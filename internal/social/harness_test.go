package social

import (
	"bytes"
	"context"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Kolonnade/Poikile/bucket"
	"github.com/Kolonnade/Poikile/store/memory"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/brennanMKE/BeerMeWebsite/internal/admin"
	"github.com/brennanMKE/BeerMeWebsite/internal/assets"
	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
	"github.com/brennanMKE/BeerMeWebsite/internal/chapters"
	"github.com/brennanMKE/BeerMeWebsite/internal/legacy"
	"github.com/brennanMKE/BeerMeWebsite/internal/testdb"
)

// Every credential here is an obviously fake fixture. Nothing in these
// tests reaches a real network: Bluesky and Mastodon are httptest fakes.
const (
	fakeAppPassword = "fake-app-pass-word"
	fakeToken       = "fake-mastodon-token-abc"
)

type harness struct {
	t      *testing.T
	pool   *pgxpool.Pool
	s      *Service
	admin  *admin.Service
	ctx    context.Context // an admin organizer's browser session
	helper context.Context // an organizer who is not an admin
	slug   string
	chID   string
	clock  time.Time
	mu     sync.Mutex
	logs   *bytes.Buffer
}

func (h *harness) now() time.Time {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.clock
}

func (h *harness) advance(d time.Duration) {
	h.mu.Lock()
	h.clock = h.clock.Add(d)
	h.mu.Unlock()
}

// setup imports the old site's events and wires social posting into the
// admin service, as main does.
func setup(t *testing.T) *harness {
	t.Helper()
	pool := testdb.New(t)
	ctx := context.Background()
	store := &chapters.Store{Pool: pool}
	as := &assets.Service{Provider: memory.New(), Template: bucket.Baseline("https://x"), Prefix: "beerme-test-",
		Images: assets.ImageConfig(), Cache: assets.NewCache(), Chapters: store, Pool: pool}
	if err := legacy.Import(ctx, pool, as, "../admin/testdata/old", slog.New(slog.NewTextHandler(io.Discard, nil))); err != nil {
		t.Fatal(err)
	}
	sealer, _ := NewSealer(bytes.Repeat([]byte{3}, 32))
	h := &harness{t: t, pool: pool, slug: "sf", clock: time.Now(), logs: &bytes.Buffer{}}
	h.s = &Service{Pool: pool, Store: store, BaseURL: "https://www.beerbeerbeer.me", Sealer: sealer,
		Images: AssetImages{as}, Log: slog.New(slog.NewTextHandler(h.logs, nil)), Now: h.now}
	h.admin = &admin.Service{Pool: pool, Store: store, Assets: as, BaseURL: "https://www.beerbeerbeer.me", Hooks: h.s}
	if err := pool.QueryRow(ctx, `SELECT id FROM chapters WHERE slug = 'sf'`).Scan(&h.chID); err != nil {
		t.Fatal(err)
	}
	for _, o := range []struct {
		ctx   *context.Context
		email string
		admin bool
	}{{&h.ctx, "boss@example.com", true}, {&h.helper, "helper@example.com", false}} {
		var org auth.Organizer
		if err := pool.QueryRow(ctx, `INSERT INTO organizers (subject, email, is_admin) VALUES ($1, $1, $2) RETURNING id, email, is_admin`,
			o.email, o.admin).Scan(&org.ID, &org.Email, &org.IsAdmin); err != nil {
			t.Fatal(err)
		}
		*o.ctx = auth.WithOrganizer(ctx, &org)
	}
	return h
}

// connect saves a connection row directly, sealed, without a test.
func (h *harness) connect(network, account, service, secret string) {
	h.t.Helper()
	plain, _ := json.Marshal(credentials{Secret: secret})
	sealed, err := h.s.Sealer.Seal(plain, h.chID, network)
	if err != nil {
		h.t.Fatal(err)
	}
	if _, err := h.pool.Exec(context.Background(), `INSERT INTO social_connections (chapter_id, network, account, service, sealed)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT (chapter_id, network) DO UPDATE SET account = $3, service = $4, sealed = $5`,
		h.chID, network, account, service, sealed); err != nil {
		h.t.Fatal(err)
	}
	h.s.dropClients(h.chID, network)
}

