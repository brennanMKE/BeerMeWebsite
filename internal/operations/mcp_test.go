package operations_test

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/brennanMKE/BeerMeWebsite/internal/apikeys"
	"github.com/brennanMKE/BeerMeWebsite/internal/apiv1"
)

func TestMCP(t *testing.T) {
	h := setup(t)

	// Public: initialize, the read-only tools, a call and an error, no key.
	out, r := h.rpc("/mcp", "", "initialize", initParams())
	if r.Code != 200 {
		t.Fatalf("initialize = %d %s", r.Code, r.Body)
	}
	if info := out["result"].(map[string]any)["serverInfo"].(map[string]any); info["name"] != "beerme" {
		t.Errorf("serverInfo %v", info)
	}
	names, size := h.tools("/mcp", "")
	want := []string{"get_chapter", "get_event", "guide", "list_chapters", "list_events", "list_venues", "next_event"}
	slices.Sort(names)
	if !slices.Equal(names, want) {
		t.Errorf("public tools = %v", names)
	}
	t.Logf("public tools/list: %d tools, %d bytes", len(names), size)
	text, isErr := h.call("/mcp", "", "list_events", map[string]any{"slug": "sf", "when": "past", "limit": 2})
	if isErr || !strings.Contains(text, `"nextCursor"`) || !strings.Contains(text, "Crafty Fox") {
		t.Errorf("list_events = %s", text)
	}
	text, isErr = h.call("/mcp", "", "get_chapter", map[string]any{"slug": "la"})
	if !isErr || !strings.Contains(text, `"not_found"`) || !strings.Contains(text, "list_chapters") {
		t.Errorf("unknown chapter = %v %s", isErr, text)
	}
	text, isErr = h.call("/mcp", "", "list_events", map[string]any{"slug": "sf", "status": "draft"})
	if !isErr || !strings.Contains(text, "It takes: slug, when, detail, limit, cursor") {
		t.Errorf("unknown argument = %v %s", isErr, text)
	}

	// Admin: no key is a plain 401; the tool list follows the key's scopes.
	if _, r := h.rpc("/admin/mcp", "", "tools/list", map[string]any{}); r.Code != 401 || !strings.Contains(string(r.Body), "unauthorized") {
		t.Errorf("admin without a key = %d %s", r.Code, r.Body)
	}
	readOnly := h.key(h.orgID, apikeys.NewKey{Preset: apikeys.PresetReadOnly})
	all := h.key(h.adminID, apikeys.NewKey{Preset: apikeys.PresetAll})
	eventsOnly := h.key(h.orgID, apikeys.NewKey{Scopes: []string{apikeys.EventsWrite}})
	ro, roSize := h.tools("/admin/mcp", readOnly)
	every, allSize := h.tools("/admin/mcp", all)
	ev, evSize := h.tools("/admin/mcp", eventsOnly)
	t.Logf("admin tools/list: read-only %d tools %d bytes; all %d tools %d bytes; events:write %d tools %d bytes",
		len(ro), roSize, len(every), allSize, len(ev), evSize)
	// tools/list is sent to the model on every connection: keep it small.
	// The admin budget was 11500 bytes for 22 tools; social posting added
	// seven (list, get, update, send, skip, status, pause: about 2.4 KB), so
	// it is 13000. Connections and settings stay off MCP (session only).
	if size > 3000 || allSize > 13000 {
		t.Errorf("tools/list grew: public %d bytes, admin %d bytes", size, allSize)
	}
	for _, n := range ro {
		if op, _ := h.reg.Lookup(n); op.Method != http.MethodGet {
			t.Errorf("a read-only key sees %s", n)
		}
	}
	if slices.Contains(ro, "list_organizers") || !slices.Contains(ro, "list_audit_log") || !slices.Contains(ro, "guide") {
		t.Errorf("read-only tools = %v", ro)
	}
	if !slices.Contains(every, "list_organizers") || !slices.Contains(every, "publish_event") || slices.Contains(every, "create_api_key") ||
		slices.Contains(every, "upload_image") || !slices.Contains(every, "create_image_upload") {
		t.Errorf("all tools = %v", every)
	}
	if slices.Contains(ev, "list_venues_admin") || !slices.Contains(ev, "duplicate_event") {
		t.Errorf("events:write tools = %v", ev)
	}
	for _, n := range []string{"list_social_posts", "get_social_post", "update_social_post", "send_social_post", "skip_social_post", "get_social_status", "set_social_paused"} {
		if !slices.Contains(every, n) {
			t.Errorf("all tools lack %s", n)
		}
	}
	if !slices.Contains(ro, "list_social_posts") || slices.Contains(ro, "send_social_post") || slices.Contains(ev, "list_social_posts") {
		t.Errorf("social scopes: read-only %v, events:write %v", ro, ev)
	}
	for _, n := range []string{"save_social_connection", "test_social_connection", "delete_social_connection", "update_social_settings"} {
		if slices.Contains(every, n) {
			t.Errorf("%s is an MCP tool; credentials and settings are session only", n)
		}
	}

	// A call, and its audit trail via mcp.
	text, isErr = h.call("/admin/mcp", eventsOnly, "list_events_admin", map[string]any{"slug": "sf", "limit": 1})
	if isErr || !strings.Contains(text, `"venueName"`) {
		t.Fatalf("list_events_admin = %s", text)
	}
	var page struct{ Items []struct{ ID string } }
	json.Unmarshal([]byte(text), &page)
	text, isErr = h.call("/admin/mcp", eventsOnly, "duplicate_event", map[string]any{"id": page.Items[0].ID})
	if isErr || !strings.Contains(text, `"status":"draft"`) {
		t.Fatalf("duplicate_event = %s", text)
	}
	var via, keyName string
	h.pool.QueryRow(t.Context(), `SELECT via, api_key_name FROM audit_log WHERE action = 'event.duplicated'`).Scan(&via, &keyName)
	if via != "mcp" || keyName == "" {
		t.Errorf("audit via %q key %q", via, keyName)
	}
	// Errors say how to fix the call.
	text, isErr = h.call("/admin/mcp", eventsOnly, "create_event", map[string]any{"slug": "sf", "date": "2027-02-09"})
	if !isErr || !strings.Contains(text, `"venue"`) || !strings.Contains(text, "newVenue") {
		t.Errorf("create_event without a venue = %s", text)
	}
	text, isErr = h.call("/admin/mcp", eventsOnly, "publish_event", map[string]any{"id": page.Items[0].ID})
	if !isErr || !strings.Contains(text, "conflict") {
		t.Errorf("publish a published event = %s", text)
	}
	// A tool the key cannot see cannot be called either.
	if out, _ := h.rpc("/admin/mcp", readOnly, "tools/call", map[string]any{"name": "publish_event", "arguments": map[string]any{"id": page.Items[0].ID}}); out["error"] == nil {
		t.Errorf("read-only publish = %v", out)
	}
	text, _ = h.call("/admin/mcp", all, "whoami", map[string]any{})
	if !strings.Contains(text, "boss@example.com") || !strings.Contains(text, "organizers:admin") {
		t.Errorf("whoami = %s", text)
	}
	text, _ = h.call("/admin/mcp", all, "guide", map[string]any{"topic": "duplicate"})
	if !strings.Contains(text, "second Tuesday") {
		t.Errorf("guide = %s", text)
	}
}

