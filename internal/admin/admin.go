// Package admin is what organizers can do (PRD §5.2): events, venues,
// images, organizers and the audit log. It holds every business rule for
// them, once; /api/v1 and both MCP servers call it through the operation
// registry (internal/operations), and so does the admin SPA. Every change
// is written to the audit log in the same transaction.
package admin

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/brennanMKE/BeerMeWebsite/internal/apierr"
	"github.com/brennanMKE/BeerMeWebsite/internal/assets"
	"github.com/brennanMKE/BeerMeWebsite/internal/audit"
	"github.com/brennanMKE/BeerMeWebsite/internal/locations"
	"github.com/brennanMKE/BeerMeWebsite/internal/paging"
)

// Service runs organizer actions.
type Service struct {
	Pool    *pgxpool.Pool
	Store   *locations.Store
	Assets  *assets.Service // images; nil refuses uploads
	BaseURL string
	Now     func() time.Time // nil is time.Now
	// Hooks hears about every edit and status change inside its
	// transaction: social posting keeps the event's posts in step. Nil is none.
	Hooks Hooks
}

// Hooks is told of a change to an event inside the transaction making it;
// an error rolls the change back. action is publish, unpublish, cancel,
// reinstate or update.
type Hooks interface {
	EventChanged(ctx context.Context, tx pgx.Tx, eventID, action string) error
}

func (s *Service) hook(ctx context.Context, tx pgx.Tx, id, action string) error {
	if s.Hooks == nil {
		return nil
	}
	return s.Hooks.EventChanged(ctx, tx, id, action)
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func errEventNotFound() error {
	return apierr.NotFound("event", "list_events_admin lists a location's events with their ids")
}

// ---- views

// LocationView is the location settings the editor needs.
type LocationView struct {
	ID           string `json:"id"`
	Slug         string `json:"slug"`
	Name         string `json:"name"`
	TimeZone     string `json:"timeZone"`
	DefaultStart string `json:"defaultStart" jsonschema:"HH:MM, a new event's start"`
	DefaultEnd   string `json:"defaultEnd"`
	URL          string `json:"url"`
}

// VenueView is a venue in the editor.
type VenueView struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Address string  `json:"address"`
	Yelp    string  `json:"yelp"`
	Map     string  `json:"map"`
	PhotoID *string `json:"photoId"`
	Events  int     `json:"events" jsonschema:"how many events it has hosted, drafts included"`
}

// ImageView is a location image to pick from.
type ImageView struct {
	ID       string `json:"id"`
	Thumb    string `json:"thumb"`
	Card     string `json:"card"`
	Alt      string `json:"alt"`
	Filename string `json:"filename"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}

// EventView is an event in the editor, with times in the location's zone.
type EventView struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Status      string     `json:"status" jsonschema:"draft, published or cancelled"`
	Date        string     `json:"date"`  // 2026-12-08
	Start       string     `json:"start"` // 18:00
	End         string     `json:"end"`
	When        string     `json:"when"` // Tuesday, 12/8, 6PM
	Venue       *VenueView `json:"venue"`
	BannerID    *string    `json:"bannerId"`
	PhotoID     *string    `json:"photoId"`
	Banner      string     `json:"banner,omitempty"` // thumb URL, venue photo as fallback
	Notes       string     `json:"notes"`
	LumaURL     string     `json:"lumaUrl"`
	Sequence    int        `json:"sequence"`
	PublishedAt *time.Time `json:"publishedAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
	URL         string     `json:"url"` // on the public page
	Upcoming    bool       `json:"upcoming"`
}

func (s *Service) locationBySlug(ctx context.Context, slug string) (*locations.Location, error) {
	c, err := s.Store.LocationBySlug(ctx, slug)
	if errors.Is(err, locations.ErrNotFound) {
		return nil, apierr.NotFound("location "+slug, "list_locations gives the slugs (\"sf\" is San Francisco)")
	}
	return c, err
}

// Location is a location's settings.
func (s *Service) Location(ctx context.Context, slug string) (LocationView, error) {
	c, err := s.locationBySlug(ctx, slug)
	if err != nil {
		return LocationView{}, err
	}
	return LocationView{ID: c.ID, Slug: c.Slug, Name: c.Name, TimeZone: c.TimeZone,
		DefaultStart: c.DefaultStart, DefaultEnd: c.DefaultEnd, URL: s.BaseURL + "/" + c.Slug + "/"}, nil
}

