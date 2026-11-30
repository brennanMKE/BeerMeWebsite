// Package legacy imports the old static site (brennanMKE/beerbeerbeer.me):
// sf/events.json as published events with their venues, and every image in
// sf/ into the location's Poikile bucket, attached to its event and kept
// reachable at its old path (PRD §7).
package legacy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/brennanMKE/BeerMeWebsite/internal/assets"
	"github.com/brennanMKE/BeerMeWebsite/internal/locations"
)

// The SF location as the old pages describe it.
const (
	sfSlug        = "sf"
	sfDescription = "A monthly social for Swift developers. Or anyone really. To drink beer. Location changes every month."
	sfBlueskyDID  = "did:plc:soiwup4dlevrwj57xpaach74"
	sfBlueskyName = "sf.beerbeerbeer.me"
)

// eventImages maps an event date to its banner and photo in sf/. The old
// events.json had no image fields; this is read from the file names and the
// files' dates on the live server (banner-fieldwork.jpg dates from the
// January 2026 Fieldwork night and was shown again for October's).
var eventImages = map[string][2]string{
	"2025-02-18": {"banner-little-skillet.png", ""},
	"2025-03-11": {"banner-mission-bowling-club.jpg", ""},
	"2025-04-15": {"banner-cityscape.jpg", ""},
	"2025-05-21": {"banner-sparksocialsf.png", "sparksocialsf-firepit.jpg"},
	"2025-07-16": {"banner-standarddeviant2.jpg", "standarddeviant2-beer.jpg"},
	"2025-08-20": {"banner-zeitgeist.jpg", ""},
	"2026-01-13": {"banner-fieldwork.jpg", ""},
	"2026-02-17": {"banner-barebottle.jpg", "barebottle.jpg"},
	"2026-05-19": {"banner-biergarten.jpg", "biergarten.jpg"},
	"2026-06-23": {"banner-mars.jpg", "mars.jpg"},
	"2026-10-06": {"banner-fieldwork.jpg", "fieldwork.jpg"},
	"2026-11-10": {"banner-crafty-fox.jpg", "crafty-fox-drink.jpg"},
}

// skipped images are not migrated.
var skipped = map[string]bool{"banner (too big).png": true}

type oldFile struct {
	Location    string     `json:"location"`
	EventName   string     `json:"eventName"`
	Description string     `json:"description"`
	Events      []oldEvent `json:"events"`
}

type oldEvent struct {
	Title     string `json:"title"`
	Date      string `json:"date"`
	StartTime string `json:"startTime"`
	EndTime   string `json:"endTime"`
	Timezone  string `json:"timezone"`
	Location  string `json:"location"`
	Address   string `json:"address"`
	Yelp      string `json:"yelp"`
}

// ErrAlreadyImported means the location exists; the import runs once.
var ErrAlreadyImported = errors.New("legacy: the sf location already exists")

