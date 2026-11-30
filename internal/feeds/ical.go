package feeds

import (
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/brennanMKE/BeerMeWebsite/internal/locations"
)

const icalStamp = "20060102T150405Z"

// ICal writes the location's calendar (RFC 5545): every public event,
// cancelled ones with STATUS:CANCELLED so subscribed calendars drop them.
func ICal(w io.Writer, in Input) error {
	c := newCal(in)
	c.prop("X-WR-CALDESC", text(in.Location.Description))
	c.prop("REFRESH-INTERVAL;VALUE=DURATION", "PT6H")
	c.prop("X-PUBLISHED-TTL", "PT6H")
	for _, e := range in.Listing.All() {
		c.event(in, e)
	}
	return c.end(w)
}

// ICalEvent writes a calendar holding one event, for "add to calendar".
func ICalEvent(w io.Writer, in Input, e *locations.Event) error {
	c := newCal(in)
	c.event(in, e)
	return c.end(w)
}

type cal struct{ b strings.Builder }

func newCal(in Input) *cal {
	c := &cal{}
	c.prop("BEGIN", "VCALENDAR")
	c.prop("VERSION", "2.0")
	c.prop("PRODID", "-//"+UIDDomain+"//"+in.Location.Name+"//EN")
	c.prop("CALSCALE", "GREGORIAN")
	c.prop("METHOD", "PUBLISH")
	c.prop("X-WR-CALNAME", text(in.Location.Name))
	c.prop("X-WR-TIMEZONE", in.Location.TimeZone)
	return c
}

func (c *cal) event(in Input, e *locations.Event) {
	loc := in.Location.Loc()
	status := "CONFIRMED"
	if e.Cancelled() {
		status = "CANCELLED"
	}
	c.prop("BEGIN", "VEVENT")
	c.prop("UID", e.ID+"@"+UIDDomain)
	c.prop("DTSTAMP", e.UpdatedAt.UTC().Format(icalStamp))
	c.prop("LAST-MODIFIED", e.UpdatedAt.UTC().Format(icalStamp))
	c.prop("SEQUENCE", strconv.Itoa(e.Sequence))
	c.prop("STATUS", status)
	c.prop("SUMMARY", text(EntryTitle(&locations.Event{Title: in.Location.Name + " at " + e.Title, Status: e.Status})))
	c.prop("DTSTART", e.StartsAt.UTC().Format(icalStamp))
	c.prop("DTEND", e.EndsAt.UTC().Format(icalStamp))
	loc2 := VenueName(e)
	if a := Address(e); a != "" {
		loc2 += ", " + a
	}
	c.prop("LOCATION", text(loc2))
	desc := in.Location.Name + ", " + LongWhen(e.StartsAt, loc) + "."
	if y := YelpURL(e); y != "" {
		desc += "\nYelp: " + y
	}
	if m := MapURL(e); m != "" {
		desc += "\nMap: " + m
	}
	if e.LumaURL != "" {
		desc += "\nRSVP: " + e.LumaURL
	}
	if e.Notes != "" {
		desc += "\n\n" + e.Notes
	}
	c.prop("DESCRIPTION", text(desc))
	c.prop("URL", in.EventURL(e))
	c.prop("END", "VEVENT")
}

func (c *cal) end(w io.Writer) error {
	c.prop("END", "VCALENDAR")
	_, err := io.WriteString(w, c.b.String())
	return err
}

// prop writes "NAME:value", folded at 75 octets with CRLF endings.
func (c *cal) prop(name, value string) {
	c.b.WriteString(fold(name + ":" + value))
	c.b.WriteString("\r\n")
}

// text escapes a TEXT value (RFC 5545 §3.3.11).
func text(s string) string {
	r := strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`, "\r", `\n`)
	return r.Replace(s)
}

// fold splits a content line into lines of at most 75 octets, never inside
// a UTF-8 sequence; continuation lines start with one space (§3.1).
func fold(line string) string {
	const limit = 75
	if len(line) <= limit {
		return line
	}
	var b strings.Builder
	n := 0 // octets on the current physical line
	for _, r := range line {
		size := utf8.RuneLen(r)
		if n+size > limit {
			b.WriteString("\r\n ")
			n = 1
		}
		b.WriteRune(r)
		n += size
	}
	return b.String()
}
