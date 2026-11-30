package operations

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"

	"github.com/brennanMKE/BeerMeWebsite/internal/api"
	"github.com/brennanMKE/BeerMeWebsite/internal/apierr"
	"github.com/brennanMKE/BeerMeWebsite/internal/apiv1"
	"github.com/brennanMKE/BeerMeWebsite/internal/chapters"
	"github.com/brennanMKE/BeerMeWebsite/internal/paging"
)

// Image is an image at its three served sizes.
type Image struct {
	Thumb  string `json:"thumb"`
	Card   string `json:"card"`
	Banner string `json:"banner"`
	Alt    string `json:"alt"`
}

// ChapterItem is a chapter in a list.
type ChapterItem struct {
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Location string `json:"location"`
	URL      string `json:"url"`
}

// Feeds are a chapter's subscription and data URLs.
type Feeds struct {
	ICal       string `json:"ical" jsonschema:"iCalendar; subscribe with webcal"`
	Webcal     string `json:"webcal"`
	RSS        string `json:"rss"`
	Atom       string `json:"atom"`
	EventsJSON string `json:"eventsJson"`
	Fragment   string `json:"fragment" jsonschema:"an HTML list of events to embed"`
}

// ChapterDetail is one chapter.
type ChapterDetail struct {
	ChapterItem
	Description string       `json:"description"`
	TimeZone    string       `json:"timeZone" jsonschema:"IANA zone every time is in"`
	Feeds       Feeds        `json:"feeds"`
	Bluesky     string       `json:"bluesky,omitempty"`
	Mastodon    string       `json:"mastodon,omitempty"`
	Profile     *Image       `json:"profile,omitempty"`
	Banner      *Image       `json:"banner,omitempty"`
	Next        *PublicEvent `json:"next" jsonschema:"the next event still on, or null"`
	Upcoming    int          `json:"upcoming" jsonschema:"how many upcoming events are listed"`
	Past        int          `json:"past"`
}

// PublicEvent is a public event. A compact one (a list's default) has
// only id, title, status, startsAt, when, venueName and url.
type PublicEvent struct {
	ID        string      `json:"id"`
	Title     string      `json:"title"`
	Status    string      `json:"status" jsonschema:"published or cancelled"`
	StartsAt  string      `json:"startsAt" jsonschema:"RFC 3339 in the chapter's zone"`
	When      string      `json:"when" jsonschema:"e.g. Tuesday, 12/8, 6PM"`
	VenueName string      `json:"venueName,omitempty"`
	URL       string      `json:"url" jsonschema:"the event on the chapter page"`
	EndsAt    string      `json:"endsAt,omitempty"`
	Date      string      `json:"date,omitempty" jsonschema:"e.g. Tuesday, December 8, 2026"`
	TimeRange string      `json:"timeRange,omitempty"`
	Venue     *api.Venue  `json:"venue,omitempty"`
	ICS       string      `json:"ics,omitempty" jsonschema:"this event alone, to add to a calendar"`
	Luma      string      `json:"luma,omitempty" jsonschema:"RSVP on Luma"`
	Notes     string      `json:"notes,omitempty"`
	Banner    *Image      `json:"banner,omitempty"`
	Photo     *Image      `json:"photo,omitempty"`
}

// PublicVenue is a bar that has hosted a public event.
type PublicVenue struct {
	Name     string `json:"name"`
	Address  string `json:"address"`
	Yelp     string `json:"yelp,omitempty"`
	Map      string `json:"map,omitempty"`
	Events   int    `json:"events" jsonschema:"public events held there"`
	LastDate string `json:"lastDate" jsonschema:"YYYY-MM-DD of the latest"`
}

type public struct {
	site *api.Site
}

func (p *public) abs(u string) string {
	if u == "" || strings.HasPrefix(u, "http") {
		return u
	}
	return p.site.BaseURL + u
}

