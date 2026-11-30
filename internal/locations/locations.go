// Package locations is the domain of locations, venues and events, and their
// PostgreSQL store.
package locations

import (
	"sort"
	"time"
)

// Event statuses.
const (
	Draft     = "draft"
	Published = "published"
	Cancelled = "cancelled"
)

// Location is one city's social, served at /{slug}/.
type Location struct {
	ID            string
	Slug          string
	Name          string // "SF Beer"
	City          string // "San Francisco"
	Description   string
	TimeZone      string
	DefaultStart  string // "18:00"
	DefaultEnd    string
	Bucket        string
	ProfileAsset  *string
	BannerAsset   *string
	BlueskyHandle string
	BlueskyDID    string
	MastodonURL   string
	LumaCalendar  string
	Hashtags      []string
	PastLimit     int
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Loc is the location's time zone, UTC if it does not load.
func (c *Location) Loc() *time.Location {
	if l, err := time.LoadLocation(c.TimeZone); err == nil {
		return l
	}
	return time.UTC
}

// Venue is a bar that hosts events; venues are reused across events.
type Venue struct {
	ID         string
	LocationID string
	Name       string
	Address    string
	YelpURL    string
	MapURL     string
	PhotoAsset *string
}

// Event is one night at one venue.
type Event struct {
	ID          string
	LocationID  string
	Title       string
	StartsAt    time.Time
	EndsAt      time.Time
	Status      string
	Venue       *Venue
	BannerAsset *string
	PhotoAsset  *string
	Notes       string
	LumaURL     string
	Sequence    int
	PublishedAt *time.Time
	CancelledAt *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Cancelled reports whether the event was called off.
func (e *Event) Cancelled() bool { return e.Status == Cancelled }

// Banner is the event's banner image, else its venue's photo.
func (e *Event) Banner() *string {
	if e.BannerAsset != nil {
		return e.BannerAsset
	}
	if e.Venue != nil {
		return e.Venue.PhotoAsset
	}
	return nil
}

// Photo is the event's photo, else its venue's photo.
func (e *Event) Photo() *string {
	if e.PhotoAsset != nil {
		return e.PhotoAsset
	}
	if e.Venue != nil {
		return e.Venue.PhotoAsset
	}
	return nil
}

// Listing is a location's public events, split around now.
type Listing struct {
	Upcoming []*Event // soonest first
	Past     []*Event // newest first, at most the location's past limit
}

// Split orders events for display: an event is upcoming until it ends.
// pastLimit < 0 keeps every past event.
func Split(events []*Event, now time.Time, pastLimit int) Listing {
	var l Listing
	for _, e := range events {
		if e.EndsAt.After(now) {
			l.Upcoming = append(l.Upcoming, e)
		} else {
			l.Past = append(l.Past, e)
		}
	}
	sort.SliceStable(l.Upcoming, func(i, j int) bool { return l.Upcoming[i].StartsAt.Before(l.Upcoming[j].StartsAt) })
	sort.SliceStable(l.Past, func(i, j int) bool { return l.Past[i].StartsAt.After(l.Past[j].StartsAt) })
	if pastLimit >= 0 && len(l.Past) > pastLimit {
		l.Past = l.Past[:pastLimit]
	}
	return l
}

// All is upcoming then past, the order every feed uses.
func (l Listing) All() []*Event {
	out := make([]*Event, 0, len(l.Upcoming)+len(l.Past))
	return append(append(out, l.Upcoming...), l.Past...)
}

// Featured is the event a location page leads with: the next one that is
// still on, else the most recent past one. Nil when there are none.
func (l Listing) Featured() *Event {
	for _, e := range l.Upcoming {
		if !e.Cancelled() {
			return e
		}
	}
	for _, e := range l.Past {
		if !e.Cancelled() {
			return e
		}
	}
	return nil
}

// Next is the next upcoming event that is still on, or nil.
func (l Listing) Next() *Event {
	for _, e := range l.Upcoming {
		if !e.Cancelled() {
			return e
		}
	}
	return nil
}

// LastUpdated is the latest UpdatedAt among the location and its events.
func LastUpdated(c *Location, events []*Event) time.Time {
	t := c.UpdatedAt
	for _, e := range events {
		if e.UpdatedAt.After(t) {
			t = e.UpdatedAt
		}
	}
	return t.UTC()
}
