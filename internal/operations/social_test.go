package operations_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/brennanMKE/BeerMeWebsite/internal/apikeys"
	"github.com/brennanMKE/BeerMeWebsite/internal/social"
)

const fakeToken = "fake-mastodon-token-ops"

// fakeInstance is a Mastodon instance that knows fakeToken; it never posts.
func fakeInstance(t *testing.T) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+fakeToken {
			w.WriteHeader(401)
			io.WriteString(w, `{"error":"invalid token"}`)
			return
		}
		io.WriteString(w, `{"acct":"sfbeer","url":"https://x/@sfbeer"}`)
	}))
	t.Cleanup(srv.Close)
	return srv
}

type postList struct {
	Items []social.PostView `json:"items"`
}

// TestSocialOperations: the session connects an account (admins only, never
// a key); publishing writes posts; REST and MCP list, edit, send and skip
// them the same way; credentials never come back.
func TestSocialOperations(t *testing.T) {
	h := setup(t)
	admin, helper := "session:"+h.adminID, "session:"+h.orgID
	inst := fakeInstance(t)
	connect := map[string]any{"account": inst.URL, "secret": fakeToken}

	// Connections: admin's session only.
	if r := h.do("POST", "/api/v1/admin/locations/sf/social/mastodon", helper, connect); r.Code != 403 || !strings.Contains(string(r.Body), "admin") {
		t.Errorf("non-admin connect = %d %s", r.Code, r.Body)
	}
	all := h.key(h.adminID, apikeys.NewKey{Preset: apikeys.PresetAll})
	if r := h.do("POST", "/api/v1/admin/locations/sf/social/mastodon", all, connect); r.Code != 403 || !strings.Contains(string(r.Body), "/admin/settings") {
		t.Errorf("connect with a key = %d %s", r.Code, r.Body)
	}
	r := h.do("POST", "/api/v1/admin/locations/sf/social/mastodon", admin, connect)
	var conn social.ConnectionView
	r.json(t, &conn)
	if r.Code != 200 || conn.Status != "ok" || !strings.HasPrefix(conn.AccountName, "@sfbeer@") || strings.Contains(string(r.Body), fakeToken) {
		t.Fatalf("connect = %d %s", r.Code, r.Body)
	}
	if r := h.do("POST", "/api/v1/admin/locations/sf/social/mastodon/test", admin, nil); r.Code != 200 || !strings.Contains(string(r.Body), `"status":"ok"`) {
		t.Errorf("test = %d %s", r.Code, r.Body)
	}
	if r := h.do("PATCH", "/api/v1/admin/locations/sf/social", admin, map[string]any{"hashtags": []string{"#SFBeer", "swiftlang"}}); r.Code != 200 ||
		!strings.Contains(string(r.Body), `"hashtags":["sfbeer","swiftlang"]`) {
		t.Errorf("settings = %d %s", r.Code, r.Body)
	}

	// Status over MCP: connected, dry run, no secret.
	reader := h.key(h.orgID, apikeys.NewKey{Preset: apikeys.PresetReadOnly})
	text, isErr := h.call("/admin/mcp", reader, "get_social_status", map[string]any{"slug": "sf"})
	if isErr || !strings.Contains(text, `"connected":true`) || !strings.Contains(text, `"dryRun":true`) || strings.Contains(text, fakeToken) {
		t.Errorf("get_social_status = %s", text)
	}

	// Publish a new event: the announcement and reminder are planned.
	r = h.do("POST", "/api/v1/admin/locations/sf/events", admin, map[string]any{"date": time.Now().AddDate(0, 0, 9).Format("2006-01-02"),
		"newVenue": map[string]any{"name": "Zeitgeist", "address": "199 Valencia St"}})
	var ev struct{ ID string }
	r.json(t, &ev)
	h.do("POST", "/api/v1/admin/events/"+ev.ID+"/publish", admin, nil)
	var rest postList
	h.do("GET", "/api/v1/admin/events/"+ev.ID+"/social-posts", admin, nil).json(t, &rest)
	text, isErr = h.call("/admin/mcp", reader, "list_social_posts", map[string]any{"id": ev.ID})
	var viaMCP postList
	json.Unmarshal([]byte(text), &viaMCP)
	if isErr || len(rest.Items) != 2 || len(viaMCP.Items) != 2 || rest.Items[0].ID != viaMCP.Items[0].ID ||
		rest.Items[0].Kind != "announce" || rest.Items[1].Kind != "reminder" {
		t.Fatalf("list: rest %+v mcp %s", rest.Items, text)
	}
	announce, reminder := rest.Items[0], rest.Items[1]
	if !strings.Contains(announce.Body, "#sfbeer #swiftlang") || announce.State != "scheduled" {
		t.Errorf("announce = %+v", announce)
	}

	// A read-only key cannot change a post.
	if out, _ := h.rpc("/admin/mcp", reader, "tools/call", map[string]any{"name": "skip_social_post", "arguments": map[string]any{"id": announce.ID}}); out["error"] == nil {
		t.Errorf("read-only skip = %v", out)
	}
	writer := h.key(h.orgID, apikeys.NewKey{Scopes: []string{apikeys.SocialWrite}})
	text, isErr = h.call("/admin/mcp", writer, "update_social_post", map[string]any{"id": announce.ID, "body": strings.Repeat("x", 501)})
	if !isErr || !strings.Contains(text, `"body"`) || !strings.Contains(text, "501 of 500") {
		t.Errorf("over-long update = %s", text)
	}
	text, isErr = h.call("/admin/mcp", writer, "update_social_post", map[string]any{"id": announce.ID, "body": "Zeitgeist on Tuesday! #sfbeer"})
	if isErr || !strings.Contains(text, `"edited":true`) {
		t.Errorf("update = %s", text)
	}
	var via, keyName string
	h.pool.QueryRow(t.Context(), `SELECT via, api_key_name FROM audit_log WHERE action = 'social.post.updated'`).Scan(&via, &keyName)
	if via != "mcp" || keyName == "" {
		t.Errorf("audit via %q key %q", via, keyName)
	}

	// Send now over MCP; the dry-run worker records it; it never goes twice.
	text, isErr = h.call("/admin/mcp", writer, "send_social_post", map[string]any{"id": announce.ID})
	if isErr || !strings.Contains(text, `"state":"scheduled"`) {
		t.Fatalf("send = %s", text)
	}
	if n, err := h.social.Tick(t.Context()); err != nil || n != 1 {
		t.Fatalf("tick = %d %v", n, err)
	}
	var got social.PostView
	h.do("GET", "/api/v1/admin/social-posts/"+announce.ID, admin, nil).json(t, &got)
	if got.State != "sent" || !got.DryRun {
		t.Errorf("after the worker: %+v", got)
	}
	if r := h.do("POST", "/api/v1/admin/social-posts/"+announce.ID+"/send", admin, nil); r.Code != 409 || !strings.Contains(string(r.Body), "never sent twice") {
		t.Errorf("send again = %d %s", r.Code, r.Body)
	}
	if r := h.do("POST", "/api/v1/admin/social-posts/"+reminder.ID+"/skip", admin, nil); r.Code != 200 || !strings.Contains(string(r.Body), `"state":"cancelled"`) {
		t.Errorf("skip = %d %s", r.Code, r.Body)
	}

	// Pause: anyone with social:write; resume: admins only.
	if text, isErr = h.call("/admin/mcp", writer, "set_social_paused", map[string]any{"paused": true}); isErr || !strings.Contains(text, `"paused":true`) {
		t.Errorf("pause = %s", text)
	}
	if text, isErr = h.call("/admin/mcp", writer, "set_social_paused", map[string]any{"paused": false}); !isErr || !strings.Contains(text, "forbidden") {
		t.Errorf("non-admin resume = %s", text)
	}
	if r := h.do("POST", "/api/v1/admin/social/paused", admin, map[string]any{"paused": false}); r.Code != 200 || !strings.Contains(string(r.Body), `"paused":false`) {
		t.Errorf("admin resume = %d %s", r.Code, r.Body)
	}

	// Disconnect, and the secret is gone from the database.
	if r := h.do("DELETE", "/api/v1/admin/locations/sf/social/mastodon", admin, nil); r.Code != 200 {
		t.Errorf("disconnect = %d %s", r.Code, r.Body)
	}
	var n int
	h.pool.QueryRow(t.Context(), `SELECT count(*) FROM social_connections`).Scan(&n)
	if n != 0 || strings.Contains(h.log.String(), fakeToken) {
		t.Errorf("after disconnect: %d rows; token in log %v", n, strings.Contains(h.log.String(), fakeToken))
	}
}
