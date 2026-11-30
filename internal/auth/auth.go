// Package auth signs organizers in through the Portiko provider at
// accounts.beerbeerbeer.me (PRD §5.3). Portiko says who someone is; the
// organizers table says what they may do. The site is a relying party built
// on Portiko's rp and rp/session/pgstore, as ShortLinks' external mode is.
package auth

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Kolonnade/Portiko/rp"
	"github.com/Kolonnade/Portiko/rp/session"
	"github.com/Kolonnade/Portiko/rp/session/pgstore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/brennanMKE/BeerMeWebsite/internal/config"
)

// Organizer is someone allowed into /admin.
type Organizer struct {
	ID          string `json:"id"`
	Email       string `json:"email,omitempty"`
	DisplayName string `json:"displayName"`
	IsAdmin     bool   `json:"isAdmin"`
}

// Auth is the relying party. It binds to the provider in the background, so
// the public site serves even while accounts.beerbeerbeer.me is unreachable;
// until then sign-in answers 503.
type Auth struct {
	cfg   *config.Config
	pool  *pgxpool.Pool
	log   *slog.Logger
	state atomic.Pointer[state]
	// HTTPClient reaches the provider; nil uses a client with a timeout.
	HTTPClient *http.Client
}

type state struct {
	client   *rp.Client
	sessions *pgstore.Store
}

// New returns an unbound Auth.
func New(cfg *config.Config, pool *pgxpool.Pool, log *slog.Logger) *Auth {
	return &Auth{cfg: cfg, pool: pool, log: log}
}

// Enabled reports whether sign-in is configured at all.
func (a *Auth) Enabled() bool { return a.cfg.SignInEnabled() }

// Ready reports whether the provider has been reached.
func (a *Auth) Ready() bool { return a.state.Load() != nil }

// Start binds to the provider, retrying with backoff until ctx ends.
func (a *Auth) Start(ctx context.Context) {
	if !a.Enabled() {
		return
	}
	go func() {
		wait := time.Second
		for {
			err := a.Bind(ctx)
			if err == nil {
				a.log.Info("sign-in ready", "issuer", a.cfg.PortikoIssuer, "client_id", a.cfg.PortikoClientID)
				return
			}
			a.log.Warn("sign-in unavailable; retrying", "issuer", a.cfg.PortikoIssuer, "in", wait, "err", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			wait = min(wait*2, time.Minute)
		}
	}()
}

// Bind discovers the provider and makes sign-in live.
func (a *Auth) Bind(ctx context.Context) error {
	store, err := pgstore.New(pgstore.Config{Pool: a.pool, Key: deriveKey(a.cfg.CookieKey, "rp sessions"), Table: "rp_sessions"})
	if err != nil {
		return err
	}
	if err := store.Migrate(ctx); err != nil {
		return err
	}
	hc := a.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 15 * time.Second}
	}
	client, err := rp.New(ctx, rp.Config{
		Issuer:       a.cfg.PortikoIssuer,
		ClientID:     a.cfg.PortikoClientID,
		ClientSecret: a.cfg.PortikoClientSecret,
		RedirectURL:  a.cfg.BaseURL + "/auth/callback",
		Sessions:     store,
		Scopes:       []string{"email", "profile"},
		HTTPClient:   hc,
		Insecure:     strings.HasPrefix(a.cfg.BaseURL, "http://"),
		CookieKey:    deriveKey(a.cfg.CookieKey, "rp cookies"),
		OnSignIn:     a.onSignIn,
	})
	if err != nil {
		return err
	}
	a.state.Store(&state{client: client, sessions: store})
	go store.RunPruner(ctx, time.Hour)
	return nil
}

// deriveKey separates COOKIE_KEY into independent 32-byte keys, one per use.
func deriveKey(root, purpose string) []byte {
	h := sha256.New()
	h.Write([]byte("beerme " + purpose + "\x00"))
	h.Write([]byte(root))
	return h.Sum(nil)
}

