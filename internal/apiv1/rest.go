package apiv1

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/brennanMKE/BeerMeWebsite/internal/apierr"
	"github.com/brennanMKE/BeerMeWebsite/internal/apikeys"
	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
)

// Sessions is the browser sign-in (auth.Auth).
type Sessions interface {
	Optional(next http.Handler) http.Handler
	SessionOrganizer(r *http.Request) (*auth.Organizer, int, string)
	SameOrigin(r *http.Request) bool
}

// KeyResolver finds the caller behind an API key (apikeys.Store).
type KeyResolver interface {
	Resolve(ctx context.Context, secret string) (*auth.Principal, error)
}

// Route is a route under /api/v1/ that is not an operation (the upload
// ticket endpoint), with its OpenAPI path item entry.
type Route struct {
	Method, Path string
	Handler      http.Handler
	Doc          map[string]any
}

// Deps is what the REST router and the admin MCP server need besides the
// registry.
type Deps struct {
	BaseURL  string
	Keys     KeyResolver
	Sessions Sessions // nil: API keys only
	// Limits: PublicLimit per IP (share it with /mcp), AdminLimit per key
	// or session (share it with /admin/mcp), AuthFailLimit per IP for
	// failed key checks. nil is unlimited, for tests.
	PublicLimit, AdminLimit, AuthFailLimit *Limiter
	Extra                                  []Route
}

// Methods are the ones Mount routes to the router.
var Methods = []string{http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodDelete, http.MethodOptions}

// Mount registers h for every method under Prefix on mux. A pattern with no
// method would conflict with the site's catch-all.
func Mount(mux interface{ Handle(string, http.Handler) }, h http.Handler) {
	for _, m := range Methods {
		mux.Handle(m+" "+Prefix, h)
	}
}

// NewRouter freezes reg and returns the /api/v1/ handler: the OpenAPI
// document, every operation, the extra routes, and JSON 404s and 405s.
func NewRouter(reg *Registry, d *Deps) http.Handler {
	reg.Freeze()
	doc, err := BuildOpenAPI(reg, d.BaseURL, d.Extra)
	if err != nil {
		panic("apiv1: OpenAPI: " + err.Error())
	}
	inner := http.NewServeMux()
	inner.HandleFunc("GET "+OpenAPIPath, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		cacheable(w, r, doc, "public, max-age=300")
	})
	for _, op := range reg.Operations() {
		if op.Access == Public {
			inner.Handle(op.Method+" "+op.Path, d.public(reg, op))
		} else {
			inner.Handle(op.Method+" "+op.Path, d.admin(reg, op))
		}
	}
	for _, x := range d.Extra {
		inner.Handle(x.Method+" "+x.Path, x.Handler)
	}
	inner.HandleFunc(Prefix, func(w http.ResponseWriter, r *http.Request) {
		public := !strings.HasPrefix(r.URL.Path, AdminPrefix)
		if public {
			w.Header().Set("Access-Control-Allow-Origin", "*")
		}
		var allow []string
		for _, m := range []string{http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodDelete} {
			probe := r.Clone(r.Context())
			probe.Method = m
			if _, pat := inner.Handler(probe); pat != "" && pat != Prefix {
				allow = append(allow, m)
			}
		}
		if r.Method == http.MethodOptions && public && len(allow) > 0 {
			w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "*")
			w.Header().Set("Access-Control-Max-Age", "86400")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if len(allow) > 0 {
			w.Header().Set("Allow", strings.Join(allow, ", "))
			WriteError(w, &apierr.Error{Status: http.StatusMethodNotAllowed, Code: apierr.CodeMethodNotAllowed,
				Message: r.URL.Path + " takes " + strings.Join(allow, ", ") + ", not " + r.Method + "."})
			return
		}
		WriteError(w, apierr.NotFound("endpoint "+r.URL.Path, "GET "+OpenAPIPath+" lists every endpoint"))
	})
	return inner
}

// public serves a read-only operation: per-IP limit, CORS *, cacheable.
func (d *Deps) public(reg *Registry, op Operation) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		if wait, ok := d.PublicLimit.Allow("ip:" + ClientIP(r)); !ok {
			WriteError(w, apierr.RateLimited(wait))
			return
		}
		in, e := bind(op, w, r)
		if e != nil {
			WriteError(w, e)
			return
		}
		out, e := reg.Invoke(r.Context(), op, in, Call{Transport: "rest"})
		if e != nil {
			WriteError(w, e)
			return
		}
		b, err := json.Marshal(out)
		if err != nil {
			WriteError(w, apierr.As(reg.log(), op.Name, err))
			return
		}
		cacheable(w, r, b, "public, max-age=60")
	})
}

