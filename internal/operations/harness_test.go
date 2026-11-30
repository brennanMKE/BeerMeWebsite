package operations_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Kolonnade/Poikile/bucket"
	"github.com/Kolonnade/Poikile/store/memory"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/brennanMKE/BeerMeWebsite/internal/admin"
	"github.com/brennanMKE/BeerMeWebsite/internal/api"
	"github.com/brennanMKE/BeerMeWebsite/internal/apikeys"
	"github.com/brennanMKE/BeerMeWebsite/internal/apiv1"
	"github.com/brennanMKE/BeerMeWebsite/internal/assets"
	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
	"github.com/brennanMKE/BeerMeWebsite/internal/legacy"
	"github.com/brennanMKE/BeerMeWebsite/internal/locations"
	"github.com/brennanMKE/BeerMeWebsite/internal/mcpserver"
	"github.com/brennanMKE/BeerMeWebsite/internal/operations"
	"github.com/brennanMKE/BeerMeWebsite/internal/social"
	"github.com/brennanMKE/BeerMeWebsite/internal/testdb"
)

// fakeSessions stands in for Portiko: X-Test-Session names the signed-in
// organizer's id.
type fakeSessions struct {
	pool *pgxpool.Pool
	base string
}

func (f fakeSessions) Optional(next http.Handler) http.Handler { return next }

func (f fakeSessions) SessionOrganizer(r *http.Request) (*auth.Organizer, int, string) {
	id := r.Header.Get("X-Test-Session")
	if id == "" {
		return nil, 401, "not signed in"
	}
	var o auth.Organizer
	err := f.pool.QueryRow(r.Context(), `SELECT id, email, display_name, is_admin FROM organizers
		WHERE id = $1 AND disabled_at IS NULL`, id).Scan(&o.ID, &o.Email, &o.DisplayName, &o.IsAdmin)
	if err != nil {
		return nil, 403, "not an organizer"
	}
	return &o, 0, ""
}

func (f fakeSessions) SameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	return o == "" || o == f.base
}

type harness struct {
	t       *testing.T
	pool    *pgxpool.Pool
	srv     *httptest.Server
	reg     *apiv1.Registry
	keys    *apikeys.Store
	adminID string // an admin organizer
	orgID   string // an organizer who is not an admin
	log     *bytes.Buffer
	social  *social.Service
}

// setup imports the real old events.json and serves /api/v1, /mcp and
// /admin/mcp, with sessions faked and no rate limits.
func setup(t *testing.T) *harness {
	t.Helper()
	pool := testdb.New(t)
	ctx := context.Background()
	logBuf := &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(logBuf, nil))
	store := &locations.Store{Pool: pool}
	as := &assets.Service{Provider: memory.New(), Template: bucket.Baseline("https://x"), Prefix: "beerme-test-",
		Images: assets.ImageConfig(), Cache: assets.NewCache(), Locations: store, Pool: pool}
	if err := legacy.Import(ctx, pool, as, "../admin/testdata/old", slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, pool: pool, log: logBuf}
	for _, o := range []struct {
		id    *string
		email string
		admin bool
	}{{&h.adminID, "boss@example.com", true}, {&h.orgID, "helper@example.com", false}} {
		if err := pool.QueryRow(ctx, `INSERT INTO organizers (subject, email, display_name, is_admin) VALUES ($1, $1, $2, $3) RETURNING id`,
			o.email, strings.Split(o.email, "@")[0], o.admin).Scan(o.id); err != nil {
			t.Fatal(err)
		}
	}
	srv := httptest.NewUnstartedServer(nil)
	base := "http://" + srv.Listener.Addr().String()
	h.keys = &apikeys.Store{Pool: pool}
	site := &api.Site{Store: store, BaseURL: base, Now: time.Now}
	deps := &apiv1.Deps{BaseURL: base, Keys: h.keys, Sessions: fakeSessions{pool, base}}
	sealer, _ := social.NewSealer(bytes.Repeat([]byte{5}, 32))
	h.social = &social.Service{Pool: pool, Store: store, BaseURL: base, Sealer: sealer, DryRun: true, Log: log}
	reg, extra := operations.Build(operations.Deps{Site: site, Keys: h.keys, BaseURL: base, Log: log, Social: h.social,
		Admin: &admin.Service{Pool: pool, Store: store, Assets: as, BaseURL: base, Hooks: h.social}}, nil)
	deps.Extra = extra
	h.reg = reg
	mux := http.NewServeMux()
	apiv1.Mount(mux, apiv1.NewRouter(reg, deps))
	mcpserver.Mount(mux, mcpserver.PublicPath, mcpserver.Public(reg, nil, log))
	mcpserver.Mount(mux, mcpserver.AdminPath, mcpserver.Admin(reg, deps, log))
	srv.Config.Handler = mux
	srv.Start()
	t.Cleanup(srv.Close)
	h.srv = srv
	return h
}