// draft makes a draft event days from now at Crafty Fox-like new venue.
func (h *harness) draft(days int) admin.EventView {
	h.t.Helper()
	date := time.Now().AddDate(0, 0, days).Format("2006-01-02")
	v, err := h.admin.CreateEvent(h.ctx, h.slug, admin.EventInput{Date: &date,
		NewVenue: &admin.VenueInput{Name: "Crafty Fox", Address: "1700 Mission St, San Francisco"}})
	if err != nil {
		h.t.Fatal(err)
	}
	return v
}

func (h *harness) act(id, action string) {
	h.t.Helper()
	if _, err := h.admin.Transition(h.ctx, id, action); err != nil {
		h.t.Fatalf("%s: %v", action, err)
	}
}

func (h *harness) posts(eventID string) []PostView {
	h.t.Helper()
	ps, err := h.s.ListPosts(h.ctx, eventID)
	if err != nil {
		h.t.Fatal(err)
	}
	return ps
}

// live is the event's posts that are not cancelled, as "kind/network/state".
func (h *harness) live(eventID string) []string {
	var out []string
	for _, p := range h.posts(eventID) {
		if p.State != StateCancelled {
			out = append(out, p.Kind+"/"+p.Network+"/"+p.State)
		}
	}
	return out
}

func (h *harness) find(eventID, kind, network string, live bool) PostView {
	h.t.Helper()
	for _, p := range h.posts(eventID) {
		if p.Kind == kind && p.Network == network && (!live || p.State != StateCancelled) {
			return p
		}
	}
	h.t.Fatalf("no %s %s post", kind, network)
	return PostView{}
}

func (h *harness) exec(sql string, args ...any) {
	h.t.Helper()
	if _, err := h.pool.Exec(context.Background(), sql, args...); err != nil {
		h.t.Fatal(err)
	}
}

// photo uploads a small JPEG and sets it as the event's photo.
func (h *harness) photo(eventID string) {
	h.t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	for x := 0; x < 64; x++ {
		img.Set(x, x%48, color.RGBA{200, 120, 0, 255})
	}
	var buf bytes.Buffer
	jpeg.Encode(&buf, img, nil)
	im, err := h.admin.UploadImage(h.ctx, admin.Upload{Slug: h.slug, Filename: "fox.jpg", Alt: "The bar at Crafty Fox", Data: buf.Bytes()})
	if err != nil {
		h.t.Fatal(err)
	}
	if _, err := h.admin.UpdateEvent(h.ctx, eventID, admin.EventInput{PhotoID: &im.ID}); err != nil {
		h.t.Fatal(err)
	}
}

// due makes every scheduled post due now.
func (h *harness) due() {
	h.exec(`UPDATE social_posts SET scheduled_at = $1, next_attempt_at = $1 WHERE state = 'scheduled'`, h.now().Add(-time.Second))
}

func (h *harness) state(id string) (state string, attempts int, lastError string) {
	h.t.Helper()
	if err := h.pool.QueryRow(context.Background(), `SELECT state, attempts, last_error FROM social_posts WHERE id = $1`, id).
		Scan(&state, &attempts, &lastError); err != nil {
		h.t.Fatal(err)
	}
	return
}

var _ = pgx.ErrNoRows

// ---- fake networks

type fakeReq struct {
	Path, Auth, Key, ContentType string
	Body                         []byte
}

type fake struct {
	srv  *httptest.Server
	mu   sync.Mutex
	reqs []fakeReq
	// fail, when set, answers a path with a status before the normal handler.
	fail    map[string][]int
	records map[string]bool
	handle  func(w http.ResponseWriter, r *http.Request, body []byte)
}

