package web

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Kolonnade/Poikile/bucket"
	"github.com/Kolonnade/Poikile/store/memory"

	"github.com/brennanMKE/BeerMeWebsite/internal/api"
	"github.com/brennanMKE/BeerMeWebsite/internal/assets"
	"github.com/brennanMKE/BeerMeWebsite/internal/chapters"
	"github.com/brennanMKE/BeerMeWebsite/internal/legacy"
	"github.com/brennanMKE/BeerMeWebsite/internal/testdb"
)

const base = "https://www.beerbeerbeer.me"

// site imports testdata/old (the real events.json and one image) into a
// fresh database and returns the public handler.
func site(t *testing.T) http.Handler {
	t.Helper()
	pool := testdb.New(t)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := &chapters.Store{Pool: pool}
	as := &assets.Service{Provider: memory.New(), Template: bucket.Baseline(base), Prefix: "beerme-test-",
		Images: assets.ImageConfig(), Cache: assets.NewCache(), Chapters: store, Pool: pool}
	if err := legacy.Import(context.Background(), pool, as, "testdata/old", log); err != nil {
		t.Fatal(err)
	}
	if err := legacy.Import(context.Background(), pool, as, "testdata/old", log); err != legacy.ErrAlreadyImported {
		t.Fatalf("second import: %v", err)
	}
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	shell := fstest.MapFS{"index.html": {Data: []byte(`<html><head><!--ssr-head--></head><body><div id="app"></div><!--ssr-body--></body></html>`)},
		"favicon.ico": {Data: []byte("icon")}}
	s := &Server{Site: &api.Site{Store: store, BaseURL: base, Now: func() time.Time { return now }},
		Assets: as, Dist: shell, BaseURL: base, Log: log}
	return s.Handler()
}

func fetch(t *testing.T, h http.Handler, host, path string) *http.Response {
	t.Helper()
	r := httptest.NewRequest("GET", path, nil)
	r.Host = host
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Result()
}

func body(t *testing.T, res *http.Response) string {
	b, _ := io.ReadAll(res.Body)
	return string(b)
}

func TestPublicURLs(t *testing.T) {
	h := site(t)
	www := "www.beerbeerbeer.me"
	for _, tc := range []struct {
		path, ctype string
		status      int
		contains    string
	}{
		{"/", "text/html", 200, `<title>Beer Beer Beer</title>`},
		{"/sf/", "text/html", 200, `<link rel="alternate" type="application/rss+xml" title="SF Beer RSS" href="https://www.beerbeerbeer.me/sf/rss">`},
		{"/sf/", "text/html", 200, `<meta property="og:title" content="SF Beer - San Francisco">`},
		{"/sf/", "text/html", 200, `<noscript>`},
		{"/sf/ical", "text/calendar; charset=utf-8", 200, "SUMMARY:SF Beer at Crafty Fox"},
		{"/sf/rss", "application/rss+xml; charset=utf-8", 200, "<guid isPermaLink=\"false\">"},
		{"/sf/atom", "application/atom+xml; charset=utf-8", 200, "tag:beerbeerbeer.me,2025:sf/event/"},
		{"/sf/events", "text/html; charset=utf-8", 200, "Standard Deviant</a>, Wednesday, 7/16, 7PM</li>"},
		{"/sf/events.json", "application/json; charset=utf-8", 200, `"domainName": "beerbeerbeer.me"`},
		{"/api/chapters/sf", "application/json; charset=utf-8", 200, `"name":"SF Beer"`},
		{"/favicon.ico", "", 200, "icon"},
		{"/nope", "text/html", 404, ""},
		{"/sf/nope.jpg", "text/html", 404, ""},
		{"/xx/", "text/html", 404, ""},
		{"/xx/rss", "text/html", 404, ""},
	} {
		res := fetch(t, h, www, tc.path)
		b := body(t, res)
		if res.StatusCode != tc.status {
			t.Errorf("%s: status %d, want %d", tc.path, res.StatusCode, tc.status)
		}
		if tc.ctype != "" && !strings.HasPrefix(res.Header.Get("Content-Type"), tc.ctype) {
			t.Errorf("%s: content type %q", tc.path, res.Header.Get("Content-Type"))
		}
		if !strings.Contains(b, tc.contains) {
			t.Errorf("%s: body lacks %q", tc.path, tc.contains)
		}
	}
	if res := fetch(t, h, www, "/sf"); res.StatusCode != 301 || res.Header.Get("Location") != "/sf/" {
		t.Errorf("/sf: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
}

func TestLegacyImageRedirectsToServedVariant(t *testing.T) {
	h := site(t)
	res := fetch(t, h, "www.beerbeerbeer.me", "/sf/standarddeviant2-beer.jpg")
	loc := res.Header.Get("Location")
	if res.StatusCode != 301 || !strings.HasPrefix(loc, "/media/") {
		t.Fatalf("redirect: %d %q", res.StatusCode, loc)
	}
	img := fetch(t, h, "www.beerbeerbeer.me", loc)
	if img.StatusCode != 200 || img.Header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("media: %d %s", img.StatusCode, img.Header.Get("Content-Type"))
	}
	if !strings.Contains(img.Header.Get("Cache-Control"), "immutable") {
		t.Error("public images should be immutable")
	}
	// Originals are never served, and unknown sizes are refused.
	id := strings.TrimSuffix(strings.TrimPrefix(loc, "/media/"), "?size=banner")
	for _, size := range []string{"original", "huge", ""} {
		if r := fetch(t, h, "www.beerbeerbeer.me", "/media/"+id+"?size="+size); r.StatusCode != 404 {
			t.Errorf("size %q: %d", size, r.StatusCode)
		}
	}
}

func TestChapterSubdomain(t *testing.T) {
	h := site(t)
	res := fetch(t, h, "sf.beerbeerbeer.me", "/.well-known/atproto-did")
	if b := body(t, res); res.StatusCode != 200 || b != "did:plc:soiwup4dlevrwj57xpaach74" {
		t.Errorf("atproto-did: %d %q", res.StatusCode, b)
	}
	res = fetch(t, h, "sf.beerbeerbeer.me", "/")
	if res.StatusCode != 301 || res.Header.Get("Location") != base+"/sf/" {
		t.Errorf("sf host: %d %s", res.StatusCode, res.Header.Get("Location"))
	}
	if res := fetch(t, h, "zz.beerbeerbeer.me", "/.well-known/atproto-did"); res.StatusCode != 404 {
		t.Errorf("unknown chapter host: %d", res.StatusCode)
	}
}

func TestEventICS(t *testing.T) {
	h := site(t)
	res := fetch(t, h, "www.beerbeerbeer.me", "/api/chapters/sf")
	b := body(t, res)
	i := strings.Index(b, `"ics":"`)
	if i < 0 {
		t.Fatal("no ics link")
	}
	link := b[i+7:]
	link = link[:strings.IndexByte(link, '"')]
	res = fetch(t, h, "www.beerbeerbeer.me", link)
	ics := body(t, res)
	if res.StatusCode != 200 || strings.Count(ics, "BEGIN:VEVENT") != 1 {
		t.Errorf("%s: %d\n%s", link, res.StatusCode, ics)
	}
	if r := fetch(t, h, "www.beerbeerbeer.me", "/sf/events/00000000-0000-4000-8000-000000000000.ics"); r.StatusCode != 404 {
		t.Errorf("unknown event: %d", r.StatusCode)
	}
}
