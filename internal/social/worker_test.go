package social

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/brennanMKE/BeerMeWebsite/internal/admin"
)

func (h *harness) tick() int {
	h.t.Helper()
	n, err := h.s.Tick(context.Background())
	if err != nil {
		h.t.Fatal(err)
	}
	return n
}

// published makes an event with a photo, publishes it with both networks
// connected to the fakes, and makes its announcements due.
func (h *harness) published(pds, masto *fake) admin.EventView {
	h.t.Helper()
	h.connect(Bluesky, "sf.beerbeerbeer.me", pds.srv.URL, fakeAppPassword)
	h.connect(Mastodon, masto.srv.URL, "", fakeToken)
	ev := h.draft(10)
	h.photo(ev.ID)
	h.act(ev.ID, admin.Publish)
	h.exec(`UPDATE social_posts SET scheduled_at = $2, next_attempt_at = $2 WHERE event_id = $1 AND kind = 'announce'`,
		ev.ID, h.now().Add(-time.Second))
	return ev
}

func TestWorkerDryRun(t *testing.T) {
	h := setup(t)
	pds, masto := fakePDS(t), fakeMastodon(t)
	ev := h.published(pds, masto)
	h.s.DryRun = true
	if n := h.tick(); n != 2 {
		t.Fatalf("dry run finished %d posts, want the 2 due announcements", n)
	}
	if pds.all() != 0 || masto.all() != 0 {
		t.Errorf("dry run called the networks: %d bluesky, %d mastodon", pds.all(), masto.all())
	}
	for _, n := range Networks {
		p := h.find(ev.ID, Announce, n, true)
		if p.State != StateSent || !p.DryRun || p.RemoteURL != "" || p.SentAt == nil {
			t.Errorf("%s: %+v", n, p)
		}
	}
	if !strings.Contains(h.logs.String(), "social dry run: would post") || !strings.Contains(h.logs.String(), "SF Beer this month") {
		t.Errorf("dry run log: %s", h.logs)
	}
	if strings.Contains(h.logs.String(), fakeAppPassword) || strings.Contains(h.logs.String(), fakeToken) {
		t.Error("a credential reached the log")
	}
	// The reminders are not due yet; a second tick sends nothing more.
	if n := h.tick(); n != 0 {
		t.Errorf("second tick finished %d", n)
	}
	// The dry-run announcement counts as sent: cancelling now writes the
	// cancellation posts.
	h.act(ev.ID, admin.Cancel)
	eq(t, "after cancel", h.live(ev.ID), []string{"announce/bluesky/sent", "announce/mastodon/sent",
		"cancelled/bluesky/scheduled", "cancelled/mastodon/scheduled"})
}

