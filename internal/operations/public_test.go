package operations_test

import (
	"strings"
	"testing"

	"github.com/brennanMKE/BeerMeWebsite/internal/admin"
)

// TestPublicNeverLeaksDrafts makes a draft at a venue no public event has
// used, with notes, and checks that no public operation (REST or MCP)
// shows any of it.
func TestPublicNeverLeaksDrafts(t *testing.T) {
	h := setup(t)
	var ev admin.EventView
	r := h.do("POST", "/api/v1/admin/locations/sf/events", "session:"+h.adminID, map[string]any{"date": "2027-03-09", "title": "Secret Plans",
		"notes": "do not tell", "newVenue": map[string]any{"name": "Hidden Bar", "address": "1 Nowhere St"}})
	if r.Code != 201 {
		t.Fatalf("create = %d %s", r.Code, r.Body)
	}
	r.json(t, &ev)
	secrets := []string{ev.ID, "Secret Plans", "do not tell", "Hidden Bar", "helper@example.com", "boss@example.com"}
	paths := []string{
		"/api/v1/locations", "/api/v1/locations/sf",
		"/api/v1/locations/sf/events", "/api/v1/locations/sf/events?when=all&limit=200&detail=true",
		"/api/v1/locations/sf/events?when=past&limit=200", "/api/v1/locations/sf/next-event",
		"/api/v1/locations/sf/venues?limit=200", "/api/v1/guide?topic=publishing",
	}
	for _, p := range paths {
		r := h.do("GET", p, "", nil)
		if r.Code != 200 {
			t.Errorf("GET %s = %d %s", p, r.Code, r.Body)
		}
		if r.Hdr.Get("Access-Control-Allow-Origin") != "*" || !strings.Contains(r.Hdr.Get("Cache-Control"), "public") || r.Hdr.Get("ETag") == "" {
			t.Errorf("GET %s headers %v", p, r.Hdr)
		}
		for _, s := range secrets {
			if strings.Contains(string(r.Body), s) {
				t.Errorf("GET %s shows %q", p, s)
			}
		}
	}
	if r := h.do("GET", "/api/v1/events/"+ev.ID, "", nil); r.Code != 404 {
		t.Errorf("draft by id = %d %s", r.Code, r.Body)
	}
	for _, tool := range []struct {
		name string
		args map[string]any
	}{{"list_events", map[string]any{"slug": "sf", "when": "all", "limit": 200, "detail": true}}, {"get_event", map[string]any{"id": ev.ID}},
		{"list_venues", map[string]any{"slug": "sf", "limit": 200}}, {"get_location", map[string]any{"slug": "sf"}}} {
		text, _ := h.call("/mcp", "", tool.name, tool.args)
		for _, s := range secrets[1:] {
			if strings.Contains(text, s) {
				t.Errorf("MCP %s shows %q", tool.name, s)
			}
		}
	}
	// The public API ignores credentials and offers no admin operation.
	if r := h.do("GET", "/api/v1/locations/sf/events?status=draft", "", nil); r.Code != 400 {
		t.Errorf("an unknown parameter = %d", r.Code)
	}

	// Once published it appears, and the cache does not hide the change.
	h.do("GET", "/api/v1/locations/sf/events?when=all&limit=200", "", nil)
	if r := h.do("POST", "/api/v1/admin/events/"+ev.ID+"/publish", "session:"+h.adminID, nil); r.Code != 200 {
		t.Fatalf("publish = %d", r.Code)
	}
	if r := h.do("GET", "/api/v1/locations/sf/events?when=all&limit=200", "", nil); !strings.Contains(string(r.Body), "Secret Plans") {
		t.Error("a published event must appear at once")
	}
	if r := h.do("GET", "/api/v1/events/"+ev.ID, "", nil); r.Code != 200 || !strings.Contains(string(r.Body), "do not tell") {
		t.Errorf("published by id = %d %s", r.Code, r.Body)
	}
}

func TestPublicOperations(t *testing.T) {
	h := setup(t)
	var ch struct {
		Slug, TimeZone string
		Feeds          struct{ ICal, Webcal, RSS, Atom string }
		Past           int
	}
	h.do("GET", "/api/v1/locations/sf", "", nil).json(t, &ch)
	if ch.Slug != "sf" || ch.TimeZone != "America/Los_Angeles" || !strings.HasSuffix(ch.Feeds.ICal, "/sf/ical") ||
		!strings.HasPrefix(ch.Feeds.Webcal, "webcal://") || ch.Past != 13 {
		t.Errorf("location %+v", ch)
	}
	var page struct {
		Items      []map[string]any
		NextCursor *string
	}
	h.do("GET", "/api/v1/locations/sf/events?when=past&limit=5", "", nil).json(t, &page)
	if len(page.Items) != 5 || page.NextCursor == nil || page.Items[0]["title"] != "Crafty Fox" || page.Items[0]["ics"] != nil {
		t.Fatalf("past page %+v", page)
	}
	if r := h.do("GET", "/api/v1/locations/sf/events?cursor=bogus", "", nil); r.Code != 400 || r.problem(t).Error.Fields["cursor"] == "" {
		t.Errorf("bad cursor = %d %s", r.Code, r.Body)
	}
	if r := h.do("GET", "/api/v1/locations/nowhere", "", nil); r.Code != 404 || !strings.Contains(r.problem(t).Error.Message, "list_locations") {
		t.Errorf("unknown location = %d %s", r.Code, r.Body)
	}
	if r := h.do("OPTIONS", "/api/v1/locations/sf", "", nil); r.Code != 204 || r.Hdr.Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("preflight = %d %v", r.Code, r.Hdr)
	}
	r := h.do("GET", "/api/v1/locations/sf", "", nil)
	req := r.Hdr.Get("ETag")
	if req == "" {
		t.Fatal("no ETag")
	}
	if r := h.do("GET", "/api/v1/openapi.json", "", nil); r.Code != 200 || !strings.Contains(string(r.Body), `"openapi": "3.1.0"`) {
		t.Errorf("openapi = %d", r.Code)
	}
}
