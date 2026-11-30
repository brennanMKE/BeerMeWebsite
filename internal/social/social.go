// Package social posts each event to the location's Bluesky and Mastodon
// accounts (PRD §5.4, docs/social-posts.md).
//
// Connections are saved per location with their credentials sealed
// (seal.go); the credentials are write-only. Publishing, cancelling,
// unpublishing and editing an event write social_posts rows in the same
// transaction (lifecycle.go, called by internal/admin through its Hooks).
// The worker (worker.go) sends due rows, each at most once. The operations
// on /api/v1 and /admin/mcp call this package through internal/operations.
package social

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/brennanMKE/BeerMeWebsite/internal/apierr"
	"github.com/brennanMKE/BeerMeWebsite/internal/audit"
	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
	"github.com/brennanMKE/BeerMeWebsite/internal/bluesky"
	"github.com/brennanMKE/BeerMeWebsite/internal/locations"
	"github.com/brennanMKE/BeerMeWebsite/internal/mastodon"
)

// Service runs social posting.
type Service struct {
	Pool    *pgxpool.Pool
	Store   *locations.Store
	BaseURL string
	Sealer  *Sealer // nil: ENCRYPTION_KEY is unset and connections are off
	DryRun  bool    // SOCIAL_DRY_RUN: record what would be sent, call no network
	// EnvPaused is SOCIAL_PAUSED: nothing is sent, and the setting can't undo it.
	EnvPaused bool
	Images    ImageSource // the event's picture; nil sends text only
	Log       *slog.Logger
	Now       func() time.Time // nil is time.Now

	wakeOnce sync.Once
	wake     chan struct{}
	cmu      sync.Mutex
	clients  map[string]any // live clients by connection, so a Bluesky session is reused
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) log() *slog.Logger {
	if s.Log == nil {
		return slog.Default()
	}
	return s.Log
}

func (s *Service) wakeCh() chan struct{} {
	s.wakeOnce.Do(func() { s.wake = make(chan struct{}, 1) })
	return s.wake
}

// Wake asks the worker to look for due posts now.
func (s *Service) Wake() {
	select {
	case s.wakeCh() <- struct{}{}:
	default:
	}
}

// Enabled reports whether connections can be saved (ENCRYPTION_KEY is set).
func (s *Service) Enabled() bool { return s != nil && s.Sealer != nil }

const pausedKey = "social_paused"

// Paused reports whether sending is paused, and by what: "environment"
// (SOCIAL_PAUSED) or "settings" (an organizer).
func (s *Service) Paused(ctx context.Context) (bool, string, error) {
	if s.EnvPaused {
		return true, "environment", nil
	}
	var v string
	err := s.Pool.QueryRow(ctx, `SELECT value FROM server_settings WHERE key = $1`, pausedKey).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, "", nil
	}
	if err != nil {
		return false, "", err
	}
	if v == "true" {
		return true, "settings", nil
	}
	return false, "", nil
}

