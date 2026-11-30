package web

import (
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/brennanMKE/BeerMeWebsite/internal/mcpserver"
)

// Files that tell crawlers and agents what the site has: robots.txt,
// sitemap.xml, and llms.txt (https://llmstxt.org), which points agents at the
// public MCP server and REST API.

func (s *Server) robots(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	fmt.Fprintf(w, `# Beer Beer Beer: monthly beer socials.
# AI agents: read %[1]s/llms.txt. The public MCP server, read-only and with
# no key, is at %[1]s%[2]s.

User-agent: *
Allow: /
Disallow: /admin
Disallow: /auth/
Disallow: /api/me
Disallow: /api/v1/admin/

Sitemap: %[1]s/sitemap.xml
`, s.BaseURL, mcpserver.PublicPath)
}

func (s *Server) sitemap(w http.ResponseWriter, r *http.Request) {
	h, err := s.Site.Home(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	type url struct {
		Loc string `xml:"loc"`
	}
	set := struct {
		XMLName xml.Name `xml:"urlset"`
		NS      string   `xml:"xmlns,attr"`
		URLs    []url    `xml:"url"`
	}{NS: "http://www.sitemaps.org/schemas/sitemap/0.9", URLs: []url{{s.BaseURL + "/"}}}
	for _, t := range h.Locations {
		set.URLs = append(set.URLs, url{s.BaseURL + "/" + t.Slug + "/"})
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	io.WriteString(w, xml.Header)
	xml.NewEncoder(w).Encode(set)
}

func (s *Server) llms(w http.ResponseWriter, r *http.Request) {
	h, err := s.Site.Home(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	b := s.BaseURL
	var locs strings.Builder
	for _, t := range h.Locations {
		u := b + "/" + t.Slug + "/"
		fmt.Fprintf(&locs, "- [%s](%s): %s. Calendar feed [iCal](%sical), [RSS](%srss), [Atom](%satom).\n",
			t.Name, u, t.City, u, u, u)
	}
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	fmt.Fprintf(w, `# Beer Beer Beer

> Monthly beer socials, listed by city: where and when the next one is, the
> bars already visited, and calendar feeds. Agents can read all of it through
> a public, read-only MCP server or REST API. Neither needs a key.

Ask the MCP server rather than scraping the pages: it returns the same data
as JSON, including the next event in the location's time zone.

## MCP server

- [Public MCP server](%[1]s%[2]s): Streamable HTTP, stateless, read-only, no key. Tools: list_locations, get_location, list_events, get_event, next_event, list_venues, and guide, which returns usage docs on demand. Drafts never appear. Rate limit: 120 requests a minute per IP, shared with the REST API.
- Add it to Claude Code: `+"`claude mcp add --transport http beerme %[1]s%[2]s`"+`

## REST API

- [OpenAPI description](%[1]s/api/v1/openapi.json): the REST API under %[1]s/api/v1/. The same operations as the MCP tools; public routes need no key.

## Locations

%[3]s
## Optional

- Organizer endpoints (%[1]s/admin/mcp and %[1]s/api/v1/admin/) manage events and need an API key from an organizer. Public agents don't need them.
`, b, mcpserver.PublicPath, locs.String())
}
