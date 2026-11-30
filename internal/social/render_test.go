package social

import (
	"strings"
	"testing"
	"time"
)

func details() Details {
	la, _ := time.LoadLocation("America/Los_Angeles")
	return Details{Title: "Crafty Fox", Venue: "Crafty Fox", Address: "1700 Mission St",
		URL:    "https://www.beerbeerbeer.me/sf/#event-11111111-1111-4111-8111-111111111111",
		Starts: time.Date(2026, 12, 8, 18, 0, 0, 0, la), Ends: time.Date(2026, 12, 8, 20, 30, 0, 0, la),
		Hashtags: []string{"sanfrancisco", "swiftlang"}}
}

func TestRender(t *testing.T) {
	got := Render(DefaultTemplate(Announce, "SF Beer"), details())
	want := "SF Beer this month: Crafty Fox, Tuesday, December 8, 6PM–8:30PM.\n1700 Mission St\n\n" +
		"https://www.beerbeerbeer.me/sf/#event-11111111-1111-4111-8111-111111111111\n\n#sanfrancisco #swiftlang"
	if got != want {
		t.Errorf("announce =\n%s\nwant\n%s", got, want)
	}
	// No address: the empty line folds away.
	d := details()
	d.Address = ""
	if got := Render(DefaultTemplate(Reminder, "SF Beer"), d); strings.Contains(got, "\n\n\n") || !strings.HasPrefix(got, "Tonight: SF Beer at Crafty Fox, 6PM–8:30PM.\n\nhttps://") {
		t.Errorf("reminder without address = %q", got)
	}
	for _, k := range Kinds {
		body := Render(DefaultTemplate(k, "SF Beer"), details())
		for _, n := range Networks {
			if p := CheckBody(n, body); p != "" {
				t.Errorf("%s on %s: %s", k, n, p)
			}
		}
	}
}

func TestSource(t *testing.T) {
	a, b := details(), details()
	b.Hashtags = nil
	if a.Source() != b.Source() {
		t.Error("hashtags changed the source")
	}
	b.Starts = b.Starts.Add(time.Hour)
	if a.Source() == b.Source() {
		t.Error("a new time kept the source")
	}
}

func TestCheckTemplate(t *testing.T) {
	if err := CheckTemplate("t", "{title} at {venue} {url} {hashtags}"); err != nil {
		t.Error(err)
	}
	if err := CheckTemplate("t", "{title} {short_url}"); err == nil || !strings.Contains(err.Error(), "{short_url} is not a placeholder") {
		t.Errorf("unknown placeholder: %v", err)
	}
	if err := CheckTemplate("t", strings.Repeat("x", MaxTemplate+1)); err == nil {
		t.Error("over-long template accepted")
	}
}

func TestCleanHashtags(t *testing.T) {
	got, err := CleanHashtags([]string{"#SanFrancisco", " swiftlang ", "#sanfrancisco", ""})
	if err != nil || strings.Join(got, " ") != "sanfrancisco swiftlang" {
		t.Errorf("= %v %v", got, err)
	}
	for _, bad := range [][]string{{"a", "b", "c"}, {"two words"}, {"#123"}, {"a-b"}} {
		if _, err := CleanHashtags(bad); err == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}

func TestLimits(t *testing.T) {
	// Bluesky counts graphemes: 300 flags fit, 301 do not.
	flags := strings.Repeat("\U0001F1FA\U0001F1F8", 300)
	if CheckBody(Bluesky, flags) != "" || CheckBody(Bluesky, flags+"x") == "" {
		t.Error("Bluesky grapheme limit")
	}
	// Mastodon counts a link as 23 whatever its length.
	long := strings.Repeat("a", 470) + " https://www.beerbeerbeer.me/sf/#event-" + strings.Repeat("1", 200)
	if Length(Mastodon, long) != 494 || CheckBody(Mastodon, long) != "" {
		t.Errorf("Mastodon length = %d", Length(Mastodon, long))
	}
	if p := CheckBody(Mastodon, strings.Repeat("é", 501)); !strings.Contains(p, "501 of 500") {
		t.Errorf("Mastodon over = %q", p)
	}
	if CheckBody(Bluesky, "  ") == "" {
		t.Error("empty body accepted")
	}
}
