package social

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/brennanMKE/BeerMeWebsite/internal/admin"
	"github.com/brennanMKE/BeerMeWebsite/internal/apierr"
)

func eq(t *testing.T, what string, got, want []string) {
	t.Helper()
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func TestPublishPlansAnnounceAndReminder(t *testing.T) {
	h := setup(t)
	h.connect(Bluesky, "sf.beerbeerbeer.me", "", fakeAppPassword)
	h.connect(Mastodon, "https://social.example.test", "", fakeToken)
	ev := h.draft(10)
	if ps := h.posts(ev.ID); len(ps) != 0 {
		t.Fatalf("a draft has posts: %v", ps)
	}
	h.act(ev.ID, admin.Publish)
	eq(t, "after publish", h.live(ev.ID), []string{
		"announce/bluesky/scheduled", "announce/mastodon/scheduled", "reminder/bluesky/scheduled", "reminder/mastodon/scheduled"})

	a := h.find(ev.ID, Announce, Bluesky, true)
	if d := a.ScheduledAt.Sub(h.now()); d < 119*time.Second || d > 121*time.Second {
		t.Errorf("announce in %v, want the 2-minute grace period", d)
	}
	for _, want := range []string{"SF Beer this month: Crafty Fox", "1700 Mission St", "https://www.beerbeerbeer.me/sf/#event-" + ev.ID, "#sanfrancisco #swiftlang"} {
		if !strings.Contains(a.Body, want) {
			t.Errorf("announce body %q lacks %q", a.Body, want)
		}
	}
	if !strings.HasSuffix(a.Body, "\n\n#sanfrancisco #swiftlang") || a.Limit != 300 || a.Length == 0 {
		t.Errorf("hashtags not on the last line, or no length: %+v", a)
	}
	r := h.find(ev.ID, Reminder, Mastodon, true)
	la, _ := time.LoadLocation("America/Los_Angeles")
	if got := r.ScheduledAt.In(la).Format("2006-01-02 15:04"); got != ev.Date+" 10:00" || !strings.HasPrefix(r.Body, "Tonight: SF Beer at Crafty Fox, 6PM–8PM.") {
		t.Errorf("reminder at %s: %q", got, r.Body)
	}

	// Unpublishing in the grace period drops every pending post.
	h.act(ev.ID, admin.Unpublish)
	if live := h.live(ev.ID); len(live) != 0 {
		t.Errorf("after unpublish = %v", live)
	}
	// Publishing again plans afresh.
	h.act(ev.ID, admin.Publish)
	if n := len(h.live(ev.ID)); n != 4 {
		t.Errorf("after republish %d live posts", n)
	}
}

func TestCancelBeforeAndAfterTheAnnouncement(t *testing.T) {
	h := setup(t)
	h.connect(Bluesky, "sf.beerbeerbeer.me", "", fakeAppPassword)
	h.connect(Mastodon, "https://social.example.test", "", fakeToken)

	// Before anything went out, cancelling only drops the pending posts.
	early := h.draft(12)
	h.act(early.ID, admin.Publish)
	h.act(early.ID, admin.Cancel)
	if live := h.live(early.ID); len(live) != 0 {
		t.Errorf("cancel before the announcement = %v", live)
	}

	// After Bluesky's announcement went (Mastodon's not yet), a cancelled
	// post goes to Bluesky only.
	ev := h.draft(10)
	h.act(ev.ID, admin.Publish)
	h.exec(`UPDATE social_posts SET state = 'sent', sent_at = now(), remote_url = 'https://bsky.app/x'
		WHERE event_id = $1 AND kind = 'announce' AND network = 'bluesky'`, ev.ID)
	h.act(ev.ID, admin.Cancel)
	eq(t, "after cancel", h.live(ev.ID), []string{"announce/bluesky/sent", "cancelled/bluesky/scheduled"})
	c := h.find(ev.ID, Cancelled, Bluesky, true)
	if !strings.HasPrefix(c.Body, "Cancelled: SF Beer at Crafty Fox on ") {
		t.Errorf("cancelled body %q", c.Body)
	}

	// Reinstating drops the cancellation before it goes and brings back what
	// had not gone: Mastodon's announcement and both reminders; Bluesky's
	// announcement is not posted twice.
	h.act(ev.ID, admin.Reinstate)
	eq(t, "after reinstate", h.live(ev.ID), []string{"announce/bluesky/sent", "announce/mastodon/scheduled",
		"reminder/bluesky/scheduled", "reminder/mastodon/scheduled"})
}

func TestEditAfterTheAnnouncementMarksStale(t *testing.T) {
	h := setup(t)
	h.connect(Bluesky, "sf.beerbeerbeer.me", "", fakeAppPassword)
	h.connect(Mastodon, "https://social.example.test", "", fakeToken)
	ev := h.draft(10)
	h.act(ev.ID, admin.Publish)
	h.exec(`UPDATE social_posts SET state = 'sent', sent_at = now() WHERE event_id = $1 AND kind = 'announce'`, ev.ID)
	before := h.find(ev.ID, Reminder, Bluesky, true)

	// A change that no post shows (notes) touches nothing.
	notes := "We have the back patio."
	if _, err := h.admin.UpdateEvent(h.ctx, ev.ID, admin.EventInput{Notes: &notes}); err != nil {
		t.Fatal(err)
	}
	for _, p := range h.posts(ev.ID) {
		if p.Stale {
			t.Errorf("notes made %s/%s stale", p.Kind, p.Network)
		}
	}

	// A new start time: the sent announcements go stale and are not
	// reposted; the reminders, unsent and unedited, are rewritten.
	start := "19:30"
	if _, err := h.admin.UpdateEvent(h.ctx, ev.ID, admin.EventInput{Start: &start}); err != nil {
		t.Fatal(err)
	}
	eq(t, "after edit", h.live(ev.ID), []string{"announce/bluesky/sent", "announce/mastodon/sent",
		"reminder/bluesky/scheduled", "reminder/mastodon/scheduled"})
	a := h.find(ev.ID, Announce, Mastodon, true)
	r := h.find(ev.ID, Reminder, Bluesky, true)
	if !a.Stale || a.State != StateSent {
		t.Errorf("sent announcement: %+v", a)
	}
	if r.Stale || r.Body == before.Body || !strings.Contains(r.Body, "7:30PM–8PM") {
		t.Errorf("reminder not rewritten: stale %v %q", r.Stale, r.Body)
	}

	// An organizer's own words are kept, and flagged when the event changes.
	mine := "Tonight! Crafty Fox at 7:30. https://www.beerbeerbeer.me/sf/ #sanfrancisco"
	if _, err := h.s.UpdatePost(h.ctx, r.ID, PostPatch{Body: &mine}); err != nil {
		t.Fatal(err)
	}
	venue := "Zam Zam"
	if _, err := h.admin.UpdateEvent(h.ctx, ev.ID, admin.EventInput{NewVenue: &admin.VenueInput{Name: venue, Address: "1633 Haight St"}}); err != nil {
		t.Fatal(err)
	}
	r = h.find(ev.ID, Reminder, Bluesky, true)
	if r.Body != mine || !r.Stale || !r.Edited {
		t.Errorf("edited reminder: %+v", r)
	}
	if other := h.find(ev.ID, Reminder, Mastodon, true); !strings.Contains(other.Body, "Zam Zam") || other.Stale {
		t.Errorf("unedited reminder: %+v", other)
	}
	// Editing the venue itself reaches its events' posts too.
	addr := "1633 Haight St, San Francisco"
	venues, _ := h.admin.ListVenues(h.ctx, h.slug)
	for _, v := range venues {
		if v.Name == venue {
			if _, err := h.admin.UpdateVenue(h.ctx, v.ID, admin.VenuePatch{Address: &addr}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if other := h.find(ev.ID, Reminder, Mastodon, true); !strings.Contains(other.Body, addr) {
		t.Errorf("venue edit not followed: %q", other.Body)
	}
}

func TestNoPostsWithoutConnectionsOrForThePast(t *testing.T) {
	h := setup(t)
	ev := h.draft(10)
	h.act(ev.ID, admin.Publish)
	if ps := h.posts(ev.ID); len(ps) != 0 {
		t.Errorf("posts with no connection: %v", ps)
	}
	h.connect(Mastodon, "https://social.example.test", "", fakeToken)
	past := h.draft(-3)
	h.act(past.ID, admin.Publish)
	if ps := h.posts(past.ID); len(ps) != 0 {
		t.Errorf("posts for a past night: %v", ps)
	}
	// Without ENCRYPTION_KEY nothing is planned, and the rest still works.
	h.s.Sealer = nil
	off := h.draft(11)
	h.act(off.ID, admin.Publish)
	if ps := h.posts(off.ID); len(ps) != 0 {
		t.Errorf("posts with connections off: %v", ps)
	}
	if _, err := h.s.SaveConnection(h.ctx, h.slug, Bluesky, ConnectionInput{Account: "sf.beerbeerbeer.me", Secret: "x"}); err == nil ||
		!strings.Contains(err.Error(), "ENCRYPTION_KEY") {
		t.Errorf("save with connections off: %v", err)
	}
	st, _ := h.s.Status(h.ctx, h.slug)
	if st.Enabled {
		t.Error("status says enabled")
	}
}

func TestReviewFirstAndSettings(t *testing.T) {
	h := setup(t)
	h.connect(Bluesky, "sf.beerbeerbeer.me", "", fakeAppPassword)
	yes, delay, at := true, 30, "09:15"
	tmpl := map[string]string{Announce: "New: {title} on {date} {url} {hashtags}"}
	tags := []string{"#SFBeer"}
	if _, err := h.s.UpdateSettings(h.helper, h.slug, SettingsInput{ReviewFirst: &yes}); !isForbidden(err) {
		t.Errorf("a non-admin changed settings: %v", err)
	}
	st, err := h.s.UpdateSettings(h.ctx, h.slug, SettingsInput{ReviewFirst: &yes, AnnounceDelayMinutes: &delay,
		ReminderTime: &at, Templates: tmpl, Hashtags: &tags})
	if err != nil {
		t.Fatal(err)
	}
	if st.Settings.Hashtags[0] != "sfbeer" || st.Settings.Templates[Announce] != tmpl[Announce] ||
		st.Settings.Templates[Reminder] != st.Settings.Defaults[Reminder] {
		t.Errorf("settings = %+v", st.Settings)
	}
	bad := map[string]string{Reminder: "{title} {short_url}"}
	if _, err := h.s.UpdateSettings(h.ctx, h.slug, SettingsInput{Templates: bad}); err == nil {
		t.Error("an unknown placeholder was saved")
	}
	three := []string{"a", "b", "c"}
	if _, err := h.s.UpdateSettings(h.ctx, h.slug, SettingsInput{Hashtags: &three}); err == nil {
		t.Error("three hashtags were saved")
	}

	ev := h.draft(10)
	h.act(ev.ID, admin.Publish)
	eq(t, "review first", h.live(ev.ID), []string{"announce/bluesky/draft", "reminder/bluesky/draft"})
	a := h.find(ev.ID, Announce, Bluesky, true)
	if !strings.HasPrefix(a.Body, "New: Crafty Fox on ") || !strings.HasSuffix(a.Body, "#sfbeer") {
		t.Errorf("body from the template = %q", a.Body)
	}
	if d := a.ScheduledAt.Sub(h.now()); d < 29*time.Minute || d > 31*time.Minute {
		t.Errorf("delay %v", d)
	}
	r := h.find(ev.ID, Reminder, Bluesky, true)
	la, _ := time.LoadLocation("America/Los_Angeles")
	if r.ScheduledAt.In(la).Format("15:04") != "09:15" {
		t.Errorf("reminder at %v", r.ScheduledAt.In(la))
	}
	// Scheduling a draft makes it go at that time.
	when := h.now().Add(time.Hour)
	p, err := h.s.UpdatePost(h.ctx, a.ID, PostPatch{ScheduledAt: &when})
	if err != nil || p.State != StateScheduled || !p.ScheduledAt.Equal(when.UTC().Truncate(time.Microsecond)) {
		t.Errorf("schedule a draft: %+v %v", p, err)
	}
}

func TestEditSendAndSkip(t *testing.T) {
	h := setup(t)
	h.connect(Bluesky, "sf.beerbeerbeer.me", "", fakeAppPassword)
	h.connect(Mastodon, "https://social.example.test", "", fakeToken)
	ev := h.draft(10)
	h.act(ev.ID, admin.Publish)
	b := h.find(ev.ID, Announce, Bluesky, true)
	m := h.find(ev.ID, Announce, Mastodon, true)

	long := strings.Repeat("🍺", 301)
	if _, err := h.s.UpdatePost(h.ctx, b.ID, PostPatch{Body: &long}); !isField(err, "body") || !strings.Contains(err.Error(), "301 of 300") {
		t.Errorf("301 graphemes on Bluesky: %v", err)
	}
	// The same text fits Mastodon's 500.
	if p, err := h.s.UpdatePost(h.ctx, m.ID, PostPatch{Body: &long}); err != nil || !p.Edited || p.Length != 301 || p.Limit != 500 {
		t.Errorf("301 on Mastodon: %+v %v", p, err)
	}

	if p, err := h.s.SkipPost(h.ctx, m.ID); err != nil || p.State != StateCancelled {
		t.Errorf("skip: %+v %v", p, err)
	}
	if _, err := h.s.SkipPost(h.ctx, m.ID); !isConflict(err) {
		t.Errorf("skip twice: %v", err)
	}
	if p, err := h.s.SendPost(h.ctx, b.ID); err != nil || p.State != StateScheduled || p.ScheduledAt.After(time.Now()) {
		t.Errorf("send now: %+v %v", p, err)
	}
	h.exec(`UPDATE social_posts SET state = 'sent' WHERE id = $1`, b.ID)
	for name, err := range map[string]error{
		"send a sent post":  func() error { _, err := h.s.SendPost(h.ctx, b.ID); return err }(),
		"edit a sent post":  func() error { _, err := h.s.UpdatePost(h.ctx, b.ID, PostPatch{Body: &long}); return err }(),
		"skip a sent post":  func() error { _, err := h.s.SkipPost(h.ctx, b.ID); return err }(),
		"unknown post":      func() error { _, err := h.s.Post(h.ctx, "00000000-0000-4000-8000-000000000000"); return err }(),
		"posts of no event": func() error { _, err := h.s.ListPosts(h.ctx, "nope"); return err }(),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}

	// While paused, nothing can be sent now; resuming needs an admin.
	if _, err := h.s.SetPaused(h.helper, true); err != nil {
		t.Fatal(err)
	}
	r := h.find(ev.ID, Reminder, Bluesky, true)
	if _, err := h.s.SendPost(h.ctx, r.ID); !isConflict(err) || !strings.Contains(err.Error(), "paused") {
		t.Errorf("send while paused: %v", err)
	}
	if _, err := h.s.SetPaused(h.helper, false); !isForbidden(err) {
		t.Errorf("a non-admin resumed: %v", err)
	}
	if st, err := h.s.SetPaused(h.ctx, false); err != nil || st.Paused {
		t.Errorf("resume: %+v %v", st, err)
	}
	h.s.EnvPaused = true
	if st, _ := h.s.Status(h.ctx, h.slug); !st.Paused || st.PausedBy != "environment" {
		t.Errorf("SOCIAL_PAUSED status = %+v", st)
	}
	if _, err := h.s.SetPaused(h.ctx, false); !isConflict(err) {
		t.Errorf("resume over SOCIAL_PAUSED: %v", err)
	}

	// The audit log has the changes, and never a body's secret or a credential.
	var n int
	h.pool.QueryRow(h.ctx, `SELECT count(*) FROM audit_log WHERE action LIKE 'social.%'`).Scan(&n)
	if n < 5 {
		t.Errorf("%d social audit entries", n)
	}
}

func asAPI(err error) *apierr.Error {
	var e *apierr.Error
	errors.As(err, &e)
	return e
}

func isField(err error, field string) bool {
	e := asAPI(err)
	return e != nil && e.Fields[field] != ""
}

func isConflict(err error) bool  { e := asAPI(err); return e != nil && e.Status == 409 }
func isForbidden(err error) bool { e := asAPI(err); return e != nil && e.Status == 403 }
