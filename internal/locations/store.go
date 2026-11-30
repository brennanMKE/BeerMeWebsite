package locations

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrNotFound is returned for a missing row.
var ErrNotFound = errors.New("not found")

// Store reads and writes locations, venues, events and assets.
type Store struct{ Pool *pgxpool.Pool }

const locationCols = `id, slug, name, city, description, time_zone,
	to_char(default_start, 'HH24:MI'), to_char(default_end, 'HH24:MI'), bucket,
	profile_asset, banner_asset, bluesky_handle, bluesky_did, mastodon_url,
	luma_calendar_id, hashtags, past_limit, created_at, updated_at`

func scanLocation(row pgx.Row) (*Location, error) {
	var c Location
	err := row.Scan(&c.ID, &c.Slug, &c.Name, &c.City, &c.Description, &c.TimeZone,
		&c.DefaultStart, &c.DefaultEnd, &c.Bucket, &c.ProfileAsset, &c.BannerAsset,
		&c.BlueskyHandle, &c.BlueskyDID, &c.MastodonURL, &c.LumaCalendar, &c.Hashtags, &c.PastLimit,
		&c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &c, err
}

// Locations lists every location in display order.
func (s *Store) Locations(ctx context.Context) ([]*Location, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+locationCols+` FROM locations ORDER BY sort_order, name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Location
	for rows.Next() {
		c, err := scanLocation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// LocationBySlug finds a location by its URL slug.
func (s *Store) LocationBySlug(ctx context.Context, slug string) (*Location, error) {
	return scanLocation(s.Pool.QueryRow(ctx, `SELECT `+locationCols+` FROM locations WHERE slug = $1`, slug))
}

// isPublic is the one rule for which events the public may see: published
// ones, and cancelled ones that had been published (so calendars learn of
// the cancellation). Drafts never appear.
const isPublic = `(e.status = 'published' OR (e.status = 'cancelled' AND e.published_at IS NOT NULL))`

// PublicEventLocation is the slug of the location a public event belongs to,
// or ErrNotFound for a draft or an unknown id.
func (s *Store) PublicEventLocation(ctx context.Context, id string) (string, error) {
	var slug string
	err := s.Pool.QueryRow(ctx, `SELECT c.slug FROM events e JOIN locations c ON c.id = e.location_id
		WHERE e.id::text = $1 AND `+isPublic, id).Scan(&slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return slug, err
}

// PublicEvents lists a location's events that the public may see (isPublic).
func (s *Store) PublicEvents(ctx context.Context, locationID string) ([]*Event, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT e.id, e.location_id, e.title, e.starts_at, e.ends_at, e.status,
		       e.banner_asset, e.photo_asset, e.notes, e.luma_url, e.sequence, e.published_at,
		       e.cancelled_at, e.created_at, e.updated_at,
		       v.id, v.name, v.address, v.yelp_url, v.map_url, v.photo_asset
		FROM events e LEFT JOIN venues v ON v.id = e.venue_id
		WHERE e.location_id = $1 AND `+isPublic+`
		ORDER BY e.starts_at`, locationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Event
	for rows.Next() {
		var e Event
		var vid, vname, vaddr, vyelp, vmap *string
		var vphoto *string
		if err := rows.Scan(&e.ID, &e.LocationID, &e.Title, &e.StartsAt, &e.EndsAt, &e.Status,
			&e.BannerAsset, &e.PhotoAsset, &e.Notes, &e.LumaURL, &e.Sequence, &e.PublishedAt,
			&e.CancelledAt, &e.CreatedAt, &e.UpdatedAt,
			&vid, &vname, &vaddr, &vyelp, &vmap, &vphoto); err != nil {
			return nil, err
		}
		if vid != nil {
			e.Venue = &Venue{ID: *vid, LocationID: e.LocationID, Name: *vname, Address: *vaddr,
				YelpURL: *vyelp, MapURL: *vmap, PhotoAsset: vphoto}
		}
		out = append(out, &e)
	}
	return out, rows.Err()
}

// Asset is a stored image's metadata; its bytes are in Poikile.
type Asset struct {
	ID               string
	LocationID       string
	Bucket           string // the location's bucket
	ContentType      string
	Width, Height    int
	SizeBytes        int64
	SHA256           string
	AltText          string
	OriginalFilename string
	Variants         []Variant
	LegacyPath       *string
	CreatedAt        time.Time
	Public           bool // attached to a published event, a venue or a location, or a legacy image
}

// Variant is one stored display size of an image.
type Variant struct {
	Name        string `json:"name"`
	Width       int    `json:"width"`
	Height      int    `json:"height"`
	ContentType string `json:"content_type"`
	Size        int64  `json:"size"`
	ETag        string `json:"etag"`
}

// Variant finds a variant by name.
func (a *Asset) Variant(name string) (Variant, bool) {
	for _, v := range a.Variants {
		if v.Name == name {
			return v, true
		}
	}
	return Variant{}, false
}

const assetSelect = `
	SELECT a.id, a.location_id, c.bucket, a.content_type, a.width, a.height, a.size_bytes,
	       a.sha256, a.alt_text, a.original_filename, a.variants, a.legacy_path, a.created_at,
	       (a.legacy_path IS NOT NULL
	        OR EXISTS (SELECT 1 FROM locations x WHERE a.id IN (x.profile_asset, x.banner_asset))
	        OR EXISTS (SELECT 1 FROM venues v WHERE v.photo_asset = a.id)
	        OR EXISTS (SELECT 1 FROM events e WHERE a.id IN (e.banner_asset, e.photo_asset)
	                   AND e.published_at IS NOT NULL AND e.status <> 'draft'))
	FROM assets a JOIN locations c ON c.id = a.location_id`

func scanAsset(row pgx.Row) (*Asset, error) {
	var a Asset
	var variants []byte
	err := row.Scan(&a.ID, &a.LocationID, &a.Bucket, &a.ContentType, &a.Width, &a.Height, &a.SizeBytes,
		&a.SHA256, &a.AltText, &a.OriginalFilename, &variants, &a.LegacyPath, &a.CreatedAt, &a.Public)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &a, json.Unmarshal(variants, &a.Variants)
}

// Asset loads one asset.
func (s *Store) Asset(ctx context.Context, id string) (*Asset, error) {
	return scanAsset(s.Pool.QueryRow(ctx, assetSelect+` WHERE a.id = $1`, id))
}

// AssetByLegacyPath finds the asset imported from an old static-site path.
func (s *Store) AssetByLegacyPath(ctx context.Context, path string) (*Asset, error) {
	return scanAsset(s.Pool.QueryRow(ctx, assetSelect+` WHERE a.legacy_path = $1`, path))
}

// Assets loads several assets by id, keyed by id.
func (s *Store) Assets(ctx context.Context, ids []string) (map[string]*Asset, error) {
	out := make(map[string]*Asset, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.Pool.Query(ctx, assetSelect+` WHERE a.id = ANY($1::uuid[])`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		a, err := scanAsset(rows)
		if err != nil {
			return nil, err
		}
		out[a.ID] = a
	}
	return out, rows.Err()
}
