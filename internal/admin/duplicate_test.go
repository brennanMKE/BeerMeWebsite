package admin

import (
	"testing"
	"time"
)

func TestNextMonthSameWeekday(t *testing.T) {
	la, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	const layout = "Mon 2006-01-02 15:04 MST"
	cases := []struct{ from, want string }{
		{"Tue 2026-12-08 18:00 PST", "Tue 2027-01-12 18:00 PST"}, // second Tuesday, over the new year
		{"Tue 2026-10-13 18:00 PDT", "Tue 2026-11-10 18:00 PST"}, // the clocks go back; still 6PM
		{"Tue 2027-02-09 18:00 PST", "Tue 2027-03-09 18:00 PST"}, // the same day number
		{"Tue 2027-03-09 18:30 PST", "Tue 2027-04-13 18:30 PDT"}, // the clocks go forward
		{"Tue 2026-09-01 18:00 PDT", "Tue 2026-10-06 18:00 PDT"}, // first Tuesday
		{"Tue 2026-09-29 18:00 PDT", "Tue 2026-10-27 18:00 PDT"}, // a fifth Tuesday becomes the last
		{"Sat 2027-01-30 21:00 PST", "Sat 2027-02-27 21:00 PST"}, // a fifth Saturday into February
	}
	for _, c := range cases {
		from, err := time.ParseInLocation(layout, c.from, la)
		if err != nil {
			t.Fatal(err)
		}
		if got := nextMonthSameWeekday(from).Format(layout); got != c.want {
			t.Errorf("%s -> %s, want %s", c.from, got, c.want)
		}
	}
}
