package locations_test

import (
	"context"
	"testing"

	"github.com/brennanMKE/BeerMeWebsite/internal/locations"
	"github.com/brennanMKE/BeerMeWebsite/internal/testdb"
)

var slugCases = map[string]bool{
	"sf": true, "oak": true, "sj": true, "east-bay": true, "a1": true, "abcdefghijklmnop": true,
	"": false, "s": false, "abcdefghijklmnopq": false, "1sf": false, "-sf": false, "SF": false,
	"s f": false, "sf.": false, "café": false, "sf_east": false,
}

func TestValidSlug(t *testing.T) {
	for slug, ok := range slugCases {
		if err := locations.ValidSlug(slug); (err == nil) != ok {
			t.Errorf("ValidSlug(%q) = %v, want ok=%v", slug, err, ok)
		}
	}
	for _, slug := range locations.Reserved {
		if err := locations.ValidSlug(slug); err == nil {
			t.Errorf("ValidSlug(%q) accepted a reserved slug", slug)
		}
	}
}

// TestSlugCheckConstraint keeps the database's CHECK (migration 0005) and
// ValidSlug in agreement, reserved list included.
func TestSlugCheckConstraint(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	slugs := []string{}
	for s := range slugCases {
		slugs = append(slugs, s)
	}
	slugs = append(slugs, locations.Reserved...)
	for _, slug := range slugs {
		_, err := pool.Exec(ctx, `INSERT INTO locations (slug, name, time_zone) VALUES ($1, 'x', 'UTC')`, slug)
		goOK := locations.ValidSlug(slug) == nil
		if (err == nil) != goOK {
			t.Errorf("slug %q: database err %v, ValidSlug ok=%v", slug, err, goOK)
		}
		pool.Exec(ctx, `DELETE FROM locations WHERE slug = $1`, slug)
	}
}
