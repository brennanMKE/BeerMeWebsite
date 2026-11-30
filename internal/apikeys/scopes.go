package apikeys

import (
	"slices"
	"strings"
)

// Scopes. Each names one resource and one access level; a write scope also
// grants the read scope of the same resource.
const (
	EventsRead      = "events:read"
	EventsWrite     = "events:write"
	VenuesRead      = "venues:read"
	VenuesWrite     = "venues:write"
	ImagesRead      = "images:read"
	ImagesWrite     = "images:write"
	SocialRead      = "social:read"  // social posts and connection status, never credentials
	SocialWrite     = "social:write" // edit, send and skip posts; pause posting
	AuditRead       = "audit:read"
	OrganizersAdmin = "organizers:admin" // only an admin organizer may hold it
)

// Known is every scope, in display order. The api_keys scopes check in the
// latest migration that sets it (0004) must hold exactly this set
// (TestScopesMatchMigration).
var Known = []string{EventsRead, EventsWrite, VenuesRead, VenuesWrite, ImagesRead, ImagesWrite,
	SocialRead, SocialWrite, AuditRead, OrganizersAdmin}

// Presets name common scope sets.
const (
	PresetReadOnly = "read-only" // every :read scope
	PresetAll      = "all"       // every scope the organizer may hold
)

// IsKnown reports whether s is a scope.
func IsKnown(s string) bool { return slices.Contains(Known, s) }

// Preset returns a preset's scopes for an organizer, or nil for an unknown
// name. "all" leaves out organizers:admin for an organizer who is not an
// admin.
func Preset(name string, isAdmin bool) []string {
	switch name {
	case PresetReadOnly:
		var out []string
		for _, s := range Known {
			if strings.HasSuffix(s, ":read") {
				out = append(out, s)
			}
		}
		return out
	case PresetAll:
		return ForOrganizer(isAdmin)
	}
	return nil
}

// ForOrganizer is every scope an organizer may hold, which is also what a
// browser session may do.
func ForOrganizer(isAdmin bool) []string {
	if isAdmin {
		return slices.Clone(Known)
	}
	return slices.DeleteFunc(slices.Clone(Known), func(s string) bool { return s == OrganizersAdmin })
}

// Satisfies reports whether granted scopes allow an operation requiring
// required: the scope itself, or for "R:read" also "R:write".
func Satisfies(granted []string, required string) bool {
	if slices.Contains(granted, required) {
		return true
	}
	resource, ok := strings.CutSuffix(required, ":read")
	return ok && slices.Contains(granted, resource+":write")
}

// Normalize sorts and de-duplicates scopes.
func Normalize(scopes []string) []string {
	s := slices.Clone(scopes)
	slices.SortFunc(s, func(a, b string) int { return slices.Index(Known, a) - slices.Index(Known, b) })
	return slices.Compact(s)
}
