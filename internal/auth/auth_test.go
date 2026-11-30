package auth_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Kolonnade/Portiko/provider"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
	"github.com/brennanMKE/BeerMeWebsite/internal/config"
	"github.com/brennanMKE/BeerMeWebsite/internal/testdb"
)

func organizer(t *testing.T, pool *pgxpool.Pool, email string) (subject *string, admin bool, ok bool) {
	t.Helper()
	err := pool.QueryRow(context.Background(), `SELECT subject, is_admin FROM organizers WHERE lower(email) = $1`, email).Scan(&subject, &admin)
	return subject, admin, err == nil
}

func TestSignInRules(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	const admin = "boss@example.com"

	// Someone who is neither invited nor the admin signs in, but is not an organizer.
	if err := auth.SignIn(ctx, pool, admin, "sub-stranger", "Stranger@Example.com", "S"); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := organizer(t, pool, "stranger@example.com"); ok {
		t.Error("a stranger must not become an organizer")
	}

	// ADMIN_EMAIL becomes the first admin, matched case-insensitively.
	if err := auth.SignIn(ctx, pool, admin, "sub-boss", "Boss@Example.com", "Boss"); err != nil {
		t.Fatal(err)
	}
	if sub, isAdmin, ok := organizer(t, pool, admin); !ok || !isAdmin || sub == nil || *sub != "sub-boss" {
		t.Fatalf("admin row: ok=%v admin=%v subject=%v", ok, isAdmin, sub)
	}
	// Signing in again finds the same row by subject, even if the email changed.
	if err := auth.SignIn(ctx, pool, admin, "sub-boss", "new-address@example.com", ""); err != nil {
		t.Fatal(err)
	}
	var n int
	pool.QueryRow(ctx, `SELECT count(*) FROM organizers`).Scan(&n)
	if n != 1 {
		t.Errorf("organizers = %d, want 1", n)
	}

	// An invitation (a row with no subject) is claimed by the first sign-in with that email.
	if _, err := pool.Exec(ctx, `INSERT INTO organizers (email) VALUES ('helper@example.com')`); err != nil {
		t.Fatal(err)
	}
	if err := auth.SignIn(ctx, pool, admin, "sub-helper", "HELPER@example.com", "Helper"); err != nil {
		t.Fatal(err)
	}
	if sub, isAdmin, ok := organizer(t, pool, "helper@example.com"); !ok || isAdmin || sub == nil || *sub != "sub-helper" {
		t.Errorf("invited row: ok=%v admin=%v subject=%v", ok, isAdmin, sub)
	}
	// Another account with the same email cannot take an invitation that is already claimed.
	if err := auth.SignIn(ctx, pool, admin, "sub-impostor", "helper@example.com", ""); err != nil {
		t.Fatal(err)
	}
	if sub, _, _ := organizer(t, pool, "helper@example.com"); *sub != "sub-helper" {
		t.Error("a claimed invitation must keep its subject")
	}

	var audits int
	pool.QueryRow(ctx, `SELECT count(*) FROM audit_log`).Scan(&audits)
	if audits != 3 {
		t.Errorf("audit rows = %d, want 3 (admin created, admin sign-in, helper joined)", audits)
	}
	if err := auth.SignIn(ctx, pool, admin, "", "x@example.com", ""); err == nil {
		t.Error("a sign-in without a subject must fail")
	}
}

