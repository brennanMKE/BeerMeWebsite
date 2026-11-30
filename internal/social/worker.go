package social

import (
	"context"
	"encoding/binary"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/brennanMKE/BeerMeWebsite/internal/audit"
	"github.com/brennanMKE/BeerMeWebsite/internal/bluesky"
	"github.com/brennanMKE/BeerMeWebsite/internal/locations"
	"github.com/brennanMKE/BeerMeWebsite/internal/mastodon"
)

// MaxAttempts is how many times a post is tried before it fails for good.
const MaxAttempts = 4

// Backoff is the wait before attempt n+1, after n failed attempts.
func Backoff(n int) time.Duration {
	steps := []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute}
	if n < 1 {
		n = 1
	}
	if n > len(steps) {
		n = len(steps)
	}
	return steps[n-1]
}

// Interval is how often the worker looks for due posts.
const Interval = 15 * time.Second

// mastodonKeyLife is how long a Mastodon instance remembers an
// Idempotency-Key. A post interrupted longer ago than this can't be retried
// safely.
const mastodonKeyLife = 50 * time.Minute

// Run sends due posts until ctx ends: it first recovers posts a crash left
// in sending, then looks every Interval, and at once when woken.
func (s *Service) Run(ctx context.Context) {
	if n, err := s.Recover(ctx); err != nil {
		s.log().Error("social: recover", "err", err)
	} else if n > 0 {
		s.log().Warn("social: recovered posts left sending", "posts", n)
	}
	t := time.NewTicker(Interval)
	defer t.Stop()
	for {
		if _, err := s.Tick(ctx); err != nil && ctx.Err() == nil {
			s.log().Error("social: tick", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.wakeCh():
		}
	}
}

// Recover handles posts left in sending by a crash or restart. Retrying is
// safe where the network would recognize the first attempt: Bluesky by the
// post's fixed record key, Mastodon by its Idempotency-Key while the
// instance still remembers it. Past that, the post fails with a note to
// check the account by hand rather than risk posting twice.
func (s *Service) Recover(ctx context.Context) (int, error) {
	now := s.now()
	tag, err := s.Pool.Exec(ctx, `UPDATE social_posts SET
			state = CASE WHEN network = 'mastodon' AND claimed_at < $2 THEN 'failed' ELSE 'scheduled' END,
			last_error = CASE WHEN network = 'mastodon' AND claimed_at < $2
				THEN 'Interrupted while sending over an hour ago. Check the account before sending it again: it may have gone.'
				ELSE 'Interrupted while sending; retrying.' END,
			next_attempt_at = $1, updated_at = $1
		WHERE state = 'sending'`, now, now.Add(-mastodonKeyLife))
	if err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// claimed is a post the worker has moved to sending.
type claimed struct {
	id, eventID, kind, network, body, key string
	attempts                              int
	createdAt                             time.Time
}

// claim moves one due post from scheduled to sending, in one statement, so
// two workers (or a worker and a retry) never both have it.
func (s *Service) claim(ctx context.Context) (*claimed, error) {
	now := s.now()
	var c claimed
	err := s.Pool.QueryRow(ctx, `UPDATE social_posts SET state = 'sending', attempts = attempts + 1, claimed_at = $1, updated_at = $1
		WHERE state = 'scheduled' AND id = (
			SELECT id FROM social_posts WHERE state = 'scheduled' AND scheduled_at <= $1 AND COALESCE(next_attempt_at, scheduled_at) <= $1
			ORDER BY scheduled_at, id LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING id, event_id, kind, network, body, idempotency_key::text, attempts, created_at`, now).
		Scan(&c.id, &c.eventID, &c.kind, &c.network, &c.body, &c.key, &c.attempts, &c.createdAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &c, nil
}

// Tick sends every post that is due, unless posting is paused. It returns
// how many it finished (sent, failed or dropped).
func (s *Service) Tick(ctx context.Context) (int, error) {
	n := 0
	for ctx.Err() == nil {
		if paused, _, err := s.Paused(ctx); err != nil || paused {
			return n, err
		}
		c, err := s.claim(ctx)
		if err != nil || c == nil {
			return n, err
		}
		s.send(ctx, c)
		n++
	}
	return n, ctx.Err()
}

// sent is what a network answered.
type sent struct{ remoteID, remoteURL string }

// send posts one claimed row and records the outcome. A row is finished
// only from sending, so a post is never recorded (or sent) twice.
func (s *Service) send(ctx context.Context, c *claimed) {
	e, err := s.loadEvent(ctx, s.Pool, c.eventID)
	if err != nil {
		s.finish(ctx, c, nil, err)
		return
	}
	if want := wantStatus(c.kind); e.status != want {
		s.drop(ctx, c, "The event is "+e.status+" now, so this was not sent.")
		return
	}
	if c.kind != Cancelled && !e.endsAt.After(s.now()) {
		s.drop(ctx, c, "The event was over, so this was not sent.")
		return
	}
	if problem := CheckBody(c.network, c.body); problem != "" {
		s.finish(ctx, c, nil, permanent(problem))
		return
	}
	conn, err := s.loadConnection(ctx, s.Pool, e.location.ID, c.network)
	if err == nil && conn == nil {
		err = permanent("The location has no " + c.network + " account connected.")
	}
	if err != nil {
		s.finish(ctx, c, nil, err)
		return
	}
	if s.DryRun {
		s.log().Info("social dry run: would post", "post", c.id, "event", c.eventID, "network", c.network,
			"kind", c.kind, "account", conn.account, "body", c.body)
		s.finish(ctx, c, &sent{}, nil)
		return
	}
	pic := s.picture(ctx, e)
	cl, secret, err := s.client(conn)
	if err != nil {
		s.finish(ctx, c, nil, scrubbed(err, secret))
		return
	}
	sctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	var out *sent
	switch cl := cl.(type) {
	case *bluesky.Client:
		out, err = s.postBluesky(sctx, cl, c, e, pic)
	case *mastodon.Client:
		out, err = s.postMastodon(sctx, cl, c, pic)
	}
	s.finish(ctx, c, out, scrubbed(err, secret))
}

// RecordKey is a post's Bluesky record key: a TID from when the row was
// made and its idempotency key, the same on every attempt.
func RecordKey(createdAt time.Time, idempotencyKey string) string {
	b := []byte(strings.ReplaceAll(idempotencyKey, "-", ""))
	var clock uint16
	if len(b) >= 4 {
		clock = binary.BigEndian.Uint16([]byte{hexByte(b[0], b[1]), hexByte(b[2], b[3])}) & 1023
	}
	return bluesky.TID(createdAt.UnixMicro(), clock)
}

func hexByte(a, b byte) byte {
	v := func(c byte) byte {
		switch {
		case c >= '0' && c <= '9':
			return c - '0'
		case c >= 'a' && c <= 'f':
			return c - 'a' + 10
		}
		return 0
	}
	return v(a)<<4 | v(b)
}

func (s *Service) postBluesky(ctx context.Context, cl *bluesky.Client, c *claimed, e *eventInfo, pic *Picture) (*sent, error) {
	in := bluesky.PostInput{Text: c.body, RKey: RecordKey(c.createdAt, c.key), CreatedAt: s.now(),
		Embed: &bluesky.ExternalCard{URI: e.details.URL, Title: e.details.Title + " · " + e.location.Name,
			Description: e.details.Starts.Format("Monday, January 2") + ", " + clock(e.details.Starts) + " · " + e.details.Address}}
	if pic != nil {
		in.Image = &bluesky.Image{Data: pic.Data, MIME: pic.MIME, Alt: pic.Alt, Width: pic.Width, Height: pic.Height}
	}
	res, err := cl.Post(ctx, in)
	if err != nil {
		return nil, err
	}
	if res.MediaErr != nil {
		s.log().Warn("social: bluesky image not attached", "post", c.id, "err", res.MediaErr)
	}
	return &sent{remoteID: res.URI, remoteURL: res.WebURL}, nil
}

func (s *Service) postMastodon(ctx context.Context, cl *mastodon.Client, c *claimed, pic *Picture) (*sent, error) {
	var media []string
	if pic != nil {
		mctx, cancel := context.WithTimeout(ctx, 45*time.Second)
		id, err := cl.UploadMedia(mctx, pic.Data, pic.MIME, pic.Alt)
		cancel()
		if err != nil {
			s.log().Warn("social: mastodon image not attached", "post", c.id, "err", err)
		} else {
			media = []string{id}
		}
	}
	st, err := cl.PostStatus(ctx, c.body, c.key, media...)
	if err != nil {
		return nil, err
	}
	return &sent{remoteID: st.ID, remoteURL: st.URL}, nil
}

type permanentError string

func (e permanentError) Error() string { return string(e) }

func permanent(msg string) error { return permanentError(msg) }

func isPermanent(err error) bool {
	var p permanentError
	return errors.As(err, &p) || errors.Is(err, ErrOpen) || bluesky.IsPermanent(err) || mastodon.IsPermanent(err)
}

var bearerRE = regexp.MustCompile(`(?i)bearer\s+\S+`)

// scrubbed removes the secret, and anything shaped like a bearer token,
// from an error before it is stored or logged.
func scrubbed(err error, secret string) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	if secret != "" {
		msg = strings.ReplaceAll(msg, secret, "[redacted]")
	}
	msg = bearerRE.ReplaceAllString(msg, "Bearer [redacted]")
	if isPermanent(err) {
		return permanentError(msg)
	}
	return errors.New(msg)
}

// finish records a claimed post's outcome: sent; back to scheduled after a
// backoff; or failed, when the error is permanent or the attempts are used.
func (s *Service) finish(ctx context.Context, c *claimed, out *sent, err error) {
	now := s.now()
	ctx = context.WithoutCancel(ctx) // record the outcome even while shutting down
	if err == nil {
		_, dbErr := s.Pool.Exec(ctx, `UPDATE social_posts SET state = 'sent', remote_id = $2, remote_url = $3, dry_run = $4,
			sent_at = $5, last_error = '', updated_at = $5 WHERE id = $1 AND state = 'sending'`,
			c.id, out.remoteID, out.remoteURL, s.DryRun, now)
		if dbErr == nil {
			dbErr = audit.Write(ctx, s.Pool, "social.post.sent", "social_post:"+c.id, map[string]any{
				"event": c.eventID, "network": c.network, "kind": c.kind, "remote_url": out.remoteURL, "dry_run": s.DryRun})
		}
		if dbErr != nil {
			s.log().Error("social: record sent", "post", c.id, "err", dbErr)
		}
		s.log().Info("social: sent", "post", c.id, "network", c.network, "kind", c.kind, "url", out.remoteURL, "dry_run", s.DryRun)
		return
	}
	msg := err.Error()
	if len(msg) > 500 {
		msg = msg[:500]
	}
	if isPermanent(err) || c.attempts >= MaxAttempts {
		_, dbErr := s.Pool.Exec(ctx, `UPDATE social_posts SET state = 'failed', last_error = $2, updated_at = $3
			WHERE id = $1 AND state = 'sending'`, c.id, msg, now)
		if dbErr == nil {
			dbErr = audit.Write(ctx, s.Pool, "social.post.failed", "social_post:"+c.id, map[string]any{
				"event": c.eventID, "network": c.network, "kind": c.kind, "attempts": c.attempts})
		}
		if dbErr != nil {
			s.log().Error("social: record failure", "post", c.id, "err", dbErr)
		}
		s.log().Warn("social: failed", "post", c.id, "network", c.network, "attempts", c.attempts, "err", msg)
		return
	}
	next := now.Add(Backoff(c.attempts))
	if _, dbErr := s.Pool.Exec(ctx, `UPDATE social_posts SET state = 'scheduled', next_attempt_at = $2, last_error = $3, updated_at = $4
		WHERE id = $1 AND state = 'sending'`, c.id, next, msg, now); dbErr != nil {
		s.log().Error("social: record retry", "post", c.id, "err", dbErr)
	}
	s.log().Warn("social: will retry", "post", c.id, "network", c.network, "attempt", c.attempts, "at", next, "err", msg)
}

// drop cancels a claimed post that should no longer go.
func (s *Service) drop(ctx context.Context, c *claimed, why string) {
	if _, err := s.Pool.Exec(context.WithoutCancel(ctx), `UPDATE social_posts SET state = 'cancelled', last_error = $2, updated_at = now()
		WHERE id = $1 AND state = 'sending'`, c.id, why); err != nil {
		s.log().Error("social: drop", "post", c.id, "err", err)
	}
}

// ---- the picture

// Picture is an image to attach, with its alt text.
type Picture struct {
	Data          []byte
	MIME, Alt     string
	Width, Height int
}

// ImageSource fetches an image by asset id.
type ImageSource interface {
	Picture(ctx context.Context, assetID string) (*Picture, error)
}

// picture is the event's photo, else its banner (each falls back to the
// venue's photo), or nil.
func (s *Service) picture(ctx context.Context, e *eventInfo) *Picture {
	if s.Images == nil {
		return nil
	}
	var photo, banner, venuePhoto *string
	if err := s.Pool.QueryRow(ctx, `SELECT e.photo_asset, e.banner_asset, v.photo_asset
		FROM events e LEFT JOIN venues v ON v.id = e.venue_id WHERE e.id = $1`, e.id).Scan(&photo, &banner, &venuePhoto); err != nil {
		return nil
	}
	ev := locations.Event{PhotoAsset: photo, BannerAsset: banner, Venue: &locations.Venue{PhotoAsset: venuePhoto}}
	id := ev.Photo()
	if ev.PhotoAsset == nil && ev.BannerAsset != nil {
		id = ev.BannerAsset
	}
	if id == nil {
		return nil
	}
	p, err := s.Images.Picture(ctx, *id)
	if err != nil {
		s.log().Warn("social: picture", "asset", *id, "err", err)
		return nil
	}
	return p
}
