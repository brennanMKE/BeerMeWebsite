// Package web serves the public site: the SPA shell with server-rendered
// meta tags, every legacy feed and URL (PRD §4), images, and the location
// subdomains' atproto DID.
package web

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/brennanMKE/BeerMeWebsite/internal/api"
	"github.com/brennanMKE/BeerMeWebsite/internal/apiv1"
	"github.com/brennanMKE/BeerMeWebsite/internal/assets"
	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
	"github.com/brennanMKE/BeerMeWebsite/internal/feeds"
	"github.com/brennanMKE/BeerMeWebsite/internal/locations"
	"github.com/brennanMKE/BeerMeWebsite/internal/mcpserver"
)

// Server is the public site.
type Server struct {
	Site    *api.Site
	Assets  *assets.Service
	Dist    fs.FS // the built SPA (web/dist)
	BaseURL string
	Log     *slog.Logger
	Auth    *auth.Auth // organizer sign-in; nil disables /admin and /auth
	Issuer  string     // the sign-in provider's origin, allowed as a form target

	// API serves /api/v1/ (apiv1.NewRouter); PublicMCP /mcp and AdminMCP
	// /admin/mcp (internal/mcpserver). nil leaves a route out.
	API, PublicMCP, AdminMCP http.Handler
}

// Mux is where routes are registered: an *http.ServeMux, or a test's
// recorder of patterns.
type Mux interface {
	Handle(pattern string, handler http.Handler)
	HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request))
}

// Handler builds the routes, wrapped in the host router and headers.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	s.routes(mux)
	return s.hosts(s.headers(mux))
}

// routes registers every route. Each literal first path segment must be in
// locations.Reserved, so no location's slug can shadow it
// (TestReservedRoutes).
func (s *Server) routes(mux Mux) {
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := s.Site.Store.Pool.Ping(r.Context()); err != nil {
			http.Error(w, "db unavailable", http.StatusServiceUnavailable)
			return
		}
		io.WriteString(w, "ok\n")
	})
	s.Site.Routes(mux, s.Log)
	if s.Auth != nil {
		s.Auth.Routes(mux)
		mux.Handle("GET /admin", s.Auth.Require(http.HandlerFunc(s.admin)))
		mux.Handle("GET /admin/{$}", s.Auth.Require(http.HandlerFunc(s.admin)))
		// The editor's own pages: /admin/events, /admin/events/new, /admin/events/{id}.
		mux.Handle("GET /admin/{page}", s.Auth.Require(http.HandlerFunc(s.admin)))
		mux.Handle("GET /admin/events/{id}", s.Auth.Require(http.HandlerFunc(s.admin)))
		mux.HandleFunc("GET /join/{code}", s.joinLink)
		mux.Handle("GET /join", s.Auth.Optional(http.HandlerFunc(s.joinPage)))
		mux.Handle("POST /join", s.Auth.Optional(http.HandlerFunc(s.joinPost)))
	}
	if s.API != nil {
		apiv1.Mount(mux, s.API)
	}
	if s.PublicMCP != nil {
		mcpserver.Mount(mux, mcpserver.PublicPath, s.PublicMCP)
	}
	if s.AdminMCP != nil {
		mcpserver.Mount(mux, mcpserver.AdminPath, s.AdminMCP)
	}
	mux.Handle("GET /media/{id}", s.media())
	mux.HandleFunc("GET /assets/{file}", s.static)
	mux.HandleFunc("GET /images/{file}", s.static)

	mux.HandleFunc("GET /robots.txt", s.robots)
	mux.HandleFunc("GET /sitemap.xml", s.sitemap)
	mux.HandleFunc("GET /llms.txt", s.llms)

	mux.HandleFunc("GET /{$}", s.home)
	mux.HandleFunc("GET /{slug}", s.slugOrFile)
	mux.HandleFunc("GET /{slug}/{$}", s.location)
	mux.HandleFunc("GET /{slug}/{file}", s.locationFile)
	mux.HandleFunc("GET /{slug}/events/{file}", s.eventICS)
	mux.HandleFunc("/", s.notFound)
}

// hosts answers location subdomains (sf.beerbeerbeer.me): the atproto DID
// that verifies the Bluesky handle, and a redirect to the location for
// anything else.
func (s *Server) hosts(next http.Handler) http.Handler {
	main := hostOf(s.BaseURL)
	apex := strings.TrimPrefix(main, "www.")
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := strings.ToLower(r.Host)
		sub, ok := strings.CutSuffix(host, "."+apex)
		if host == main || !ok || sub == "" || strings.Contains(sub, ".") || sub == "www" {
			next.ServeHTTP(w, r)
			return
		}
		c, err := s.Site.Store.LocationBySlug(r.Context(), sub)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if r.URL.Path == "/.well-known/atproto-did" {
			if c.BlueskyDID == "" {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			io.WriteString(w, c.BlueskyDID)
			return
		}
		http.Redirect(w, r, s.BaseURL+"/"+c.Slug+"/", http.StatusMovedPermanently)
	})
}