func TestWorkerSends(t *testing.T) {
	h := setup(t)
	pds, masto := fakePDS(t), fakeMastodon(t)
	ev := h.published(pds, masto)
	if n := h.tick(); n != 2 {
		t.Fatalf("sent %d", n)
	}
	b := h.find(ev.ID, Announce, Bluesky, true)
	m := h.find(ev.ID, Announce, Mastodon, true)
	if b.State != StateSent || !strings.HasPrefix(b.RemoteID, "at://did:plc:fake/app.bsky.feed.post/") ||
		!strings.HasPrefix(b.RemoteURL, "https://bsky.app/profile/sf.beerbeerbeer.me/post/") || b.DryRun {
		t.Errorf("bluesky: %+v", b)
	}
	if m.State != StateSent || m.RemoteID != "109" || m.RemoteURL != masto.srv.URL+"/@sfbeer/109" {
		t.Errorf("mastodon: %+v", m)
	}

	// Bluesky: the photo with its alt text, link and hashtag facets.
	var rec struct {
		RKey   string
		Record struct {
			Text   string
			Facets []struct {
				Features []struct {
					Type string `json:"$type"`
					URI  string
					Tag  string
				}
			}
			Embed struct {
				Type   string `json:"$type"`
				Images []struct{ Alt string }
			}
		}
	}
	json.Unmarshal(pds.last("/xrpc/com.atproto.repo.createRecord").Body, &rec)
	if rec.Record.Text != b.Body || rec.Record.Embed.Type != "app.bsky.embed.images" || len(rec.Record.Embed.Images) != 1 ||
		rec.Record.Embed.Images[0].Alt != "The bar at Crafty Fox" {
		t.Errorf("bluesky record: %+v", rec.Record)
	}
	var link, tags []string
	for _, f := range rec.Record.Facets {
		for _, x := range f.Features {
			if x.URI != "" {
				link = append(link, x.URI)
			}
			if x.Tag != "" {
				tags = append(tags, x.Tag)
			}
		}
	}
	if len(link) != 1 || link[0] != "https://www.beerbeerbeer.me/sf/#event-"+ev.ID || strings.Join(tags, " ") != "sanfrancisco swiftlang" {
		t.Errorf("facets: links %v tags %v", link, tags)
	}
	if up := pds.last("/xrpc/com.atproto.repo.uploadBlob"); up.ContentType != "image/jpeg" || len(up.Body) == 0 {
		t.Errorf("uploadBlob: %+v", up.ContentType)
	}

	// Mastodon: the image with its alt text, then the status with the row's
	// idempotency key.
	var key string
	h.pool.QueryRow(h.ctx, `SELECT idempotency_key::text FROM social_posts WHERE id = $1`, m.ID).Scan(&key)
	st := masto.last("/api/v1/statuses")
	var status struct {
		Status   string
		MediaIDs []string `json:"media_ids"`
	}
	json.Unmarshal(st.Body, &status)
	if st.Key != key || status.Status != m.Body || len(status.MediaIDs) != 1 {
		t.Errorf("status: key %q (want %q) %+v", st.Key, key, status)
	}
	if media := masto.last("/api/v2/media"); !strings.Contains(string(media.Body), "The bar at Crafty Fox") {
		t.Error("the media upload has no alt text")
	}

	// Sent posts are never sent again.
	before := pds.count("/xrpc/com.atproto.repo.createRecord") + masto.count("/api/v1/statuses")
	h.exec(`UPDATE social_posts SET scheduled_at = now() - interval '1 hour', next_attempt_at = NULL WHERE event_id = $1`, ev.ID)
	h.tick()
	if pds.count("/xrpc/com.atproto.repo.createRecord")+masto.count("/api/v1/statuses") != before+2 {
		// the two reminders, now due, go; the announcements do not go again
		t.Errorf("posts after a second tick: %d, want %d", pds.count("/xrpc/com.atproto.repo.createRecord")+masto.count("/api/v1/statuses"), before+2)
	}
	h.tick()
	if n := pds.count("/xrpc/com.atproto.repo.createRecord") + masto.count("/api/v1/statuses"); n != before+2 {
		t.Errorf("a third tick posted again: %d", n)
	}
}

func TestWorkerRetriesWithBackoff(t *testing.T) {
	h := setup(t)
	pds, masto := fakePDS(t), fakeMastodon(t)
	ev := h.published(pds, masto)
	masto.fail["/api/v1/statuses"] = []int{503, 502}
	h.tick()
	m := h.find(ev.ID, Announce, Mastodon, true)
	state, attempts, lastErr := h.state(m.ID)
	if state != StateScheduled || attempts != 1 || !strings.Contains(lastErr, "503") || strings.Contains(lastErr, fakeToken) {
		t.Fatalf("after a 503: %s %d %q", state, attempts, lastErr)
	}
	// Not before the backoff.
	h.tick()
	if _, attempts, _ = h.state(m.ID); attempts != 1 {
		t.Errorf("retried before the backoff: %d attempts", attempts)
	}
	h.advance(Backoff(1) + time.Second)
	h.tick()
	if state, attempts, _ = h.state(m.ID); state != StateScheduled || attempts != 2 {
		t.Errorf("after a 502: %s %d", state, attempts)
	}
	h.advance(Backoff(2) + time.Second)
	h.tick()
	if state, attempts, lastErr = h.state(m.ID); state != StateSent || attempts != 3 || lastErr != "" {
		t.Errorf("third try: %s %d %q", state, attempts, lastErr)
	}
	// Every attempt carried the same Idempotency-Key.
	keys := map[string]bool{}
	masto.mu.Lock()
	for _, r := range masto.reqs {
		if r.Path == "/api/v1/statuses" {
			keys[r.Key] = true
		}
	}
	masto.mu.Unlock()
	if len(keys) != 1 {
		t.Errorf("idempotency keys across retries: %v", keys)
	}
}