// SetPaused pauses or resumes all sending. Anyone with social:write may
// pause; resuming takes an admin organizer, and cannot undo SOCIAL_PAUSED.
func (s *Service) SetPaused(ctx context.Context, paused bool) (StatusView, error) {
	if !paused {
		if p, ok := auth.PrincipalFrom(ctx); !ok || !p.Organizer.IsAdmin {
			return StatusView{}, apierr.Forbidden("Only an admin organizer can resume posting.")
		}
		if s.EnvPaused {
			return StatusView{}, apierr.Conflict("Posting is paused by SOCIAL_PAUSED on the server; it resumes when that is unset and the server restarts.")
		}
	}
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		v := map[bool]string{true: "true", false: "false"}[paused]
		if _, err := tx.Exec(ctx, `INSERT INTO server_settings (key, value) VALUES ($1, $2)
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, pausedKey, v); err != nil {
			return err
		}
		return audit.Write(ctx, tx, map[bool]string{true: "social.paused", false: "social.resumed"}[paused], "social", nil)
	})
	if err != nil {
		return StatusView{}, err
	}
	if !paused {
		s.Wake()
	}
	return s.status(ctx, nil)
}

// ---- views

// ConnectionView is one network's account for a location. It never holds
// the credentials.
type ConnectionView struct {
	Network       string     `json:"network"`
	Connected     bool       `json:"connected"`
	Account       string     `json:"account,omitempty" jsonschema:"Bluesky handle, or Mastodon instance URL"`
	Service       string     `json:"service,omitempty" jsonschema:"Bluesky PDS, when not bsky.social"`
	Status        string     `json:"status,omitempty" jsonschema:"last test: unchecked, ok or error"`
	AccountName   string     `json:"accountName,omitempty" jsonschema:"the account the network says this is"`
	LastCheckedAt *time.Time `json:"lastCheckedAt,omitempty"`
	LastError     string     `json:"lastError,omitempty"`
	UpdatedAt     *time.Time `json:"updatedAt,omitempty"`
}

// SettingsView is a location's post settings.
type SettingsView struct {
	Templates            map[string]string `json:"templates" jsonschema:"by kind: announce, reminder, cancelled"`
	Defaults             map[string]string `json:"defaults" jsonschema:"the built-in template for each kind"`
	Hashtags             []string          `json:"hashtags" jsonschema:"without #, at most 2"`
	AnnounceDelayMinutes int               `json:"announceDelayMinutes"`
	ReminderTime         string            `json:"reminderTime" jsonschema:"HH:MM local on the event day"`
	ReviewFirst          bool              `json:"reviewFirst" jsonschema:"new posts wait as drafts for Send now"`
	Placeholders         []string          `json:"placeholders"`
}

// StatusView is whether and where a location posts.
type StatusView struct {
	Enabled     bool             `json:"enabled" jsonschema:"false when ENCRYPTION_KEY is unset: no connections"`
	DryRun      bool             `json:"dryRun" jsonschema:"SOCIAL_DRY_RUN: posts are recorded, not sent"`
	Paused      bool             `json:"paused"`
	PausedBy    string           `json:"pausedBy,omitempty" jsonschema:"environment or settings"`
	Connections []ConnectionView `json:"connections,omitempty"`
	Settings    *SettingsView    `json:"settings,omitempty"`
}

func (s *Service) location(ctx context.Context, slug string) (*locations.Location, error) {
	c, err := s.Store.LocationBySlug(ctx, slug)
	if errors.Is(err, locations.ErrNotFound) {
		return nil, apierr.NotFound("location "+slug, "list_locations gives the slugs (\"sf\" is San Francisco)")
	}
	return c, err
}

// Status is a location's connections (no secrets), settings and the switches.
func (s *Service) Status(ctx context.Context, slug string) (StatusView, error) {
	c, err := s.location(ctx, slug)
	if err != nil {
		return StatusView{}, err
	}
	return s.status(ctx, c)
}

func (s *Service) status(ctx context.Context, c *locations.Location) (StatusView, error) {
	paused, by, err := s.Paused(ctx)
	if err != nil {
		return StatusView{}, err
	}
	v := StatusView{Enabled: s.Enabled(), DryRun: s.DryRun, Paused: paused, PausedBy: by}
	if c == nil {
		return v, nil
	}
	if v.Connections, err = s.connections(ctx, c.ID); err != nil {
		return StatusView{}, err
	}
	set, err := loadSettings(ctx, s.Pool, c)
	if err != nil {
		return StatusView{}, err
	}
	v.Settings = set.view(c)
	return v, nil
}

func (s *Service) connections(ctx context.Context, locationID string) ([]ConnectionView, error) {
	out := make([]ConnectionView, len(Networks))
	for i, n := range Networks {
		out[i] = ConnectionView{Network: n}
	}
	rows, err := s.Pool.Query(ctx, `SELECT network, account, service, status, account_name, last_checked_at, last_error, updated_at
		FROM social_connections WHERE location_id = $1`, locationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var v ConnectionView
		var at time.Time
		if err := rows.Scan(&v.Network, &v.Account, &v.Service, &v.Status, &v.AccountName, &v.LastCheckedAt, &v.LastError, &at); err != nil {
			return nil, err
		}
		v.Connected, v.UpdatedAt = true, &at
		for i := range out {
			if out[i].Network == v.Network {
				out[i] = v
			}
		}
	}
	return out, rows.Err()
}

// ---- settings

type settings struct {
	templates   map[string]string // "" is the default
	delay       int
	reminder    string // HH:MM
	reviewFirst bool
	hashtags    []string
}

func loadSettings(ctx context.Context, q querier, c *locations.Location) (settings, error) {
	set := settings{templates: map[string]string{}, delay: 2, reminder: "10:00", hashtags: c.Hashtags}
	var a, r, x string
	err := q.QueryRow(ctx, `SELECT announce_template, reminder_template, cancelled_template, announce_delay_minutes,
			to_char(reminder_time, 'HH24:MI'), review_first FROM social_settings WHERE location_id = $1`, c.ID).
		Scan(&a, &r, &x, &set.delay, &set.reminder, &set.reviewFirst)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return set, err
	}
	set.templates[Announce], set.templates[Reminder], set.templates[Cancelled] = a, r, x
	if set.hashtags == nil {
		set.hashtags = []string{}
	}
	return set, nil
}

func (set settings) template(kind, locationName string) string {
	if t := set.templates[kind]; t != "" {
		return t
	}
	return DefaultTemplate(kind, locationName)
}

func (set settings) view(c *locations.Location) *SettingsView {
	v := &SettingsView{Templates: map[string]string{}, Defaults: map[string]string{}, Hashtags: set.hashtags,
		AnnounceDelayMinutes: set.delay, ReminderTime: set.reminder, ReviewFirst: set.reviewFirst, Placeholders: Placeholders}
	for _, k := range Kinds {
		v.Templates[k] = set.template(k, c.Name)
		v.Defaults[k] = DefaultTemplate(k, c.Name)
	}
	return v
}

// SettingsInput changes a location's post settings; fields left out keep
// their values.
type SettingsInput struct {
	Templates            map[string]string `json:"templates,omitempty" jsonschema:"by kind; empty restores the default"`
	Hashtags             *[]string         `json:"hashtags,omitempty"`
	AnnounceDelayMinutes *int              `json:"announceDelayMinutes,omitempty" jsonschema:"0-10080"`
	ReminderTime         *string           `json:"reminderTime,omitempty" jsonschema:"HH:MM"`
	ReviewFirst          *bool             `json:"reviewFirst,omitempty"`
}

func requireAdmin(ctx context.Context) error {
	if p, ok := auth.PrincipalFrom(ctx); !ok || !p.Organizer.IsAdmin {
		return apierr.Forbidden("Only an admin organizer can change social accounts and settings.")
	}
	return nil
}

// UpdateSettings changes the templates, hashtags and timing. Admins only.
// Posts already written keep their text.
func (s *Service) UpdateSettings(ctx context.Context, slug string, in SettingsInput) (StatusView, error) {
	if err := requireAdmin(ctx); err != nil {
		return StatusView{}, err
	}
	c, err := s.location(ctx, slug)
	if err != nil {
		return StatusView{}, err
	}
	set, err := loadSettings(ctx, s.Pool, c)
	if err != nil {
		return StatusView{}, err
	}
	for k, t := range in.Templates {
		if !contains(Kinds, k) {
			return StatusView{}, apierr.Field("templates", "%q is not a kind of post: announce, reminder or cancelled.", k)
		}
		t = strings.TrimSpace(strings.ReplaceAll(t, "\r\n", "\n"))
		if err := CheckTemplate("templates."+k, t); err != nil {
			return StatusView{}, err
		}
		if t == DefaultTemplate(k, c.Name) {
			t = ""
		}
		set.templates[k] = t
	}
	if in.Hashtags != nil {
		if set.hashtags, err = CleanHashtags(*in.Hashtags); err != nil {
			return StatusView{}, err
		}
	}
	if in.AnnounceDelayMinutes != nil {
		if *in.AnnounceDelayMinutes < 0 || *in.AnnounceDelayMinutes > 10080 {
			return StatusView{}, apierr.Field("announceDelayMinutes", "Give a delay from 0 to 10080 minutes (a week).")
		}
		set.delay = *in.AnnounceDelayMinutes
	}
	if in.ReminderTime != nil {
		if _, err := time.Parse("15:04", *in.ReminderTime); err != nil {
			return StatusView{}, apierr.Field("reminderTime", "Give the reminder time as HH:MM, such as 10:00.")
		}
		set.reminder = *in.ReminderTime
	}
	if in.ReviewFirst != nil {
		set.reviewFirst = *in.ReviewFirst
	}
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO social_settings (location_id, announce_template, reminder_template, cancelled_template,
				announce_delay_minutes, reminder_time, review_first, updated_by, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now())
			ON CONFLICT (location_id) DO UPDATE SET announce_template = EXCLUDED.announce_template,
				reminder_template = EXCLUDED.reminder_template, cancelled_template = EXCLUDED.cancelled_template,
				announce_delay_minutes = EXCLUDED.announce_delay_minutes, reminder_time = EXCLUDED.reminder_time,
				review_first = EXCLUDED.review_first, updated_by = EXCLUDED.updated_by, updated_at = now()`,
			c.ID, set.templates[Announce], set.templates[Reminder], set.templates[Cancelled],
			set.delay, set.reminder, set.reviewFirst, actorID(ctx)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE locations SET hashtags = $2, updated_at = now() WHERE id = $1`, c.ID, set.hashtags); err != nil {
			return err
		}
		return audit.Write(ctx, tx, "social.settings.updated", "location:"+c.ID, map[string]any{
			"hashtags": set.hashtags, "announce_delay_minutes": set.delay, "reminder_time": set.reminder, "review_first": set.reviewFirst})
	})
	if err != nil {
		return StatusView{}, err
	}
	return s.Status(ctx, slug)
}

func actorID(ctx context.Context) *string {
	if p, ok := auth.PrincipalFrom(ctx); ok {
		return &p.Organizer.ID
	}
	return nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// ---- connections

// ConnectionInput is an account to connect. Secret is the Bluesky app
// password or the Mastodon access token; left empty on a saved connection,
// the saved one is kept.
type ConnectionInput struct {
	Account string `json:"account" jsonschema:"Bluesky handle (sf.beerbeerbeer.me) or Mastodon instance URL (https://…)"`
	Secret  string `json:"secret,omitempty" jsonschema:"app password or access token; write-only"`
	Service string `json:"service,omitempty" jsonschema:"Bluesky PDS URL; default https://bsky.social"`
}

type credentials struct {
	Secret string `json:"secret"`
}

func checkNetwork(n string) error {
	if !contains(Networks, n) {
		return apierr.NotFound("network "+n, "the networks are bluesky and mastodon")
	}
	return nil
}

func errDisabled() error {
	return apierr.Conflict("Social connections are off: ENCRYPTION_KEY isn't set on this server (docs/configuration.md).")
}

// cleanConnection checks an account for a network.
func cleanConnection(network string, in *ConnectionInput) error {
	in.Account, in.Secret, in.Service = strings.TrimSpace(in.Account), strings.TrimSpace(in.Secret), strings.TrimSpace(in.Service)
	switch network {
	case Bluesky:
		in.Account = strings.ToLower(strings.TrimPrefix(in.Account, "@"))
		if !handleRE(in.Account) {
			return apierr.Field("account", "Give the Bluesky handle, such as sf.beerbeerbeer.me.")
		}
		if in.Service != "" {
			u, err := bluesky.ParsePDS(in.Service)
			if err != nil {
				return apierr.Field("service", "The PDS must be an https URL, such as https://bsky.social.")
			}
			in.Service = u.String()
			if in.Service == bluesky.DefaultPDSURL {
				in.Service = ""
			}
		}
	case Mastodon:
		if !strings.Contains(in.Account, "://") {
			in.Account = "https://" + in.Account
		}
		u, err := url.Parse(in.Account)
		if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" ||
			(u.Scheme != "https" && !(u.Scheme == "http" && bluesky.IsLoopback(u.Hostname()))) {
			return apierr.Field("account", "Give the Mastodon instance as an https URL, such as https://mastodon.social.")
		}
		in.Account = u.Scheme + "://" + strings.ToLower(u.Host) + strings.TrimRight(u.Path, "/")
		in.Service = ""
	}
	if len(in.Secret) > 500 {
		return apierr.Field("secret", "That is too long to be an app password or access token.")
	}
	return nil
}

func handleRE(h string) bool {
	if len(h) < 3 || len(h) > 253 || !strings.Contains(h, ".") {
		return false
	}
	for _, part := range strings.Split(h, ".") {
		if part == "" || len(part) > 63 || part[0] == '-' || part[len(part)-1] == '-' {
			return false
		}
		for _, r := range part {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return false
			}
		}
	}
	return true
}

// SaveConnection seals and saves an account for a location, then tests it.
// It is saved even when the test fails, so a network outage doesn't lose
// what was typed; the result says what the test found. Admins only.
func (s *Service) SaveConnection(ctx context.Context, slug, network string, in ConnectionInput) (ConnectionView, error) {
	if err := requireAdmin(ctx); err != nil {
		return ConnectionView{}, err
	}
	if err := checkNetwork(network); err != nil {
		return ConnectionView{}, err
	}
	if !s.Enabled() {
		return ConnectionView{}, errDisabled()
	}
	c, err := s.location(ctx, slug)
	if err != nil {
		return ConnectionView{}, err
	}
	if err := cleanConnection(network, &in); err != nil {
		return ConnectionView{}, err
	}
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var sealed []byte
		if in.Secret == "" {
			err := tx.QueryRow(ctx, `SELECT sealed FROM social_connections WHERE location_id = $1 AND network = $2`, c.ID, network).Scan(&sealed)
			if errors.Is(err, pgx.ErrNoRows) {
				what := map[string]string{Bluesky: "the app password", Mastodon: "the access token"}[network]
				return apierr.Field("secret", "Paste %s.", what)
			}
			if err != nil {
				return err
			}
		} else {
			plain, _ := json.Marshal(credentials{Secret: in.Secret})
			if sealed, err = s.Sealer.Seal(plain, c.ID, network); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO social_connections (location_id, network, account, service, sealed,
				status, account_name, last_checked_at, last_error, updated_by, updated_at)
			VALUES ($1, $2, $3, $4, $5, 'unchecked', '', NULL, '', $6, now())
			ON CONFLICT (location_id, network) DO UPDATE SET account = EXCLUDED.account, service = EXCLUDED.service,
				sealed = EXCLUDED.sealed, status = 'unchecked', account_name = '', last_checked_at = NULL, last_error = '',
				updated_by = EXCLUDED.updated_by, updated_at = now()`,
			c.ID, network, in.Account, in.Service, sealed, actorID(ctx)); err != nil {
			return err
		}
		// Never the secret, not even whether it changed: just the account.
		return audit.Write(ctx, tx, "social.connection.saved", "location:"+c.ID, map[string]any{"network": network, "account": in.Account})
	})
	if err != nil {
		return ConnectionView{}, err
	}
	return s.TestConnection(ctx, slug, network)
}

