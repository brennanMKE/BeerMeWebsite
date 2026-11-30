package web

import (
	"strings"
	"testing"

	"github.com/brennanMKE/BeerMeWebsite/internal/api"
)

// TestNoscriptNext: without JavaScript the page still says where and when
// the next event is, in full, with its calendar and RSVP links.
func TestNoscriptNext(t *testing.T) {
	p := &api.LocationPage{Location: api.Location{Name: "SF Beer",
		Feeds: api.Feeds{Webcal: "webcal://www.beerbeerbeer.me/sf/ical"}}}
	p.Next = &api.Event{Title: "October social", Date: "Tuesday, October 6, 2026", TimeRange: "6:00 – 8:00 PM",
		ICS: "/sf/events/abc.ics", Luma: "https://luma.com/sfbeer", Notes: "Back patio <tonight>",
		Venue: &api.Venue{Name: "Fieldwork", Address: "300 Toni Stone Xing", Map: "https://maps.apple.com/?q=Fieldwork&x=1"}}
	got := noscriptNext(p)
	for _, want := range []string{
		"<h2>Next up</h2><p><strong>Fieldwork</strong></p>",
		"<p>Tuesday, October 6, 2026, 6:00 – 8:00 PM</p>",
		`<a href="https://maps.apple.com/?q=Fieldwork&amp;x=1">300 Toni Stone Xing</a>`,
		"Back patio &lt;tonight&gt;",
		`<a href="https://luma.com/sfbeer">RSVP on Luma</a> · <a href="/sf/events/abc.ics">Add to calendar</a>`,
		`<a href="webcal://www.beerbeerbeer.me/sf/ical">Subscribe to the calendar</a>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("noscript next lacks %q in:\n%s", want, got)
		}
	}

	// No venue: the title stands in, and there is no address or RSVP.
	p.Next = &api.Event{Title: "October social", Date: "Tuesday, October 6, 2026", TimeRange: "6:00 – 8:00 PM", ICS: "/x.ics"}
	got = noscriptNext(p)
	if !strings.Contains(got, "<strong>October social</strong>") || strings.Contains(got, "Luma") {
		t.Errorf("without a venue: %s", got)
	}

	p.Next = nil
	if got = noscriptNext(p); !strings.Contains(got, "To be announced.") || !strings.Contains(got, "Subscribe to the calendar") {
		t.Errorf("nothing announced: %s", got)
	}
}