func mustOrganizer(t *testing.T, h *harness, id string) *auth.Organizer {
	t.Helper()
	var o auth.Organizer
	if err := h.pool.QueryRow(context.Background(), `SELECT id, email, is_admin FROM organizers WHERE id = $1`, id).
		Scan(&o.ID, &o.Email, &o.IsAdmin); err != nil {
		t.Fatal(err)
	}
	return &o
}

// key makes an API key for an organizer.
func (h *harness) key(orgID string, in apikeys.NewKey) string {
	h.t.Helper()
	if in.Name == "" {
		in.Name = "test " + time.Now().Format(time.RFC3339Nano)
	}
	_, secret, err := h.keys.Create(context.Background(), mustOrganizer(h.t, h, orgID), in)
	if err != nil {
		h.t.Fatal(err)
	}
	return secret
}

type resp struct {
	Code int
	Body []byte
	Hdr  http.Header
}

func (r resp) json(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.Body, v); err != nil {
		t.Fatalf("decode %d %s: %v", r.Code, r.Body, err)
	}
}

// problem is the error envelope.
type problem struct {
	Error struct {
		Code    string            `json:"code"`
		Message string            `json:"message"`
		Fields  map[string]string `json:"fields"`
	} `json:"error"`
}

func (r resp) problem(t *testing.T) problem {
	var p problem
	r.json(t, &p)
	return p
}

// do calls the server. auth is "" (anonymous), "session:<organizer id>" or
// an API key.
func (h *harness) do(method, path, authz string, body any) resp {
	h.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, h.srv.URL+path, rd)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if id, ok := strings.CutPrefix(authz, "session:"); ok {
		req.Header.Set("X-Test-Session", id)
	} else if authz != "" {
		req.Header.Set("Authorization", "Bearer "+authz)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return resp{Code: res.StatusCode, Body: b, Hdr: res.Header}
}

// rpc posts one JSON-RPC request to an MCP endpoint.
func (h *harness) rpc(path, key, method string, params any) (map[string]any, resp) {
	h.t.Helper()
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	req, _ := http.NewRequest("POST", h.srv.URL+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", "2025-06-18")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	r := resp{Code: res.StatusCode, Body: body, Hdr: res.Header}
	var out map[string]any
	if res.StatusCode == 200 {
		r.json(h.t, &out)
	}
	return out, r
}

func initParams() map[string]any {
	return map[string]any{"protocolVersion": "2025-06-18", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "test", "version": "1"}}
}

// tools lists an MCP endpoint's tool names.
func (h *harness) tools(path, key string) ([]string, int) {
	h.t.Helper()
	out, r := h.rpc(path, key, "tools/list", map[string]any{})
	if r.Code != 200 {
		h.t.Fatalf("tools/list %s = %d %s", path, r.Code, r.Body)
	}
	var names []string
	for _, tl := range out["result"].(map[string]any)["tools"].([]any) {
		names = append(names, tl.(map[string]any)["name"].(string))
	}
	b, _ := json.Marshal(out["result"])
	// MCP_TOOLS_DUMP=dir writes each list there, to read or measure.
	if dir := os.Getenv("MCP_TOOLS_DUMP"); dir != "" {
		os.WriteFile(filepath.Join(dir, strings.Trim(strings.ReplaceAll(path, "/", "-"), "-")+"-"+strconv.Itoa(len(names))+".json"), r.Body, 0o644)
	}
	return names, len(b)
}

// call runs a tool and returns its text and whether it was an error.
func (h *harness) call(path, key, tool string, args any) (string, bool) {
	h.t.Helper()
	out, r := h.rpc(path, key, "tools/call", map[string]any{"name": tool, "arguments": args})
	if r.Code != 200 {
		h.t.Fatalf("tools/call %s = %d %s", tool, r.Code, r.Body)
	}
	res, ok := out["result"].(map[string]any)
	if !ok {
		h.t.Fatalf("tools/call %s: %s", tool, r.Body)
	}
	isErr, _ := res["isError"].(bool)
	text := res["content"].([]any)[0].(map[string]any)["text"].(string)
	return text, isErr
}
