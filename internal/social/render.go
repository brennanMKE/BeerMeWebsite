package social

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/brennanMKE/BeerMeWebsite/internal/apierr"
	"github.com/brennanMKE/BeerMeWebsite/internal/bluesky"
	"github.com/brennanMKE/BeerMeWebsite/internal/mastodon"
)

// Networks and post kinds.
const (
	Bluesky  = "bluesky"
	Mastodon = "mastodon"

	Announce  = "announce"
	Reminder  = "reminder"
	Cancelled = "cancelled"
)

// Networks in display order.
var Networks = []string{Bluesky, Mastodon}

// Kinds in display order.
var Kinds = []string{Announce, Reminder, Cancelled}

// Post states.
const (
	StateDraft     = "draft"
	StateScheduled = "scheduled"
	StateSending   = "sending"
	StateSent      = "sent"
	StateFailed    = "failed"
	StateCancelled = "cancelled"
)

// Placeholders a template may use.
var Placeholders = []string{"{title}", "{venue}", "{date}", "{time}", "{address}", "{url}", "{hashtags}"}

// MaxHashtags is how many hashtags a location may have; they go on the last line.
const MaxHashtags = 2

// MaxTemplate caps a template's length.
const MaxTemplate = 1000

// DefaultTemplate is a kind's built-in template for a location.
func DefaultTemplate(kind, locationName string) string {
	switch kind {
	case Reminder:
		return "Tonight: " + locationName + " at {venue}, {time}.\n{address}\n\n{url}\n\n{hashtags}"
	case Cancelled:
		return "Cancelled: " + locationName + " at {venue} on {date} is off. Sorry!\n\n{url}\n\n{hashtags}"
	}
	return locationName + " this month: {venue}, {date}, {time}.\n{address}\n\n{url}\n\n{hashtags}"
}

// Details are what a post says about its event.
type Details struct {
	Title, Venue, Address, URL string
	Starts, Ends               time.Time // in the location's zone
	Hashtags                   []string  // without the #
}

func clock(t time.Time) string {
	if t.Minute() == 0 {
		return t.Format("3PM")
	}
	return t.Format("3:04PM")
}

func (d Details) values() map[string]string {
	tags := make([]string, len(d.Hashtags))
	for i, h := range d.Hashtags {
		tags[i] = "#" + h
	}
	venue := d.Venue
	if venue == "" {
		venue = d.Title
	}
	return map[string]string{
		"{title}": d.Title, "{venue}": venue, "{date}": d.Starts.Format("Monday, January 2"),
		"{time}": clock(d.Starts) + "–" + clock(d.Ends), "{address}": d.Address, "{url}": d.URL,
		"{hashtags}": strings.Join(tags, " "),
	}
}

// Source is a fingerprint of what the post says about the event, to tell
// whether an edit changed anything a post shows.
func (d Details) Source() string {
	v := d.values()
	h := sha256.New()
	for _, p := range Placeholders {
		if p != "{hashtags}" {
			h.Write([]byte(v[p] + "\x00"))
		}
	}
	return hex.EncodeToString(h.Sum(nil)[:12])
}

var blankRuns = regexp.MustCompile(`\n{3,}`)

// Render fills a template. Lines left blank by an empty value are folded,
// so a venue with no address does not leave a gap.
func Render(tmpl string, d Details) string {
	v := d.values()
	pairs := make([]string, 0, 2*len(v))
	for _, p := range Placeholders {
		pairs = append(pairs, p, v[p])
	}
	out := strings.NewReplacer(pairs...).Replace(tmpl)
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	return strings.TrimSpace(blankRuns.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"))
}

var placeholderRE = regexp.MustCompile(`\{[^{}\s]*\}`)

// CheckTemplate refuses unknown placeholders and over-long templates.
func CheckTemplate(field, tmpl string) error {
	if utf8.RuneCountInString(tmpl) > MaxTemplate {
		return apierr.Field(field, "A template can be at most %d characters.", MaxTemplate)
	}
	for _, p := range placeholderRE.FindAllString(tmpl, -1) {
		if !slices.Contains(Placeholders, p) {
			return apierr.Field(field, "%s is not a placeholder. Use %s.", p, strings.Join(Placeholders, ", "))
		}
	}
	return nil
}

var hashtagRE = regexp.MustCompile(`^[\p{Ll}\p{N}_]{1,64}$`)

// CleanHashtags lowercases, drops a leading #, removes repeats, and allows
// at most MaxHashtags.
func CleanHashtags(in []string) ([]string, error) {
	out := []string{}
	for _, h := range in {
		h = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(h), "#"))
		if h == "" || slices.Contains(out, h) {
			continue
		}
		if !hashtagRE.MatchString(h) || isDigits(h) {
			return nil, apierr.Field("hashtags", "#%s is not a hashtag: use letters, digits and _, not only digits.", h)
		}
		out = append(out, h)
	}
	if len(out) > MaxHashtags {
		return nil, apierr.Field("hashtags", "Use at most %d hashtags; more reads as spam.", MaxHashtags)
	}
	return out, nil
}

func isDigits(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// Limit is a network's post length limit.
func Limit(network string) int {
	if network == Bluesky {
		return bluesky.MaxGraphemes
	}
	return mastodon.MaxCharacters
}

// Length counts a body the way its network does: graphemes on Bluesky,
// characters with every link as 23 on Mastodon.
func Length(network, body string) int {
	if network == Bluesky {
		return bluesky.GraphemeCount(body)
	}
	return mastodon.CountCharacters(body)
}

// CheckBody says what is wrong with a body for a network, or "".
func CheckBody(network, body string) string {
	name := map[string]string{Bluesky: "Bluesky", Mastodon: "Mastodon"}[network]
	switch {
	case strings.TrimSpace(body) == "":
		return "The post is empty."
	case Length(network, body) > Limit(network):
		unit := "characters"
		if network == Bluesky {
			unit = "characters (graphemes)"
		}
		return fmt.Sprintf("Too long for %s: %d of %d %s.", name, Length(network, body), Limit(network), unit)
	case network == Bluesky && len(body) > bluesky.MaxTextBytes:
		return "Too long for Bluesky."
	}
	return ""
}