const eventSelect = `
	SELECT e.id, e.location_id, e.title, e.starts_at, e.ends_at, e.status, e.banner_asset, e.photo_asset,
	       e.notes, e.luma_url, e.sequence, e.published_at, e.updated_at,
	       v.id, v.name, v.address, v.yelp_url, v.map_url, v.photo_asset
	FROM events e LEFT JOIN venues v ON v.id = e.venue_id`

type eventRow struct {
	locations.Event
	venue *VenueView
}

func scanEvent(row pgx.Row) (*eventRow, error) {
	var e eventRow
	var vid, vname, vaddr, vyelp, vmap, vphoto *string
	err := row.Scan(&e.ID, &e.LocationID, &e.Title, &e.StartsAt, &e.EndsAt, &e.Status, &e.BannerAsset, &e.PhotoAsset,
		&e.Notes, &e.LumaURL, &e.Sequence, &e.PublishedAt, &e.UpdatedAt,
		&vid, &vname, &vaddr, &vyelp, &vmap, &vphoto)
	if err != nil {
		return nil, err
	}
	if vid != nil {
		e.venue = &VenueView{ID: *vid, Name: *vname, Address: *vaddr, Yelp: *vyelp, Map: *vmap, PhotoID: vphoto}
		e.Venue = &locations.Venue{ID: *vid, Name: *vname, Address: *vaddr, YelpURL: *vyelp, MapURL: *vmap, PhotoAsset: vphoto}
	}
	return &e, nil
}

func (s *Service) view(c *locations.Location, e *eventRow, now time.Time) EventView {
	loc := c.Loc()
	st, en := e.StartsAt.In(loc), e.EndsAt.In(loc)
	v := EventView{ID: e.ID, Title: e.Title, Status: e.Status, Date: st.Format("2006-01-02"),
		Start: st.Format("15:04"), End: en.Format("15:04"), When: shortWhen(st),
		Venue: e.venue, BannerID: e.BannerAsset, PhotoID: e.PhotoAsset, Notes: e.Notes, LumaURL: e.LumaURL,
		Sequence: e.Sequence, PublishedAt: e.PublishedAt, UpdatedAt: e.UpdatedAt,
		URL: s.BaseURL + "/" + c.Slug + "/#event-" + e.ID, Upcoming: e.EndsAt.After(now)}
	v.Banner = assets.URL(e.Banner(), "thumb")
	return v
}

func shortWhen(t time.Time) string {
	if t.Minute() == 0 {
		return t.Format("Monday, 1/2, 3PM")
	}
	return t.Format("Monday, 1/2, 3:04PM")
}

// EventFilter narrows a location's events.
type EventFilter struct {
	Status string // "", draft, published or cancelled
	When   string // "", all, upcoming (soonest first) or past (newest first)
	paging.Page
}

// ListEvents lists a location's events, drafts included: upcoming soonest
// first, past and all newest first.
func (s *Service) ListEvents(ctx context.Context, slug string, f EventFilter) ([]EventView, *string, error) {
	c, err := s.locationBySlug(ctx, slug)
	if err != nil {
		return nil, nil, err
	}
	size, err := f.Size()
	if err != nil {
		return nil, nil, err
	}
	switch f.Status {
	case "", locations.Draft, locations.Published, locations.Cancelled:
	default:
		return nil, nil, apierr.Field("status", "status must be draft, published or cancelled, or left out for all.")
	}
	now := s.now()
	args := []any{c.ID}
	arg := func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}
	where, order, cmp := ` WHERE e.location_id = $1`, ` ORDER BY e.starts_at DESC, e.id DESC`, "<"
	if f.Status != "" {
		where += ` AND e.status = ` + arg(f.Status)
	}
	switch f.When {
	case "", "all":
	case "upcoming":
		where += ` AND e.ends_at > ` + arg(now)
		order, cmp = ` ORDER BY e.starts_at, e.id`, ">"
	case "past":
		where += ` AND e.ends_at <= ` + arg(now)
	default:
		return nil, nil, apierr.Field("when", "when must be upcoming, past or all.")
	}
	if f.Cursor != "" {
		var after struct {
			T  time.Time `json:"t"`
			ID string    `json:"id"`
		}
		if err := paging.Decode(f.Cursor, &after); err != nil || !isUUID(after.ID) {
			return nil, nil, paging.BadCursor()
		}
		where += ` AND (e.starts_at, e.id) ` + cmp + ` (` + arg(after.T) + `, ` + arg(after.ID) + `::uuid)`
	}
	rows, err := s.Pool.Query(ctx, eventSelect+where+order+` LIMIT `+arg(size+1), args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	out := []EventView{}
	var last *eventRow
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, nil, err
		}
		if len(out) == size {
			next := paging.Encode(map[string]any{"t": last.StartsAt, "id": last.ID})
			return out, next, nil
		}
		out = append(out, s.view(c, e, now))
		last = e
	}
	return out, nil, rows.Err()
}

