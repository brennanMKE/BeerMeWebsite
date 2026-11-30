package web

import (
	"bytes"
	"encoding/json"
	"html"
	"strings"

	"github.com/brennanMKE/BeerMeWebsite/internal/api"
	"github.com/brennanMKE/BeerMeWebsite/internal/feeds"
)

// meta is what a link preview needs; previews never run JavaScript.
type meta struct {
	Title       string
	SiteName    string
	Description string
	URL         string
	Image       string // absolute
	ImageAlt    string
	Feeds       *api.Feeds
	FeedTitle   string
	Mastodon    string
}

func (m meta) render() string {
	var b strings.Builder
	esc := html.EscapeString
	tag := func(format string, args ...string) {
		for i := range args {
			args[i] = esc(args[i])
		}
		r := strings.NewReplacer("{0}", get(args, 0), "{1}", get(args, 1), "{2}", get(args, 2))
		b.WriteString("    " + r.Replace(format) + "\n")
	}
	tag(`<title>{0}</title>`, m.Title)
	tag(`<meta name="description" content="{0}">`, m.Description)
	tag(`<link rel="canonical" href="{0}">`, m.URL)
	// For agents: the guide to the public MCP server, and the API description.
	tag(`<link rel="alternate" type="text/markdown" title="For AI agents: the public MCP server and API" href="/llms.txt">`)
	tag(`<link rel="service-desc" type="application/json" href="/api/v1/openapi.json">`)
	tag(`<meta property="og:title" content="{0}">`, m.Title)
	tag(`<meta property="og:description" content="{0}">`, m.Description)
	tag(`<meta property="og:site_name" content="{0}">`, m.SiteName)
	tag(`<meta property="og:type" content="website">`)
	tag(`<meta property="og:url" content="{0}">`, m.URL)
	tag(`<meta name="author" content="Beer Beer Beer Me">`)
	tag(`<meta name="twitter:card" content="summary_large_image">`)
	tag(`<meta name="twitter:title" content="{0}">`, m.Title)
	tag(`<meta name="twitter:description" content="{0}">`, m.Description)
	if m.Image != "" {
		tag(`<meta property="og:image" content="{0}">`, m.Image)
		tag(`<meta property="og:image:alt" content="{0}">`, m.ImageAlt)
		tag(`<meta name="twitter:image" content="{0}">`, m.Image)
		tag(`<meta name="twitter:image:alt" content="{0}">`, m.ImageAlt)
	}
	if m.Feeds != nil {
		tag(`<link rel="alternate" type="text/calendar" title="{0} iCal" href="{1}">`, m.FeedTitle, m.Feeds.Webcal)
		tag(`<link rel="alternate" type="application/rss+xml" title="{0} RSS" href="{1}">`, m.FeedTitle, m.Feeds.RSS)
		tag(`<link rel="alternate" type="application/atom+xml" title="{0} Atom" href="{1}">`, m.FeedTitle, m.Feeds.Atom)
	}
	if m.Mastodon != "" {
		tag(`<link rel="me" href="{0}">`, m.Mastodon)
	}
	return b.String()
}

func get(a []string, i int) string {
	if i < len(a) {
		return a[i]
	}
	return ""
}

func locationMeta(baseURL string, p *api.LocationPage) meta {
	m := meta{
		Title:       p.Location.Name + " - " + p.Location.City,
		SiteName:    p.Location.Name,
		Description: p.Location.Description,
		URL:         p.Location.URL,
		Feeds:       &p.Location.Feeds,
		FeedTitle:   p.Location.Name,
		Mastodon:    p.Location.Mastodon,
	}
	if n := p.Next; n != nil && n.Venue != nil {
		// A shared link previews the next event.
		m.Description = "Next: " + n.Venue.Name + ", " + n.Date + ", " + n.TimeRange + ". " + p.Location.Description
	}
	if banner, _ := p.HeroImages(); banner != nil {
		m.Image, m.ImageAlt = baseURL+banner.Card, banner.Alt
	}
	return m
}

