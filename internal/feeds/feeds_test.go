package feeds

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/brennanMKE/BeerMeWebsite/internal/locations"
)

var update = flag.Bool("update", false, "rewrite golden files")

func fixture(t *testing.T) Input {
	t.Helper()
	la, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, la)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	ptr := func(t time.Time) *time.Time { return &t }
	edited := time.Date(2026, 11, 20, 17, 0, 0, 0, time.UTC)
	c := &locations.Location{ID: "00000000-0000-4000-8000-000000000001", Slug: "sf", Name: "SF Beer",
		City: "San Francisco", Description: "A monthly social for Swift developers.",
		TimeZone: "America/Los_Angeles", PastLimit: 2, UpdatedAt: edited}
	fox := &locations.Venue{Name: "Crafty Fox", Address: "1700 Mission St San Francisco, CA 94103",
		YelpURL: "https://www.yelp.com/biz/the-crafty-fox-ale-house-san-francisco"}
	spark := &locations.Venue{Name: "Spark Social SF", Address: "601 Mission Bay Blvd N San Francisco, CA",
		YelpURL: "https://www.yelp.com/biz/spark-social-sf-san-francisco"}
	cafe := &locations.Venue{Name: "Café Ünïcode; with, escapes", Address: "1 Long Street Name That Goes On And On, San Francisco, CA 94110"}
	events := []*locations.Event{
		{ID: "11111111-1111-4111-8111-111111111111", Title: "Spark Social SF", Venue: spark, Status: locations.Published,
			StartsAt: at("2025-05-21 18:30"), EndsAt: at("2025-05-21 21:00"), PublishedAt: ptr(at("2025-05-21 00:00")), UpdatedAt: edited},
		{ID: "22222222-2222-4222-8222-222222222222", Title: "Crafty Fox", Venue: fox, Status: locations.Published,
			StartsAt: at("2026-11-10 18:00"), EndsAt: at("2026-11-10 20:00"), PublishedAt: ptr(at("2026-11-10 00:00")), UpdatedAt: edited},
		{ID: "33333333-3333-4333-8333-333333333333", Title: "Café Ünïcode", Venue: cafe, Status: locations.Published,
			StartsAt: at("2026-12-08 18:00"), EndsAt: at("2026-12-08 20:00"), PublishedAt: ptr(at("2026-11-25 10:00")),
			UpdatedAt: edited, Sequence: 2, LumaURL: "https://luma.com/abc123"},
		{ID: "44444444-4444-4444-8444-444444444444", Title: "Fieldwork", Status: locations.Cancelled,
			StartsAt: at("2027-01-12 18:00"), EndsAt: at("2027-01-12 20:00"), PublishedAt: ptr(at("2026-11-26 10:00")),
			CancelledAt: ptr(at("2026-11-27 10:00")), UpdatedAt: edited, Sequence: 1},
		{ID: "55555555-5555-4555-8555-555555555555", Title: "Trick Dog", Status: locations.Published,
			StartsAt: at("2025-01-14 19:00"), EndsAt: at("2025-01-14 22:00"), PublishedAt: ptr(at("2025-01-14 00:00")), UpdatedAt: edited},
	}
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	return Input{BaseURL: "https://www.beerbeerbeer.me", Location: c,
		Listing: locations.Split(events, now, c.PastLimit), Updated: locations.LastUpdated(c, events)}
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/feeds -update)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from golden file; run with -update after checking:\n%s", name, got)
	}
}

func TestGolden(t *testing.T) {
	in := fixture(t)
	for name, enc := range map[string]func(*bytes.Buffer) error{
		"sf.ics":      func(b *bytes.Buffer) error { return ICal(b, in) },
		"sf.rss":      func(b *bytes.Buffer) error { return RSS(b, in) },
		"sf.atom":     func(b *bytes.Buffer) error { return Atom(b, in) },
		"sf.fragment": func(b *bytes.Buffer) error { return Fragment(b, in) },
		"event.ics":   func(b *bytes.Buffer) error { return ICalEvent(b, in, in.Listing.Upcoming[0]) },
		"events.json": func(b *bytes.Buffer) error {
			return EventsJSON(b, in, in.Listing.All(), func(id *string, size string) string { return "" })
		},
	} {
		t.Run(name, func(t *testing.T) {
			var b bytes.Buffer
			if err := enc(&b); err != nil {
				t.Fatal(err)
			}
			golden(t, name, b.Bytes())
		})
	}
}

func TestICalLines(t *testing.T) {
	var b bytes.Buffer
	if err := ICal(&b, fixture(t)); err != nil {
		t.Fatal(err)
	}
	s := b.String()
	if !strings.HasSuffix(s, "END:VCALENDAR\r\n") {
		t.Error("calendar must end with END:VCALENDAR and CRLF")
	}
	for i, line := range strings.Split(strings.TrimSuffix(s, "\r\n"), "\r\n") {
		if len(line) > 75 {
			t.Errorf("line %d is %d octets: %q", i, len(line), line)
		}
		if !utf8.ValidString(line) {
			t.Errorf("line %d splits a UTF-8 sequence: %q", i, line)
		}
		if strings.Contains(line, "\n") {
			t.Errorf("line %d has a bare LF", i)
		}
	}
	for _, want := range []string{"UID:22222222-2222-4222-8222-222222222222@beerbeerbeer.me",
		"STATUS:CANCELLED", "SEQUENCE:2", "X-WR-CALNAME:SF Beer"} {
		if !strings.Contains(s, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(s, "UUID:") {
		t.Error("UUID: is not an iCalendar property; use UID:")
	}
}

func TestFold(t *testing.T) {
	long := strings.Repeat("é", 60) // 120 octets
	got := fold("DESCRIPTION:" + long)
	for _, l := range strings.Split(got, "\r\n") {
		if len(l) > 75 || !utf8.ValidString(l) {
			t.Fatalf("bad folded line %q", l)
		}
	}
	if strings.ReplaceAll(got, "\r\n ", "") != "DESCRIPTION:"+long {
		t.Error("unfolding must give back the line")
	}
}

func TestShortWhen(t *testing.T) {
	la, _ := time.LoadLocation("America/Los_Angeles")
	for in, want := range map[string]string{
		"2026-11-11T02:00:00Z": "Tuesday, 11/10, 6PM",
		"2025-05-22T01:30:00Z": "Wednesday, 5/21, 6:30PM",
	} {
		ts, _ := time.Parse(time.RFC3339, in)
		if got := ShortWhen(ts, la); got != want {
			t.Errorf("ShortWhen(%s) = %q, want %q", in, got, want)
		}
	}
}

// The fragment keeps the old CGI's markup line for line (testdata/live
// was fetched from the old site on 2026-11-29).
func TestFragmentMatchesOldMarkup(t *testing.T) {
	var b bytes.Buffer
	if err := Fragment(&b, fixture(t)); err != nil {
		t.Fatal(err)
	}
	old, err := os.ReadFile("testdata/live-events.html")
	if err != nil {
		t.Fatal(err)
	}
	oldLines := map[string]bool{}
	for _, l := range strings.Split(string(old), "\n") {
		oldLines[l] = true
	}
	for _, l := range []string{
		"<h2>Upcoming Events</h2>", `<ul class="events">`, "<h2>Past Events</h2>",
		"<li><a href='https://www.yelp.com/biz/the-crafty-fox-ale-house-san-francisco' target='_blank'>Crafty Fox</a>, Tuesday, 11/10, 6PM</li>",
	} {
		if !oldLines[l] || !strings.Contains(b.String(), l+"\n") {
			t.Errorf("line %q should be in both the old and the new fragment", l)
		}
	}
}