func (f *fake) count(path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, r := range f.reqs {
		if r.Path == path {
			n++
		}
	}
	return n
}

func (f *fake) last(path string) fakeReq {
	f.mu.Lock()
	defer f.mu.Unlock()
	for i := len(f.reqs) - 1; i >= 0; i-- {
		if f.reqs[i].Path == path {
			return f.reqs[i]
		}
	}
	return fakeReq{}
}

func (f *fake) all() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.reqs)
}

func newFake(t *testing.T, handle func(f *fake, w http.ResponseWriter, r *http.Request, body []byte)) *fake {
	f := &fake{fail: map[string][]int{}, records: map[string]bool{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.reqs = append(f.reqs, fakeReq{r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Idempotency-Key"), r.Header.Get("Content-Type"), body})
		var status int
		if q := f.fail[r.URL.Path]; len(q) > 0 {
			status, f.fail[r.URL.Path] = q[0], q[1:]
		}
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if status != 0 {
			w.WriteHeader(status)
			io.WriteString(w, `{"error":"boom `+r.Header.Get("Authorization")+`"}`)
			return
		}
		handle(f, w, r, body)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

// fakePDS is a Bluesky PDS that takes fakeAppPassword.
func fakePDS(t *testing.T) *fake {
	return newFake(t, func(f *fake, w http.ResponseWriter, r *http.Request, body []byte) {
		switch r.URL.Path {
		case "/xrpc/com.atproto.server.createSession":
			if !strings.Contains(string(body), fakeAppPassword) {
				w.WriteHeader(401)
				io.WriteString(w, `{"error":"AuthenticationRequired","message":"Invalid identifier or password"}`)
				return
			}
			io.WriteString(w, `{"accessJwt":"acc","refreshJwt":"ref","did":"did:plc:fake","handle":"sf.beerbeerbeer.me"}`)
		case "/xrpc/com.atproto.repo.getRecord":
			f.mu.Lock()
			has := f.records[r.URL.Query().Get("rkey")]
			f.mu.Unlock()
			if !has {
				w.WriteHeader(400)
				io.WriteString(w, `{"error":"RecordNotFound"}`)
				return
			}
			io.WriteString(w, `{"uri":"at://did:plc:fake/app.bsky.feed.post/`+r.URL.Query().Get("rkey")+`"}`)
		case "/xrpc/com.atproto.repo.uploadBlob":
			io.WriteString(w, `{"blob":{"$type":"blob","ref":{"$link":"blobcid"},"mimeType":"image/jpeg","size":10}}`)
		case "/xrpc/com.atproto.repo.createRecord":
			var in struct{ RKey string }
			json.Unmarshal(body, &in)
			f.mu.Lock()
			f.records[in.RKey] = true
			f.mu.Unlock()
			io.WriteString(w, `{"uri":"at://did:plc:fake/app.bsky.feed.post/`+in.RKey+`","cid":"cid"}`)
		default:
			w.WriteHeader(404)
		}
	})
}

// fakeMastodon is an instance that takes fakeToken.
func fakeMastodon(t *testing.T) *fake {
	return newFake(t, func(f *fake, w http.ResponseWriter, r *http.Request, body []byte) {
		if r.Header.Get("Authorization") != "Bearer "+fakeToken {
			w.WriteHeader(401)
			io.WriteString(w, `{"error":"The access token is invalid"}`)
			return
		}
		switch r.URL.Path {
		case "/api/v1/accounts/verify_credentials":
			io.WriteString(w, `{"acct":"sfbeer","url":"https://x/@sfbeer"}`)
		case "/api/v2/media":
			io.WriteString(w, `{"id":"m1"}`)
		case "/api/v1/statuses":
			io.WriteString(w, `{"id":"109","url":"`+f.srv.URL+`/@sfbeer/109","uri":"x"}`)
		default:
			w.WriteHeader(404)
		}
	})
}
