package apikeys

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// TestScopesMatchMigration keeps the database's scope check and Known in step.
func TestScopesMatchMigration(t *testing.T) {
	b, err := os.ReadFile("../../migrations/0003_api_keys.sql")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)scopes <@ ARRAY\[(.*?)\]`).FindSubmatch(b)
	if m == nil {
		t.Fatal("no scope check in the migration")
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
	if p := Preset(PresetReadOnly, true); len(p) != 4 {
		t.Errorf("read-only = %v", p)
	}
}
