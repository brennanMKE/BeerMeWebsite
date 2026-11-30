package auth

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNotEmail(t *testing.T) {
	for in, want := range map[string]string{"Brennan": "Brennan", "": "", "someone@example.com": ""} {
		if got := notEmail(in); got != want {
			t.Errorf("notEmail(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMeViewHasNoEmail(t *testing.T) {
	b, _ := json.Marshal(MeView{SignedIn: true, Name: "Brennan", Organizer: &Organizer{ID: "1", DisplayName: "Brennan"}})
	if strings.Contains(string(b), "email") {
		t.Errorf("MeView JSON carries an email field: %s", b)
	}
}
