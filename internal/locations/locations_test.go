package locations

import (
	"testing"
	"time"
)

func TestSplit(t *testing.T) {
	now := time.Date(2026, 11, 29, 20, 0, 0, 0, time.UTC)
	ev := func(id string, startHours float64, status string) *Event {
		s := now.Add(time.Duration(startHours * float64(time.Hour)))
		return &Event{ID: id, StartsAt: s, EndsAt: s.Add(2 * time.Hour), Status: status}
	}
	events := []*Event{
		ev("past-old", -1000, Published),
		ev("running", -1, Published), // started, not over: still upcoming
		ev("next-cancelled", 24, Cancelled),
		ev("later", 48, Published),
		ev("past-new", -100, Published),
		ev("past-oldest", -2000, Published),
	}
	l := Split(events, now, 2)
	ids := func(es []*Event) (out []string) {
		for _, e := range es {
			out = append(out, e.ID)
		}
		return
	}
	if got := ids(l.Upcoming); len(got) != 3 || got[0] != "running" || got[1] != "next-cancelled" || got[2] != "later" {
		t.Errorf("upcoming = %v", got)
	}
	if got := ids(l.Past); len(got) != 2 || got[0] != "past-new" || got[1] != "past-old" {
		t.Errorf("past = %v (newest first, limited to 2)", got)
	}
	if l.Next().ID != "running" || l.Featured().ID != "running" {
		t.Errorf("next = %s", l.Next().ID)
	}
	l = Split([]*Event{ev("a", -100, Published), ev("b", 24, Cancelled)}, now, -1)
	if l.Next() != nil || l.Featured().ID != "a" {
		t.Error("with nothing on, feature the latest past event")
	}
}
