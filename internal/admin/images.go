package admin

import (
	"context"
	"errors"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/brennanMKE/BeerMeWebsite/internal/apierr"
	"github.com/brennanMKE/BeerMeWebsite/internal/assets"
	"github.com/brennanMKE/BeerMeWebsite/internal/audit"
	"github.com/brennanMKE/BeerMeWebsite/internal/paging"
)

// ListImages lists a chapter's images, newest first.
func (s *Service) ListImages(ctx context.Context, slug string, p paging.Page) ([]ImageView, *string, error) {
	c, err := s.chapterBySlug(ctx, slug)
	if err != nil {
		return nil, nil, err
	}
	size, err := p.Size()
	if err != nil {
		return nil, nil, err
	}
	var after struct {
		T  time.Time `json:"t"`
		ID string    `json:"id"`
	}
	q := `SELECT id, alt_text, original_filename, width, height, created_at FROM assets WHERE chapter_id = $1`
	args := []any{c.ID, size + 1}
	if p.Cursor != "" {
		if err := paging.Decode(p.Cursor, &after); err != nil || !isUUID(after.ID) {
			return nil, nil, paging.BadCursor()
		}
		q += ` AND (created_at, id) < ($3, $4::uuid)`
		args = append(args, after.T, after.ID)
	}
	rows, err := s.Pool.Query(ctx, q+` ORDER BY created_at DESC, id DESC LIMIT $2`, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	out := []ImageView{}
	var lastAt time.Time
	for rows.Next() {
		var v ImageView
		var at time.Time
		if err := rows.Scan(&v.ID, &v.Alt, &v.Filename, &v.Width, &v.Height, &at); err != nil {
			return nil, nil, err
		}
		if len(out) == size {
			return out, paging.Encode(map[string]any{"t": lastAt, "id": out[len(out)-1].ID}), nil
		}
		v.Thumb, v.Card = assets.URL(&v.ID, "thumb"), assets.URL(&v.ID, "card")
		out = append(out, v)
		lastAt = at
	}
	return out, nil, rows.Err()
}

// Image types accepted for upload.
var imageTypes = map[string]bool{"image/jpeg": true, "image/png": true, "image/gif": true, "image/webp": true}

// Upload is an image file to add to a chapter.
type Upload struct {
	ChapterID string // set, or Slug
	Slug      string
	Filename  string
	Alt       string
	Data      []byte
}

// UploadImage stores an image in the chapter's bucket through Poikile:
// alt text is required, at most assets.MaxUpload bytes, and it must decode
// as a JPEG, PNG, GIF or WebP. Display sizes are made with private
// metadata stripped.
func (s *Service) UploadImage(ctx context.Context, u Upload) (ImageView, error) {
	if s.Assets == nil {
		return ImageView{}, apierr.Unavailable("image storage is not set up on this server")
	}
	alt := strings.TrimSpace(u.Alt)
	if alt == "" {
		return ImageView{}, apierr.Field("alt", "Describe the image in alt text (what a person who can't see it should know), such as \"The bar at Crafty Fox\".")
	}
	if len(alt) > 300 {
		return ImageView{}, apierr.Field("alt", "Alt text can be at most 300 characters.")
	}
	if len(u.Data) == 0 {
		return ImageView{}, apierr.Field("file", "Send the image as the multipart field \"file\".")
	}
	if len(u.Data) > assets.MaxUpload {
		return ImageView{}, apierr.TooLarge("An image can be at most 15 MB.")
	}
	if ct := http.DetectContentType(u.Data); !imageTypes[ct] {
		return ImageView{}, apierr.Field("file", "That file is %s, not an image. Send a JPEG, PNG, GIF or WebP.", ct)
	}
	var chapterID, bkt string
	q, arg := `SELECT id, bucket FROM chapters WHERE slug = $1`, u.Slug
	if u.ChapterID != "" {
		q, arg = `SELECT id, bucket FROM chapters WHERE id = $1`, u.ChapterID
	}
	if err := s.Pool.QueryRow(ctx, q, arg).Scan(&chapterID, &bkt); err != nil {
		return ImageView{}, apierr.NotFound("chapter", "list_chapters gives the slugs")
	}
	if bkt == "" {
		var err error
		if bkt, err = s.Assets.BucketName(chapterID); err != nil {
			return ImageView{}, err
		}
		if err := s.Assets.EnsureBucket(ctx, bkt); err != nil {
			return ImageView{}, err
		}
		if _, err := s.Pool.Exec(ctx, `UPDATE chapters SET bucket = $1 WHERE id = $2`, bkt, chapterID); err != nil {
			return ImageView{}, err
		}
	}
	name := path.Base(strings.ReplaceAll(u.Filename, `\`, "/"))
	if name == "." || name == "/" {
		name = ""
	}
	id, err := s.Assets.Put(ctx, assets.Upload{ChapterID: chapterID, Bucket: bkt, Filename: name, AltText: alt, Data: u.Data})
	if errors.Is(err, assets.ErrNotImage) {
		return ImageView{}, apierr.Field("file", "That file could not be read as an image. Send a JPEG, PNG, GIF or WebP.")
	}
	if err != nil {
		return ImageView{}, err
	}
	if err := audit.Write(ctx, s.Pool, "image.uploaded", "asset:"+id, map[string]any{"file": name, "bytes": len(u.Data)}); err != nil {
		return ImageView{}, err
	}
	var v ImageView
	err = s.Pool.QueryRow(ctx, `SELECT id, alt_text, original_filename, width, height FROM assets WHERE id = $1`, id).
		Scan(&v.ID, &v.Alt, &v.Filename, &v.Width, &v.Height)
	v.Thumb, v.Card = assets.URL(&v.ID, "thumb"), assets.URL(&v.ID, "card")
	return v, err
}