func hostOf(u string) string {
	u = strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://")
	h, _, _ := strings.Cut(u, "/")
	return strings.ToLower(h)
}

// csp allows only the site's own scripts, styles and images, plus the
// shell's inline scripts by hash (the theme script in web/index.html, which
// must run before the first paint). Forms may also post to the sign-in
// provider, because signing out can redirect there.
func (s *Server) csp() string {
	form := "'self'"
	if s.Issuer != "" {
		form += " " + s.Issuer
	}
	script := "'self'"
	for _, h := range inlineScriptHashes(s.shell()) {
		script += " " + h
	}
	return "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src " + script + "; " +
		"connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'none'; " +
		"frame-ancestors 'none'; form-action " + form
}

// inlineScript is a bare <script> element: the only inline scripts the
// shell has. The page data's <script type="application/json"> is not run,
// so the CSP does not apply to it.
var inlineScript = regexp.MustCompile(`(?s)<script>(.*?)</script>`)

// inlineScriptHashes returns a CSP source ('sha256-...') for each inline
// script in the shell, so a change to the script needs no change here.
func inlineScriptHashes(shell []byte) []string {
	var out []string
	for _, m := range inlineScript.FindAllSubmatch(shell, -1) {
		sum := sha256.Sum256(m[1])
		out = append(out, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
	}
	return out
}

func (s *Server) headers(next http.Handler) http.Handler {
	csp := s.csp()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) shell() []byte {
	b, err := fs.ReadFile(s.Dist, "index.html")
	if err != nil {
		return []byte(placeholder)
	}
	return b
}

const placeholder = `<!doctype html><html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1"><!--ssr-head--></head>
<body><p>The web app is not built. Run <code>make web</code>.</p><!--ssr-body--></body></html>`

func (s *Server) html(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if w.Header().Get("Cache-Control") == "" {
		w.Header().Set("Cache-Control", "no-cache")
	}
	w.WriteHeader(status)
	w.Write(body)
}

func (s *Server) home(w http.ResponseWriter, r *http.Request) {
	h, err := s.Site.Home(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.html(w, http.StatusOK, page(s.shell(), homeMeta(s.BaseURL, h), noscriptHome(h),
		map[string]any{"view": "home", "home": h}))
}

func (s *Server) location(w http.ResponseWriter, r *http.Request) {
	p, err := s.Site.Page(r.Context(), r.PathValue("slug"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	in := feeds.Input{BaseURL: s.BaseURL, Location: p.Model, Listing: p.Listing, Updated: p.Updated}
	s.html(w, http.StatusOK, page(s.shell(), locationMeta(s.BaseURL, p), noscriptLocation(p, in),
		map[string]any{"view": "location", "page": p}))
}

// slugOrFile redirects /sf to /sf/, or serves a top-level file such as
// /favicon.ico.
func (s *Server) slugOrFile(w http.ResponseWriter, r *http.Request) {
	slug := r.PathValue("slug")
	if _, err := s.Site.Store.LocationBySlug(r.Context(), slug); err == nil {
		http.Redirect(w, r, "/"+slug+"/", http.StatusMovedPermanently)
		return
	}
	s.static(w, r)
}

// static serves a file from the built app; hashed assets are immutable.
func (s *Server) static(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "index.html" || name == "" {
		s.notFound(w, r)
		return
	}
	f, err := s.Dist.Open(name)
	if err != nil {
		s.notFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		s.notFound(w, r)
		return
	}
	if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=86400")
	}
	http.ServeContent(w, r, name, time.Time{}, f.(io.ReadSeeker))
}

// locationFeeds are the per-location URLs, /{slug}/{name}.
var locationFeeds = map[string]feedKind{
	"ical": feedICal, "rss": feedRSS, "atom": feedAtom,
	"events": feedFragment, "events.json": feedJSON,
}

// admin serves the organizer area's page; the app decides what to show from
// who is signed in.
func (s *Server) admin(w http.ResponseWriter, r *http.Request) {
	m := meta{Title: "Organizers - Beer Beer Beer", SiteName: "Beer Beer Beer Me",
		Description: "Organizer sign-in for SF Beer.", URL: s.BaseURL + "/admin"}
	w.Header().Set("X-Robots-Tag", "noindex")
	w.Header().Set("Cache-Control", "no-store")
	s.html(w, http.StatusOK, page(s.shell(), m, "", map[string]any{"view": "admin", "me": s.Auth.Me(r)}))
}

// locationFile serves a location's feeds, or redirects an old image path.
func (s *Server) locationFile(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("slug") == "admin" && s.Auth != nil {
		// /admin/<anything>: the app's own routes, behind sign-in.
		s.Auth.Require(http.HandlerFunc(s.admin)).ServeHTTP(w, r)
		return
	}
	if kind, ok := locationFeeds[r.PathValue("file")]; ok {
		s.feed(kind)(w, r)
		return
	}
	s.legacyImage(w, r)
}

// legacyImage sends an old static-site image path to its Poikile URL.
func (s *Server) legacyImage(w http.ResponseWriter, r *http.Request) {
	a, err := s.Site.Store.AssetByLegacyPath(r.Context(), r.URL.Path)
	if err != nil {
		s.notFound(w, r)
		return
	}
	size := "banner"
	if strings.Contains(path.Base(r.URL.Path), "profile") {
		size = "card"
	}
	http.Redirect(w, r, assets.URL(&a.ID, size), http.StatusMovedPermanently)
}

func (s *Server) notFound(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	m := meta{Title: "Not found - Beer Beer Beer", SiteName: "Beer Beer Beer Me",
		Description: "There is no page here.", URL: s.BaseURL + r.URL.Path}
	s.html(w, http.StatusNotFound, page(s.shell(), m, "", map[string]any{"view": "notfound"}))
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, locations.ErrNotFound) {
		s.notFound(w, r)
		return
	}
	s.Log.Error("request failed", "path", r.URL.Path, "err", err)
	http.Error(w, "Something went wrong.", http.StatusInternalServerError)
}

type feedKind int

const (
	feedICal feedKind = iota
	feedRSS
	feedAtom
	feedFragment
	feedJSON
)

var feedTypes = map[feedKind]string{
	feedICal:     "text/calendar; charset=utf-8",
	feedRSS:      "application/rss+xml; charset=utf-8",
	feedAtom:     "application/atom+xml; charset=utf-8",
	feedFragment: "text/html; charset=utf-8",
	feedJSON:     "application/json; charset=utf-8",
}

func (s *Server) feed(kind feedKind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := s.Site.Page(r.Context(), r.PathValue("slug"))
		if err != nil {
			s.fail(w, r, err)
			return
		}
		in := feeds.Input{BaseURL: s.BaseURL, Location: p.Model, Listing: p.Listing, Updated: p.Updated}
		var b bytes.Buffer
		switch kind {
		case feedICal:
			err = feeds.ICal(&b, in)
		case feedRSS:
			err = feeds.RSS(&b, in)
		case feedAtom:
			err = feeds.Atom(&b, in)
		case feedFragment:
			err = feeds.Fragment(&b, in)
		case feedJSON:
			err = feeds.EventsJSON(&b, in, p.Events, func(id *string, size string) string {
				if u := assets.URL(id, size); u != "" {
					return s.BaseURL + u
				}
				return ""
			})
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
		s.cacheable(w, r, feedTypes[kind], b.Bytes())
	}
}

// eventICS serves one event as a calendar file: /{slug}/events/{id}.ics.
func (s *Server) eventICS(w http.ResponseWriter, r *http.Request) {
	id, ok := strings.CutSuffix(r.PathValue("file"), ".ics")
	if !ok {
		s.notFound(w, r)
		return
	}
	p, err := s.Site.Page(r.Context(), r.PathValue("slug"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for _, e := range p.Events {
		if e.ID == id {
			in := feeds.Input{BaseURL: s.BaseURL, Location: p.Model, Listing: p.Listing, Updated: p.Updated}
			var b bytes.Buffer
			if err := feeds.ICalEvent(&b, in, e); err != nil {
				s.fail(w, r, err)
				return
			}
			w.Header().Set("Content-Disposition", `inline; filename="`+p.Model.Slug+"-"+slugify(e.Title)+`.ics"`)
			s.cacheable(w, r, feedTypes[feedICal], b.Bytes())
			return
		}
	}
	s.notFound(w, r)
}

func slugify(t string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(t) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}

// cacheable writes a feed body with a content ETag, answering 304 when
// the client already has it.
func (s *Server) cacheable(w http.ResponseWriter, r *http.Request, ctype string, body []byte) {
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:12]) + `"`
	h := w.Header()
	h.Set("Content-Type", ctype)
	h.Set("Cache-Control", "public, max-age=300")
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Write(body)
}

// media serves images: to a signed-in organizer every image, so the editor
// shows drafts' pictures; to everyone else only the public ones.
func (s *Server) media() http.Handler {
	public := withoutCookies(s.Assets.Handler())
	if s.Auth == nil {
		return public
	}
	organizer := s.Assets.OrganizerHandler()
	return s.Auth.Optional(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.Auth.Me(r).Organizer != nil {
			organizer.ServeHTTP(w, r)
			return
		}
		public.ServeHTTP(w, r)
	}))
}

// withoutCookies drops any cookie set so far, for a response that shared
// caches may store: Optional can renew the visitor's session cookie.
func withoutCookies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Del("Set-Cookie")
		next.ServeHTTP(w, r)
	})
}
