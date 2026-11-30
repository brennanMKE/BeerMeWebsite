// Package mcpserver serves the operation registry (internal/apiv1) as two
// MCP servers (docs/mcp.md), both stateless Streamable HTTP answering in
// JSON:
//
//   - /mcp, public: no key, the read-only public operations, behind the
//     same per-IP budget as the public REST API.
//   - /admin/mcp: a bearer API key, behind the same per-key budget and
//     failed-attempt limit as /api/v1/admin/. The tool list is the
//     operations the key's scopes allow; each distinct scope set gets one
//     cached server.
//
// Every tool is an operation: its name is the operationId, and a call runs
// the operation's own Decode and Registry.Invoke in process, so REST and
// MCP share validation, rules and the error envelope. Tools carry short
// descriptions and no output schema, and answer with compact JSON, to keep
// tools/list and results cheap for a model; the guide tool holds the
// longer docs.
package mcpserver

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"

	"github.com/google/jsonschema-go/jsonschema"
	sdkauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/brennanMKE/BeerMeWebsite/internal/apierr"
	"github.com/brennanMKE/BeerMeWebsite/internal/apiv1"
	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
)

// Paths.
const (
	PublicPath = "/mcp"
	AdminPath  = "/admin/mcp"
)

const publicInstructions = `Read-only information about Beer Beer Beer Me's monthly socials (location "sf" is SF Beer, San Francisco): ` +
	`the next event, upcoming and past ones, the bars, and the calendar and feed links. No key needed. ` +
	`Times are in the location's time zone. Link people to each event's url. Call guide for more (topics: feeds, times).`

const adminInstructions = `Beer Beer Beer Me organizer tools for location events, venues, images and organizers. ` +
	`The tools listed are the ones this API key's scopes allow; whoami shows them. ` +
	`Lists are compact unless detail=true, and page with cursor. ` +
	`A description starting PUBLIC changes what the public sees at once, and DESTRUCTIVE cannot be undone: confirm with the person before calling either. ` +
	`Before publishing, duplicating or uploading for the first time, read guide (topics: publishing, duplicate, times, images, errors).`

// Mount registers h at path for the methods Streamable HTTP uses.
func Mount(mux interface{ Handle(string, http.Handler) }, path string, h http.Handler) {
	for _, m := range []string{http.MethodPost, http.MethodGet, http.MethodDelete} {
		mux.Handle(m+" "+path, h)
	}
}

func streamOptions(log *slog.Logger) *mcp.StreamableHTTPOptions {
	return &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
		// Apache proxies with the public Host header, which the SDK's
		// DNS-rebinding guard would refuse. No cookie authenticates either
		// endpoint, so rebinding gains an attacker nothing.
		DisableLocalhostProtection:   true,
		MaxRequestBodyBytes:          apiv1.MaxBodyBytes,
		PropagateRequestCancellation: true,
		Logger:                       log,
	}
}

// quiet keeps the SDK's warnings and drops its per-request INFO lines.
func quiet(log *slog.Logger) *slog.Logger {
	if log == nil {
		log = slog.Default()
	}
	return slog.New(warnAndAbove{log.Handler()})
}

// Public is the /mcp handler: every public operation as a tool.
func Public(reg *apiv1.Registry, limit *apiv1.Limiter, log *slog.Logger) http.Handler {
	reg.Freeze()
	log = quiet(log)
	s := mcp.NewServer(&mcp.Implementation{Name: "beerme", Title: "Beer Beer Beer Me", Version: reg.Version},
		&mcp.ServerOptions{Instructions: publicInstructions, Logger: log})
	for _, op := range reg.Operations() {
		if op.OnPublicMCP() {
			s.AddTool(Tool(op), handler(reg, op))
		}
	}
	stream := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, streamOptions(log))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if wait, ok := limit.Allow("ip:" + apiv1.ClientIP(r)); !ok {
			apiv1.WriteError(w, apierr.RateLimited(wait))
			return
		}
		stream.ServeHTTP(w, r)
	})
}

const extraPrincipal = "principal"