// TestRelyingParty runs the site's sign-in routes against a real Portiko
// provider on another origin.
func TestRelyingParty(t *testing.T) {
	pool, dsn := testdb.NewWithURL(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)

	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	if _, err := pool.Exec(ctx, `CREATE SCHEMA idp`); err != nil {
		t.Fatal(err)
	}
	provDB := dsn + sep + "search_path=idp"
	if _, err := provider.Migrate(ctx, provDB); err != nil {
		t.Fatal(err)
	}
	provSrv := httptest.NewUnstartedServer(nil)
	issuer := "http://localhost:" + strings.Split(provSrv.Listener.Addr().String(), ":")[1]
	prov, err := provider.New(ctx, &provider.Config{
		Issuer: issuer, DatabaseURL: provDB, ServiceName: "Accounts", WebAuthnRPID: "localhost",
		WebAuthnRPOrigins: []string{issuer}, CryptoKey: [32]byte{7, 7, 7}, DevInsecure: true,
	}, provider.Options{})
	if err != nil {
		t.Fatal(err)
	}
	provSrv.Config.Handler = prov.Handler()
	provSrv.Start()
	t.Cleanup(func() { provSrv.Close(); prov.Close() })

	site := httptest.NewUnstartedServer(nil)
	siteOrigin := "http://" + site.Listener.Addr().String()
	if err := prov.RegisterClient(ctx, provider.Client{
		ID: "www-test", Secret: "test-client-secret-0123456789", Audience: siteOrigin, DisplayName: "SF Beer",
		RedirectURIs: []string{siteOrigin + "/auth/callback"}, FirstParty: true,
	}); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{BaseURL: siteOrigin, CookieKey: strings.Repeat("k", 64),
		PortikoIssuer: issuer, PortikoClientID: "www-test", PortikoClientSecret: "test-client-secret-0123456789",
		AdminEmail: "boss@example.com"}
	a := auth.New(cfg, pool, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := a.Bind(ctx); err != nil {
		t.Fatalf("bind: %v", err)
	}
	mux := http.NewServeMux()
	a.Routes(mux)
	mux.Handle("GET /admin", a.Require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "admin page")
	})))
	site.Config.Handler = mux
	site.Start()
	t.Cleanup(site.Close)

	noFollow := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	do := func(method, path string, hdr map[string]string) *http.Response {
		t.Helper()
		req, _ := http.NewRequest(method, siteOrigin+path, nil)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		res, err := noFollow.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res
	}

	res := do("GET", "/auth/login?return_to=/admin", nil)
	if loc := res.Header.Get("Location"); res.StatusCode != 302 || !strings.HasPrefix(loc, issuer+"/oauth/authorize") || !strings.Contains(loc, "client_id=www-test") {
		t.Errorf("login = %d %q", res.StatusCode, loc)
	}
	// The provider accepts that request (it answers with its login page, not an error).
	if res2, err := noFollow.Get(res.Header.Get("Location")); err != nil || res2.StatusCode != 302 || !strings.Contains(res2.Header.Get("Location"), "/login") {
		t.Errorf("authorize at the provider: %v %v", err, res2)
	}
	if res := do("GET", "/admin", nil); res.StatusCode != 302 || !strings.HasPrefix(res.Header.Get("Location"), "/auth/login?return_to=") {
		t.Errorf("anonymous /admin = %d %q, want a redirect to sign in", res.StatusCode, res.Header.Get("Location"))
	}
	if res := do("POST", "/auth/backchannel", nil); res.StatusCode != 400 {
		t.Errorf("backchannel without a token = %d, want 400", res.StatusCode)
	}
	if res := do("POST", "/auth/logout", map[string]string{"Origin": "https://evil.example"}); res.StatusCode != 403 {
		t.Errorf("cross-site logout = %d, want 403", res.StatusCode)
	}
	if res := do("POST", "/auth/logout", map[string]string{"Origin": siteOrigin}); res.StatusCode != 302 {
		t.Errorf("same-site logout = %d, want a redirect", res.StatusCode)
	}
	req, _ := http.NewRequest("GET", siteOrigin+"/api/me", nil)
	me, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(me.Body)
	me.Body.Close()
	if !strings.Contains(string(b), `"signedIn":false`) || !strings.Contains(string(b), `"signInReady":true`) {
		t.Errorf("/api/me = %s", b)
	}
}

func TestDisabledAndUnavailable(t *testing.T) {
	pool := testdb.New(t)
	off := auth.New(&config.Config{BaseURL: "https://x.example", CookieKey: strings.Repeat("k", 64)}, pool,
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	mux := http.NewServeMux()
	off.Routes(mux)
	for path, want := range map[string]int{"/auth/login": 404, "/auth/callback": 404} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != want {
			t.Errorf("sign-in off: GET %s = %d, want %d", path, w.Code, want)
		}
	}
	unbound := auth.New(&config.Config{BaseURL: "https://x.example", CookieKey: strings.Repeat("k", 64),
		PortikoIssuer: "https://accounts.invalid", PortikoClientID: "c", PortikoClientSecret: strings.Repeat("s", 16)}, pool,
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	mux = http.NewServeMux()
	unbound.Routes(mux)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", "/auth/login", nil))
	if w.Code != 503 {
		t.Errorf("provider unreachable: /auth/login = %d, want 503", w.Code)
	}
}
