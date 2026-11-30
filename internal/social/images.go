package social

import (
	"context"
	"errors"
	"io"
	"regexp"
	"strings"

	"github.com/brennanMKE/BeerMeWebsite/internal/assets"
	"github.com/brennanMKE/BeerMeWebsite/internal/bluesky"
)

// AssetImages reads a location image's display size from Poikile for a post.
type AssetImages struct{ Assets *assets.Service }

// Picture is the image's card size (1200px), or its thumbnail when the
// card is over Bluesky's blob limit.
func (a AssetImages) Picture(ctx context.Context, id string) (*Picture, error) {
	as, err := a.Assets.Locations.Asset(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, size := range []string{"card", "thumb"} {
		v, ok := as.Variant(size)
		if !ok || v.Size > bluesky.MaxImageBytes {
			continue
		}
		rc, _, err := a.Assets.Provider.Get(ctx, as.Bucket, as.ID+"/"+v.Name)
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(io.LimitReader(rc, bluesky.MaxImageBytes+1))
		rc.Close()
		if err != nil {
			return nil, err
		}
		return &Picture{Data: data, MIME: v.ContentType, Alt: as.AltText, Width: v.Width, Height: v.Height}, nil
	}
	return nil, errors.New("social: the image has no size small enough to post")
}

var uuidRE = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func isUUID(s string) bool { return uuidRE.MatchString(s) }

func normalizeNewlines(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }

func trimSpaceRight(s string) string { return strings.TrimRight(strings.TrimLeft(s, "\n"), " \t\n") }
