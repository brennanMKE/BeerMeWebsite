package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Kolonnade/Poikile/store/memory"

	"github.com/brennanMKE/BeerMeWebsite/internal/api"
	"github.com/brennanMKE/BeerMeWebsite/internal/assets"
	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
	"github.com/brennanMKE/BeerMeWebsite/internal/config"
	"github.com/brennanMKE/BeerMeWebsite/internal/locations"
	"github.com/brennanMKE/BeerMeWebsite/internal/testdb"
)

// TestJoinLink: the code moves from the URL into a host-only cookie, and
// the join page never takes a cross-site post. (Redeeming is tested with
// the operations, where sessions are faked.)
func TestJoinLink(t *testing.T) {
	pool := testdb.New(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	shell := fstest.MapFS{"index.html": {Data: []byte(`<html><head><!--ssr-head--></head><body><!--ssr-body--></body></html>`)}}
	s := &Server{Site: &api.Site{BaseURL: base, Now: time.Now}, Dist: shell,
		Assets: &assets.Service{Provider: memory.New(), Cache: assets.NewCache(), Locations: &locations.Store{Pool: pool}}, BaseURL: base, Log: log,
		Auth: auth.New(&config.Config{BaseURL: base, CookieKey: strings.Repeat("k", 64)}, pool, log)}
	h := s.Handler()
	do := func(method, path string, hdr map[string]string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		r.Host = "www.beerbeerbeer.me"
		for k, v := range hdr {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	w := do("GET", "/join/abc123", nil)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/join" || w.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("GET /join/abc123 = %d %v", w.Code, w.Header())
	}
	c := w.Result().Cookies()
	if len(c) != 1 || c[0].Name != "__Host-beerme-join" || c[0].Value != "abc123" || !c[0].HttpOnly || !c[0].Secure ||
		c[0].Path != "/" || c[0].SameSite != http.SameSiteLaxMode || c[0].MaxAge <= 0 || c[0].MaxAge > 3600 {
		t.Errorf("cookie %+v", c)
	}

	// Sign-in isn't bound in this test, so the page says so.
	w = do("GET", "/join", map[string]string{"Cookie": "__Host-beerme-join=abc123"})
	if b := w.Body.String(); w.Code != 200 || !strings.Contains(b, `"view":"join"`) || !strings.Contains(b, `"state":"unavailable"`) ||
		w.Header().Get("X-Robots-Tag") != "noindex" {
		t.Errorf("GET /join = %d %s", w.Code, b)
	}
	if w := do("POST", "/join", map[string]string{"Origin": "https://evil.example"}); w.Code != http.StatusForbidden {
		t.Errorf("cross-site POST /join = %d", w.Code)
	}
	if w := do("POST", "/join", map[string]string{"Origin": base}); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/join" {
		t.Errorf("POST /join signed out = %d %s", w.Code, w.Header().Get("Location"))
	}
}
