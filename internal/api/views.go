// Package api builds the public JSON views of locations and events, served
// at /api/… and inlined into the SPA's first page load.
package api

import (
	"context"
	"time"

	"github.com/brennanMKE/BeerMeWebsite/internal/assets"
	"github.com/brennanMKE/BeerMeWebsite/internal/feeds"
	"github.com/brennanMKE/BeerMeWebsite/internal/locations"
)

// Site reads public views from the store.
type Site struct {
	Store   *locations.Store
	BaseURL string
	Now     func() time.Time
}

// Image is one image at every served size.
type Image struct {
	Thumb  string `json:"thumb"`
	Card   string `json:"card"`
	Banner string `json:"banner"`
	Alt    string `json:"alt"`
}

// Venue is a public venue.
type Venue struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Yelp    string `json:"yelp,omitempty"`
	Map     string `json:"map,omitempty"`
}

// Event is a public event with display strings already formatted in the
// location's time zone.
type Event struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	StartsAt  string `json:"startsAt"`
	EndsAt    string `json:"endsAt"`
	When      string `json:"when"`      // "Tuesday, 11/10, 6PM"
	Date      string `json:"date"`      // "Tuesday, November 10, 2026"
	TimeRange string `json:"timeRange"` // "6:00 – 8:00 PM"
	Venue     *Venue `json:"venue,omitempty"`
	Banner    *Image `json:"banner,omitempty"`
	Photo     *Image `json:"photo,omitempty"`
	ICS       string `json:"ics"`
	Luma      string `json:"luma,omitempty"` // RSVP on Luma
	Notes     string `json:"notes,omitempty"`
}

// Feeds are a location's subscription URLs.
type Feeds struct {
	ICal   string `json:"ical"`
	Webcal string `json:"webcal"`
	RSS    string `json:"rss"`
	Atom   string `json:"atom"`
}

// Location is a public location.
type Location struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	City        string `json:"city"`
	Description string `json:"description"`
	TimeZone    string `json:"timeZone"`
	URL         string `json:"url"`
	Bluesky     string `json:"bluesky,omitempty"`
	Mastodon    string `json:"mastodon,omitempty"`
	Profile     *Image `json:"profile,omitempty"`
	Banner      *Image `json:"banner,omitempty"`
	Feeds       Feeds  `json:"feeds"`
}

// LocationPage is everything /{slug}/ shows.
type LocationPage struct {
	Location Location `json:"location"`
	Featured *Event   `json:"featured"` // leads the page: next event, else the latest
	Next     *Event   `json:"next"`     // next event still on, if any
	Upcoming []*Event `json:"upcoming"`
	Past     []*Event `json:"past"`

	// For server rendering; not sent.
	Model   *locations.Location `json:"-"`
	Listing locations.Listing   `json:"-"`
	Events  []*locations.Event  `json:"-"`
	Updated time.Time           `json:"-"`

	site *Site
	imgs map[string]*locations.Asset
}

// Event is the public view of any of the page's events, past the
// listing's limit too, or nil when id is not one of them.
func (p *LocationPage) Event(id string) *Event {
	for _, e := range p.Events {
		if e.ID == id {
			return p.site.event(feeds.Input{BaseURL: p.site.BaseURL, Location: p.Model, Listing: p.Listing}, e, p.imgs)
		}
	}
	return nil
}

// Tile is one location on the home page.
type Tile struct {
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	City    string `json:"city"`
	URL     string `json:"url"`
	Image   *Image `json:"image,omitempty"`   // the featured event's photo
	Profile *Image `json:"profile,omitempty"` // the location's profile image
}

// Home is everything / shows.
type Home struct {
	Locations []Tile `json:"locations"`
}