func TestWorkerFailures(t *testing.T) {
	h := setup(t)
	pds, masto := fakePDS(t), fakeMastodon(t)
	ev := h.published(pds, masto)
	// A refused token is permanent: failed at once, with no secret in the error.
	h.connect(Mastodon, masto.srv.URL, "", "wrong-token-xyz")
	// A Bluesky outage that outlasts every attempt fails after MaxAttempts.
	pds.fail["/xrpc/com.atproto.repo.createRecord"] = []int{500, 500, 500, 500}
	h.tick()
	m := h.find(ev.ID, Announce, Mastodon, true)
	state, attempts, lastErr := h.state(m.ID)
	if state != StateFailed || attempts != 1 || strings.Contains(lastErr, "wrong-token-xyz") {
		t.Errorf("bad token: %s %d %q", state, attempts, lastErr)
	}
	b := h.find(ev.ID, Announce, Bluesky, true)
	for i := 1; i < MaxAttempts; i++ {
		h.advance(Backoff(i) + time.Second)
		h.tick()
	}
	if state, attempts, _ = h.state(b.ID); state != StateFailed || attempts != MaxAttempts {
		t.Errorf("after %d server errors: %s %d", MaxAttempts, state, attempts)
	}
	// Send now retries a failed post from the start.
	if p, err := h.s.SendPost(h.ctx, b.ID); err != nil || p.State != StateScheduled || p.Attempts != 0 {
		t.Errorf("send now on failed: %+v %v", p, err)
	}
	h.tick()
	if state, _, _ = h.state(b.ID); state != StateSent {
		t.Errorf("resent: %s", state)
	}
	// A post whose event was unpublished behind its back is dropped, not sent.
	h.exec(`UPDATE social_posts SET scheduled_at = now() - interval '1 minute', next_attempt_at = NULL WHERE kind = 'reminder'`)
	h.exec(`UPDATE events SET status = 'draft' WHERE id = $1`, ev.ID)
	before := pds.count("/xrpc/com.atproto.repo.createRecord")
	h.tick()
	if pds.count("/xrpc/com.atproto.repo.createRecord") != before {
		t.Error("a post for a draft event went out")
	}
	r := h.find(ev.ID, Reminder, Bluesky, false)
	if state, _, lastErr = h.state(r.ID); state != StateCancelled || !strings.Contains(lastErr, "draft") {
		t.Errorf("reminder for a draft: %s %q", state, lastErr)
	}
}

// Two workers at once never send the same row twice.
func TestWorkerNoDoubleSend(t *testing.T) {
	h := setup(t)
	pds, masto := fakePDS(t), fakeMastodon(t)
	h.published(pds, masto)
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			h.s.Tick(context.Background())
		}()
	}
	wg.Wait()
	if n := pds.count("/xrpc/com.atproto.repo.createRecord"); n != 1 {
		t.Errorf("bluesky createRecord %d times", n)
	}
	if n := masto.count("/api/v1/statuses"); n != 1 {
		t.Errorf("mastodon statuses %d times", n)
	}
}

// A crash between claiming and recording leaves a row in sending. On start
// it is retried where the network recognizes the first attempt, and failed
// for a person to check where it might not.
func TestWorkerCrashRecovery(t *testing.T) {
	h := setup(t)
	pds, masto := fakePDS(t), fakeMastodon(t)
	ev := h.published(pds, masto)
	b := h.find(ev.ID, Announce, Bluesky, true)
	m := h.find(ev.ID, Announce, Mastodon, true)
	// The Bluesky post had gone out before the crash; the Mastodon one was
	// claimed over an hour ago.
	var created time.Time
	var key string
	h.pool.QueryRow(h.ctx, `SELECT created_at, idempotency_key::text FROM social_posts WHERE id = $1`, b.ID).Scan(&created, &key)
	pds.records[RecordKey(created, key)] = true
	h.exec(`UPDATE social_posts SET state = 'sending', attempts = 1, claimed_at = now() WHERE id = $1`, b.ID)
	h.exec(`UPDATE social_posts SET state = 'sending', attempts = 1, claimed_at = now() - interval '2 hours' WHERE id = $1`, m.ID)

	// While a row is sending, the worker leaves it alone.
	if n := h.tick(); n != 0 {
		t.Errorf("tick took %d sending rows", n)
	}
	n, err := h.s.Recover(context.Background())
	if err != nil || n != 2 {
		t.Fatalf("recovered %d %v", n, err)
	}
	h.tick()
	if state, _, _ := h.state(b.ID); state != StateSent || pds.count("/xrpc/com.atproto.repo.createRecord") != 0 {
		t.Errorf("bluesky after recovery: %s, createRecord %d (the record already existed)", state, pds.count("/xrpc/com.atproto.repo.createRecord"))
	}
	if p := h.find(ev.ID, Announce, Bluesky, true); !strings.HasSuffix(p.RemoteID, "/"+RecordKey(created, key)) {
		t.Errorf("remote id %q", p.RemoteID)
	}
	if state, _, lastErr := h.state(m.ID); state != StateFailed || !strings.Contains(lastErr, "Check the account") || masto.count("/api/v1/statuses") != 0 {
		t.Errorf("mastodon after recovery: %s %q", state, lastErr)
	}
}

