// Package feeds renders a chapter's events as iCalendar, RSS 2.0, Atom,
// the legacy HTML fragment and events.json (PRD §4). Every encoder is a
// pure function of its Input, so golden files pin the output.
package feeds

import (
	"net/url"
	"strings"
	"time"

	"github.com/brennanMKE/BeerMeWebsite/internal/chapters"
)

// UIDDomain qualifies stable identifiers (iCal UID, RSS guid, Atom tag
// URIs). It is fixed, not derived from BASE_URL, so identifiers are the
// same in every environment and never change for subscribers.
const UIDDomain = "beerbeerbeer.me"

// tagDate is the date in the Atom tag: URIs (RFC 4151); the domain was held
// on it. It must never change.
const tagDate = "2025"

// Input is everything a feed needs.
type Input struct {
	BaseURL string // https://www.beerbeerbeer.me
	Chapter *chapters.Chapter
	Listing chapters.Listing
	Updated time.Time // latest change to the chapter or its events
}

// ChapterURL is the chapter page, e.g. https://www.beerbeerbeer.me/sf/.
func (in Input) ChapterURL() string { return in.BaseURL + "/" + in.Chapter.Slug + "/" }

// FeedURL is one of the chapter's feeds, e.g. …/sf/rss.
func (in Input) FeedURL(name string) string { return in.BaseURL + "/" + in.Chapter.Slug + "/" + name }

// EventURL is the event's anchor on the chapter page.
func (in Input) EventURL(e *chapters.Event) string { return in.ChapterURL() + "#event-" + e.ID }

// ICSURL is the single-event calendar file.
func (in Input) ICSURL(e *chapters.Event) string {
	return in.BaseURL + "/" + in.Chapter.Slug + "/events/" + e.ID + ".ics"
}

// Title is the feed title, e.g. "SF Beer - San Francisco".
func (in Input) Title() string {
	if in.Chapter.Location == "" {
		return in.Chapter.Name
	}
	return in.Chapter.Name + " - " + in.Chapter.Location
}

// VenueName is the event's venue name, else its title.
func VenueName(e *chapters.Event) string {
	if e.Venue != nil && e.Venue.Name != "" {
		return e.Venue.Name
	}
	return e.Title
}

// Address is the venue address, or "".
func Address(e *chapters.Event) string {
	if e.Venue != nil {
		return e.Venue.Address
	}
	return ""
}

// YelpURL is the venue's Yelp page, or "".
func YelpURL(e *chapters.Event) string {
	if e.Venue != nil {
		return e.Venue.YelpURL
	}
	return ""
}

// MapURL is the venue's map link, else a map search for its address.
func MapURL(e *chapters.Event) string {
	if e.Venue == nil {
		return ""
	}
	if e.Venue.MapURL != "" {
		return e.Venue.MapURL
	}
	if e.Venue.Address == "" {
		return ""
	}
	return "https://maps.apple.com/?q=" + url.QueryEscape(e.Venue.Name+", "+e.Venue.Address)
}

// ShortWhen is the fragment's date, e.g. "Tuesday, 11/10, 6PM" or
// "Wednesday, 5/21, 6:30PM", in the chapter's time zone.
func ShortWhen(t time.Time, loc *time.Location) string {
	t = t.In(loc)
	if t.Minute() == 0 {
		return t.Format("Monday, 1/2, 3PM")
	}
	return t.Format("Monday, 1/2, 3:04PM")
}

// LongWhen is a full date and time, e.g.
// "Tuesday, November 10, 2026 at 6:00 PM".
func LongWhen(t time.Time, loc *time.Location) string {
	return t.In(loc).Format("Monday, January 2, 2006 at 3:04 PM")
}

// Summary is the one-paragraph description used by RSS and Atom.
func Summary(e *chapters.Event, loc *time.Location) string {
	var b strings.Builder
	if e.Cancelled() {
		b.WriteString("Cancelled: ")
	}
	b.WriteString(VenueName(e))
	b.WriteString(", ")
	b.WriteString(LongWhen(e.StartsAt, loc))
	b.WriteString(".")
	if a := Address(e); a != "" {
		b.WriteString(" " + a + ".")
	}
	if y := YelpURL(e); y != "" {
		b.WriteString(" Yelp: " + y)
	}
	return b.String()
}

// EntryTitle is an item's title: the event title, marked when cancelled.
func EntryTitle(e *chapters.Event) string {
	if e.Cancelled() {
		return "Cancelled: " + e.Title
	}
	return e.Title
}
