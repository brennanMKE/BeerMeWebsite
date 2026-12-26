package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWithoutCookies(t *testing.T) {
	h := withoutCookies(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public")
		w.WriteHeader(http.StatusOK)
	}))
	w := httptest.NewRecorder()
	http.SetCookie(w, &http.Cookie{Name: "session", Value: "x"}) // as Optional does
	h.ServeHTTP(w, httptest.NewRequest("GET", "/media/x", nil))
	if res := w.Result(); len(res.Cookies()) != 0 || res.Header.Get("Cache-Control") != "public" {
		t.Errorf("headers = %v, want no cookie", res.Header)
	}
}
