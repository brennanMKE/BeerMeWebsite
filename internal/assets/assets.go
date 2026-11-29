// Package assets stores chapter images through Poikile (PRD §5.5): one
// bucket per chapter, keys "<uuid>/original" and "<uuid>/<variant>", and
// every display size re-encoded with private metadata stripped. Filenames
// and alt text live in Postgres, never in keys.
package assets

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Kolonnade/Poikile/bucket"
	"github.com/Kolonnade/Poikile/cache"
	"github.com/Kolonnade/Poikile/process/image"
	"github.com/Kolonnade/Poikile/serve"
	pstore "github.com/Kolonnade/Poikile/store"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/brennanMKE/BeerMeWebsite/internal/chapters"
)

// BucketKind is the Poikile bucket kind for a chapter's images.
const BucketKind = "ch"

// MaxUpload caps an image upload.
const MaxUpload = 15 << 20

// Served display sizes, smallest first.
var Sizes = []string{"thumb", "card", "banner"}

// ImageConfig is the processing pipeline: three served JPEG sizes and a
// metadata-free full-size original that is kept but never served.
func ImageConfig() image.Config {
	c := image.DefaultConfig()
	c.Variants = []image.Variant{
		{Name: "thumb", LongEdge: 480, Quality: 85, Served: true},
		{Name: "card", LongEdge: 1200, Quality: 85, Served: true},
		{Name: "banner", LongEdge: 2400, Quality: 82, Served: true},
		{Name: "original", LongEdge: 0, Quality: 92, Served: false},
	}
	return c
}

// Service stores and serves images.
type Service struct {
	Provider pstore.Provider
	Template bucket.Template
	Prefix   string
	Images   image.Config
	Cache    *cache.Cache
	Chapters *chapters.Store
	Pool     *pgxpool.Pool
}

// NewCache is the two-tier serving cache: recent uploads, then older ones.
func NewCache() *cache.Cache {
	return cache.New(cache.Config{Tiers: []cache.Tier{
		{Name: "recent", Bytes: 64 << 20, Admit: cache.NewerThan(30 * 24 * time.Hour)},
		{Name: "older", Bytes: 64 << 20},
	}})
}

// BucketName names a chapter's bucket.
func (s *Service) BucketName(chapterID string) (string, error) {
	return bucket.Name(s.Prefix, BucketKind, chapterID)
}

// EnsureBucket creates the chapter's bucket with Poikile's baseline.
func (s *Service) EnsureBucket(ctx context.Context, name string) error {
	return s.Provider.EnsureBucket(ctx, name, s.Template)
}

// Upload is an image to store.
type Upload struct {
	ChapterID  string
	Bucket     string
	Filename   string
	AltText    string
	LegacyPath string // old static-site path, "" for a new upload
	Data       []byte
}

// ErrNotImage refuses bytes that do not decode as an image.
var ErrNotImage = errors.New("assets: not an image")

// Put keeps the original untouched, writes every served variant, and
// records the asset. It returns the new asset id.
func (s *Service) Put(ctx context.Context, u Upload) (string, error) {
	if len(u.Data) > MaxUpload {
		return "", fmt.Errorf("assets: %s is larger than %d bytes", u.Filename, MaxUpload)
	}
	if u.AltText == "" {
		return "", errors.New("assets: alt text is required")
	}
	res, err := image.Process(bytes.NewReader(u.Data), s.Images)
	if err != nil {
		return "", fmt.Errorf("%w: %s: %v", ErrNotImage, u.Filename, err)
	}
	var id string
	if err := s.Pool.QueryRow(ctx, `SELECT gen_random_uuid()`).Scan(&id); err != nil {
		return "", err
	}
	ct := http.DetectContentType(u.Data)
	if err := s.Provider.Put(ctx, u.Bucket, id+"/original", bytes.NewReader(u.Data),
		pstore.ObjectInfo{ContentType: ct, Size: int64(len(u.Data))}); err != nil {
		return "", fmt.Errorf("assets: put original: %w", err)
	}
	var variants []chapters.Variant
	for _, v := range res.Variants {
		if !v.Served {
			continue
		}
		if err := s.Provider.Put(ctx, u.Bucket, id+"/"+v.Name, bytes.NewReader(v.Data),
			pstore.ObjectInfo{ContentType: v.ContentType, Size: int64(len(v.Data))}); err != nil {
			return "", fmt.Errorf("assets: put %s: %w", v.Name, err)
		}
		sum := sha256.Sum256(v.Data)
		variants = append(variants, chapters.Variant{Name: v.Name, Width: v.Width, Height: v.Height,
			ContentType: v.ContentType, Size: int64(len(v.Data)), ETag: hex.EncodeToString(sum[:16])})
	}
	vj, _ := json.Marshal(variants)
	sum := sha256.Sum256(u.Data)
	var legacy *string
	if u.LegacyPath != "" {
		legacy = &u.LegacyPath
	}
	_, err = s.Pool.Exec(ctx, `INSERT INTO assets (id, chapter_id, content_type, width, height, size_bytes,
		sha256, alt_text, original_filename, variants, legacy_path)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		id, u.ChapterID, ct, res.Width, res.Height, len(u.Data), hex.EncodeToString(sum[:]),
		u.AltText, u.Filename, vj, legacy)
	return id, err
}

// Handler serves /media/{id}?size=… through Poikile's cache. Images are
// public and immutable (an asset id never gets new bytes), so they carry a
// long public Cache-Control that Apache or a CDN may cache.
func (s *Service) Handler() http.Handler {
	return serve.New(serve.Config{
		Resolver:     resolver{s.Chapters},
		Provider:     s.Provider,
		Cache:        s.Cache,
		Variants:     Sizes,
		CacheControl: "public, max-age=31536000, immutable",
	})
}

// resolver lets anyone see an image attached to a chapter, a venue, a
// published event, or imported from the old site; nothing else (drafts'
// images wait for organizer sign-in).
type resolver struct{ store *chapters.Store }

func (r resolver) Resolve(req *http.Request, id, size string) (serve.Asset, error) {
	if !bucket.IsUUID(id) {
		return serve.Asset{}, serve.ErrNotFound
	}
	a, err := r.store.Asset(req.Context(), id)
	if err != nil || !a.Public {
		return serve.Asset{}, serve.ErrNotFound
	}
	v, ok := a.Variant(size)
	if !ok {
		return serve.Asset{}, serve.ErrNotFound
	}
	return serve.Asset{ID: a.ID, Owner: a.ChapterID, Bucket: a.Bucket, Key: a.ID + "/" + v.Name,
		Variant: v.Name, ContentType: v.ContentType, Size: v.Size, CreatedAt: a.CreatedAt, ETag: v.ETag}, nil
}

// URL is the served path of an asset at a size, "" for no asset.
func URL(id *string, size string) string {
	if id == nil || *id == "" {
		return ""
	}
	return "/media/" + *id + "?size=" + size
}