func homeMeta(baseURL string, h *api.Home) meta {
	m := meta{Title: "Beer Beer Beer", SiteName: "Beer Beer Beer Me",
		Description: "Join us for monthly beer socials!", URL: baseURL + "/"}
	if len(h.Locations) > 0 && h.Locations[0].Image != nil {
		m.Image, m.ImageAlt = baseURL+h.Locations[0].Image.Card, h.Locations[0].Image.Alt
	}
	return m
}

// page fills the SPA shell: head tags, a <noscript> body, and the view's
// data as inert JSON so the app renders without a fetch.
func page(shell []byte, m meta, noscript string, data any) []byte {
	js, _ := json.Marshal(data)
	// Inside <script type="application/json">, only "</" can end the element.
	js = bytes.ReplaceAll(js, []byte("</"), []byte(`<\/`))
	out := bytes.Replace(shell, []byte("<!--ssr-head-->"), []byte(strings.TrimLeft(m.render(), " ")), 1)
	body := `<script id="page-data" type="application/json">` + string(js) + `</script>`
	if noscript != "" {
		body = "<noscript>" + noscript + "</noscript>\n    " + body
	}
	return bytes.Replace(out, []byte("<!--ssr-body-->"), []byte(body), 1)
}

// noscriptLocation is the location page without JavaScript: the heading,
// the next event in full (the app's countdown needs a script, so the date
// stands in for it), and the same list as /{slug}/events.
func noscriptLocation(p *api.LocationPage, in feeds.Input) string {
	esc := html.EscapeString
	var b bytes.Buffer
	b.WriteString("<main class=\"noscript\"><h1>" + esc(p.Location.Name) + "</h1><p>" +
		esc(p.Location.Description) + "</p>")
	b.WriteString(noscriptNext(p))
	feeds.Fragment(&b, in)
	b.WriteString("</main>")
	return b.String()
}

// noscriptNext is the next event, or that none is announced, with the
// calendar subscription either way.
func noscriptNext(p *api.LocationPage) string {
	esc := html.EscapeString
	var b strings.Builder
	b.WriteString("<div class=\"next\"><h2>Next up</h2>")
	if n := p.Next; n != nil {
		name := n.Title
		if n.Venue != nil {
			name = n.Venue.Name
		}
		b.WriteString("<p><strong>" + esc(name) + "</strong></p><p>" + esc(n.Date) + ", " + esc(n.TimeRange) + "</p>")
		if n.Venue != nil && n.Venue.Address != "" {
			if n.Venue.Map != "" {
				b.WriteString(`<p><a href="` + esc(n.Venue.Map) + `">` + esc(n.Venue.Address) + "</a></p>")
			} else {
				b.WriteString("<p>" + esc(n.Venue.Address) + "</p>")
			}
		}
		if n.Notes != "" {
			b.WriteString("<p>" + esc(n.Notes) + "</p>")
		}
		b.WriteString("<p>")
		if n.Luma != "" {
			b.WriteString(`<a href="` + esc(n.Luma) + `">RSVP on Luma</a> · `)
		}
		b.WriteString(`<a href="` + esc(n.ICS) + `">Add to calendar</a></p>`)
	} else {
		b.WriteString("<p>To be announced. The next one will be announced soon.</p>")
	}
	b.WriteString(`<p><a href="` + esc(p.Location.Feeds.Webcal) + `">Subscribe to the calendar</a></p></div>`)
	return b.String()
}

func noscriptHome(h *api.Home) string {
	var b strings.Builder
	b.WriteString("<main class=\"noscript\"><h1>Beer Beer Beer</h1><ul>")
	for _, c := range h.Locations {
		b.WriteString(`<li><a href="` + html.EscapeString(c.URL) + `">` + html.EscapeString(c.City) + `</a></li>`)
	}
	b.WriteString("</ul></main>")
	return b.String()
}