// Routes mounts the relying-party endpoints.
func (a *Auth) Routes(mux interface {
	HandleFunc(string, func(http.ResponseWriter, *http.Request))
}) {
	ready := func(h func(*state) http.Handler) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			st := a.state.Load()
			if st == nil {
				unavailable(w, a.Enabled())
				return
			}
			h(st).ServeHTTP(w, r)
		}
	}
	mux.HandleFunc("GET /auth/login", ready(func(s *state) http.Handler { return s.client.LoginHandler() }))
	mux.HandleFunc("GET /auth/callback", ready(func(s *state) http.Handler { return s.client.CallbackHandler() }))
	mux.HandleFunc("POST /auth/backchannel", ready(func(s *state) http.Handler { return s.client.BackchannelLogoutHandler() }))
	mux.HandleFunc("POST /auth/events", ready(func(s *state) http.Handler { return s.client.EventsHandler() }))
	mux.HandleFunc("POST /auth/logout", ready(func(s *state) http.Handler {
		return a.sameOrigin(s.client.EndSessionHandler("/"))
	}))
	mux.HandleFunc("GET /api/me", func(w http.ResponseWriter, r *http.Request) {
		a.Optional(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			writeJSON(w, http.StatusOK, a.Me(r))
		})).ServeHTTP(w, r)
	})
}

func unavailable(w http.ResponseWriter, enabled bool) {
	if !enabled {
		http.Error(w, "Sign-in is not set up on this server.", http.StatusNotFound)
		return
	}
	w.Header().Set("Retry-After", "60")
	http.Error(w, "Sign-in is unavailable right now. Try again in a minute.", http.StatusServiceUnavailable)
}

// sameOrigin refuses a state-changing request another site's page sent.
func (a *Auth) sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !a.SameOrigin(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// SameOrigin reports whether a state-changing request came from this
// site's own pages: its Origin is the site's, or, with no Origin, the
// browser does not say it came from elsewhere.
func (a *Auth) SameOrigin(r *http.Request) bool {
	if o := r.Header.Get("Origin"); o != "" {
		return o == origin(a.cfg.BaseURL)
	}
	site := r.Header.Get("Sec-Fetch-Site")
	return site == "" || site == "same-origin"
}

func origin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// Require runs next for a signed-in person and sends anyone else to sign in.
func (a *Auth) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		st := a.state.Load()
		if st == nil {
			next.ServeHTTP(w, r) // the page explains that sign-in is off or unavailable
			return
		}
		st.client.RequireUser(next).ServeHTTP(w, r)
	})
}

// Optional attaches the session when there is one.
func (a *Auth) Optional(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		st := a.state.Load()
		if st == nil {
			next.ServeHTTP(w, r)
			return
		}
		st.client.OptionalUser(next).ServeHTTP(w, r)
	})
}

// MeView is what the admin page knows about the person viewing it.
type MeView struct {
	SignInEnabled bool       `json:"signInEnabled"`
	SignInReady   bool       `json:"signInReady"`
	SignedIn      bool       `json:"signedIn"`
	Name          string     `json:"name,omitempty"`
	Avatar        string     `json:"avatar,omitempty"`
	Organizer     *Organizer `json:"organizer"`
	AccountsURL   string     `json:"accountsUrl,omitempty"`
}

// Me describes the request's person; use it under Require or Optional. It
// never carries an email address: the page doesn't need one, and showing it
// on screen is a privacy leak.
func (a *Auth) Me(r *http.Request) MeView {
	v := MeView{SignInEnabled: a.Enabled(), SignInReady: a.Ready(), AccountsURL: a.cfg.PortikoIssuer}
	s, ok := rp.SessionFrom(r.Context())
	if !ok {
		return v
	}
	v.SignedIn, v.Name, v.Avatar = true, notEmail(s.Name), s.Avatar
	if o, err := a.OrganizerBySubject(r.Context(), s.Subject); err == nil {
		o.Email, o.DisplayName = "", notEmail(o.DisplayName)
		v.Organizer = o
	} else if !errors.Is(err, pgx.ErrNoRows) {
		a.log.Error("organizer lookup", "err", err)
	}
	return v
}

// OrganizerBySubject finds an active organizer.
func (a *Auth) OrganizerBySubject(ctx context.Context, subject string) (*Organizer, error) {
	var o Organizer
	err := a.pool.QueryRow(ctx, `SELECT id, email, display_name, is_admin FROM organizers
		WHERE subject = $1 AND disabled_at IS NULL`, subject).Scan(&o.ID, &o.Email, &o.DisplayName, &o.IsAdmin)
	if err != nil {
		return nil, err
	}
	return &o, nil
}

// onSignIn links the Portiko account to an organizer: by subject, else to an
// invitation for its verified email, else (for ADMIN_EMAIL) as the first
// admin. Anyone else still signs in; they just are not an organizer.
func (a *Auth) onSignIn(ctx context.Context, s *session.Session) error {
	return SignIn(ctx, a.pool, a.cfg.AdminEmail, s.Subject, s.Email, s.Name)
}