func (s *Service) loadEvent(ctx context.Context, q querier, id string) (*locations.Location, *eventRow, error) {
	if !isUUID(id) {
		return nil, nil, errEventNotFound()
	}
	e, err := scanEvent(q.QueryRow(ctx, eventSelect+` WHERE e.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, errEventNotFound()
	}
	if err != nil {
		return nil, nil, err
	}
	var slug string
	if err := q.QueryRow(ctx, `SELECT slug FROM locations WHERE id = $1`, e.LocationID).Scan(&slug); err != nil {
		return nil, nil, err
	}
	c, err := s.Store.LocationBySlug(ctx, slug)
	return c, e, err
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Event is one event, drafts included.
func (s *Service) Event(ctx context.Context, id string) (EventView, error) {
	c, e, err := s.loadEvent(ctx, s.Pool, id)
	if err != nil {
		return EventView{}, err
	}
	return s.view(c, e, s.now()), nil
}

// ---- input

// VenueInput is a new venue.
type VenueInput struct {
	Name    string `json:"name"`
	Address string `json:"address,omitempty"`
	Yelp    string `json:"yelp,omitempty" jsonschema:"https URL"`
	Map     string `json:"map,omitempty" jsonschema:"https URL; default a map search for the address"`
}

func (v *VenueInput) clean() error {
	v.Name, v.Address = strings.TrimSpace(v.Name), strings.TrimSpace(v.Address)
	v.Yelp, v.Map = strings.TrimSpace(v.Yelp), strings.TrimSpace(v.Map)
	if v.Name == "" {
		return apierr.Field("venue.name", "The venue needs a name.")
	}
	if v.Yelp != "" && !isHTTPS(v.Yelp) {
		return apierr.Field("venue.yelp", "The Yelp link must start with https://.")
	}
	if v.Map != "" && !isHTTPS(v.Map) {
		return apierr.Field("venue.map", "The map link must start with https://.")
	}
	return nil
}

// EventInput is a new event, or changes to one: a field left out keeps its
// value (on create, the location's default times).
type EventInput struct {
	Title    *string     `json:"title,omitempty" jsonschema:"blank or left out: the venue's name"`
	Date     *string     `json:"date,omitempty" jsonschema:"YYYY-MM-DD, in the location's time zone"`
	Start    *string     `json:"start,omitempty" jsonschema:"HH:MM 24-hour local; default the location's"`
	End      *string     `json:"end,omitempty" jsonschema:"HH:MM; at or before start means past midnight"`
	VenueID  *string     `json:"venueId,omitempty" jsonschema:"an existing venue's id"`
	NewVenue *VenueInput `json:"newVenue,omitempty" jsonschema:"creates the venue (or reuses one with the same name and address) instead of venueId"`
	BannerID *string     `json:"bannerId,omitempty" jsonschema:"image id; empty string clears"`
	PhotoID  *string     `json:"photoId,omitempty" jsonschema:"image id; empty string clears"`
	Notes    *string     `json:"notes,omitempty" jsonschema:"at most 2000 characters, shown publicly"`
	LumaURL  *string     `json:"lumaUrl,omitempty" jsonschema:"https://luma.com/… or https://lu.ma/…; empty string clears"`
}

// form is an event's full set of fields, as the editor's form has them.
type form struct {
	Title, Date, Start, End, VenueID string
	NewVenue                         *VenueInput
	BannerID, PhotoID                *string
	Notes, LumaURL                   string
}

// apply lays in's fields over f.
func (f form) apply(in EventInput) form {
	set := func(dst *string, src *string) {
		if src != nil {
			*dst = *src
		}
	}
	set(&f.Title, in.Title)
	set(&f.Date, in.Date)
	set(&f.Start, in.Start)
	set(&f.End, in.End)
	set(&f.Notes, in.Notes)
	set(&f.LumaURL, in.LumaURL)
	if in.VenueID != nil {
		f.VenueID, f.NewVenue = *in.VenueID, nil
	}
	if in.NewVenue != nil {
		f.NewVenue = in.NewVenue
	}
	if in.BannerID != nil {
		f.BannerID = nilIfEmpty(in.BannerID)
	}
	if in.PhotoID != nil {
		f.PhotoID = nilIfEmpty(in.PhotoID)
	}
	return f
}

var lumaRE = regexp.MustCompile(`^https://(luma\.com|lu\.ma)/\S+$`)

// times turns the form's local date and times into instants. An end at or
// before the start means the night runs past midnight.
func (f *form) times(loc *time.Location) (time.Time, time.Time, error) {
	if !regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`).MatchString(f.Date) {
		return time.Time{}, time.Time{}, apierr.Field("date", "Give a date as YYYY-MM-DD, such as 2026-12-08.")
	}
	s, err := time.ParseInLocation("2006-01-02 15:04", f.Date+" "+f.Start, loc)
	if err != nil {
		if _, derr := time.Parse("2006-01-02", f.Date); derr != nil {
			return time.Time{}, time.Time{}, apierr.Field("date", "%s is not a date; give YYYY-MM-DD.", f.Date)
		}
		return time.Time{}, time.Time{}, apierr.Field("start", "Give a start time as HH:MM, 24-hour, such as 18:00.")
	}
	e, err := time.ParseInLocation("2006-01-02 15:04", f.Date+" "+f.End, loc)
	if err != nil {
		return time.Time{}, time.Time{}, apierr.Field("end", "Give an end time as HH:MM, 24-hour, such as 20:00.")
	}
	if !e.After(s) {
		e = e.AddDate(0, 0, 1)
	}
	if e.Sub(s) > 12*time.Hour {
		return time.Time{}, time.Time{}, apierr.Field("end", "An event can last at most 12 hours.")
	}
	return s, e, nil
}

func (f *form) clean() error {
	f.Title, f.Notes, f.LumaURL = strings.TrimSpace(f.Title), strings.TrimSpace(f.Notes), strings.TrimSpace(f.LumaURL)
	if f.LumaURL != "" && !lumaRE.MatchString(f.LumaURL) {
		return apierr.Field("lumaUrl", "The Luma link must look like https://luma.com/… or https://lu.ma/….")
	}
	if len(f.Notes) > 2000 {
		return apierr.Field("notes", "Notes can be at most 2,000 characters.")
	}
	if f.NewVenue != nil {
		if err := f.NewVenue.clean(); err != nil {
			return err
		}
	} else if !isUUID(f.VenueID) {
		return apierr.Field("venue", "Choose a venue (venueId from list_venues_admin), or add a new one with newVenue.")
	}
	if f.Title == "" && f.NewVenue != nil {
		f.Title = f.NewVenue.Name
	}
	for field, id := range map[string]*string{"bannerId": f.BannerID, "photoId": f.PhotoID} {
		if id != nil && !isUUID(*id) {
			return apierr.Field(field, "That image does not exist; list_images gives the ids.")
		}
	}
	return nil
}

func nilIfEmpty(p *string) *string {
	if p == nil || *p == "" {
		return nil
	}
	return p
}

// resolveVenue returns the event's venue id, creating the new venue if asked.
// A new venue with the same name and address as an existing one reuses it.
func resolveVenue(ctx context.Context, tx pgx.Tx, locationID string, f *form) (string, string, error) {
	if f.NewVenue != nil {
		v := f.NewVenue
		var id string
		err := tx.QueryRow(ctx, `INSERT INTO venues (location_id, name, address, yelp_url, map_url)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (location_id, name, address) DO UPDATE SET updated_at = now()
			RETURNING id`, locationID, v.Name, v.Address, v.Yelp, v.Map).Scan(&id)
		return id, v.Name, err
	}
	var name string
	err := tx.QueryRow(ctx, `SELECT name FROM venues WHERE id = $1 AND location_id = $2`, f.VenueID, locationID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", apierr.Field("venue", "That venue does not exist in this location; list_venues_admin gives the ids.")
	}
	return f.VenueID, name, err
}

func checkImages(ctx context.Context, tx pgx.Tx, locationID string, f *form) error {
	for field, id := range map[string]*string{"bannerId": f.BannerID, "photoId": f.PhotoID} {
		if id == nil {
			continue
		}
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM assets WHERE id = $1 AND location_id = $2)`, *id, locationID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return apierr.Field(field, "That image does not exist in this location; list_images gives the ids.")
		}
	}
	return nil
}

// CreateEvent adds a draft. Nothing public changes until it is published.
func (s *Service) CreateEvent(ctx context.Context, slug string, in EventInput) (EventView, error) {
	c, err := s.locationBySlug(ctx, slug)
	if err != nil {
		return EventView{}, err
	}
	f := form{Start: c.DefaultStart, End: c.DefaultEnd}.apply(in)
	if err := f.clean(); err != nil {
		return EventView{}, err
	}
	starts, ends, err := f.times(c.Loc())
	if err != nil {
		return EventView{}, err
	}
	var id string
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		venueID, venueName, err := resolveVenue(ctx, tx, c.ID, &f)
		if err != nil {
			return err
		}
		if f.Title == "" {
			f.Title = venueName
		}
		if err := checkImages(ctx, tx, c.ID, &f); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `INSERT INTO events (location_id, venue_id, title, starts_at, ends_at,
				status, banner_asset, photo_asset, notes, luma_url)
			VALUES ($1, $2, $3, $4, $5, 'draft', $6, $7, $8, $9) RETURNING id`,
			c.ID, venueID, f.Title, starts, ends, f.BannerID, f.PhotoID, f.Notes, f.LumaURL).Scan(&id); err != nil {
			return err
		}
		return audit.Write(ctx, tx, "event.created", "event:"+id, map[string]any{"title": f.Title, "date": f.Date})
	})
	if err != nil {
		return EventView{}, err
	}
	return s.Event(ctx, id)
}

