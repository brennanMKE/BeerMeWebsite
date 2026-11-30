package apikeys

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestScopesMatchMigration keeps the database's scope check and Known in step.
func TestScopesMatchMigration(t *testing.T) {
	// The last migration that sets the check is the one in force.
	files, _ := filepath.Glob("../../migrations/*.sql")
	slices.Sort(files)
	var m [][]byte
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if all := regexp.MustCompile(`(?s)scopes <@ ARRAY\[(.*?)\]`).FindAllSubmatch(b, -1); len(all) > 0 {
			m = all[len(all)-1]
		}
	}
	if m == nil {
		t.Fatal("no scope check in the migrations")
	}
	var got []string
	for _, s := range regexp.MustCompile(`'([^']+)'`).FindAllSubmatch(m[1], -1) {
		got = append(got, string(s[1]))
	}
	if !slices.Equal(got, Known) {
		t.Errorf("migration scopes %v, Known %v", got, Known)
	}
}

func TestSecrets(t *testing.T) {
	a, _ := Generate(Prefix)
	b, _ := Generate(Prefix)
	if a == b || !LooksLikeKey(a) || len(a) != Length || !strings.HasPrefix(a, "bm_") {
		t.Fatalf("keys %q %q", a, b)
	}
	if !Equal(a, Hash(a)) || Equal(b, Hash(a)) {
		t.Error("Equal")
	}
	if LooksLikeKey("bm_short") || LooksLikeKey("ocsf_"+a[3:]) {
		t.Error("LooksLikeKey")
	}
	if p := Preset(PresetAll, false); slices.Contains(p, OrganizersAdmin) || len(p) != len(Known)-1 {
		t.Errorf("all for a non-admin = %v", p)
	}
	if p := Preset(PresetReadOnly, true); len(p) != 5 {
		t.Errorf("read-only = %v", p)
	}
}
