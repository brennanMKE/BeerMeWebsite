package operations_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/brennanMKE/BeerMeWebsite/internal/apikeys"
)

func TestAPIKeysOverREST(t *testing.T) {
	h := setup(t)
	ctx := context.Background()
	s := "session:" + h.orgID

	// An organizer makes a key from the browser session; the secret is shown once.
	var made struct {
		Key    apikeys.Key `json:"key"`
		Secret string      `json:"secret"`
	}
	r := h.do("POST", "/api/v1/admin/keys", s, map[string]any{"name": "Claude Code", "preset": "read-only"})
	if r.Code != 201 {
		t.Fatalf("create key = %d %s", r.Code, r.Body)
	}
	r.json(t, &made)
	if !apikeys.LooksLikeKey(made.Secret) || made.Key.Prefix != made.Secret[:12] || made.Key.Status != "active" ||
		strings.Join(made.Key.Scopes, " ") != "events:read venues:read images:read social:read audit:read" {
		t.Fatalf("made %+v", made)
	}
	if d := made.Key.ExpiresAt.Sub(made.Key.CreatedAt).Hours(); d != 90*24 {
		t.Errorf("default expiry = %v hours", d)
	}
	var stored []byte
	h.pool.QueryRow(ctx, `SELECT key_hash FROM api_keys WHERE id = $1`, made.Key.ID).Scan(&stored)
	if string(stored) == made.Secret || !apikeys.Equal(made.Secret, stored) {
		t.Error("only the key's hash is stored")
	}
	if r := h.do("GET", "/api/v1/admin/keys", s, nil); strings.Contains(string(r.Body), made.Secret) || !strings.Contains(string(r.Body), made.Key.Prefix) {
		t.Errorf("the list shows the prefix, never the key: %s", r.Body)
	}
	// A non-admin may not make an organizers:admin key; names are unique among active keys.
	if r := h.do("POST", "/api/v1/admin/keys", s, map[string]any{"name": "x", "scopes": []string{"organizers:admin"}}); r.Code != 400 {
		t.Errorf("non-admin organizers:admin key = %d", r.Code)
	}
	if r := h.do("POST", "/api/v1/admin/keys", s, map[string]any{"name": "claude code", "preset": "all"}); r.Code != 400 || r.problem(t).Error.Fields["name"] == "" {
		t.Errorf("same name = %d %s", r.Code, r.Body)
	}

	// The key reads, but a read-only key cannot write.
	key := made.Secret
	if r := h.do("GET", "/api/v1/admin/locations/sf/events", key, nil); r.Code != 200 {
		t.Errorf("read with key = %d %s", r.Code, r.Body)
	}
	r = h.do("POST", "/api/v1/admin/locations/sf/events", key, map[string]any{"date": "2026-12-08"})
	if r.Code != 403 || !strings.Contains(r.problem(t).Error.Message, "events:write") {
		t.Errorf("write with read-only key = %d %s", r.Code, r.Body)
	}
	// Keys never manage keys.
	if r := h.do("GET", "/api/v1/admin/keys", key, nil); r.Code != 403 {
		t.Errorf("key lists keys = %d", r.Code)
	}
	// Admin-only operations need an admin, whatever the key.
	if r := h.do("GET", "/api/v1/admin/organizers", key, nil); r.Code != 403 {
		t.Errorf("non-admin lists organizers = %d", r.Code)
	}

	// A write by a key needs no same-origin check, and the audit log names the key.
	writer := h.key(h.orgID, apikeys.NewKey{Name: "agent", Scopes: []string{apikeys.EventsWrite}})
	req, _ := http.NewRequest("POST", h.srv.URL+"/api/v1/admin/events/"+firstEvent(t, h)+"/duplicate", nil)
	req.Header.Set("Authorization", "Bearer "+writer)
	req.Header.Set("Origin", "https://evil.example")
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != 201 {
		t.Fatalf("key duplicate = %v %v", err, res.StatusCode)
	}
	var keyName, via string
	h.pool.QueryRow(ctx, `SELECT api_key_name, via FROM audit_log WHERE action = 'event.duplicated'`).Scan(&keyName, &via)
	if keyName != "agent" || via != "api_key" {
		t.Errorf("audit = %q %q", keyName, via)
	}
	// The browser session's writes must be same-origin.
	req, _ = http.NewRequest("POST", h.srv.URL+"/api/v1/admin/events/"+firstEvent(t, h)+"/duplicate", nil)
	req.Header.Set("X-Test-Session", h.orgID)
	req.Header.Set("Origin", "https://evil.example")
	if res, _ := http.DefaultClient.Do(req); res.StatusCode != 403 {
		t.Errorf("cross-site session write = %d", res.StatusCode)
	}

	// Revoking stops the key at once; so do a bad key and a removed organizer.
	if r := h.do("DELETE", "/api/v1/admin/keys/"+made.Key.ID, s, nil); r.Code != 200 {
		t.Fatalf("revoke = %d %s", r.Code, r.Body)
	}
	if r := h.do("GET", "/api/v1/admin/me", key, nil); r.Code != 401 || r.Hdr.Get("WWW-Authenticate") == "" {
		t.Errorf("revoked key = %d", r.Code)
	}
	if r := h.do("GET", "/api/v1/admin/me", "bm_"+strings.Repeat("x", 43), nil); r.Code != 401 {
		t.Errorf("unknown key = %d", r.Code)
	}
	if r := h.do("DELETE", "/api/v1/admin/organizers/"+h.orgID, "session:"+h.adminID, nil); r.Code != 200 || !strings.Contains(string(r.Body), "disabled") {
		t.Fatalf("remove organizer = %d %s", r.Code, r.Body)
	}
	if r := h.do("GET", "/api/v1/admin/me", writer, nil); r.Code != 401 {
		t.Errorf("a removed organizer's key = %d", r.Code)
	}
	if strings.Contains(h.log.String(), writer) || strings.Contains(h.log.String(), key) {
		t.Error("a key reached the log")
	}
}

