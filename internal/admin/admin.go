// Package admin is the organizers' JSON API for events and venues (PRD §5.2,
// milestone 4). Every route runs behind an organizer guard, and every change
// is written to the audit log in the same transaction.
package admin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/brennanMKE/BeerMeWebsite/internal/assets"
	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
	"github.com/brennanMKE/BeerMeWebsite/internal/chapters"
)

// API serves /api/admin/....
type API struct {
	Pool    *pgxpool.Pool
	Store   *chapters.Store
	BaseURL string
	Log     *slog.Logger
	// Guard admits organizers only and attaches the organizer (auth.WithOrganizer).
	Guard func(http.Handler) http.Handler
}

// Routes mounts the API.
func (a *API) Routes(mux *http.ServeMux) {
	h := func(pattern string, f func(http.ResponseWriter, *http.Request) error) {
		mux.Handle(pattern, a.Guard(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if err := f(w, r); err != nil {
				a.fail(w, err)
			}
		})))
	}
	h("GET /api/admin/chapters/{slug}", a.chapter)
	h("GET /api/admin/chapters/{slug}/events", a.listEvents)
	h("POST /api/admin/chapters/{slug}/events", a.createEvent)
	h("GET /api/admin/chapters/{slug}/venues", a.listVenues)
	h("GET /api/admin/chapters/{slug}/images", a.listImages)
	h("GET /api/admin/events/{id}", a.getEvent)
	h("PUT /api/admin/events/{id}", a.updateEvent)
	h("DELETE /api/admin/events/{id}", a.deleteEvent)
	h("POST /api/admin/events/{id}/{action}", a.eventAction)
	h("PUT /api/admin/venues/{id}", a.updateVenue)
}

// Errors that become client errors.
type clientError struct {
	status int
	msg    string
	// field names the form field at fault, so the editor can show the
	// message beside it: "date", "end", "venue", "venue.name", "lumaUrl", ….
	field string
}

func (e clientError) Error() string { return e.msg }

func badRequest(format string, args ...any) error {
	return clientError{status: http.StatusBadRequest, msg: fmt.Sprintf(format, args...)}
}

// fieldError is a bad request about one field of the form.
func fieldError(field, format string, args ...any) error {
	return clientError{status: http.StatusBadRequest, msg: fmt.Sprintf(format, args...), field: field}
}

func conflict(format string, args ...any) error {
	return clientError{status: http.StatusConflict, msg: fmt.Sprintf(format, args...)}
}

var errNotFound = clientError{status: http.StatusNotFound, msg: "not found"}

func (a *API) fail(w http.ResponseWriter, err error) {
	var ce clientError
	if errors.As(err, &ce) {
		body := map[string]string{"error": ce.msg}
		if ce.field != "" {
			body["field"] = ce.field
		}
		writeJSON(w, ce.status, body)
		return
	}
	if errors.Is(err, chapters.ErrNotFound) || errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	a.Log.Error("admin api", "err", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Something went wrong. Nothing was saved."})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return badRequest("The request was not valid JSON: %v", err)
	}
	return nil
}

// ---- views

// ChapterView is the chapter settings the editor needs.
type ChapterView struct {
	ID           string `json:"id"`
	Slug         string `json:"slug"`
	Name         string `json:"name"`
	TimeZone     string `json:"timeZone"`
	DefaultStart string `json:"defaultStart"`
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
	Events  int     `json:"events"`
}

