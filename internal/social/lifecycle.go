package social

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/brennanMKE/BeerMeWebsite/internal/apierr"
	"github.com/brennanMKE/BeerMeWebsite/internal/audit"
	"github.com/brennanMKE/BeerMeWebsite/internal/locations"
)

// Event actions EventChanged hears about (internal/admin's transitions,
// and "update" for an edit).
const (
	ActPublish   = "publish"
	ActUnpublish = "unpublish"
	ActCancel    = "cancel"
	ActReinstate = "reinstate"
	ActUpdate    = "update"
)

// eventInfo is an event as its posts need it.
type eventInfo struct {
	id, status string
	location   *locations.Location
	details    Details
	startsAt   time.Time
	endsAt     time.Time
}

func (s *Service) loadEvent(ctx context.Context, q querier, id string) (*eventInfo, error) {
	var e eventInfo
	var slug string
	var venue, address *string
	err := q.QueryRow(ctx, `SELECT e.id, e.status, e.title, e.starts_at, e.ends_at, v.name, v.address, c.slug
		FROM events e JOIN locations c ON c.id = e.location_id LEFT JOIN venues v ON v.id = e.venue_id
		WHERE e.id = $1`, id).Scan(&e.id, &e.status, &e.details.Title, &e.startsAt, &e.endsAt, &venue, &address, &slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apierr.NotFound("event", "list_events_admin lists a location's events with their ids")
	}
	if err != nil {
		return nil, err
	}
	if e.location, err = s.Store.LocationBySlug(ctx, slug); err != nil {
		return nil, err
	}
	loc := e.location.Loc()
	if venue != nil {
		e.details.Venue = *venue
	}
	if address != nil {
		e.details.Address = *address
	}
	e.details.Starts, e.details.Ends = e.startsAt.In(loc), e.endsAt.In(loc)
	e.details.URL = s.BaseURL + "/" + e.location.Slug + "/#event-" + e.id
	return &e, nil
}

func (s *Service) connectedNetworks(ctx context.Context, tx pgx.Tx, locationID string) ([]string, error) {
	if !s.Enabled() {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `SELECT network FROM social_connections WHERE location_id = $1`, locationID)
	if err != nil {
		return nil, err
	}
	nets, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	var out []string
	for _, n := range Networks { // display order
		if contains(nets, n) {
			out = append(out, n)
		}
	}
	return out, nil
}