func firstEvent(t *testing.T, h *harness) string {
	var id string
	if err := h.pool.QueryRow(context.Background(), `SELECT id FROM events ORDER BY starts_at DESC LIMIT 1`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// TestKeyStore covers create, verify, scopes, expiry, revocation and a
// disabled organizer at the store.
func TestKeyStore(t *testing.T) {
	h := setup(t)
	ctx := context.Background()
	secret := h.key(h.adminID, apikeys.NewKey{Preset: apikeys.PresetAll, ExpiresInDays: 1})
	p, err := h.keys.Resolve(ctx, secret)
	if err != nil || p.Organizer.ID != h.adminID || len(p.Scopes) != len(apikeys.Known) || p.Via != "api_key" {
		t.Fatalf("resolve = %+v %v", p, err)
	}
	if !apikeys.Satisfies(p.Scopes, apikeys.EventsRead) || apikeys.Satisfies([]string{apikeys.EventsRead}, apikeys.EventsWrite) ||
		!apikeys.Satisfies([]string{apikeys.VenuesWrite}, apikeys.VenuesRead) {
		t.Error("scope rules")
	}
	// A key one character off is not found.
	wrong := secret[:len(secret)-1] + map[bool]string{true: "A", false: "B"}[secret[len(secret)-1] != 'A']
	if _, err := h.keys.Resolve(ctx, wrong); err != apikeys.ErrInvalid {
		t.Errorf("wrong key = %v", err)
	}
	// Expired.
	h.pool.Exec(ctx, `UPDATE api_keys SET created_at = now() - interval '2 days', expires_at = now() - interval '1 second'`)
	if _, err := h.keys.Resolve(ctx, secret); err != apikeys.ErrInvalid {
		t.Errorf("expired key = %v", err)
	}
	// An organizer who is no longer admin keeps the key without organizers:admin.
	fresh := h.key(h.adminID, apikeys.NewKey{Preset: apikeys.PresetAll})
	h.pool.Exec(ctx, `UPDATE organizers SET is_admin = false WHERE id = $1`, h.adminID)
	if p, err := h.keys.Resolve(ctx, fresh); err != nil || strings.Contains(strings.Join(p.Scopes, " "), "organizers:admin") {
		t.Errorf("demoted = %+v %v", p, err)
	}
	h.pool.Exec(ctx, `UPDATE organizers SET disabled_at = now() WHERE id = $1`, h.adminID)
	if _, err := h.keys.Resolve(ctx, fresh); err != apikeys.ErrInvalid {
		t.Errorf("disabled organizer's key = %v", err)
	}
	// Bad requests.
	for _, in := range []apikeys.NewKey{{Name: "a"}, {Name: "b", Scopes: []string{"events:delete"}}, {Name: "c", Preset: "everything"},
		{Name: "d", Preset: "all", ExpiresInDays: 400}, {Name: "", Preset: "all"}} {
		if _, _, err := h.keys.Create(ctx, mustOrganizer(t, h, h.orgID), in); err == nil {
			t.Errorf("create %+v succeeded", in)
		}
	}
}
