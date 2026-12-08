package locations

import (
	"errors"
	"regexp"
	"slices"
)

// Reserved are the names a location's slug can never be, because the site
// already uses them as a first path segment (/admin/, /api/, /mcp) or a
// subdomain ({slug}.beerbeerbeer.me hosts a location's Bluesky handle, so
// accounts., go., mcp., next. and www. are taken). Migration 0006's CHECK
// constraint has the same list, less llms.txt (no slug can contain a dot); web's TestReservedRoutes checks that every
// route on the mux is here.
var Reserved = []string{
	"accounts", "admin", "api", "assets", "atom", "auth", "events",
	"favicon.ico", "feeds", "go", "healthz", "ical", "id", "images",
	"join", "llms.txt", "mcp", "media", "next", "robots.txt", "rss", "sitemap.xml", "static",
	"well-known", "www",
}

var slugFormat = regexp.MustCompile(`^[a-z][a-z0-9-]{1,15}$`)

// Slug errors.
var (
	ErrSlugFormat   = errors.New("a location's slug is 2-16 lowercase letters, digits or hyphens, starting with a letter")
	ErrSlugReserved = errors.New("that slug is reserved: the site uses it for a page or subdomain")
)

// ValidSlug checks a new location's slug (PRD §4.2).
func ValidSlug(slug string) error {
	if !slugFormat.MatchString(slug) {
		return ErrSlugFormat
	}
	if slices.Contains(Reserved, slug) {
		return ErrSlugReserved
	}
	return nil
}
