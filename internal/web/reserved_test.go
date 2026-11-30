package web

import (
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Kolonnade/Poikile/store/memory"

	"github.com/brennanMKE/BeerMeWebsite/internal/api"
	"github.com/brennanMKE/BeerMeWebsite/internal/assets"
	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
	"github.com/brennanMKE/BeerMeWebsite/internal/config"
	"github.com/brennanMKE/BeerMeWebsite/internal/locations"
)

type patterns []string

func (p *patterns) Handle(pattern string, _ http.Handler) { *p = append(*p, pattern) }
func (p *patterns) HandleFunc(pattern string, _ func(http.ResponseWriter, *http.Request)) {
	*p = append(*p, pattern)
}

// TestReservedRoutes registers every route, with sign-in, the API and both
// MCP servers on, and checks that each literal first path segment is a
// reserved slug, so a new route cannot collide with a location unnoticed.
func TestReservedRoutes(t *testing.T) {
	stub := http.NotFoundHandler()
	s := &Server{Site: &api.Site{}, Assets: &assets.Service{Provider: memory.New(), Cache: assets.NewCache(), Locations: &locations.Store{}}, Dist: fstest.MapFS{},
		BaseURL: base, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Auth: auth.New(&config.Config{BaseURL: base}, nil, nil),
		API:  stub, PublicMCP: stub, AdminMCP: stub}
	var p patterns
	s.routes(&p)
	seen := map[string]bool{}
	for _, pat := range p {
		path := pat
		if _, after, ok := strings.Cut(pat, " "); ok {
			path = after
		}
		seg, _, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
		if seg == "" || strings.HasPrefix(seg, "{") {
			continue // "/", "/{$}" and the /{slug}/… routes themselves
		}
		seen[seg] = true
		if !slices.Contains(locations.Reserved, seg) {
			t.Errorf("route %q: add %q to locations.Reserved and migration CHECK", pat, seg)
		}
	}
	for _, want := range []string{"admin", "api", "auth", "mcp", "media", "assets", "images", "healthz"} {
		if !seen[want] {
			t.Errorf("no route under /%s/ was registered; the test is not seeing every route", want)
		}
	}
}