// Admin is the /admin/mcp handler.
func Admin(reg *apiv1.Registry, d *apiv1.Deps, log *slog.Logger) http.Handler {
	reg.Freeze()
	log = quiet(log)
	var servers sync.Map // scope-set key -> *mcp.Server
	serverFor := func(r *http.Request) *mcp.Server {
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			return nil
		}
		key := scopeKey(p)
		if s, ok := servers.Load(key); ok {
			return s.(*mcp.Server)
		}
		s := mcp.NewServer(&mcp.Implementation{Name: "beerme-admin", Title: "Beer Beer Beer Me organizers", Version: reg.Version},
			&mcp.ServerOptions{Instructions: adminInstructions, Logger: log})
		for _, op := range reg.Operations() {
			if op.OnAdminMCP() && apiv1.Allowed(op, p) {
				s.AddTool(Tool(op), handler(reg, op))
			}
		}
		got, _ := servers.LoadOrStore(key, s)
		return got.(*mcp.Server)
	}
	stream := mcp.NewStreamableHTTPHandler(serverFor, streamOptions(log))
	// The SDK's bearer check hands the caller to each tool call (req.Extra)
	// from what KeyPrincipal already resolved; the key is looked up once.
	bearer := sdkauth.RequireBearerToken(func(_ context.Context, _ string, r *http.Request) (*sdkauth.TokenInfo, error) {
		p, ok := auth.PrincipalFrom(r.Context())
		if !ok {
			return nil, sdkauth.ErrInvalidToken
		}
		return &sdkauth.TokenInfo{Scopes: p.Scopes, UserID: "key:" + p.KeyID, Expiration: *p.ExpiresAt,
			Extra: map[string]any{extraPrincipal: p}}, nil
	}, nil)(stream)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, e := d.KeyPrincipal(r, "mcp")
		if e != nil {
			apiv1.WriteError(w, e)
			return
		}
		bearer.ServeHTTP(w, r.WithContext(auth.WithPrincipal(r.Context(), p)))
	})
}

// scopeKey groups callers who see the same tools.
func scopeKey(p *auth.Principal) string {
	s := slices.Clone(p.Scopes)
	slices.Sort(s)
	k := strings.Join(slices.Compact(s), ",")
	if p.Organizer.IsAdmin {
		k += "|admin"
	}
	return k
}

// Tool is op as an MCP tool: its name, one description, its input schema,
// and hints. No output schema: results are compact JSON text.
func Tool(op apiv1.Operation) *mcp.Tool {
	read := op.Method == http.MethodGet
	in := op.InputSchema()
	open(in)
	hints := &mcp.ToolAnnotations{ReadOnlyHint: read, IdempotentHint: read}
	if !read {
		// destructiveHint means something only on a tool that writes.
		destructive := op.Destructive
		hints.DestructiveHint = &destructive
	}
	return &mcp.Tool{Name: op.Name, Description: op.Describe(), InputSchema: in, Annotations: hints}
}

// open drops "additionalProperties": false from a tool's schema to keep
// tools/list small. Unknown arguments are still refused: Decode rejects
// them with a message that lists the ones the tool takes.
func open(s *jsonschema.Schema) {
	if s == nil {
		return
	}
	s.AdditionalProperties = nil
	for _, p := range s.Properties {
		open(p)
	}
	open(s.Items)
}

// handler runs op for one tools/call. Failures are tool errors whose text
// is the error envelope, so the model can read the message and fix the
// call.
func handler(reg *apiv1.Registry, op apiv1.Operation) mcp.ToolHandler {
	return func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		if op.Access != apiv1.Public {
			var p *auth.Principal
			if req.Extra != nil && req.Extra.TokenInfo != nil {
				p, _ = req.Extra.TokenInfo.Extra[extraPrincipal].(*auth.Principal)
			}
			if p == nil {
				return errorResult(apierr.Unauthorized("a valid API key is required")), nil
			}
			if !apiv1.Allowed(op, p) {
				return errorResult(apiv1.Refusal(op, p)), nil
			}
			ctx = auth.WithPrincipal(ctx, p)
		}
		var raw []byte
		if req.Params != nil {
			raw = req.Params.Arguments
		}
		in, err := op.Decode(raw)
		if err != nil {
			return errorResult(apierr.As(nil, op.Name, err)), nil
		}
		out, e := reg.Invoke(ctx, op, in, apiv1.Call{Transport: "mcp"})
		if e != nil {
			return errorResult(e), nil
		}
		b, err := json.Marshal(out)
		if err != nil {
			return errorResult(apierr.As(nil, op.Name, err)), nil
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil
	}
}

func errorResult(e *apierr.Error) *mcp.CallToolResult {
	b, _ := json.Marshal(e.Body())
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}
}

type warnAndAbove struct{ slog.Handler }

func (w warnAndAbove) Enabled(ctx context.Context, l slog.Level) bool {
	return l >= slog.LevelWarn && w.Handler.Enabled(ctx, l)
}

func (w warnAndAbove) WithAttrs(a []slog.Attr) slog.Handler {
	return warnAndAbove{w.Handler.WithAttrs(a)}
}

func (w warnAndAbove) WithGroup(n string) slog.Handler { return warnAndAbove{w.Handler.WithGroup(n)} }