// TestParity: every operation is a REST route, in the OpenAPI document,
// and a tool on exactly the MCP server it belongs to.
func TestParity(t *testing.T) {
	h := setup(t)
	var doc struct {
		Paths map[string]map[string]struct {
			OperationID string `json:"operationId"`
			MCP         string `json:"x-mcp"`
		}
	}
	h.do("GET", "/api/v1/openapi.json", "", nil).json(t, &doc)
	public, _ := h.tools("/mcp", "")
	admin, _ := h.tools("/admin/mcp", h.key(h.adminID, apikeys.NewKey{Preset: apikeys.PresetAll}))
	ops := h.reg.Operations()
	if len(ops) < 30 {
		t.Errorf("only %d operations", len(ops))
	}
	for _, op := range ops {
		entry, ok := doc.Paths[op.Path][strings.ToLower(op.Method)]
		if !ok || entry.OperationID != op.Name {
			t.Errorf("%s: not in OpenAPI at %s %s", op.Name, op.Method, op.Path)
		}
		// The route exists: a request answers with anything but the router's 404 or 405.
		path := strings.NewReplacer("{slug}", "sf", "{id}", "00000000-0000-4000-8000-000000000000").Replace(op.Path)
		r := h.do(op.Method, path, "", nil)
		if r.Code == 405 || (r.Code == 404 && strings.Contains(string(r.Body), "endpoint")) {
			t.Errorf("%s: %s %s = %d %s", op.Name, op.Method, path, r.Code, r.Body)
		}
		if got, want := slices.Contains(public, op.Name), op.Access == apiv1.Public; got != want {
			t.Errorf("%s: on /mcp = %v, want %v", op.Name, got, want)
		}
		if got, want := slices.Contains(admin, op.Name), op.OnAdminMCP(); got != want {
			t.Errorf("%s: on /admin/mcp = %v, want %v", op.Name, got, want)
		}
		if !op.OnPublicMCP() && !op.OnAdminMCP() && op.NoMCP == "" && op.Access != apiv1.SessionOnly {
			t.Errorf("%s is on no MCP server and says no reason", op.Name)
		}
	}
	if n := len(public) + len(admin); n == 0 {
		t.Fatal("no tools")
	}
}

func TestRegistryRules(t *testing.T) {
	h := setup(t)
	op, _ := h.reg.Lookup("list_events")
	bad := map[string]func(o *apiv1.Operation){
		"public write":          func(o *apiv1.Operation) { o.Name, o.Method = "x1", http.MethodPost },
		"public under admin":    func(o *apiv1.Operation) { o.Name, o.Path = "x2", "/api/v1/admin/chapters/{slug}/events" },
		"admin outside admin":   func(o *apiv1.Operation) { o.Name, o.Access, o.Scope = "x3", apiv1.Scoped, apikeys.EventsRead },
		"write with read scope": func(o *apiv1.Operation) { o.Name, o.Path, o.Method, o.Access, o.Scope = "x4", "/api/v1/admin/x/{slug}", http.MethodPost, apiv1.Scoped, apikeys.EventsRead },
		"unknown scope":         func(o *apiv1.Operation) { o.Name, o.Path, o.Access, o.Scope = "x5", "/api/v1/admin/y/{slug}", apiv1.Scoped, "events:delete" },
		"duplicate name":        func(o *apiv1.Operation) { o.Path = "/api/v1/z/{slug}" },
	}
	for name, f := range bad {
		o := op
		f(&o)
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s: Add did not panic", name)
				}
			}()
			reg := apiv1.NewRegistry("t", nil)
			if name == "duplicate name" {
				reg.Add(op)
			}
			reg.Add(o)
		}()
	}
}