// ImageView is a chapter image to pick from.
type ImageView struct {
	ID       string `json:"id"`
	Thumb    string `json:"thumb"`
	Card     string `json:"card"`
	Alt      string `json:"alt"`
	Filename string `json:"filename"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}

// EventView is an event in the editor, with times in the chapter's zone.
type EventView struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Status      string     `json:"status"`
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

func (a *API) chapterBySlug(ctx context.Context, slug string) (*chapters.Chapter, error) {
	c, err := a.Store.ChapterBySlug(ctx, slug)
	if errors.Is(err, chapters.ErrNotFound) {
		return nil, errNotFound
	}
	return c, err
}

func (a *API) chapter(w http.ResponseWriter, r *http.Request) error {
	c, err := a.chapterBySlug(r.Context(), r.PathValue("slug"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, ChapterView{ID: c.ID, Slug: c.Slug, Name: c.Name, TimeZone: c.TimeZone,
		DefaultStart: c.DefaultStart, DefaultEnd: c.DefaultEnd, URL: a.BaseURL + "/" + c.Slug + "/"})
	return nil
}

const eventSelect = `
	SELECT e.id, e.chapter_id, e.title, e.starts_at, e.ends_at, e.status, e.banner_asset, e.photo_asset,
	       e.notes, e.luma_url, e.sequence, e.published_at, e.updated_at,
	       v.id, v.name, v.address, v.yelp_url, v.map_url, v.photo_asset
	FROM events e LEFT JOIN venues v ON v.id = e.venue_id`

type eventRow struct {
	chapters.Event
	venue *VenueView
}

func scanEvent(row pgx.Row) (*eventRow, error) {
	var e eventRow
	var vid, vname, vaddr, vyelp, vmap, vphoto *string
	err := row.Scan(&e.ID, &e.ChapterID, &e.Title, &e.StartsAt, &e.EndsAt, &e.Status, &e.BannerAsset, &e.PhotoAsset,
		&e.Notes, &e.LumaURL, &e.Sequence, &e.PublishedAt, &e.UpdatedAt,
		&vid, &vname, &vaddr, &vyelp, &vmap, &vphoto)
	if err != nil {
		return nil, err
	}
	if vid != nil {
		e.venue = &VenueView{ID: *vid, Name: *vname, Address: *vaddr, Yelp: *vyelp, Map: *vmap, PhotoID: vphoto}
		e.Venue = &chapters.Venue{ID: *vid, Name: *vname, Address: *vaddr, YelpURL: *vyelp, MapURL: *vmap, PhotoAsset: vphoto}
	}
	return &e, nil
}

func (a *API) view(c *chapters.Chapter, e *eventRow, now time.Time) EventView {
	loc := c.Loc()
	s, en := e.StartsAt.In(loc), e.EndsAt.In(loc)
	v := EventView{ID: e.ID, Title: e.Title, Status: e.Status, Date: s.Format("2006-01-02"),
		Start: s.Format("15:04"), End: en.Format("15:04"), When: shortWhen(s),
		Venue: e.venue, BannerID: e.BannerAsset, PhotoID: e.PhotoAsset, Notes: e.Notes, LumaURL: e.LumaURL,
		Sequence: e.Sequence, PublishedAt: e.PublishedAt, UpdatedAt: e.UpdatedAt,
		URL: a.BaseURL + "/" + c.Slug + "/#event-" + e.ID, Upcoming: e.EndsAt.After(now)}
	v.Banner = assets.URL(e.Banner(), "thumb")
	return v
}

func shortWhen(t time.Time) string {
	if t.Minute() == 0 {
		return t.Format("Monday, 1/2, 3PM")
	}
	return t.Format("Monday, 1/2, 3:04PM")
}

func (a *API) listEvents(w http.ResponseWriter, r *http.Request) error {
	c, err := a.chapterBySlug(r.Context(), r.PathValue("slug"))
	if err != nil {
		return err
	}
	rows, err := a.Pool.Query(r.Context(), eventSelect+` WHERE e.chapter_id = $1 ORDER BY e.starts_at DESC`, c.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []EventView{}
	now := time.Now()
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return err
		}
		out = append(out, a.view(c, e, now))
	}
	if err := rows.Err(); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (a *API) loadEvent(ctx context.Context, q pgxQuerier, id string) (*chapters.Chapter, *eventRow, error) {
	if !isUUID(id) {
		return nil, nil, errNotFound
	}
	e, err := scanEvent(q.QueryRow(ctx, eventSelect+` WHERE e.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, errNotFound
	}
	if err != nil {
		return nil, nil, err
	}
	var slug string
	if err := q.QueryRow(ctx, `SELECT slug FROM chapters WHERE id = $1`, e.ChapterID).Scan(&slug); err != nil {
		return nil, nil, err
	}
	c, err := a.Store.ChapterBySlug(ctx, slug)
	return c, e, err
}

type pgxQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (a *API) getEvent(w http.ResponseWriter, r *http.Request) error {
	c, e, err := a.loadEvent(r.Context(), a.Pool, r.PathValue("id"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, a.view(c, e, time.Now()))
	return nil
}

func (a *API) listVenues(w http.ResponseWriter, r *http.Request) error {
	c, err := a.chapterBySlug(r.Context(), r.PathValue("slug"))
	if err != nil {
		return err
	}
	rows, err := a.Pool.Query(r.Context(), `SELECT v.id, v.name, v.address, v.yelp_url, v.map_url, v.photo_asset,
			(SELECT count(*) FROM events e WHERE e.venue_id = v.id)
		FROM venues v WHERE v.chapter_id = $1 ORDER BY lower(v.name), v.address`, c.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []VenueView{}
	for rows.Next() {
		var v VenueView
		if err := rows.Scan(&v.ID, &v.Name, &v.Address, &v.Yelp, &v.Map, &v.PhotoID, &v.Events); err != nil {
			return err
		}
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, out)
	return rows.Err()
}

func (a *API) listImages(w http.ResponseWriter, r *http.Request) error {
	c, err := a.chapterBySlug(r.Context(), r.PathValue("slug"))
	if err != nil {
		return err
	}
	rows, err := a.Pool.Query(r.Context(), `SELECT id, alt_text, original_filename, width, height
		FROM assets WHERE chapter_id = $1 ORDER BY created_at DESC, original_filename`, c.ID)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := []ImageView{}
	for rows.Next() {
		var v ImageView
		if err := rows.Scan(&v.ID, &v.Alt, &v.Filename, &v.Width, &v.Height); err != nil {
			return err
		}
		v.Thumb, v.Card = assets.URL(&v.ID, "thumb"), assets.URL(&v.ID, "card")
		out = append(out, v)
	}
	writeJSON(w, http.StatusOK, out)
	return rows.Err()
}

// ---- input

// VenueInput is a new venue, or edits to one.
type VenueInput struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Yelp    string `json:"yelp"`
	Map     string `json:"map"`
}

func (v *VenueInput) clean() error {
	v.Name, v.Address = strings.TrimSpace(v.Name), strings.TrimSpace(v.Address)
	v.Yelp, v.Map = strings.TrimSpace(v.Yelp), strings.TrimSpace(v.Map)
	if v.Name == "" {
		return fieldError("venue.name", "The venue needs a name.")
	}
	if v.Yelp != "" && !isHTTPS(v.Yelp) {
		return fieldError("venue.yelp", "The Yelp link must start with https://.")
	}
	if v.Map != "" && !isHTTPS(v.Map) {
		return fieldError("venue.map", "The map link must start with https://.")
	}
	return nil
}

// EventInput is the editor's form.
type EventInput struct {
	Title    string      `json:"title"`
	Date     string      `json:"date"`
	Start    string      `json:"start"`
	End      string      `json:"end"`
	VenueID  string      `json:"venueId"`
	NewVenue *VenueInput `json:"newVenue"`
	BannerID *string     `json:"bannerId"`
	PhotoID  *string     `json:"photoId"`
	Notes    string      `json:"notes"`
	LumaURL  string      `json:"lumaUrl"`
}

var lumaRE = regexp.MustCompile(`^https://(luma\.com|lu\.ma)/\S+$`)

// times turns the form's local date and times into instants. An end at or
// before the start means the night runs past midnight.
func (in *EventInput) times(loc *time.Location) (time.Time, time.Time, error) {
	s, err := time.ParseInLocation("2006-01-02 15:04", in.Date+" "+in.Start, loc)
	if err != nil {
		return time.Time{}, time.Time{}, fieldError("date", "Give a date and a start time.")
	}
	e, err := time.ParseInLocation("2006-01-02 15:04", in.Date+" "+in.End, loc)
	if err != nil {
		return time.Time{}, time.Time{}, fieldError("end", "Give an end time.")
	}
	if !e.After(s) {
		e = e.AddDate(0, 0, 1)
	}
	if e.Sub(s) > 12*time.Hour {
		return time.Time{}, time.Time{}, fieldError("end", "An event can last at most 12 hours.")
	}
	return s, e, nil
}

func (in *EventInput) clean() error {
	in.Title, in.Notes, in.LumaURL = strings.TrimSpace(in.Title), strings.TrimSpace(in.Notes), strings.TrimSpace(in.LumaURL)
	if in.LumaURL != "" && !lumaRE.MatchString(in.LumaURL) {
		return fieldError("lumaUrl", "The Luma link must look like https://luma.com/… or https://lu.ma/….")
	}
	if len(in.Notes) > 2000 {
		return fieldError("notes", "Notes can be at most 2,000 characters.")
	}
	if in.NewVenue != nil {
		if err := in.NewVenue.clean(); err != nil {
			return err
		}
	} else if !isUUID(in.VenueID) {
		return fieldError("venue", "Choose a venue, or add a new one.")
	}
	if in.Title == "" && in.NewVenue != nil {
		in.Title = in.NewVenue.Name
	}
	for _, id := range []*string{in.BannerID, in.PhotoID} {
		if id != nil && *id != "" && !isUUID(*id) {
			return badRequest("That image does not exist.")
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
func resolveVenue(ctx context.Context, tx pgx.Tx, chapterID string, in *EventInput) (string, string, error) {
	if in.NewVenue != nil {
		v := in.NewVenue
		var id string
		err := tx.QueryRow(ctx, `INSERT INTO venues (chapter_id, name, address, yelp_url, map_url)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (chapter_id, name, address) DO UPDATE SET updated_at = now()
			RETURNING id`, chapterID, v.Name, v.Address, v.Yelp, v.Map).Scan(&id)
		return id, v.Name, err
	}
	var name string
	err := tx.QueryRow(ctx, `SELECT name FROM venues WHERE id = $1 AND chapter_id = $2`, in.VenueID, chapterID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", fieldError("venue", "That venue does not exist.")
	}
	return in.VenueID, name, err
}

func checkImages(ctx context.Context, tx pgx.Tx, chapterID string, ids ...*string) error {
	for _, id := range ids {
		if id == nil {
			continue
		}
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM assets WHERE id = $1 AND chapter_id = $2)`, *id, chapterID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return badRequest("That image does not exist.")
		}
	}
	return nil
}

func audit(ctx context.Context, tx pgx.Tx, action, subject string, detail map[string]any) error {
	o, _ := auth.OrganizerFrom(ctx)
	var actor *string
	if o != nil {
		actor = &o.ID
	}
	d, _ := json.Marshal(detail)
	_, err := tx.Exec(ctx, `INSERT INTO audit_log (actor, action, subject, detail) VALUES ($1, $2, $3, $4)`, actor, action, subject, d)
	return err
}

func (a *API) createEvent(w http.ResponseWriter, r *http.Request) error {
	c, err := a.chapterBySlug(r.Context(), r.PathValue("slug"))
	if err != nil {
		return err
	}
	var in EventInput
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := in.clean(); err != nil {
		return err
	}
	starts, ends, err := in.times(c.Loc())
	if err != nil {
		return err
	}
	var id string
	err = pgx.BeginFunc(r.Context(), a.Pool, func(tx pgx.Tx) error {
		venueID, venueName, err := resolveVenue(r.Context(), tx, c.ID, &in)
		if err != nil {
			return err
		}
		if in.Title == "" {
			in.Title = venueName
		}
		banner, photo := nilIfEmpty(in.BannerID), nilIfEmpty(in.PhotoID)
		if err := checkImages(r.Context(), tx, c.ID, banner, photo); err != nil {
			return err
		}
		if err := tx.QueryRow(r.Context(), `INSERT INTO events (chapter_id, venue_id, title, starts_at, ends_at,
				status, banner_asset, photo_asset, notes, luma_url)
			VALUES ($1, $2, $3, $4, $5, 'draft', $6, $7, $8, $9) RETURNING id`,
			c.ID, venueID, in.Title, starts, ends, banner, photo, in.Notes, in.LumaURL).Scan(&id); err != nil {
			return err
		}
		return audit(r.Context(), tx, "event.created", "event:"+id, map[string]any{"title": in.Title, "date": in.Date})
	})
	if err != nil {
		return err
	}
	c2, e, err := a.loadEvent(r.Context(), a.Pool, id)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, a.view(c2, e, time.Now()))
	return nil
}

func (a *API) updateEvent(w http.ResponseWriter, r *http.Request) error {
	var in EventInput
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := in.clean(); err != nil {
		return err
	}
	id := r.PathValue("id")
	err := pgx.BeginFunc(r.Context(), a.Pool, func(tx pgx.Tx) error {
		c, before, err := a.loadEvent(r.Context(), tx, id)
		if err != nil {
			return err
		}
		starts, ends, err := in.times(c.Loc())
		if err != nil {
			return err
		}
		venueID, venueName, err := resolveVenue(r.Context(), tx, c.ID, &in)
		if err != nil {
			return err
		}
		if in.Title == "" {
			in.Title = venueName
		}
		banner, photo := nilIfEmpty(in.BannerID), nilIfEmpty(in.PhotoID)
		if err := checkImages(r.Context(), tx, c.ID, banner, photo); err != nil {
			return err
		}
		// Every edit bumps SEQUENCE so subscribed calendars take the change.
		if _, err := tx.Exec(r.Context(), `UPDATE events SET venue_id = $2, title = $3, starts_at = $4, ends_at = $5,
				banner_asset = $6, photo_asset = $7, notes = $8, luma_url = $9,
				sequence = sequence + 1, updated_at = now()
			WHERE id = $1`, id, venueID, in.Title, starts, ends, banner, photo, in.Notes, in.LumaURL); err != nil {
			return err
		}
		return audit(r.Context(), tx, "event.updated", "event:"+id, map[string]any{
			"before": map[string]any{"title": before.Title, "starts_at": before.StartsAt},
			"after":  map[string]any{"title": in.Title, "starts_at": starts}})
	})
	if err != nil {
		return err
	}
	return a.getEvent(w, r)
}

// eventAction runs publish, unpublish, cancel, reinstate or duplicate.
func (a *API) eventAction(w http.ResponseWriter, r *http.Request) error {
	id, action := r.PathValue("id"), r.PathValue("action")
	transitions := map[string]struct {
		from []string
		sql  string
	}{
		"publish":   {[]string{chapters.Draft}, `status = 'published', published_at = COALESCE(published_at, now())`},
		"unpublish": {[]string{chapters.Published}, `status = 'draft'`},
		"cancel":    {[]string{chapters.Published}, `status = 'cancelled', cancelled_at = now()`},
		"reinstate": {[]string{chapters.Cancelled}, `status = 'published', cancelled_at = NULL`},
	}
	if action == "duplicate" {
		return a.duplicate(w, r, id)
	}
	t, ok := transitions[action]
	if !ok {
		return errNotFound
	}
	err := pgx.BeginFunc(r.Context(), a.Pool, func(tx pgx.Tx) error {
		_, e, err := a.loadEvent(r.Context(), tx, id)
		if err != nil {
			return err
		}
		allowed := false
		for _, f := range t.from {
			allowed = allowed || e.Status == f
		}
		if !allowed {
			return conflict("A %s event can't be %s.", e.Status, pastTense(action))
		}
		if _, err := tx.Exec(r.Context(), `UPDATE events SET `+t.sql+`, sequence = sequence + 1, updated_at = now() WHERE id = $1`, id); err != nil {
			return err
		}
		return audit(r.Context(), tx, "event."+action, "event:"+id, map[string]any{"title": e.Title, "from": e.Status})
	})
	if err != nil {
		return err
	}
	return a.getEvent(w, r)
}

func pastTense(action string) string {
	switch action {
	case "publish":
		return "published"
	case "unpublish":
		return "unpublished"
	case "cancel":
		return "cancelled"
	case "reinstate":
		return "reinstated"
	}
	return action
}

// duplicate copies an event as a draft a month later: the same weekday in
// the same week of the next month, at the same time of day, with no Luma
// link (that belongs to one night). The bar usually changes, so the editor
// opens on the copy.
func (a *API) duplicate(w http.ResponseWriter, r *http.Request, id string) error {
	var newID string
	err := pgx.BeginFunc(r.Context(), a.Pool, func(tx pgx.Tx) error {
		c, e, err := a.loadEvent(r.Context(), tx, id)
		if err != nil {
			return err
		}
		starts := nextMonthSameWeekday(e.StartsAt.In(c.Loc()))
		ends := starts.Add(e.EndsAt.Sub(e.StartsAt))
		if err := tx.QueryRow(r.Context(), `INSERT INTO events (chapter_id, venue_id, title, starts_at, ends_at,
				status, banner_asset, photo_asset, notes, luma_url)
			SELECT chapter_id, venue_id, title, $2, $3, 'draft', banner_asset, photo_asset, notes, ''
			FROM events WHERE id = $1 RETURNING id`, id, starts, ends).Scan(&newID); err != nil {
			return err
		}
		return audit(r.Context(), tx, "event.duplicated", "event:"+newID, map[string]any{"from": id, "title": e.Title})
	})
	if err != nil {
		return err
	}
	c, e, err := a.loadEvent(r.Context(), a.Pool, newID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, a.view(c, e, time.Now()))
	return nil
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

// deleteEvent removes a draft. Anything that is or was announced is
// unpublished or cancelled instead, so calendars hear about it.
func (a *API) deleteEvent(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")
	err := pgx.BeginFunc(r.Context(), a.Pool, func(tx pgx.Tx) error {
		_, e, err := a.loadEvent(r.Context(), tx, id)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(r.Context(), `DELETE FROM events WHERE id = $1 AND status = 'draft'`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return conflict("Only a draft can be deleted. Unpublish or cancel this event instead.")
		}
		return audit(r.Context(), tx, "event.deleted", "event:"+id, map[string]any{"title": e.Title, "starts_at": e.StartsAt})
	})
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (a *API) updateVenue(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")
	if !isUUID(id) {
		return errNotFound
	}
	var in VenueInput
	if err := decode(r, &in); err != nil {
		return err
	}
	if err := in.clean(); err != nil {
		return err
	}
	var v VenueView
	err := pgx.BeginFunc(r.Context(), a.Pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(r.Context(), `UPDATE venues SET name = $2, address = $3, yelp_url = $4, map_url = $5, updated_at = now()
			WHERE id = $1 RETURNING id, name, address, yelp_url, map_url, photo_asset`,
			id, in.Name, in.Address, in.Yelp, in.Map).Scan(&v.ID, &v.Name, &v.Address, &v.Yelp, &v.Map, &v.PhotoID)
		if err != nil {
			return err
		}
		// Published events at this venue change in calendars too.
		if _, err := tx.Exec(r.Context(), `UPDATE events SET sequence = sequence + 1, updated_at = now() WHERE venue_id = $1`, id); err != nil {
			return err
		}
		return audit(r.Context(), tx, "venue.updated", "venue:"+id, map[string]any{"name": in.Name})
	})
	if err != nil {
		var pe interface{ SQLState() string }
		if errors.As(err, &pe) && pe.SQLState() == "23505" {
			return clientError{status: http.StatusConflict, msg: "Another venue already has that name and address.", field: "venue.name"}
		}
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

var uuidRE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func isUUID(s string) bool { return uuidRE.MatchString(s) }

func isHTTPS(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != ""
}
