package apiv1

import (
	"reflect"
	"testing"
)

type pathVenue struct {
	Name string `json:"name"`
}

type PathInput struct {
	Notes  string      `json:"notes"`
	Venue  *pathVenue  `json:"venue"`
	Venues []pathVenue `json:"venues"`
}

type pathArgs struct {
	ID string `json:"id"`
	PathInput
}

type pathNested struct {
	Args pathArgs `json:"args"`
}

// The paths are written out, so both forms are tested on any Go version.
func TestJSONPath(t *testing.T) {
	args, nested := reflect.TypeOf(&pathArgs{}), reflect.TypeOf(&pathNested{})
	for _, c := range []struct {
		in         reflect.Type
		path, want string
	}{
		{args, "", ""},
		{args, "id", "id"},
		{args, "notes", "notes"},
		{args, "PathInput.notes", "notes"},
		{args, "venue.name", "venue.name"},
		{args, "PathInput.venue.name", "venue.name"},
		{args, "PathInput.venues.name", "venues.name"},
		{nested, "args.PathInput.notes", "args.notes"},
		{args, "unknown.path", "unknown.path"},
	} {
		if got := jsonPath(c.in, c.path); got != c.want {
			t.Errorf("jsonPath(%v, %q) = %q, want %q", c.in, c.path, got, c.want)
		}
	}
}