// Import reads the old site at dir and loads it.
func Import(ctx context.Context, pool *pgxpool.Pool, as *assets.Service, dir string, log *slog.Logger) error {
	raw, err := os.ReadFile(filepath.Join(dir, "sf", "events.json"))
	if err != nil {
		return err
	}
	var old oldFile
	if err := json.Unmarshal(raw, &old); err != nil {
		return fmt.Errorf("legacy: events.json: %w", err)
	}
	var exists bool
	if err := pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM locations WHERE slug = $1)`, sfSlug).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return ErrAlreadyImported
	}
	tz := "America/Los_Angeles"
	if len(old.Events) > 0 && old.Events[0].Timezone != "" {
		tz = old.Events[0].Timezone
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return err
	}

	var locationID string
	err = pool.QueryRow(ctx, `INSERT INTO locations (slug, name, city, description, time_zone,
		default_start, default_end, bluesky_handle, bluesky_did, hashtags)
		VALUES ($1, $2, $3, $4, $5, '18:00', '20:00', $6, $7, $8) RETURNING id`,
		sfSlug, old.EventName, old.Location, sfDescription, tz, sfBlueskyName, sfBlueskyDID,
		[]string{"sanfrancisco", "swiftlang"}).Scan(&locationID)
	if err != nil {
		return fmt.Errorf("legacy: location: %w", err)
	}
	bkt, err := as.BucketName(locationID)
	if err != nil {
		return err
	}
	if err := as.EnsureBucket(ctx, bkt); err != nil {
		return fmt.Errorf("legacy: bucket: %w", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE locations SET bucket = $1 WHERE id = $2`, bkt, locationID); err != nil {
		return err
	}

	// Alt text for each image, from the event it belongs to.
	alt := map[string]string{
		"profile.png": "SF Beer profile picture",
		"banner.jpg":  "SF Beer banner",
	}
	for _, e := range old.Events {
		if im, ok := eventImages[e.Date]; ok {
			alt[im[0]] = "Banner for SF Beer at " + e.Title
			if im[1] != "" {
				alt[im[1]] = "Photo at " + e.Title
			}
		}
	}
	ids := map[string]string{} // file name -> asset id
	entries, err := os.ReadDir(filepath.Join(dir, "sf"))
	if err != nil {
		return err
	}
	var names []string
	for _, ent := range entries {
		n := ent.Name()
		ext := strings.ToLower(filepath.Ext(n))
		if ent.IsDir() || skipped[n] || (ext != ".jpg" && ext != ".jpeg" && ext != ".png") {
			continue
		}
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		data, err := os.ReadFile(filepath.Join(dir, "sf", n))
		if err != nil {
			return err
		}
		a := alt[n]
		if a == "" {
			a = "SF Beer photo"
		}
		id, err := as.Put(ctx, assets.Upload{LocationID: locationID, Bucket: bkt, Filename: n,
			AltText: a, LegacyPath: "/sf/" + n, Data: data})
		if err != nil {
			return err
		}
		ids[n] = id
		log.Info("image imported", "file", n, "asset", id)
	}
	ref := func(name string) *string {
		if id, ok := ids[name]; ok {
			return &id
		}
		return nil
	}
	if _, err := pool.Exec(ctx, `UPDATE locations SET profile_asset = $1, banner_asset = $2 WHERE id = $3`,
		ref("profile.png"), ref("banner.jpg"), locationID); err != nil {
		return err
	}

	for _, e := range old.Events {
		var venueID string
		err := pool.QueryRow(ctx, `INSERT INTO venues (location_id, name, address, yelp_url)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (location_id, name, address) DO UPDATE SET yelp_url = EXCLUDED.yelp_url
			RETURNING id`, locationID, e.Location, e.Address, e.Yelp).Scan(&venueID)
		if err != nil {
			return fmt.Errorf("legacy: venue %s: %w", e.Location, err)
		}
		starts, err := time.ParseInLocation("2006-01-02 15:04", e.Date+" "+e.StartTime, loc)
		if err != nil {
			return err
		}
		ends, err := time.ParseInLocation("2006-01-02 15:04", e.Date+" "+e.EndTime, loc)
		if err != nil {
			return err
		}
		// The old feeds dated each item by its event day; keep that as the
		// publication date.
		published, _ := time.ParseInLocation("2006-01-02", e.Date, loc)
		im := eventImages[e.Date]
		if _, err := pool.Exec(ctx, `INSERT INTO events (location_id, venue_id, title, starts_at, ends_at,
			status, banner_asset, photo_asset, published_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			locationID, venueID, e.Title, starts, ends, locations.Published, ref(im[0]), ref(im[1]), published); err != nil {
			return fmt.Errorf("legacy: event %s: %w", e.Date, err)
		}
	}
	log.Info("legacy import done", "location", sfSlug, "events", len(old.Events), "images", len(ids))
	return nil
}

// AttachImage stores the image at path in the location's bucket and sets it as
// the banner or photo of the location's event on date (YYYY-MM-DD, local). The
// image keeps its old-site path (/<slug>/<file name>), and an image already
// stored under that path is reused, so running it twice changes nothing.
func AttachImage(ctx context.Context, pool *pgxpool.Pool, as *assets.Service, slug, date, role, path, alt string) error {
	column := map[string]string{"banner": "banner_asset", "photo": "photo_asset"}[role]
	if column == "" {
		return fmt.Errorf("legacy: role must be banner or photo, not %q", role)
	}
	var locationID, bkt, tz string
	err := pool.QueryRow(ctx, `SELECT id, bucket, time_zone FROM locations WHERE slug = $1`, slug).Scan(&locationID, &bkt, &tz)
	if err != nil {
		return fmt.Errorf("legacy: location %s: %w", slug, err)
	}
	var eventID, title string
	err = pool.QueryRow(ctx, `SELECT id, title FROM events WHERE location_id = $1
		AND (starts_at AT TIME ZONE $2)::date = $3::date`, locationID, tz, date).Scan(&eventID, &title)
	if err != nil {
		return fmt.Errorf("legacy: no single %s event on %s: %w", slug, date, err)
	}
	legacyPath := "/" + slug + "/" + filepath.Base(path)
	var assetID string
	err = pool.QueryRow(ctx, `SELECT id FROM assets WHERE legacy_path = $1`, legacyPath).Scan(&assetID)
	if errors.Is(err, pgx.ErrNoRows) {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if alt == "" {
			alt = map[string]string{"banner": "Banner for SF Beer at ", "photo": "Photo at "}[role] + title
		}
		if assetID, err = as.Put(ctx, assets.Upload{LocationID: locationID, Bucket: bkt, Filename: filepath.Base(path),
			AltText: alt, LegacyPath: legacyPath, Data: data}); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE events SET `+column+` = $2, sequence = sequence + 1, updated_at = now()
			WHERE id = $1 AND `+column+` IS DISTINCT FROM $2`, eventID, assetID)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO audit_log (action, subject, detail) VALUES ('event.image_attached', $1, $2)`,
			"event:"+eventID, map[string]string{"role": role, "asset": assetID, "file": filepath.Base(path)})
		return err
	})
}
