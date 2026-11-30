package apiv1

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/brennanMKE/BeerMeWebsite/internal/apierr"
	"github.com/brennanMKE/BeerMeWebsite/internal/apikeys"
	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
)

// Paths.
const (
	Prefix      = "/api/v1/"
	AdminPrefix = "/api/v1/admin/"
	OpenAPIPath = "/api/v1/openapi.json"
)

// CacheTTL is how long a public result is reused. Any admin change clears
// the cache at once.
const CacheTTL = 60 * time.Second

// Registry holds every operation, public and admin, in the order added.
type Registry struct {
	Version string
	Log     *slog.Logger // nil is slog.Default()

	ops    []Operation
	names  map[string]bool
	routes map[string]bool
	frozen bool

	mu    sync.Mutex
	gen   uint64
	cache map[string]cached
	now   func() time.Time
}

type cached struct {
	out     any
	expires time.Time
}

// NewRegistry returns an empty registry.
func NewRegistry(version string, log *slog.Logger) *Registry {
	return &Registry{Version: version, Log: log, names: map[string]bool{}, routes: map[string]bool{},
		cache: map[string]cached{}, now: time.Now}
}

func (r *Registry) log() *slog.Logger {
	if r.Log == nil {
		return slog.Default()
	}
	return r.Log
}

// Add registers ops. It panics on a wiring bug: see check.
func (r *Registry) Add(ops ...Operation) {
	for _, op := range ops {
		if err := r.check(op); err != nil {
			panic("apiv1: Add " + op.Name + ": " + err.Error())
		}
		r.names[op.Name] = true
		r.routes[op.Method+" "+op.Path] = true
		r.ops = append(r.ops, op)
	}
}

// check holds the rules that keep public and admin apart: a public
// operation is a GET outside /api/v1/admin/ with no scope, and every admin
// operation is under /api/v1/admin/, where a change needs a write scope.
func (r *Registry) check(op Operation) error {
	admin := strings.HasPrefix(op.Path, AdminPrefix)
	switch {
	case r.frozen:
		return fmt.Errorf("registry is frozen")
	case !op.Defined():
		return fmt.Errorf("not built with Define")
	case !nameRE.MatchString(op.Name):
		return fmt.Errorf("name must match %s", nameRE)
	case !strings.HasPrefix(op.Path, Prefix) || op.Path == OpenAPIPath:
		return fmt.Errorf("path %q must be under %s and not the OpenAPI document", op.Path, Prefix)
	case strings.TrimSpace(op.Summary) == "":
		return fmt.Errorf("summary is required")
	case r.names[op.Name]:
		return fmt.Errorf("duplicate name")
	case r.routes[op.Method+" "+op.Path]:
		return fmt.Errorf("duplicate route")
	case op.Status != 0 && (op.Status < 200 || op.Status > 299):
		return fmt.Errorf("status %d is not a success", op.Status)
	}
	switch op.Method {
	case http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodDelete:
	default:
		return fmt.Errorf("method %s is not used here", op.Method)
	}
	switch op.Access {
	case Public:
		switch {
		case op.Method != http.MethodGet:
			return fmt.Errorf("a public operation is a GET")
		case admin:
			return fmt.Errorf("a public operation is not under %s", AdminPrefix)
		case op.Scope != "" || op.Destructive || op.Multipart || op.NoMCP != "":
			return fmt.Errorf("a public operation takes no scope and is a read-only MCP tool")
		}
	case Scoped:
		switch {
		case !admin:
			return fmt.Errorf("an admin operation is under %s", AdminPrefix)
		case !apikeys.IsKnown(op.Scope):
			return fmt.Errorf("unknown scope %q", op.Scope)
		case op.Method != http.MethodGet && strings.HasSuffix(op.Scope, ":read"):
			return fmt.Errorf("a %s needs a write scope, not %s", op.Method, op.Scope)
		case op.AdminMCP:
			return fmt.Errorf("AdminMCP is for public operations")
		}
	case AnyCaller:
		if !admin || op.Method != http.MethodGet || op.Scope != "" {
			return fmt.Errorf("AnyCaller is for an admin GET with no scope (whoami)")
		}
	case SessionOnly:
		if !admin || op.Scope != "" {
			return fmt.Errorf("SessionOnly is for an admin operation with no scope")
		}
	default:
		return fmt.Errorf("unknown access")
	}
	return nil
}

