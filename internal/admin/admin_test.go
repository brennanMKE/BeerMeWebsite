package admin_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Kolonnade/Poikile/bucket"
	"github.com/Kolonnade/Poikile/store/memory"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/brennanMKE/BeerMeWebsite/internal/admin"
	"github.com/brennanMKE/BeerMeWebsite/internal/assets"
	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
	"github.com/brennanMKE/BeerMeWebsite/internal/chapters"
	"github.com/brennanMKE/BeerMeWebsite/internal/legacy"
	"github.com/brennanMKE/BeerMeWebsite/internal/testdb"
)

type harness struct {
	t    *testing.T
	pool *pgxpool.Pool
	mux  *http.ServeMux
}

// setup imports the real old events.json and mounts the API behind a guard
// that admits one organizer, so these tests need no identity provider.
func setup(t *testing.T) *harness {
	t.Helper()
	pool := testdb.New(t)
	ctx := context.Background()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := &chapters.Store{Pool: pool}
	as := &assets.Service{Provider: memory.New(), Template: bucket.Baseline("https://x"), Prefix: "beerme-test-",
		Images: assets.ImageConfig(), Cache: assets.NewCache(), Chapters: store, Pool: pool}
	if err := legacy.Import(ctx, pool, as, "testdata/old", log); err != nil {
		t.Fatal(err)
	}
	var orgID string
	if err := pool.QueryRow(ctx, `INSERT INTO organizers (subject, email, is_admin) VALUES ('s1', 'o@example.com', true) RETURNING id`).Scan(&orgID); err != nil {
		t.Fatal(err)
	}
	guard := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Test-Organizer") != "yes" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			next.ServeHTTP(w, r.WithContext(auth.WithOrganizer(r.Context(), &auth.Organizer{ID: orgID, IsAdmin: true})))
		})
	}
	mux := http.NewServeMux()
	(&admin.API{Pool: pool, Store: store, BaseURL: "https://www.beerbeerbeer.me", Log: log, Guard: guard}).Routes(mux)
	return &harness{t: t, pool: pool, mux: mux}
}

func (h *harness) call(method, path string, body any, out any) int {
	h.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	r := httptest.NewRequest(method, path, rd)
	r.Header.Set("X-Test-Organizer", "yes")
	w := httptest.NewRecorder()
	h.mux.ServeHTTP(w, r)
	if out != nil && w.Code < 300 {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			h.t.Fatalf("%s %s: %v: %s", method, path, err, w.Body)
		}
	}
	if w.Code >= 300 && out != nil {
		h.t.Logf("%s %s = %d %s", method, path, w.Code, w.Body)
	}
	return w.Code
}

// problem makes a call that should be refused and returns the refusal.
func (h *harness) problem(method, path string, body any) (int, struct{ Error, Field string }) {
	h.t.Helper()
	b, _ := json.Marshal(body)
	r := httptest.NewRequest(method, path, bytes.NewReader(b))
	r.Header.Set("X-Test-Organizer", "yes")
	w := httptest.NewRecorder()
	h.mux.ServeHTTP(w, r)
	var p struct{ Error, Field string }
	if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil {
		h.t.Fatalf("%s %s: %v: %s", method, path, err, w.Body)
	}
	return w.Code, p
}

