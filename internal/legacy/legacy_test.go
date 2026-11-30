package legacy_test

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/Kolonnade/Poikile/bucket"
	"github.com/Kolonnade/Poikile/store/memory"

	"github.com/brennanMKE/BeerMeWebsite/internal/assets"
	"github.com/brennanMKE/BeerMeWebsite/internal/legacy"
	"github.com/brennanMKE/BeerMeWebsite/internal/locations"
	"github.com/brennanMKE/BeerMeWebsite/internal/testdb"
)

func TestAttachImage(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	as := &assets.Service{Provider: memory.New(), Template: bucket.Baseline("https://x"), Prefix: "beerme-test-",
		Images: assets.ImageConfig(), Cache: assets.NewCache(), Locations: &locations.Store{Pool: pool}, Pool: pool}
	if err := legacy.Import(ctx, pool, as, "../web/testdata/old", slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	count := func(q string, args ...any) (n int) {
		t.Helper()
		if err := pool.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := count(`SELECT count(*) FROM assets`)
	src, err := os.ReadFile("../web/testdata/old/sf/standarddeviant2-beer.jpg")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "banner-mars.jpg") // a file the old import never saw
	if err := os.WriteFile(file, src, 0o644); err != nil {
		t.Fatal(err)
	}

	// Mars Bar (2026-06-23) had no images in the old site.
	if err := legacy.AttachImage(ctx, pool, as, "sf", "2026-06-23", "banner", file, ""); err != nil {
		t.Fatal(err)
	}
	var alt string
	var seq int
	if err := pool.QueryRow(ctx, `SELECT a.alt_text, e.sequence FROM events e JOIN assets a ON a.id = e.banner_asset
		WHERE e.title = 'Mars Bar'`).Scan(&alt, &seq); err != nil {
		t.Fatalf("banner not attached: %v", err)
	}
	if alt != "Banner for SF Beer at Mars Bar" || seq != 1 {
		t.Errorf("alt %q, sequence %d", alt, seq)
	}
	if n := count(`SELECT count(*) FROM assets WHERE legacy_path = '/sf/banner-mars.jpg'`); n != 1 || count(`SELECT count(*) FROM assets`) != before+1 {
		t.Errorf("want one new asset at /sf/banner-mars.jpg")
	}
	// A file whose old-site path was already imported reuses that asset.
	if err := legacy.AttachImage(ctx, pool, as, "sf", "2026-06-23", "photo", "../web/testdata/old/sf/standarddeviant2-beer.jpg", ""); err != nil {
		t.Fatal(err)
	}
	if n := count(`SELECT count(*) FROM assets`); n != before+1 {
		t.Errorf("assets = %d, want %d: an imported legacy path is reused", n, before+1)
	}
	// Running it again changes nothing.
	if err := legacy.AttachImage(ctx, pool, as, "sf", "2026-06-23", "banner", file, ""); err != nil {
		t.Fatal(err)
	}
	if n := count(`SELECT sequence FROM events WHERE title = 'Mars Bar'`); n != 2 {
		t.Errorf("sequence %d after a repeat, want 2 (banner, then photo)", n)
	}
	if n := count(`SELECT count(*) FROM audit_log WHERE action = 'event.image_attached'`); n != 2 {
		t.Errorf("audit rows %d, want 2", n)
	}
	for _, bad := range [][2]string{{"2026-06-24", "banner"}, {"2026-06-23", "poster"}} {
		if err := legacy.AttachImage(ctx, pool, as, "sf", bad[0], bad[1], file, ""); err == nil {
			t.Errorf("%v: want an error", bad)
		}
	}
}