// Freeze stops further Adds.
func (r *Registry) Freeze() { r.frozen = true }

// Operations returns the operations in Add order.
func (r *Registry) Operations() []Operation { return append([]Operation(nil), r.ops...) }

// Lookup finds an operation by name.
func (r *Registry) Lookup(name string) (Operation, bool) {
	for _, op := range r.ops {
		if op.Name == name {
			return op, true
		}
	}
	return Operation{}, false
}

// Allowed reports whether p may call op. organizers:admin also needs an
// admin organizer, whatever the key says.
func Allowed(op Operation, p *auth.Principal) bool {
	switch op.Access {
	case Public:
		return true
	case AnyCaller:
		return p != nil
	case SessionOnly:
		return p != nil && p.KeyID == ""
	}
	if p == nil || !apikeys.Satisfies(p.Scopes, op.Scope) {
		return false
	}
	return op.Scope != apikeys.OrganizersAdmin || p.Organizer.IsAdmin
}

// Refusal is why p may not call op.
func Refusal(op Operation, p *auth.Principal) *apierr.Error {
	switch {
	case op.Access == SessionOnly && op.SessionNote != "":
		return apierr.Forbidden("%s needs the browser session, not an API key. %s", op.Name, op.SessionNote)
	case op.Access == SessionOnly:
		return apierr.Forbidden("%s needs the browser session: API keys cannot manage API keys. Sign in at /admin/keys.", op.Name)
	case op.Scope == apikeys.OrganizersAdmin && !p.Organizer.IsAdmin:
		return apierr.Forbidden("%s is for admin organizers only.", op.Name)
	}
	return apierr.Forbidden("This key lacks the %s scope that %s needs. Make a key with it at /admin/keys.", op.Scope, op.Name)
}

// Call records how a call came in, for the log.
type Call struct {
	Transport string // "rest" or "mcp"
}

// Invoke runs op on in. It is the one call path: both REST and MCP use
// it. A public result is served from the cache when fresh; any successful
// admin change clears the cache, so the public API never shows stale data
// for longer than it takes to call again. Each call is logged once, with
// no key, IP or header.
func (r *Registry) Invoke(ctx context.Context, op Operation, in any, c Call) (any, *apierr.Error) {
	start := r.now()
	key := ""
	var gen uint64
	if op.Access == Public {
		if b, err := json.Marshal(in); err == nil {
			key = op.Name + "\x00" + string(b)
			r.mu.Lock()
			hit, ok := r.cache[key]
			gen = r.gen
			r.mu.Unlock()
			if ok && start.Before(hit.expires) {
				r.logCall(ctx, op, c, start, true, nil)
				return hit.out, nil
			}
		}
	}
	callCtx, cancel := ctx, context.CancelFunc(func() {})
	if op.Method != http.MethodGet {
		// A change that has started finishes, even if the client goes away.
		callCtx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	}
	out, err := op.Call(callCtx, in)
	cancel()
	var e *apierr.Error
	if err != nil {
		e = apierr.As(r.log(), op.Name, err)
	}
	switch {
	case e == nil && key != "":
		r.mu.Lock()
		if gen == r.gen {
			if len(r.cache) > 512 {
				r.cache = map[string]cached{}
			}
			r.cache[key] = cached{out: out, expires: start.Add(CacheTTL)}
		}
		r.mu.Unlock()
	case e == nil && op.Method != http.MethodGet:
		r.Invalidate()
	}
	r.logCall(ctx, op, c, start, false, e)
	return out, e
}

// Invalidate empties the public result cache.
func (r *Registry) Invalidate() {
	r.mu.Lock()
	r.gen++
	r.cache = map[string]cached{}
	r.mu.Unlock()
}

func (r *Registry) logCall(ctx context.Context, op Operation, c Call, start time.Time, hit bool, e *apierr.Error) {
	attrs := []any{"op", op.Name, "transport", c.Transport, "ms", r.now().Sub(start).Milliseconds()}
	if hit {
		attrs = append(attrs, "cached", true)
	}
	if p, ok := auth.PrincipalFrom(ctx); ok {
		attrs = append(attrs, "organizer", p.Organizer.ID, "via", p.Via)
		if p.KeyName != "" {
			attrs = append(attrs, "key", p.KeyName)
		}
	}
	if e != nil {
		attrs = append(attrs, "status", e.Status, "code", e.Code)
	}
	r.log().InfoContext(ctx, "api call", attrs...)
}