// TestConnection signs in with the saved credentials and records which
// account they are. A failure is recorded with a fixed message, never the
// network's own text.
func (s *Service) TestConnection(ctx context.Context, slug, network string) (ConnectionView, error) {
	if err := requireAdmin(ctx); err != nil {
		return ConnectionView{}, err
	}
	if err := checkNetwork(network); err != nil {
		return ConnectionView{}, err
	}
	if !s.Enabled() {
		return ConnectionView{}, errDisabled()
	}
	c, err := s.location(ctx, slug)
	if err != nil {
		return ConnectionView{}, err
	}
	conn, err := s.loadConnection(ctx, s.Pool, c.ID, network)
	if err != nil {
		return ConnectionView{}, err
	}
	if conn == nil {
		return ConnectionView{}, apierr.NotFound(network+" connection", "save the account first")
	}
	name, testErr := s.verify(ctx, conn)
	status, msg := "ok", ""
	if testErr != nil {
		status, msg = "error", testMessage(network, conn, testErr)
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE social_connections SET status = $3, account_name = $4, last_checked_at = now(), last_error = $5
		WHERE location_id = $1 AND network = $2`, c.ID, network, status, name, msg); err != nil {
		return ConnectionView{}, err
	}
	views, err := s.connections(ctx, c.ID)
	if err != nil {
		return ConnectionView{}, err
	}
	for _, v := range views {
		if v.Network == network {
			return v, nil
		}
	}
	return ConnectionView{}, nil
}

// DeleteConnection removes a location's account. Posts waiting to go to it
// are cancelled; posts already sent stay on the network. Admins only.
func (s *Service) DeleteConnection(ctx context.Context, slug, network string) (ConnectionView, error) {
	if err := requireAdmin(ctx); err != nil {
		return ConnectionView{}, err
	}
	if err := checkNetwork(network); err != nil {
		return ConnectionView{}, err
	}
	c, err := s.location(ctx, slug)
	if err != nil {
		return ConnectionView{}, err
	}
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM social_connections WHERE location_id = $1 AND network = $2`, c.ID, network)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		n, err := tx.Exec(ctx, `UPDATE social_posts p SET state = 'cancelled', last_error = 'The account was disconnected.', updated_at = now()
			FROM events e WHERE e.id = p.event_id AND e.location_id = $1 AND p.network = $2 AND p.state IN ('draft', 'scheduled', 'failed')`,
			c.ID, network)
		if err != nil {
			return err
		}
		return audit.Write(ctx, tx, "social.connection.deleted", "location:"+c.ID, map[string]any{"network": network, "posts_cancelled": n.RowsAffected()})
	})
	if err != nil {
		return ConnectionView{}, err
	}
	s.dropClients(c.ID, network)
	return ConnectionView{Network: network}, nil
}

