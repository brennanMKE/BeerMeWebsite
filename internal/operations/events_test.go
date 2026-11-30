package operations_test

import (
	"context"
	"strings"
	"testing"

	"github.com/brennanMKE/BeerMeWebsite/internal/admin"
)

type eventList struct {
	Items      []admin.EventView `json:"items"`
	NextCursor *string           `json:"nextCursor"`
}

type venueList struct {
	Items []admin.VenueView `json:"items"`
}

func (h *harness) venueID(name string) string {
	h.t.Helper()
	var vs venueList
	h.do("GET", "/api/v1/admin/locations/sf/venues?limit=200", "session:"+h.adminID, nil).json(h.t, &vs)
	for _, v := range vs.Items {
		if v.Name == name {
			return v.ID
		}
	}
	h.t.Fatalf("no venue %s", name)
	return ""
}

func (h *harness) publicTitles() []string {
	h.t.Helper()
	var out struct {
		Items []struct{ Title, Status string }
	}
	h.do("GET", "/api/v1/locations/sf/events?when=all&limit=200", "", nil).json(h.t, &out)
	var titles []string
	for _, e := range out.Items {
		titles = append(titles, e.Title+"/"+e.Status)
	}
	return titles
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// TestEventLifecycle drives events the way the admin SPA does: through
// /api/v1 with the browser session.
func TestEventLifecycle(t *testing.T) {
	h := setup(t)
	s := "session:" + h.adminID
	fox := h.venueID("Crafty Fox")

	// A draft at an existing venue; a blank title takes the venue's name,
	// and times default to the location's.
	var ev admin.EventView
	r := h.do("POST", "/api/v1/admin/locations/sf/events", s, map[string]any{"date": "2026-12-08", "venueId": fox})
	if r.Code != 201 {
		t.Fatalf("create = %d %s", r.Code, r.Body)
	}
	r.json(t, &ev)
	if ev.Status != "draft" || ev.Title != "Crafty Fox" || ev.Start != "18:00" || ev.End != "20:00" || ev.Date != "2026-12-08" {
		t.Errorf("created %+v", ev)
	}
	if contains(h.publicTitles(), "Crafty Fox/draft") {
		t.Error("a draft must not be public")
	}

	// Publish puts it on the public API; publishing twice is a conflict.
	if r := h.do("POST", "/api/v1/admin/events/"+ev.ID+"/publish", s, nil); r.Code != 200 {
		t.Fatalf("publish = %d %s", r.Code, r.Body)
	} else {
		r.json(t, &ev)
	}
	if ev.Status != "published" || ev.PublishedAt == nil {
		t.Errorf("published %+v", ev)
	}
	if r := h.do("POST", "/api/v1/admin/events/"+ev.ID+"/publish", s, nil); r.Code != 409 || r.problem(t).Error.Code != "conflict" {
		t.Errorf("publish again = %d %s", r.Code, r.Body)
	}

	// Edit: move it to a new venue past midnight. The title was the bar's
	// name, so it follows the bar; SEQUENCE goes up.
	seq := ev.Sequence
	edit := map[string]any{"start": "21:00", "end": "01:00",
		"newVenue": map[string]any{"name": "Zam Zam", "address": "1633 Haight St, San Francisco, CA", "yelp": "https://www.yelp.com/biz/zam-zam-san-francisco"},
		"lumaUrl":  "https://luma.com/sfbeer-dec"}
	if r := h.do("PATCH", "/api/v1/admin/events/"+ev.ID, s, edit); r.Code != 200 {
		t.Fatalf("edit = %d %s", r.Code, r.Body)
	} else {
		r.json(t, &ev)
	}
	if ev.Title != "Zam Zam" || ev.Venue == nil || ev.Venue.Name != "Zam Zam" || ev.End != "01:00" || ev.Sequence != seq+1 || ev.LumaURL != "https://luma.com/sfbeer-dec" {
		t.Errorf("edited %+v", ev)
	}
	// A partial edit keeps the rest.
	if r := h.do("PATCH", "/api/v1/admin/events/"+ev.ID, s, map[string]any{"notes": "Back patio"}); r.Code != 200 {
		t.Fatalf("notes = %d %s", r.Code, r.Body)
	} else {
		r.json(t, &ev)
	}
	if ev.Notes != "Back patio" || ev.Start != "21:00" || ev.Venue.Name != "Zam Zam" || ev.LumaURL == "" {
		t.Errorf("partial edit %+v", ev)
	}

	// Cancel keeps it public; reinstate restores it.
	if r := h.do("POST", "/api/v1/admin/events/"+ev.ID+"/cancel", s, nil); r.Code != 200 {
		t.Fatalf("cancel = %d", r.Code)
	}
	if !contains(h.publicTitles(), "Zam Zam/cancelled") {
		t.Errorf("a cancelled event stays listed as cancelled: %v", h.publicTitles())
	}
	if r := h.do("POST", "/api/v1/admin/events/"+ev.ID+"/reinstate", s, nil); r.Code != 200 {
		t.Fatalf("reinstate = %d", r.Code)
	}

	// Duplicate: a draft on next month's second Tuesday, same venue and time, no Luma link.
	var dup admin.EventView
	if r := h.do("POST", "/api/v1/admin/events/"+ev.ID+"/duplicate", s, nil); r.Code != 201 {
		t.Fatalf("duplicate = %d", r.Code)
	} else {
		r.json(t, &dup)
	}
	if dup.Status != "draft" || dup.Date != "2027-01-12" || dup.Start != "21:00" || dup.End != "01:00" || dup.Venue.Name != "Zam Zam" || dup.LumaURL != "" {
		t.Errorf("duplicate %+v", dup)
	}

	// Only a draft can be deleted.
	if r := h.do("DELETE", "/api/v1/admin/events/"+ev.ID, s, nil); r.Code != 409 {
		t.Errorf("delete published = %d", r.Code)
	}
	if r := h.do("DELETE", "/api/v1/admin/events/"+dup.ID, s, nil); r.Code != 200 {
		t.Errorf("delete draft = %d %s", r.Code, r.Body)
	}
	if r := h.do("GET", "/api/v1/admin/events/"+dup.ID, s, nil); r.Code != 404 || !strings.Contains(r.problem(t).Error.Message, "list_events_admin") {
		t.Errorf("deleted draft = %d %s", r.Code, r.Body)
	}

	if r := h.do("POST", "/api/v1/admin/events/"+ev.ID+"/unpublish", s, nil); r.Code != 200 {
		t.Fatalf("unpublish = %d", r.Code)
	}

	// The list pages with a cursor, compact unless detail=true.
	var page1, page2 eventList
	h.do("GET", "/api/v1/admin/locations/sf/events?limit=10&detail=true", s, nil).json(t, &page1)
	if len(page1.Items) != 10 || page1.NextCursor == nil || page1.Items[0].When == "" {
		t.Fatalf("page 1: %d items, next %v", len(page1.Items), page1.NextCursor)
	}
	h.do("GET", "/api/v1/admin/locations/sf/events?limit=10&detail=true&cursor="+*page1.NextCursor, s, nil).json(t, &page2)
	if len(page2.Items) != 4 || page2.NextCursor != nil || page2.Items[0].ID == page1.Items[9].ID {
		t.Errorf("page 2: %d items, next %v", len(page2.Items), page2.NextCursor)
	}
	compact := h.do("GET", "/api/v1/admin/locations/sf/events?limit=1&status=draft", s, nil)
	if !strings.Contains(string(compact.Body), `"venueName":"Zam Zam"`) || strings.Contains(string(compact.Body), "sequence") {
		t.Errorf("compact row: %s", compact.Body)
	}

	var actions []string
	rows, _ := h.pool.Query(context.Background(), `SELECT action || '/' || via FROM audit_log ORDER BY id`)
	for rows.Next() {
		var a string
		rows.Scan(&a)
		actions = append(actions, a)
	}
	want := "event.created/session event.publish/session event.updated/session event.updated/session event.cancel/session event.reinstate/session event.duplicated/session event.deleted/session event.unpublish/session"
	if got := strings.Join(actions, " "); got != want {
		t.Errorf("audit = %q\nwant    %q", got, want)
	}
}

func TestValidation(t *testing.T) {
	h := setup(t)
	s := "session:" + h.adminID
	fox := h.venueID("Crafty Fox")
	ok := func() map[string]any {
		return map[string]any{"date": "2026-12-08", "start": "18:00", "end": "20:00", "venueId": fox}
	}
	with := func(k string, v any) map[string]any { m := ok(); m[k] = v; return m }
	cases := map[string]struct {
		body  map[string]any
		field string
	}{
		"no venue":      {map[string]any{"date": "2026-12-08"}, "venue"},
		"bad date":      {with("date", "12/8/2026"), "date"},
		"too long":      {func() map[string]any { m := with("start", "06:00"); m["end"] = "23:00"; return m }(), "end"},
		"bad luma":      {with("lumaUrl", "https://evil.example/x"), "lumaUrl"},
		"unknown venue": {with("venueId", "00000000-0000-4000-8000-000000000000"), "venue"},
		"unknown image": {with("bannerId", "00000000-0000-4000-8000-000000000000"), "bannerId"},
		"http yelp":     {map[string]any{"date": "2026-12-08", "newVenue": map[string]any{"name": "X", "yelp": "http://yelp.com/x"}}, "venue.yelp"},
		"unknown field": {with("status", "published"), "status"},
		"wrong type":    {with("notes", 7), "notes"},
	}
	for name, c := range cases {
		r := h.do("POST", "/api/v1/admin/locations/sf/events", s, c.body)
		p := r.problem(t)
		if r.Code != 400 || p.Error.Code != "validation" || p.Error.Message == "" || p.Error.Fields[c.field] == "" {
			t.Errorf("%s: %d %s, want 400 on field %q", name, r.Code, r.Body, c.field)
		}
	}
	// An unknown field's message says which fields there are.
	p := h.do("POST", "/api/v1/admin/locations/sf/events", s, with("status", "published")).problem(t)
	if !strings.Contains(p.Error.Message, "venueId") {
		t.Errorf("unknown field message: %q", p.Error.Message)
	}
	for path, want := range map[string]int{
		"/api/v1/admin/events/not-a-uuid/publish":                           404,
		"/api/v1/admin/events/00000000-0000-4000-8000-000000000000/explode": 404,
		"/api/v1/admin/locations/nowhere/events":                            404,
	} {
		if r := h.do("POST", path, s, nil); r.Code != want {
			t.Errorf("POST %s = %d %s", path, r.Code, r.Body)
		}
	}
	// A path with the wrong method names the right ones.
	if r := h.do("PUT", "/api/v1/admin/events/00000000-0000-4000-8000-000000000000", s, ok()); r.Code != 405 || !strings.Contains(r.Hdr.Get("Allow"), "PATCH") {
		t.Errorf("PUT = %d %s %q", r.Code, r.Body, r.Hdr.Get("Allow"))
	}
	// Nobody signed in: 401, with the envelope.
	if r := h.do("GET", "/api/v1/admin/locations/sf/events", "", nil); r.Code != 401 || r.problem(t).Error.Code != "unauthorized" {
		t.Errorf("anonymous = %d %s", r.Code, r.Body)
	}
}

// TestVenues covers create_venue and update_venue.
func TestVenues(t *testing.T) {
	h := setup(t)
	s := "session:" + h.adminID
	var v admin.VenueView
	r := h.do("POST", "/api/v1/admin/locations/sf/venues", s, map[string]any{"name": "Zeitgeist", "address": "199 Valencia St"})
	if r.Code != 201 {
		t.Fatalf("create venue = %d %s", r.Code, r.Body)
	}
	r.json(t, &v)
	if r := h.do("POST", "/api/v1/admin/locations/sf/venues", s, map[string]any{"name": "Zeitgeist", "address": "199 Valencia St"}); r.Code != 409 ||
		!strings.Contains(r.problem(t).Error.Message, v.ID) {
		t.Errorf("duplicate venue = %d %s", r.Code, r.Body)
	}
	if r := h.do("PATCH", "/api/v1/admin/venues/"+v.ID, s, map[string]any{"yelp": "https://www.yelp.com/biz/zeitgeist"}); r.Code != 200 {
		t.Fatalf("update venue = %d %s", r.Code, r.Body)
	} else {
		r.json(t, &v)
	}
	if v.Name != "Zeitgeist" || v.Yelp == "" || v.Address != "199 Valencia St" {
		t.Errorf("updated %+v", v)
	}
	if r := h.do("PATCH", "/api/v1/admin/venues/"+v.ID, s, map[string]any{"name": " "}); r.Code != 400 || r.problem(t).Error.Fields["venue.name"] == "" {
		t.Errorf("blank name = %d %s", r.Code, r.Body)
	}
}