func (h *harness) publicTitles() []string {
	h.t.Helper()
	store := &chapters.Store{Pool: h.pool}
	c, _ := store.ChapterBySlug(context.Background(), "sf")
	es, err := store.PublicEvents(context.Background(), c.ID)
	if err != nil {
		h.t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		out = append(out, e.Title+"/"+e.Status)
	}
	return out
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func TestEventLifecycle(t *testing.T) {
	h := setup(t)

	var venues []admin.VenueView
	if code := h.call("GET", "/api/admin/chapters/sf/venues", nil, &venues); code != 200 || len(venues) != 13 {
		t.Fatalf("venues = %d, %d", code, len(venues))
	}
	var fox string
	for _, v := range venues {
		if v.Name == "Crafty Fox" {
			fox = v.ID
		}
	}

	// A draft at an existing venue; a blank title takes the venue's name.
	var ev admin.EventView
	in := map[string]any{"date": "2026-12-08", "start": "18:00", "end": "20:00", "venueId": fox}
	if code := h.call("POST", "/api/admin/chapters/sf/events", in, &ev); code != 201 {
		t.Fatalf("create = %d", code)
	}
	if ev.Status != "draft" || ev.Title != "Crafty Fox" || ev.Start != "18:00" || ev.Date != "2026-12-08" {
		t.Errorf("created %+v", ev)
	}
	if contains(h.publicTitles(), "Crafty Fox/draft") {
		t.Error("a draft must not be public")
	}

	// Publish puts it on the public site.
	if code := h.call("POST", "/api/admin/events/"+ev.ID+"/publish", nil, &ev); code != 200 || ev.Status != "published" || ev.PublishedAt == nil {
		t.Fatalf("publish = %d %+v", code, ev)
	}
	// Publishing twice is a conflict.
	if code := h.call("POST", "/api/admin/events/"+ev.ID+"/publish", nil, nil); code != 409 {
		t.Errorf("publish again = %d, want 409", code)
	}

	// Edit: move it to a new venue (created inline), past midnight; SEQUENCE goes up.
	seq := ev.Sequence
	edit := map[string]any{"title": "", "date": "2026-12-08", "start": "21:00", "end": "01:00",
		"newVenue": map[string]any{"name": "Zam Zam", "address": "1633 Haight St, San Francisco, CA", "yelp": "https://www.yelp.com/biz/zam-zam-san-francisco"},
		"lumaUrl":  "https://luma.com/sfbeer-dec"}
	if code := h.call("PUT", "/api/admin/events/"+ev.ID, edit, &ev); code != 200 {
		t.Fatalf("edit = %d", code)
	}
	if ev.Title != "Zam Zam" || ev.Venue == nil || ev.Venue.Name != "Zam Zam" || ev.End != "01:00" || ev.Sequence != seq+1 || ev.LumaURL != "https://luma.com/sfbeer-dec" {
		t.Errorf("edited %+v", ev)
	}

	// Cancel keeps it public (calendars learn of it); reinstate restores it.
	if code := h.call("POST", "/api/admin/events/"+ev.ID+"/cancel", nil, &ev); code != 200 || ev.Status != "cancelled" {
		t.Fatalf("cancel = %d %s", code, ev.Status)
	}
	if !contains(h.publicTitles(), "Zam Zam/cancelled") {
		t.Error("a cancelled event stays in the feeds as cancelled")
	}
	if code := h.call("POST", "/api/admin/events/"+ev.ID+"/reinstate", nil, &ev); code != 200 || ev.Status != "published" {
		t.Fatalf("reinstate = %d %s", code, ev.Status)
	}

	// Duplicate: a draft on next month's second Tuesday (12/8 is December's),
	// same venue and time, no Luma link.
	var dup admin.EventView
	if code := h.call("POST", "/api/admin/events/"+ev.ID+"/duplicate", nil, &dup); code != 201 {
		t.Fatalf("duplicate = %d", code)
	}
	if dup.Status != "draft" || dup.Date != "2027-01-12" || dup.Start != "21:00" || dup.End != "01:00" || dup.Venue.Name != "Zam Zam" || dup.LumaURL != "" {
		t.Errorf("duplicate %+v", dup)
	}

	// Only a draft can be deleted; a second copy made by mistake goes away.
	if code := h.call("DELETE", "/api/admin/events/"+ev.ID, nil, nil); code != 409 {
		t.Errorf("delete published = %d, want 409", code)
	}
	var stray admin.EventView
	if code := h.call("POST", "/api/admin/events/"+ev.ID+"/duplicate", nil, &stray); code != 201 {
		t.Fatalf("duplicate again = %d", code)
	}
	if code := h.call("DELETE", "/api/admin/events/"+stray.ID, nil, nil); code != 204 {
		t.Errorf("delete draft = %d, want 204", code)
	}
	if code := h.call("GET", "/api/admin/events/"+stray.ID, nil, nil); code != 404 {
		t.Errorf("deleted draft = %d, want 404", code)
	}
	if code := h.call("DELETE", "/api/admin/events/"+stray.ID, nil, nil); code != 404 {
		t.Errorf("delete again = %d, want 404", code)
	}

	// Unpublish takes it off the site again.
	if code := h.call("POST", "/api/admin/events/"+ev.ID+"/unpublish", nil, &ev); code != 200 || ev.Status != "draft" {
		t.Fatalf("unpublish = %d", code)
	}

	var list []admin.EventView
	h.call("GET", "/api/admin/chapters/sf/events", nil, &list)
	if len(list) != 15 {
		t.Errorf("events = %d, want 13 imported + 2", len(list))
	}

	var actions []string
	rows, _ := h.pool.Query(context.Background(), `SELECT action FROM audit_log ORDER BY id`)
	for rows.Next() {
		var a string
		rows.Scan(&a)
		actions = append(actions, a)
	}
	want := "event.created event.publish event.updated event.cancel event.reinstate event.duplicated event.duplicated event.deleted event.unpublish"
	if got := strings.Join(actions, " "); got != want {
		t.Errorf("audit = %q\nwant    %q", got, want)
	}
}

func TestValidation(t *testing.T) {
	h := setup(t)
	var venues []admin.VenueView
	h.call("GET", "/api/admin/chapters/sf/venues", nil, &venues)
	ok := func() map[string]any {
		return map[string]any{"date": "2026-12-08", "start": "18:00", "end": "20:00", "venueId": venues[0].ID}
	}
	cases := map[string]map[string]any{
		"no venue":      {"date": "2026-12-08", "start": "18:00", "end": "20:00"},
		"bad date":      func() map[string]any { m := ok(); m["date"] = "12/8/2026"; return m }(),
		"too long":      func() map[string]any { m := ok(); m["start"] = "06:00"; m["end"] = "23:00"; return m }(),
		"bad luma":      func() map[string]any { m := ok(); m["lumaUrl"] = "https://evil.example/x"; return m }(),
		"unknown venue": func() map[string]any { m := ok(); m["venueId"] = "00000000-0000-4000-8000-000000000000"; return m }(),
		"unknown image": func() map[string]any { m := ok(); m["bannerId"] = "00000000-0000-4000-8000-000000000000"; return m }(),
		"http yelp": {"date": "2026-12-08", "start": "18:00", "end": "20:00",
			"newVenue": map[string]any{"name": "X", "yelp": "http://yelp.com/x"}},
		"unknown field": func() map[string]any { m := ok(); m["status"] = "published"; return m }(),
	}
	// Each refusal names the form field at fault, so the editor can point at it.
	fields := map[string]string{"no venue": "venue", "bad date": "date", "too long": "end", "bad luma": "lumaUrl",
		"unknown venue": "venue", "unknown image": "", "http yelp": "venue.yelp", "unknown field": ""}
	for name, body := range cases {
		code, problem := h.problem("POST", "/api/admin/chapters/sf/events", body)
		if code != 400 || problem.Error == "" || problem.Field != fields[name] {
			t.Errorf("%s: %d %+v, want 400 on field %q", name, code, problem, fields[name])
		}
	}
	if code := h.call("POST", "/api/admin/events/not-a-uuid/publish", nil, nil); code != 404 {
		t.Errorf("bad id: %d", code)
	}
	if code := h.call("POST", "/api/admin/events/00000000-0000-4000-8000-000000000000/explode", nil, nil); code != 404 {
		t.Errorf("unknown action: %d", code)
	}
	// Without the guard's say-so, nothing runs.
	r := httptest.NewRequest("GET", "/api/admin/chapters/sf/events", nil)
	w := httptest.NewRecorder()
	h.mux.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Errorf("unguarded = %d", w.Code)
	}
}