// connection is a saved account with its secret opened.
type connection struct {
	locationID, network, account, service string
	sealed                                []byte
}

func (s *Service) loadConnection(ctx context.Context, q querier, locationID, network string) (*connection, error) {
	c := &connection{locationID: locationID, network: network}
	err := q.QueryRow(ctx, `SELECT account, service, sealed FROM social_connections WHERE location_id = $1 AND network = $2`,
		locationID, network).Scan(&c.account, &c.service, &c.sealed)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return c, err
}

func (s *Service) secret(c *connection) (string, error) {
	if s.Sealer == nil {
		return "", errors.New("social connections are off: ENCRYPTION_KEY is unset")
	}
	plain, err := s.Sealer.Open(c.sealed, c.locationID, c.network)
	if err != nil {
		return "", err
	}
	var cr credentials
	if err := json.Unmarshal(plain, &cr); err != nil || cr.Secret == "" {
		return "", ErrOpen
	}
	return cr.Secret, nil
}

func (c *connection) cacheKey() string {
	return c.locationID + "\x00" + c.network + "\x00" + c.account + "\x00" + c.service + "\x00" + string(c.sealed)
}

// client returns the live client for a connection, reusing one built from
// the same saved values so a Bluesky session is not re-created per post.
func (s *Service) client(c *connection) (any, string, error) {
	secret, err := s.secret(c)
	if err != nil {
		return nil, "", err
	}
	s.cmu.Lock()
	defer s.cmu.Unlock()
	if cl, ok := s.clients[c.cacheKey()]; ok {
		return cl, secret, nil
	}
	var cl any
	switch c.network {
	case Bluesky:
		b, err := bluesky.New(c.service, c.account, secret)
		if err != nil || b == nil {
			return nil, secret, errors.New("bluesky: the saved connection is incomplete")
		}
		cl = b
	case Mastodon:
		m, err := mastodon.New(c.account, secret)
		if err != nil || m == nil {
			return nil, secret, errors.New("mastodon: the saved connection is incomplete")
		}
		cl = m
	}
	if s.clients == nil {
		s.clients = map[string]any{}
	}
	s.clients[c.cacheKey()] = cl
	return cl, secret, nil
}