func (p *public) image(i *api.Image) *Image {
	if i == nil {
		return nil
	}
	return &Image{Thumb: p.abs(i.Thumb), Card: p.abs(i.Card), Banner: p.abs(i.Banner), Alt: i.Alt}
}

func (p *public) event(page *api.ChapterPage, e *api.Event, detail bool) PublicEvent {
	v := PublicEvent{ID: e.ID, Title: e.Title, Status: e.Status, StartsAt: e.StartsAt, When: e.When,
		URL: page.Chapter.URL + "#event-" + e.ID}
	if e.Venue != nil {
		v.VenueName = e.Venue.Name
	}
	if detail {
		v.EndsAt, v.Date, v.TimeRange, v.Venue = e.EndsAt, e.Date, e.TimeRange, e.Venue
		v.ICS, v.Luma, v.Notes = p.abs(e.ICS), e.Luma, e.Notes
		v.Banner, v.Photo = p.image(e.Banner), p.image(e.Photo)
	}
	return v
}

func (p *public) page(ctx context.Context, slug string) (*api.ChapterPage, error) {
	pg, err := p.site.Page(ctx, slug)
	if errors.Is(err, chapters.ErrNotFound) {
		return nil, apierr.NotFound("chapter "+slug, "list_chapters gives the slugs (\"sf\" is San Francisco)")
	}
	return pg, err
}

type slugIn struct {
	Slug string `json:"slug" path:"slug" jsonschema:"chapter slug, e.g. sf"`
}

type idIn struct {
	ID string `json:"id" path:"id" jsonschema:"event id"`
}

type eventsIn struct {
	Slug   string `json:"slug" path:"slug" jsonschema:"chapter slug, e.g. sf"`
	When   string `json:"when,omitempty" query:"when" jsonschema:"upcoming (default, soonest first), past (newest first) or all"`
	Detail bool   `json:"detail,omitempty" query:"detail" jsonschema:"full events instead of compact rows"`
	paging.Page
}

type venuesIn struct {
	Slug string `json:"slug" path:"slug" jsonschema:"chapter slug, e.g. sf"`
	paging.Page
}

type nextOut struct {
	Event *PublicEvent `json:"event" jsonschema:"null when nothing is scheduled"`
}