// cacheable writes a JSON body with an ETag, answering 304 when the client
// has it.
func cacheable(w http.ResponseWriter, r *http.Request, body []byte, cc string) {
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:12]) + `"`
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", cc)
	h.Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Write(body)
}

// admin serves an organizer operation to an API key or a browser session.
func (d *Deps) admin(reg *Registry, op Operation) http.Handler {
	run := func(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
		if !Allowed(op, p) {
			WriteError(w, Refusal(op, p))
			return
		}
		r = r.WithContext(auth.WithPrincipal(r.Context(), p))
		in, e := bind(op, w, r)
		if e != nil {
			WriteError(w, e)
			return
		}
		out, e := reg.Invoke(r.Context(), op, in, Call{Transport: "rest"})
		if e != nil {
			WriteError(w, e)
			return
		}
		status := op.Status
		if status == 0 {
			status = http.StatusOK
		}
		writeJSON(w, status, out)
	}
	session := func(w http.ResponseWriter, r *http.Request) {
		o, status, msg := d.Sessions.SessionOrganizer(r)
		if o == nil {
			WriteError(w, apierr.FromStatus(status, msg))
			return
		}
		if r.Method != http.MethodGet && !d.Sessions.SameOrigin(r) {
			WriteError(w, apierr.Forbidden("A browser session can change things only from this site's own pages."))
			return
		}
		if wait, ok := d.AdminLimit.Allow("organizer:" + o.ID); !ok {
			WriteError(w, apierr.RateLimited(wait))
			return
		}
		run(w, r, &auth.Principal{Organizer: o, Scopes: apikeys.ForOrganizer(o.IsAdmin), Via: "session"})
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Header.Get("Authorization") != "" {
			p, e := d.KeyPrincipal(r, "api_key")
			if e != nil {
				WriteError(w, e)
				return
			}
			run(w, r, p)
			return
		}
		if d.Sessions == nil {
			WriteError(w, unauthorized("Send an API key: Authorization: Bearer bm_…"))
			return
		}
		d.Sessions.Optional(http.HandlerFunc(session)).ServeHTTP(w, r)
	})
}

func unauthorized(msg string) *apierr.Error { return apierr.Unauthorized(msg) }

// KeyPrincipal resolves the request's bearer API key, with the per-IP
// failed-attempt limit before the lookup and the per-key limit after it.
// via is recorded in the audit log ("api_key" or "mcp").
func (d *Deps) KeyPrincipal(r *http.Request, via string) (*auth.Principal, *apierr.Error) {
	ip := ClientIP(r)
	if wait, ok := d.AuthFailLimit.Peek("fail:" + ip); !ok {
		return nil, apierr.RateLimited(wait)
	}
	h := r.Header.Get("Authorization")
	secret, ok := strings.CutPrefix(h, "Bearer ")
	if !ok || !apikeys.LooksLikeKey(strings.TrimSpace(secret)) {
		d.AuthFailLimit.Allow("fail:" + ip)
		return nil, unauthorized("Send Authorization: Bearer bm_… with an API key from /admin/keys.")
	}
	p, err := d.Keys.Resolve(r.Context(), strings.TrimSpace(secret))
	if errors.Is(err, apikeys.ErrInvalid) {
		d.AuthFailLimit.Allow("fail:" + ip)
		return nil, unauthorized("That API key is not valid: it is unknown, revoked or expired, or its organizer was removed. Make a new one at /admin/keys.")
	}
	if err != nil {
		return nil, apierr.As(nil, "resolve key", err)
	}
	if wait, ok := d.AdminLimit.Allow("key:" + p.KeyID); !ok {
		return nil, apierr.RateLimited(wait)
	}
	p.Via = via
	return p, nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	var b bytes.Buffer
	if err := json.NewEncoder(&b).Encode(v); err != nil {
		WriteError(w, apierr.As(nil, "encode", err))
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	w.Write(b.Bytes())
}

// WriteError writes the error envelope, with Retry-After for a 429 or 503
// and WWW-Authenticate for a 401.
func WriteError(w http.ResponseWriter, e *apierr.Error) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Type", "application/json; charset=utf-8")
	if e.RetryAfter > 0 {
		h.Set("Retry-After", strconv.Itoa(int(math.Ceil(e.RetryAfter.Seconds()))))
	}
	if e.Status == http.StatusUnauthorized {
		h.Set("WWW-Authenticate", `Bearer realm="beerbeerbeer.me"`)
	}
	w.WriteHeader(e.Status)
	json.NewEncoder(w).Encode(e.Body())
}