func (s *Service) dropClients(locationID, network string) {
	s.cmu.Lock()
	defer s.cmu.Unlock()
	for k := range s.clients {
		if strings.HasPrefix(k, locationID+"\x00"+network+"\x00") {
			delete(s.clients, k)
		}
	}
}

// verify signs in and returns the account's name.
func (s *Service) verify(ctx context.Context, c *connection) (string, error) {
	s.dropClients(c.locationID, c.network) // a test always signs in afresh
	cl, _, err := s.client(c)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	switch cl := cl.(type) {
	case *bluesky.Client:
		h, err := cl.VerifyCredentials(ctx)
		if err != nil {
			return "", err
		}
		return "@" + h, nil
	case *mastodon.Client:
		a, err := cl.VerifyCredentials(ctx)
		if err != nil {
			return "", err
		}
		u, _ := url.Parse(c.account)
		return "@" + a.Acct + "@" + u.Host, nil
	}
	return "", errors.New("unknown network")
}

// testMessage turns a connection failure into a fixed, secret-free message.
func testMessage(network string, c *connection, err error) string {
	host := "bsky.social"
	if network == Mastodon {
		if u, perr := url.Parse(c.account); perr == nil {
			host = u.Host
		}
	} else if c.service != "" {
		if u, perr := url.Parse(c.service); perr == nil {
			host = u.Host
		}
	}
	var be *bluesky.APIError
	var me *mastodon.APIError
	switch {
	case errors.Is(err, ErrOpen):
		return "The saved credentials don't open with this server's ENCRYPTION_KEY. Save them again."
	case errors.Is(err, bluesky.ErrAuth):
		return "Bluesky refused the handle or app password. Check both, or make a new app password."
	case errors.Is(err, mastodon.ErrAuth):
		return "The instance refused the access token. Check it has write:statuses and write:media, or make a new one."
	case errors.Is(err, bluesky.ErrRateLimited), errors.Is(err, mastodon.ErrRateLimited):
		return host + " is rate limiting this account. Try again in a few minutes."
	case errors.As(err, &be) && be.Status != 0:
		return host + " answered HTTP " + strconv.Itoa(be.Status) + "."
	case errors.As(err, &me) && me.Status != 0:
		return host + " answered HTTP " + strconv.Itoa(me.Status) + "."
	}
	return "Couldn't reach " + host + "."
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}