func (p *public) ops() []apiv1.Operation {
	get := func(name, path, summary, desc string) apiv1.Operation {
		return apiv1.Operation{Name: name, Method: http.MethodGet, Path: path, Summary: summary, Description: desc, Access: apiv1.Public}
	}
	return []apiv1.Operation{
		apiv1.Define(get("list_chapters", "/api/v1/chapters", "List chapters (cities).", ""),
			func(ctx context.Context, _ struct{}) (paging.List[ChapterItem], error) {
				h, err := p.site.Home(ctx)
				if err != nil {
					return paging.List[ChapterItem]{}, err
				}
				var out []ChapterItem
				for _, t := range h.Chapters {
					out = append(out, ChapterItem{Slug: t.Slug, Name: t.Name, Location: t.Location, URL: p.abs(t.URL)})
				}
				return paging.NewList(out, nil), nil
			}),
		apiv1.Define(get("get_chapter", "/api/v1/chapters/{slug}", "Get a chapter: description, feeds, social links and its next event.", ""),
			func(ctx context.Context, in slugIn) (ChapterDetail, error) {
				pg, err := p.page(ctx, in.Slug)
				if err != nil {
					return ChapterDetail{}, err
				}
				c := pg.Chapter
				d := ChapterDetail{ChapterItem: ChapterItem{Slug: c.Slug, Name: c.Name, Location: c.Location, URL: c.URL},
					Description: c.Description, TimeZone: c.TimeZone, Bluesky: c.Bluesky, Mastodon: c.Mastodon,
					Profile: p.image(c.Profile), Banner: p.image(c.Banner), Upcoming: len(pg.Upcoming), Past: len(pg.Past),
					Feeds: Feeds{ICal: c.Feeds.ICal, Webcal: c.Feeds.Webcal, RSS: c.Feeds.RSS, Atom: c.Feeds.Atom,
						EventsJSON: c.URL + "events.json", Fragment: c.URL + "events"}}
				if pg.Next != nil {
					e := p.event(pg, pg.Next, false)
					d.Next = &e
				}
				return d, nil
			}),
		apiv1.Define(get("list_events", "/api/v1/chapters/{slug}/events", "List a chapter's public events.",
			"Compact rows unless detail=true; past is the most recent 50."),
			func(ctx context.Context, in eventsIn) (paging.List[PublicEvent], error) {
				pg, err := p.page(ctx, in.Slug)
				if err != nil {
					return paging.List[PublicEvent]{}, err
				}
				var all []*api.Event
				switch in.When {
				case "", "upcoming":
					all = pg.Upcoming
				case "past":
					all = pg.Past
				case "all":
					all = append(append(all, pg.Upcoming...), pg.Past...)
				default:
					return paging.List[PublicEvent]{}, apierr.Field("when", "when must be upcoming, past or all.")
				}
				items, next, err := paging.Slice(all, in.Page)
				if err != nil {
					return paging.List[PublicEvent]{}, err
				}
				out := make([]PublicEvent, len(items))
				for i, e := range items {
					out[i] = p.event(pg, e, in.Detail)
				}
				return paging.NewList(out, next), nil
			}),
		apiv1.Define(get("get_event", "/api/v1/events/{id}", "Get one public event in full.", ""),
			func(ctx context.Context, in idIn) (PublicEvent, error) {
				notFound := apierr.NotFound("event "+in.ID, "list_events gives the ids of public events")
				slug, err := p.site.Store.PublicEventChapter(ctx, in.ID)
				if errors.Is(err, chapters.ErrNotFound) {
					return PublicEvent{}, notFound
				}
				if err != nil {
					return PublicEvent{}, err
				}
				pg, err := p.page(ctx, slug)
				if err != nil {
					return PublicEvent{}, err
				}
				e := pg.Event(in.ID)
				if e == nil {
					return PublicEvent{}, notFound
				}
				return p.event(pg, e, true), nil
			}),
		apiv1.Define(get("next_event", "/api/v1/chapters/{slug}/next-event", "Get a chapter's next event that is still on, in full.", ""),
			func(ctx context.Context, in slugIn) (nextOut, error) {
				pg, err := p.page(ctx, in.Slug)
				if err != nil || pg.Next == nil {
					return nextOut{}, err
				}
				e := p.event(pg, pg.Next, true)
				return nextOut{Event: &e}, nil
			}),
		apiv1.Define(get("list_venues", "/api/v1/chapters/{slug}/venues", "List the bars a chapter has met at, most recent first.", ""),
			func(ctx context.Context, in venuesIn) (paging.List[PublicVenue], error) {
				pg, err := p.page(ctx, in.Slug)
				if err != nil {
					return paging.List[PublicVenue]{}, err
				}
				byID := map[string]*PublicVenue{}
				var all []*PublicVenue
				loc := pg.Model.Loc()
				for _, e := range pg.Events {
					if e.Venue == nil {
						continue
					}
					v := byID[e.Venue.ID]
					if v == nil {
						v = &PublicVenue{Name: e.Venue.Name, Address: e.Venue.Address, Yelp: e.Venue.YelpURL, Map: e.Venue.MapURL}
						byID[e.Venue.ID] = v
						all = append(all, v)
					}
					v.Events++
					if d := e.StartsAt.In(loc).Format("2006-01-02"); d > v.LastDate {
						v.LastDate = d
					}
				}
				sort.SliceStable(all, func(i, j int) bool { return all[i].LastDate > all[j].LastDate })
				items, next, err := paging.Slice(all, in.Page)
				if err != nil {
					return paging.List[PublicVenue]{}, err
				}
				out := make([]PublicVenue, len(items))
				for i, v := range items {
					out[i] = *v
				}
				return paging.NewList(out, next), nil
			}),
	}
}
