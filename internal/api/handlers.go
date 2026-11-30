package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/brennanMKE/BeerMeWebsite/internal/locations"
)

// Routes mounts the public JSON API.
func (s *Site) Routes(mux interface {
	HandleFunc(string, func(http.ResponseWriter, *http.Request))
}, log *slog.Logger) {
	mux.HandleFunc("GET /api/locations", func(w http.ResponseWriter, r *http.Request) {
		h, err := s.Home(r.Context())
		write(w, log, h, err)
	})
	mux.HandleFunc("GET /api/locations/{slug}", func(w http.ResponseWriter, r *http.Request) {
		p, err := s.Page(r.Context(), r.PathValue("slug"))
		write(w, log, p, err)
	})
}

func write(w http.ResponseWriter, log *slog.Logger, v any, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	switch {
	case errors.Is(err, locations.ErrNotFound):
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"error":"not_found"}`))
	case err != nil:
		log.Error("api", "err", err)
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error":"internal"}`))
	default:
		json.NewEncoder(w).Encode(v)
	}
}