func TestWorkerPaused(t *testing.T) {
	h := setup(t)
	pds, masto := fakePDS(t), fakeMastodon(t)
	ev := h.published(pds, masto)
	h.s.SetPaused(h.ctx, true)
	if n := h.tick(); n != 0 || pds.all()+masto.all() != 0 {
		t.Errorf("paused: %d sent", n)
	}
	h.s.SetPaused(h.ctx, false)
	h.s.EnvPaused = true
	if n := h.tick(); n != 0 {
		t.Errorf("SOCIAL_PAUSED: %d sent", n)
	}
	h.s.EnvPaused = false
	if n := h.tick(); n != 2 {
		t.Errorf("resumed: %d sent", n)
	}
	_ = ev
}

// Save and test a connection against the fakes: the secret is sealed,
// never returned, and a refusal is a fixed message.
func TestConnections(t *testing.T) {
	h := setup(t)
	pds, masto := fakePDS(t), fakeMastodon(t)
	if _, err := h.s.SaveConnection(h.helper, h.slug, Bluesky, ConnectionInput{Account: "sf.beerbeerbeer.me", Secret: fakeAppPassword}); !isForbidden(err) {
		t.Errorf("a non-admin connected: %v", err)
	}
	v, err := h.s.SaveConnection(h.ctx, h.slug, Bluesky, ConnectionInput{Account: "@SF.beerbeerbeer.me", Secret: fakeAppPassword, Service: pds.srv.URL})
	if err != nil || !v.Connected || v.Status != "ok" || v.AccountName != "@sf.beerbeerbeer.me" || v.Account != "sf.beerbeerbeer.me" {
		t.Fatalf("bluesky: %+v %v", v, err)
	}
	v, err = h.s.SaveConnection(h.ctx, h.slug, Mastodon, ConnectionInput{Account: masto.srv.URL + "/", Secret: "wrong-token-xyz"})
	if err != nil || v.Status != "error" || !strings.Contains(v.LastError, "refused the access token") || strings.Contains(v.LastError, "wrong-token") {
		t.Fatalf("bad mastodon token: %+v %v", v, err)
	}
	// Saving again with no secret keeps the saved one; with the right one it works.
	if v, _ = h.s.SaveConnection(h.ctx, h.slug, Mastodon, ConnectionInput{Account: masto.srv.URL, Secret: fakeToken}); v.Status != "ok" ||
		!strings.HasPrefix(v.AccountName, "@sfbeer@127.0.0.1") {
		t.Errorf("mastodon: %+v", v)
	}
	if v, _ = h.s.SaveConnection(h.ctx, h.slug, Mastodon, ConnectionInput{Account: masto.srv.URL}); v.Status != "ok" {
		t.Errorf("kept secret: %+v", v)
	}
	if _, err := h.s.SaveConnection(h.ctx, h.slug, Mastodon, ConnectionInput{Account: "http://mastodon.example"}); !isField(err, "account") {
		t.Errorf("http instance: %v", err)
	}
	if _, err := h.s.SaveConnection(h.ctx, h.slug, "discord", ConnectionInput{Account: "x"}); err == nil {
		t.Error("unknown network")
	}

	// The status and the database hold no secret.
	st, _ := h.s.Status(h.ctx, h.slug)
	b, _ := json.Marshal(st)
	var raw []byte
	h.pool.QueryRow(h.ctx, `SELECT sealed FROM social_connections WHERE network = 'bluesky'`).Scan(&raw)
	var auditText string
	h.pool.QueryRow(h.ctx, `SELECT string_agg(detail::text, ' ') FROM audit_log`).Scan(&auditText)
	for _, where := range []string{string(b), string(raw), auditText, h.logs.String()} {
		if strings.Contains(where, fakeAppPassword) || strings.Contains(where, fakeToken) {
			t.Errorf("a secret leaked: %s", where)
		}
	}
	if len(st.Connections) != 2 || !st.Connections[0].Connected || !st.Connections[1].Connected {
		t.Errorf("status: %s", b)
	}

	// Another key cannot open them: the test says so plainly.
	other, _ := NewSealer([]byte("0123456789abcdef0123456789abcdef"))
	h.s.Sealer = other
	if v, _ := h.s.TestConnection(h.ctx, h.slug, Bluesky); v.Status != "error" || !strings.Contains(v.LastError, "ENCRYPTION_KEY") {
		t.Errorf("wrong key: %+v", v)
	}

	// Disconnecting cancels what was waiting to go there.
	h.s.Sealer, _ = NewSealer([]byte{3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3, 3})
	ev := h.draft(10)
	h.act(ev.ID, admin.Publish)
	if _, err := h.s.DeleteConnection(h.ctx, h.slug, Mastodon); err != nil {
		t.Fatal(err)
	}
	eq(t, "after disconnect", h.live(ev.ID), []string{"announce/bluesky/scheduled", "reminder/bluesky/scheduled"})
}
