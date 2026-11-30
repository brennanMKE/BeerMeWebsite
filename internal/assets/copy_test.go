package assets_test

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/Kolonnade/Poikile/bucket"
	"github.com/Kolonnade/Poikile/store/memory"

	"github.com/brennanMKE/BeerMeWebsite/internal/assets"
	"github.com/brennanMKE/BeerMeWebsite/internal/legacy"
	"github.com/brennanMKE/BeerMeWebsite/internal/locations"
	"github.com/brennanMKE/BeerMeWebsite/internal/testdb"
)

func TestCopy(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	src, dst := memory.New(), memory.New()
	as := &assets.Service{Provider: src, Template: bucket.Baseline("https://x"), Prefix: "beerme-test-",
		Images: assets.ImageConfig(), Cache: assets.NewCache(), Locations: &locations.Store{Pool: pool}, Pool: pool}
	if err := legacy.Import(ctx, pool, as, "../web/testdata/old", slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	res, err := assets.Copy(ctx, pool, src, dst, as)
	if err != nil {
		t.Fatal(err)
	}
	// testdata has one image: an original and three served sizes.
	if res.Buckets != 1 || res.Assets != 1 || res.Objects != 4 {
		t.Fatalf("copied %+v", res)
	}
	var id, bkt string
	if err := pool.QueryRow(ctx, `SELECT a.id, c.bucket FROM assets a JOIN locations c ON c.id = a.location_id`).Scan(&id, &bkt); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{id + "/original", id + "/thumb", id + "/card", id + "/banner"} {
		a, ai, err := src.Get(ctx, bkt, key)
		if err != nil {
			t.Fatal(err)
		}
		b, bi, err := dst.Get(ctx, bkt, key)
		if err != nil {
			t.Fatalf("%s missing from the destination: %v", key, err)
		}
		ab, _ := io.ReadAll(a)
		bb, _ := io.ReadAll(b)
		a.Close()
		b.Close()
		if !bytes.Equal(ab, bb) || ai.ContentType != bi.ContentType {
			t.Errorf("%s differs after the copy", key)
		}
	}
	if _, err := assets.Copy(ctx, pool, src, dst, as); err != nil {
		t.Errorf("a second copy must succeed: %v", err)
	}
}