// UpdateEvent changes an event. Every edit bumps its iCal SEQUENCE, so
// subscribed calendars take the change.
func (s *Service) UpdateEvent(ctx context.Context, id string, in EventInput) (EventView, error) {
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		c, before, err := s.loadEvent(ctx, tx, id)
		if err != nil {
			return err
		}
		old := s.view(c, before, s.now())
		f := form{Title: before.Title, Date: old.Date, Start: old.Start, End: old.End,
			BannerID: before.BannerAsset, PhotoID: before.PhotoAsset, Notes: before.Notes, LumaURL: before.LumaURL}
		if before.venue != nil {
			f.VenueID = before.venue.ID
			// A title that was just the bar's name follows the event to a new bar.
			if before.Title == before.venue.Name && in.Title == nil && (in.VenueID != nil || in.NewVenue != nil) {
				f.Title = ""
			}
		}
		f = f.apply(in)
		if err := f.clean(); err != nil {
			return err
		}
		starts, ends, err := f.times(c.Loc())
		if err != nil {
			return err
		}
		venueID, venueName, err := resolveVenue(ctx, tx, c.ID, &f)
		if err != nil {
			return err
		}
		if f.Title == "" {
			f.Title = venueName
		}
		if err := checkImages(ctx, tx, c.ID, &f); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE events SET venue_id = $2, title = $3, starts_at = $4, ends_at = $5,
				banner_asset = $6, photo_asset = $7, notes = $8, luma_url = $9,
				sequence = sequence + 1, updated_at = now()
			WHERE id = $1`, id, venueID, f.Title, starts, ends, f.BannerID, f.PhotoID, f.Notes, f.LumaURL); err != nil {
			return err
		}
		if err := s.hook(ctx, tx, id, "update"); err != nil {
			return err
		}
		return audit.Write(ctx, tx, "event.updated", "event:"+id, map[string]any{
			"before": map[string]any{"title": before.Title, "starts_at": before.StartsAt},
			"after":  map[string]any{"title": f.Title, "starts_at": starts}})
	})
	if err != nil {
		return EventView{}, err
	}
	return s.Event(ctx, id)
}

// Actions on an event's status.
const (
	Publish   = "publish"
	Unpublish = "unpublish"
	Cancel    = "cancel"
	Reinstate = "reinstate"
)

var transitions = map[string]struct {
	from string
	sql  string
	past string
	hint string
}{
	Publish:   {locations.Draft, `status = 'published', published_at = COALESCE(published_at, now())`, "published", "only a draft can be published"},
	Unpublish: {locations.Published, `status = 'draft'`, "unpublished", "only a published event can be unpublished; reinstate a cancelled one first"},
	Cancel:    {locations.Published, `status = 'cancelled', cancelled_at = now()`, "cancelled", "only a published event can be cancelled; a draft can be deleted instead"},
	Reinstate: {locations.Cancelled, `status = 'published', cancelled_at = NULL`, "reinstated", "only a cancelled event can be reinstated"},
}

// Transition publishes, unpublishes, cancels or reinstates an event.
func (s *Service) Transition(ctx context.Context, id, action string) (EventView, error) {
	t, ok := transitions[action]
	if !ok {
		return EventView{}, apierr.Invalid("unknown action %q", action)
	}
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		_, e, err := s.loadEvent(ctx, tx, id)
		if err != nil {
			return err
		}
		if e.Status != t.from {
			return apierr.Conflict("A %s event can't be %s: %s.", e.Status, t.past, t.hint)
		}
		if _, err := tx.Exec(ctx, `UPDATE events SET `+t.sql+`, sequence = sequence + 1, updated_at = now() WHERE id = $1`, id); err != nil {
			return err
		}
		if err := s.hook(ctx, tx, id, action); err != nil {
			return err
		}
		return audit.Write(ctx, tx, "event."+action, "event:"+id, map[string]any{"title": e.Title, "from": e.Status})
	})
	if err != nil {
		return EventView{}, err
	}
	return s.Event(ctx, id)
}

// Duplicate copies an event as a draft a month later: the same weekday in
// the same week of the next month, at the same time of day, with no Luma
// link (that belongs to one night). The bar usually changes, so the editor
// opens on the copy.
func (s *Service) Duplicate(ctx context.Context, id string) (EventView, error) {
	var newID string
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		c, e, err := s.loadEvent(ctx, tx, id)
		if err != nil {
			return err
		}
		starts := nextMonthSameWeekday(e.StartsAt.In(c.Loc()))
		ends := starts.Add(e.EndsAt.Sub(e.StartsAt))
		if err := tx.QueryRow(ctx, `INSERT INTO events (location_id, venue_id, title, starts_at, ends_at,
				status, banner_asset, photo_asset, notes, luma_url)
			SELECT location_id, venue_id, title, $2, $3, 'draft', banner_asset, photo_asset, notes, ''
			FROM events WHERE id = $1 RETURNING id`, id, starts, ends).Scan(&newID); err != nil {
			return err
		}
		return audit.Write(ctx, tx, "event.duplicated", "event:"+newID, map[string]any{"from": id, "title": e.Title})
	})
	if err != nil {
		return EventView{}, err
	}
	return s.Event(ctx, newID)
}

// nextMonthSameWeekday moves t to the next month, keeping its weekday, its
// week of the month and its time of day: the second Tuesday at 6PM stays
// the second Tuesday at 6PM, across daylight-saving changes too. A fifth
// weekday the next month lacks becomes that month's last.
func nextMonthSameWeekday(t time.Time) time.Time {
	week := (t.Day() - 1) / 7
	first := time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, t.Location())
	day := 1 + (int(t.Weekday())-int(first.Weekday())+7)%7 + 7*week
	if day > first.AddDate(0, 1, -1).Day() {
		day -= 7
	}
	return time.Date(first.Year(), first.Month(), day, t.Hour(), t.Minute(), t.Second(), 0, t.Location())
}

// DeleteDraft removes a draft. Anything that is or was announced is
// unpublished or cancelled instead, so calendars hear about it.
func (s *Service) DeleteDraft(ctx context.Context, id string) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		_, e, err := s.loadEvent(ctx, tx, id)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM events WHERE id = $1 AND status = 'draft'`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return apierr.Conflict("Only a draft can be deleted. Unpublish or cancel this %s event instead, so calendars hear about it.", e.Status)
		}
		return audit.Write(ctx, tx, "event.deleted", "event:"+id, map[string]any{"title": e.Title, "starts_at": e.StartsAt})
	})
}

var uuidRE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func isUUID(s string) bool { return uuidRE.MatchString(s) }

func isHTTPS(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != ""
}