// Page loads a location's page.
func (s *Site) Page(ctx context.Context, slug string) (*LocationPage, error) {
	c, err := s.Store.LocationBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	events, err := s.Store.PublicEvents(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	listing := locations.Split(events, s.Now(), c.PastLimit)
	imgs, err := s.images(ctx, c, events)
	if err != nil {
		return nil, err
	}
	in := feeds.Input{BaseURL: s.BaseURL, Location: c, Listing: listing}
	p := &LocationPage{Location: s.location(c, imgs), Upcoming: []*Event{}, Past: []*Event{},
		Model: c, Listing: listing, Events: events, Updated: locations.LastUpdated(c, events), site: s, imgs: imgs}
	views := map[string]*Event{}
	for _, e := range listing.All() {
		views[e.ID] = s.event(in, e, imgs)
	}
	for _, e := range listing.Upcoming {
		p.Upcoming = append(p.Upcoming, views[e.ID])
	}
	for _, e := range listing.Past {
		p.Past = append(p.Past, views[e.ID])
	}
	if f := listing.Featured(); f != nil {
		p.Featured = views[f.ID]
	}
	if n := listing.Next(); n != nil {
		p.Next = views[n.ID]
	}
	return p, nil
}

// Home loads the location tiles.
func (s *Site) Home(ctx context.Context) (*Home, error) {
	cs, err := s.Store.Locations(ctx)
	if err != nil {
		return nil, err
	}
	h := &Home{Locations: []Tile{}}
	for _, c := range cs {
		p, err := s.Page(ctx, c.Slug)
		if err != nil {
			return nil, err
		}
		t := Tile{Slug: c.Slug, Name: c.Name, City: c.City, URL: "/" + c.Slug + "/",
			Profile: p.Location.Profile}
		if p.Featured != nil && p.Featured.Photo != nil {
			t.Image = p.Featured.Photo
		} else {
			t.Image = p.Location.Banner
		}
		h.Locations = append(h.Locations, t)
	}
	return h, nil
}

// HeroImages are the banner and round profile picture at the top of a
// location page: the featured event's, falling back to the location's.
func (p *LocationPage) HeroImages() (banner, profile *Image) {
	banner, profile = p.Location.Banner, p.Location.Profile
	if f := p.Featured; f != nil {
		if f.Banner != nil {
			banner = f.Banner
		}
		if f.Photo != nil {
			profile = f.Photo
		}
	}
	return banner, profile
}

func (s *Site) images(ctx context.Context, c *locations.Location, events []*locations.Event) (map[string]*locations.Asset, error) {
	var ids []string
	add := func(id *string) {
		if id != nil {
			ids = append(ids, *id)
		}
	}
	add(c.ProfileAsset)
	add(c.BannerAsset)
	for _, e := range events {
		add(e.Banner())
		add(e.Photo())
	}
	return s.Store.Assets(ctx, ids)
}

func image(id *string, imgs map[string]*locations.Asset) *Image {
	if id == nil {
		return nil
	}
	a, ok := imgs[*id]
	if !ok {
		return nil
	}
	return &Image{Thumb: assets.URL(id, "thumb"), Card: assets.URL(id, "card"),
		Banner: assets.URL(id, "banner"), Alt: a.AltText}
}

func (s *Site) location(c *locations.Location, imgs map[string]*locations.Asset) Location {
	in := feeds.Input{BaseURL: s.BaseURL, Location: c}
	out := Location{Slug: c.Slug, Name: c.Name, City: c.City, Description: c.Description,
		TimeZone: c.TimeZone, URL: in.LocationURL(), Mastodon: c.MastodonURL,
		Profile: image(c.ProfileAsset, imgs), Banner: image(c.BannerAsset, imgs),
		Feeds: Feeds{ICal: in.FeedURL("ical"), Webcal: webcal(in.FeedURL("ical")),
			RSS: in.FeedURL("rss"), Atom: in.FeedURL("atom")}}
	if c.BlueskyHandle != "" {
		out.Bluesky = "https://bsky.app/profile/" + c.BlueskyHandle
	}
	return out
}

func webcal(u string) string {
	for _, p := range []string{"https://", "http://"} {
		if len(u) > len(p) && u[:len(p)] == p {
			return "webcal://" + u[len(p):]
		}
	}
	return u
}

func (s *Site) event(in feeds.Input, e *locations.Event, imgs map[string]*locations.Asset) *Event {
	loc := in.Location.Loc()
	st, en := e.StartsAt.In(loc), e.EndsAt.In(loc)
	v := &Event{ID: e.ID, Title: e.Title, Status: e.Status,
		StartsAt: st.Format(time.RFC3339), EndsAt: en.Format(time.RFC3339),
		When: feeds.ShortWhen(e.StartsAt, loc), Date: st.Format("Monday, January 2, 2006"),
		TimeRange: timeRange(st, en), Banner: image(e.Banner(), imgs), Photo: image(e.Photo(), imgs),
		ICS: "/" + in.Location.Slug + "/events/" + e.ID + ".ics", Notes: e.Notes, Luma: e.LumaURL}
	if e.Venue != nil {
		v.Venue = &Venue{Name: e.Venue.Name, Address: e.Venue.Address, Yelp: e.Venue.YelpURL, Map: feeds.MapURL(e)}
	}
	return v
}

// timeRange is "6:00 – 8:00 PM", or "11:00 AM – 1:00 PM" across noon.
func timeRange(s, e time.Time) string {
	if s.Format("PM") == e.Format("PM") {
		return s.Format("3:04") + " – " + e.Format("3:04 PM")
	}
	return s.Format("3:04 PM") + " – " + e.Format("3:04 PM")
}