// SignIn is onSignIn's logic, exported for tests.
func SignIn(ctx context.Context, pool *pgxpool.Pool, adminEmail, subject, email, name string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if subject == "" || email == "" {
		return errors.New("auth: the sign-in carries no subject or email")
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var id string
		err := tx.QueryRow(ctx, `UPDATE organizers SET last_sign_in_at = now(),
				display_name = CASE WHEN $2 <> '' THEN $2 ELSE display_name END
			WHERE subject = $1 RETURNING id`, subject, name).Scan(&id)
		action := "organizer.sign_in"
		if errors.Is(err, pgx.ErrNoRows) {
			// An invitation for this email, or the configured first admin.
			err = tx.QueryRow(ctx, `UPDATE organizers SET subject = $1, last_sign_in_at = now(),
					display_name = CASE WHEN $3 <> '' THEN $3 ELSE display_name END
				WHERE lower(email) = $2 AND subject IS NULL RETURNING id`, subject, email, name).Scan(&id)
			action = "organizer.joined"
			if errors.Is(err, pgx.ErrNoRows) && adminEmail != "" && email == adminEmail {
				err = tx.QueryRow(ctx, `INSERT INTO organizers (subject, email, display_name, is_admin, last_sign_in_at)
					VALUES ($1, $2, $3, true, now())
					ON CONFLICT (lower(email)) DO NOTHING RETURNING id`, subject, email, name).Scan(&id)
				action = "organizer.created_admin"
			}
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // signed in, but not an organizer
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO audit_log (actor, action, subject) VALUES ($1, $2, $3)`, id, action, "organizer:"+id)
		return err
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

type principalKey struct{}

// Principal is who is calling an organizer operation: the organizer, and
// the API key they called with, if any.
type Principal struct {
	Organizer *Organizer
	KeyID     string     // "" for a browser session
	KeyName   string     // the key's name, recorded in the audit log
	Scopes    []string   // what this caller may do; a session holds every scope its organizer may
	ExpiresAt *time.Time // the key's expiry; nil for a session
	Via       string     // "session", "api_key", "mcp" or "upload": the route the call came in by
}

// WithPrincipal attaches a caller to a context.
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, p)
}

// PrincipalFrom returns the caller WithPrincipal attached.
func PrincipalFrom(ctx context.Context) (*Principal, bool) {
	p, ok := ctx.Value(principalKey{}).(*Principal)
	return p, ok && p != nil && p.Organizer != nil
}

// WithOrganizer attaches an organizer signed in with a browser session.
func WithOrganizer(ctx context.Context, o *Organizer) context.Context {
	return WithPrincipal(ctx, &Principal{Organizer: o, Via: "session"})
}

// OrganizerFrom returns the organizer behind the context's caller.
func OrganizerFrom(ctx context.Context) (*Organizer, bool) {
	p, ok := PrincipalFrom(ctx)
	if !ok {
		return nil, false
	}
	return p.Organizer, true
}

// SessionOrganizer is the active organizer signed in on r's browser
// session; run it under Optional. Otherwise it gives the status to answer
// (401 not signed in, 403 not an organizer, 503 provider unreachable, 404
// sign-in off) and a message to show.
func (a *Auth) SessionOrganizer(r *http.Request) (*Organizer, int, string) {
	if a.state.Load() == nil {
		if !a.Enabled() {
			return nil, http.StatusNotFound, "sign-in is not set up on this server; use an API key"
		}
		return nil, http.StatusServiceUnavailable, "sign-in is unavailable right now; try again in a minute"
	}
	s, ok := rp.SessionFrom(r.Context())
	if !ok {
		return nil, http.StatusUnauthorized, "not signed in: send an API key (Authorization: Bearer bm_…) or sign in at /admin"
	}
	o, err := a.OrganizerBySubject(r.Context(), s.Subject)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, http.StatusForbidden, "this account is not an organizer"
	}
	if err != nil {
		a.log.Error("organizer lookup", "err", err)
		return nil, http.StatusInternalServerError, "internal error"
	}
	return o, 0, ""
}

// notEmail drops a name that is really an email address, which some accounts
// use as their display name.
func notEmail(name string) string {
	if strings.Contains(name, "@") {
		return ""
	}
	return name
}
