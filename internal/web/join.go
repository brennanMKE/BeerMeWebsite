package web

import (
	"errors"
	"net/http"
	"strings"

	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
)

// The join page (docs/invites.md). /join/<code> keeps the code in a
// short-lived cookie and sends the browser to /join, so the code leaves the
// address bar, history, logs and referrers. The person signs in or creates
// an account (coming back to /join), then presses Join, which redeems the
// invite for their account.

const joinCookieAge = 3600 // seconds: time enough to create an account

func (s *Server) joinCookieName() string {
	if strings.HasPrefix(s.BaseURL, "https://") {
		return "__Host-beerme-join"
	}
	return "beerme-join" // a __Host- cookie needs Secure, which plain-HTTP development can't set
}

func (s *Server) setJoinCookie(w http.ResponseWriter, code string, age int) {
	http.SetCookie(w, &http.Cookie{Name: s.joinCookieName(), Value: code, Path: "/", MaxAge: age,
		HttpOnly: true, Secure: strings.HasPrefix(s.BaseURL, "https://"), SameSite: http.SameSiteLaxMode})
}

func (s *Server) joinCode(r *http.Request) string {
	c, err := r.Cookie(s.joinCookieName())
	if err != nil {
		return ""
	}
	return c.Value
}

// joinLink takes the code out of the URL.
func (s *Server) joinLink(w http.ResponseWriter, r *http.Request) {
	code := r.PathValue("code")
	if len(code) > 100 {
		code = ""
	}
	s.setJoinCookie(w, code, joinCookieAge)
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/join", http.StatusSeeOther)
}

// joinPage shows the invite and what to do next.
func (s *Server) joinPage(w http.ResponseWriter, r *http.Request) {
	v := s.Auth.Join(r, s.joinCode(r), r.URL.Query().Get("error") == "taken")
	m := meta{Title: "Join the organizers - Beer Beer Beer", SiteName: "Beer Beer Beer Me",
		Description: "Accept an invite to organize SF Beer.", URL: s.BaseURL + "/join"}
	w.Header().Set("X-Robots-Tag", "noindex")
	w.Header().Set("Cache-Control", "no-store")
	s.html(w, http.StatusOK, page(s.shell(), m, "", map[string]any{"view": "join", "join": v}))
}

// joinPost redeems the invite for the signed-in person.
func (s *Server) joinPost(w http.ResponseWriter, r *http.Request) {
	if !s.Auth.SameOrigin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	res, signedIn, err := s.Auth.Redeem(r, s.joinCode(r))
	switch {
	case !signedIn:
		http.Redirect(w, r, "/join", http.StatusSeeOther)
	case errors.Is(err, auth.ErrEmailTaken):
		http.Redirect(w, r, "/join?error=taken", http.StatusSeeOther)
	case errors.Is(err, auth.ErrInviteInvalid):
		s.setJoinCookie(w, "", -1)
		http.Redirect(w, r, "/join", http.StatusSeeOther)
	case err != nil:
		s.fail(w, r, err)
	default:
		s.setJoinCookie(w, "", -1)
		to := "/admin"
		if res == auth.Joined || res == auth.MadeAdmin {
			to = "/admin?joined=" + string(res)
		}
		http.Redirect(w, r, to, http.StatusSeeOther)
	}
}