// EventChanged keeps an event's posts in step with what just happened to
// it, inside the same transaction (internal/admin calls it):
//
//   - publish: an announcement per connected network after the location's
//     grace period, and a reminder at the reminder time on the day;
//   - unpublish: posts not yet sent are cancelled;
//   - cancel: where the announcement went out, a cancellation post;
//     everything not yet sent is cancelled;
//   - reinstate: a pending cancellation post is dropped, and the
//     announcement and reminder come back where they had not gone;
//   - update: unsent posts the organizer hasn't edited are rewritten; edited
//     or sent ones are marked stale. Nothing is reposted.
func (s *Service) EventChanged(ctx context.Context, tx pgx.Tx, eventID, action string) error {
	e, err := s.loadEvent(ctx, tx, eventID)
	if err != nil {
		return err
	}
	switch action {
	case ActPublish:
		return s.plan(ctx, tx, e)
	case ActUnpublish:
		return cancelPending(ctx, tx, e.id, nil, "The event was unpublished.")
	case ActCancel:
		nets, err := s.connectedNetworks(ctx, tx, e.location.ID)
		if err != nil {
			return err
		}
		set, err := loadSettings(ctx, tx, e.location)
		if err != nil {
			return err
		}
		if err := cancelPending(ctx, tx, e.id, []string{Announce, Reminder}, "The event was cancelled."); err != nil {
			return err
		}
		for _, n := range nets {
			var announced bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM social_posts WHERE event_id = $1 AND network = $2
				AND kind = 'announce' AND state IN ('sending', 'sent'))`, e.id, n).Scan(&announced); err != nil {
				return err
			}
			if !announced || !e.endsAt.After(s.now()) {
				continue
			}
			if err := s.insert(ctx, tx, e, set, Cancelled, n, s.now().Add(time.Duration(set.delay)*time.Minute)); err != nil {
				return err
			}
		}
		return nil
	case ActReinstate:
		if err := cancelPending(ctx, tx, e.id, []string{Cancelled}, "The event was reinstated."); err != nil {
			return err
		}
		return s.plan(ctx, tx, e)
	case ActUpdate:
		return s.refresh(ctx, tx, e)
	}
	return nil
}

// plan writes the announcement and reminder for each connected network,
// skipping any already live or sent.
func (s *Service) plan(ctx context.Context, tx pgx.Tx, e *eventInfo) error {
	now := s.now()
	if !e.endsAt.After(now) {
		return nil // a past night is not announced
	}
	nets, err := s.connectedNetworks(ctx, tx, e.location.ID)
	if err != nil || len(nets) == 0 {
		return err
	}
	set, err := loadSettings(ctx, tx, e.location)
	if err != nil {
		return err
	}
	announceAt := now.Add(time.Duration(set.delay) * time.Minute)
	reminderAt, remind := reminderTime(e, set)
	for _, n := range nets {
		if err := s.insert(ctx, tx, e, set, Announce, n, announceAt); err != nil {
			return err
		}
		if remind && reminderAt.After(announceAt) {
			if err := s.insert(ctx, tx, e, set, Reminder, n, reminderAt); err != nil {
				return err
			}
		}
	}
	return nil
}

// reminderTime is the reminder time on the event's day, local, when that
// is before the start.
func reminderTime(e *eventInfo, set settings) (time.Time, bool) {
	st := e.details.Starts
	t, err := time.ParseInLocation("2006-01-02 15:04", st.Format("2006-01-02")+" "+set.reminder, st.Location())
	if err != nil || !t.Before(st) {
		return time.Time{}, false
	}
	return t, true
}

// insert writes one post, unless one of its kind is already live or sent
// for that network (the social_posts_one_live index). A body over the
// network's limit waits as a draft for the organizer to shorten.
func (s *Service) insert(ctx context.Context, tx pgx.Tx, e *eventInfo, set settings, kind, network string, at time.Time) error {
	d := e.details
	d.Hashtags = set.hashtags
	body := Render(set.template(kind, e.location.Name), d)
	state, problem := StateScheduled, CheckBody(network, body)
	if set.reviewFirst || problem != "" {
		state = StateDraft
	}
	_, err := tx.Exec(ctx, `INSERT INTO social_posts (event_id, kind, network, body, scheduled_at, next_attempt_at, state, source, last_error)
		VALUES ($1, $2, $3, $4, $5, $5, $6, $7, $8)
		ON CONFLICT (event_id, kind, network) WHERE state IN ('draft', 'scheduled', 'sending', 'sent') DO NOTHING`,
		e.id, kind, network, body, at, state, d.Source(), problem)
	return err
}

// cancelPending cancels an event's posts that have not gone, of the given
// kinds (nil: all).
func cancelPending(ctx context.Context, tx pgx.Tx, eventID string, kinds []string, why string) error {
	if kinds == nil {
		kinds = Kinds
	}
	_, err := tx.Exec(ctx, `UPDATE social_posts SET state = 'cancelled', last_error = $3, updated_at = now()
		WHERE event_id = $1 AND kind = ANY($2) AND state IN ('draft', 'scheduled', 'failed')`, eventID, kinds, why)
	return err
}

// refresh follows an edit. A post whose event details are unchanged is
// left alone. Otherwise an unsent post nobody edited is rewritten (and a
// reminder moved to the new day); an edited or sent one is marked stale,
// and nothing is posted again.
func (s *Service) refresh(ctx context.Context, tx pgx.Tx, e *eventInfo) error {
	if e.status == locations.Draft {
		return nil
	}
	set, err := loadSettings(ctx, tx, e.location)
	if err != nil {
		return err
	}
	d := e.details
	d.Hashtags = set.hashtags
	src := d.Source()
	rows, err := tx.Query(ctx, `SELECT id, kind, network, state, edited FROM social_posts
		WHERE event_id = $1 AND state <> 'cancelled' AND source <> $2`, e.id, src)
	if err != nil {
		return err
	}
	type row struct {
		id, kind, network, state string
		edited                   bool
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		return x, r.Scan(&x.id, &x.kind, &x.network, &x.state, &x.edited)
	})
	if err != nil {
		return err
	}
	for _, r := range list {
		pending := r.state == StateDraft || r.state == StateScheduled || r.state == StateFailed
		if !pending || r.edited {
			if _, err := tx.Exec(ctx, `UPDATE social_posts SET stale = true, source = $2, updated_at = now() WHERE id = $1`, r.id, src); err != nil {
				return err
			}
			continue
		}
		body := Render(set.template(r.kind, e.location.Name), d)
		problem := CheckBody(r.network, body)
		if _, err := tx.Exec(ctx, `UPDATE social_posts SET body = $2, source = $3, stale = false, updated_at = now(),
				last_error = CASE WHEN $4 <> '' THEN $4 ELSE last_error END,
				state = CASE WHEN $4 <> '' AND state = 'scheduled' THEN 'draft' ELSE state END
			WHERE id = $1`, r.id, body, src, problem); err != nil {
			return err
		}
		if r.kind == Reminder {
			at, ok := reminderTime(e, set)
			if !ok || !at.After(s.now()) {
				if err := cancelOne(ctx, tx, r.id, "The new time leaves no morning to remind on."); err != nil {
					return err
				}
				continue
			}
			if _, err := tx.Exec(ctx, `UPDATE social_posts SET scheduled_at = $2, next_attempt_at = $2 WHERE id = $1`, r.id, at); err != nil {
				return err
			}
		}
	}
	return nil
}

func cancelOne(ctx context.Context, tx pgx.Tx, id, why string) error {
	_, err := tx.Exec(ctx, `UPDATE social_posts SET state = 'cancelled', last_error = $2, updated_at = now() WHERE id = $1`, id, why)
	return err
}

// ---- reading and changing posts

// PostView is one post to one network.
type PostView struct {
	ID          string     `json:"id"`
	EventID     string     `json:"eventId"`
	Kind        string     `json:"kind" jsonschema:"announce, reminder or cancelled"`
	Network     string     `json:"network" jsonschema:"bluesky or mastodon"`
	Body        string     `json:"body"`
	State       string     `json:"state" jsonschema:"draft, scheduled, sending, sent, failed or cancelled"`
	ScheduledAt *time.Time `json:"scheduledAt"`
	SentAt      *time.Time `json:"sentAt,omitempty"`
	RemoteURL   string     `json:"remoteUrl,omitempty"`
	RemoteID    string     `json:"remoteId,omitempty"`
	Attempts    int        `json:"attempts"`
	LastError   string     `json:"lastError,omitempty"`
	Stale       bool       `json:"stale,omitempty" jsonschema:"the event changed after this was written or sent"`
	Edited      bool       `json:"edited,omitempty"`
	DryRun      bool       `json:"dryRun,omitempty" jsonschema:"recorded by SOCIAL_DRY_RUN; nothing was posted"`
	Length      int        `json:"length" jsonschema:"as the network counts"`
	Limit       int        `json:"limit"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

const postCols = `id, event_id, kind, network, body, state, scheduled_at, sent_at, remote_url, remote_id,
	attempts, last_error, stale, edited, dry_run, updated_at`

func scanPost(r pgx.Row) (PostView, error) {
	var p PostView
	err := r.Scan(&p.ID, &p.EventID, &p.Kind, &p.Network, &p.Body, &p.State, &p.ScheduledAt, &p.SentAt, &p.RemoteURL,
		&p.RemoteID, &p.Attempts, &p.LastError, &p.Stale, &p.Edited, &p.DryRun, &p.UpdatedAt)
	p.Length, p.Limit = Length(p.Network, p.Body), Limit(p.Network)
	return p, err
}

func errPostNotFound() error {
	return apierr.NotFound("social post", "list_social_posts lists an event's posts with their ids")
}

// ListPosts is an event's posts: by kind, then network, newest first.
func (s *Service) ListPosts(ctx context.Context, eventID string) ([]PostView, error) {
	if !isUUID(eventID) {
		return nil, apierr.NotFound("event", "list_events_admin lists a location's events with their ids")
	}
	if _, err := s.loadEvent(ctx, s.Pool, eventID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT `+postCols+` FROM social_posts WHERE event_id = $1
		ORDER BY array_position(ARRAY['announce', 'reminder', 'cancelled'], kind),
			array_position(ARRAY['bluesky', 'mastodon'], network), created_at DESC`, eventID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (PostView, error) { return scanPost(r) })
	if out == nil {
		out = []PostView{}
	}
	return out, err
}

// Post is one post.
func (s *Service) Post(ctx context.Context, id string) (PostView, error) {
	if !isUUID(id) {
		return PostView{}, errPostNotFound()
	}
	p, err := scanPost(s.Pool.QueryRow(ctx, `SELECT `+postCols+` FROM social_posts WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return PostView{}, errPostNotFound()
	}
	return p, err
}

// PostPatch changes a post that has not gone.
type PostPatch struct {
	Body        *string    `json:"body,omitempty" jsonschema:"Bluesky: 300 graphemes; Mastodon: 500 characters"`
	ScheduledAt *time.Time `json:"scheduledAt,omitempty" jsonschema:"when to send; schedules a draft"`
}

func editable(state string) bool {
	return state == StateDraft || state == StateScheduled || state == StateFailed
}

// change runs f on a post locked in a transaction, then audits it.
func (s *Service) change(ctx context.Context, id, action string, f func(tx pgx.Tx, p PostView) (map[string]any, error)) (PostView, error) {
	if !isUUID(id) {
		return PostView{}, errPostNotFound()
	}
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		p, err := scanPost(tx.QueryRow(ctx, `SELECT `+postCols+` FROM social_posts WHERE id = $1 FOR UPDATE`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return errPostNotFound()
		}
		if err != nil {
			return err
		}
		detail, err := f(tx, p)
		if err != nil {
			return err
		}
		if detail == nil {
			detail = map[string]any{}
		}
		detail["event"], detail["network"], detail["kind"] = p.EventID, p.Network, p.Kind
		return audit.Write(ctx, tx, action, "social_post:"+id, detail)
	})
	if err != nil {
		return PostView{}, err
	}
	return s.Post(ctx, id)
}

func notEditable(p PostView) error {
	return apierr.Conflict("A %s post can't be changed: only a draft, scheduled or failed one can.", p.State)
}

// UpdatePost changes a post's text or time before it goes.
func (s *Service) UpdatePost(ctx context.Context, id string, in PostPatch) (PostView, error) {
	return s.change(ctx, id, "social.post.updated", func(tx pgx.Tx, p PostView) (map[string]any, error) {
		if !editable(p.State) {
			return nil, notEditable(p)
		}
		detail := map[string]any{}
		if in.Body != nil {
			body := trimBody(*in.Body)
			if problem := CheckBody(p.Network, body); problem != "" {
				return nil, apierr.Field("body", "%s", problem)
			}
			if _, err := tx.Exec(ctx, `UPDATE social_posts SET body = $2, edited = true, stale = false,
				last_error = '', updated_at = now() WHERE id = $1`, id, body); err != nil {
				return nil, err
			}
			detail["body_changed"] = body != p.Body
		}
		if in.ScheduledAt != nil {
			at := in.ScheduledAt.UTC()
			if at.Before(s.now().Add(-time.Minute)) {
				return nil, apierr.Field("scheduledAt", "That time has passed. Use send_social_post to send it now.")
			}
			body := p.Body
			if in.Body != nil {
				body = trimBody(*in.Body)
			}
			if problem := CheckBody(p.Network, body); problem != "" {
				return nil, apierr.Field("body", "%s", problem)
			}
			if _, err := tx.Exec(ctx, `UPDATE social_posts SET scheduled_at = $2, next_attempt_at = $2, state = 'scheduled',
				attempts = CASE WHEN state = 'failed' THEN 0 ELSE attempts END, updated_at = now() WHERE id = $1`, id, at); err != nil {
				return nil, err
			}
			detail["scheduled_at"] = at
			s.Wake()
		}
		return detail, nil
	})
}

func trimBody(b string) string {
	return trimSpaceRight(normalizeNewlines(b))
}

// SendPost sends a post now: it goes on the worker's next look, in a few
// seconds. Refused while posting is paused.
func (s *Service) SendPost(ctx context.Context, id string) (PostView, error) {
	paused, by, err := s.Paused(ctx)
	if err != nil {
		return PostView{}, err
	}
	if paused {
		how := "Resume it in Settings."
		if by == "environment" {
			how = "SOCIAL_PAUSED is set on the server."
		}
		return PostView{}, apierr.Conflict("Posting is paused. %s", how)
	}
	p, err := s.change(ctx, id, "social.post.send_now", func(tx pgx.Tx, p PostView) (map[string]any, error) {
		if !editable(p.State) {
			if p.State == StateSent || p.State == StateSending {
				return nil, apierr.Conflict("This post has already gone (or is going); it is never sent twice.")
			}
			return nil, notEditable(p)
		}
		if problem := CheckBody(p.Network, p.Body); problem != "" {
			return nil, apierr.Field("body", "%s", problem)
		}
		e, err := s.loadEvent(ctx, tx, p.EventID)
		if err != nil {
			return nil, err
		}
		if want := wantStatus(p.Kind); e.status != want {
			return nil, apierr.Conflict("A %s post goes only while the event is %s; it is %s.", p.Kind, want, e.status)
		}
		var connected bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM social_connections WHERE location_id = $1 AND network = $2)`,
			e.location.ID, p.Network).Scan(&connected); err != nil {
			return nil, err
		}
		if !connected || !s.Enabled() {
			return nil, apierr.Conflict("The location has no %s account connected. An admin connects it in Settings.", p.Network)
		}
		_, err = tx.Exec(ctx, `UPDATE social_posts SET state = 'scheduled', scheduled_at = now(), next_attempt_at = now(),
			attempts = CASE WHEN state = 'failed' THEN 0 ELSE attempts END, last_error = '', updated_at = now() WHERE id = $1`, id)
		return nil, err
	})
	if err == nil {
		s.Wake()
	}
	return p, err
}

// SkipPost cancels a post that has not gone.
func (s *Service) SkipPost(ctx context.Context, id string) (PostView, error) {
	return s.change(ctx, id, "social.post.skipped", func(tx pgx.Tx, p PostView) (map[string]any, error) {
		if !editable(p.State) {
			return nil, notEditable(p)
		}
		return nil, cancelOne(ctx, tx, id, "Skipped.")
	})
}

// wantStatus is the event status a kind of post is sent under.
func wantStatus(kind string) string {
	if kind == Cancelled {
		return locations.Cancelled
	}
	return locations.Published
}
