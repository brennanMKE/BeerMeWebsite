package assets_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Kolonnade/Poikile/bucket"
	"github.com/Kolonnade/Poikile/store/memory"

	"github.com/brennanMKE/BeerMeWebsite/internal/assets"
	"github.com/brennanMKE/BeerMeWebsite/internal/legacy"
	"github.com/brennanMKE/BeerMeWebsite/internal/locations"
	"github.com/brennanMKE/BeerMeWebsite/internal/testdb"
)

// TestOrganizerHandler: a new upload on no published event is hidden from
// the public but shown, privately cached, to organizers.
func TestOrganizerHandler(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	as := &assets.Service{Provider: memory.New(), Template: bucket.Baseline("https://x"), Prefix: "beerme-test-",
		Images: assets.ImageConfig(), Cache: assets.NewCache(), Locations: &locations.Store{Pool: pool}, Pool: pool}
	if err := legacy.Import(ctx, pool, as, "../web/testdata/old", slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	var loc, bkt string
	if err := pool.QueryRow(ctx, `SELECT id, bucket FROM locations WHERE slug = 'sf'`).Scan(&loc, &bkt); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for i := range img.Pix {
		img.Pix[i] = 200
	}
	img.Set(1, 1, color.Black)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	id, err := as.Put(ctx, assets.Upload{LocationID: loc, Bucket: bkt, Filename: "draft.jpg", AltText: "Taps", Data: buf.Bytes()})
	if err != nil {
		t.Fatal(err)
	}
	get := func(h http.Handler) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/media/"+id+"?size=thumb", nil)
		r.SetPathValue("id", id)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := get(as.Handler()); w.Code != 404 {
		t.Errorf("public: %d, want 404", w.Code)
	}
	w := get(as.OrganizerHandler())
	if w.Code != 200 {
		t.Fatalf("organizer: %d, want 200", w.Code)
	}
	if cc := w.Header().Get("Cache-Control"); !strings.HasPrefix(cc, "private") {
		t.Errorf("organizer Cache-Control %q, want private", cc)
	}
}
