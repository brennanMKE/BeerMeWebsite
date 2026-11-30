package feeds

import (
	"encoding/json"
	"html"
	"io"
	"strings"

	"github.com/brennanMKE/BeerMeWebsite/internal/locations"
)

// Fragment writes the legacy HTML fragment served at /{slug}/events, which
// the old page included by SSI and other sites may embed. Its markup is
// unchanged from the CGI version; it is also the page's <noscript> body.
func Fragment(w io.Writer, in Input) error {
	var b strings.Builder
	list := func(heading string, events []*locations.Event) {
		b.WriteString("<h2>" + heading + "</h2>\n<ul class=\"events\">\n")
		for _, e := range events {
			b.WriteString("<li>")
			title := html.EscapeString(e.Title)
			if e.Cancelled() {
				title = "<s>" + title + "</s>"
			}
			if link := firstNonEmpty(YelpURL(e), MapURL(e)); link != "" {
				b.WriteString("<a href='" + html.EscapeString(link) + "' target='_blank'>" + title + "</a>")
			} else {
				b.WriteString(title)
			}
			b.WriteString(", " + ShortWhen(e.StartsAt, in.Location.Loc()))
			if e.Cancelled() {
				b.WriteString(" (cancelled)")
			}
			b.WriteString("</li>\n")
		}
		b.WriteString("</ul>\n")
	}
	list("Upcoming Events", in.Listing.Upcoming)
	list("Past Events", in.Listing.Past)
	_, err := io.WriteString(w, b.String())
	return err
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

// LegacyEvent is one event in events.json: the fields of the old
// hand-edited file, then the new ones.
type LegacyEvent struct {
	Title     string `json:"title"`
	Date      string `json:"date"`
	StartTime string `json:"startTime"`
	EndTime   string `json:"endTime"`
	Timezone  string `json:"timezone"`
	Location  string `json:"location"`
	Address   string `json:"address"`
	URL       string `json:"url"`
	Yelp      string `json:"yelp"`

	ID       string `json:"id"`
	Status   string `json:"status"`
	StartsAt string `json:"startsAt"`
	EndsAt   string `json:"endsAt"`
	Map      string `json:"map,omitempty"`
	ICS      string `json:"ics"`
	Luma     string `json:"luma,omitempty"`
	Banner   string `json:"banner,omitempty"`
	Photo    string `json:"photo,omitempty"`
}

// LegacyFile is the shape of the old sf/events.json.
type LegacyFile struct {
	DomainName  string        `json:"domainName"`
	Location    string        `json:"location"`
	EventName   string        `json:"eventName"`
	Description string        `json:"description"`
	Events      []LegacyEvent `json:"events"`
}

// EventsJSON writes events.json: every public event, oldest first as in the
// old file. imageURL maps an asset id and size to its absolute URL.
func EventsJSON(w io.Writer, in Input, events []*locations.Event, imageURL func(id *string, size string) string) error {
	loc := in.Location.Loc()
	f := LegacyFile{DomainName: UIDDomain, Location: in.Location.City, EventName: in.Location.Name,
		Description: in.Location.Description, Events: []LegacyEvent{}}
	for _, e := range events {
		s, en := e.StartsAt.In(loc), e.EndsAt.In(loc)
		f.Events = append(f.Events, LegacyEvent{
			Title: e.Title, Date: s.Format("2006-01-02"), StartTime: s.Format("15:04"), EndTime: en.Format("15:04"),
			Timezone: in.Location.TimeZone, Location: VenueName(e), Address: Address(e),
			URL: in.EventURL(e), Yelp: YelpURL(e),
			ID: e.ID, Status: e.Status, StartsAt: s.Format("2006-01-02T15:04:05Z07:00"),
			EndsAt: en.Format("2006-01-02T15:04:05Z07:00"), Map: MapURL(e), ICS: in.ICSURL(e), Luma: e.LumaURL,
			Banner: imageURL(e.Banner(), "banner"), Photo: imageURL(e.Photo(), "card"),
		})
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(f)
}
