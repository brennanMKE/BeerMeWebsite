package admin

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/brennanMKE/BeerMeWebsite/internal/apierr"
	"github.com/brennanMKE/BeerMeWebsite/internal/audit"
	"github.com/brennanMKE/BeerMeWebsite/internal/locations"
)

// ListVenues lists a location's venues by name, with how many events each
// has hosted.
func (s *Service) ListVenues(ctx context.Context, slug string) ([]VenueView, error) {
	c, err := s.locationBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT v.id, v.name, v.address, v.yelp_url, v.map_url, v.photo_asset,
			(SELECT count(*) FROM events e WHERE e.venue_id = v.id)
		FROM venues v WHERE v.location_id = $1 ORDER BY lower(v.name), v.address`, c.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []VenueView{}
	for rows.Next() {
		var v VenueView
		if err := rows.Scan(&v.ID, &v.Name, &v.Address, &v.Yelp, &v.Map, &v.PhotoID, &v.Events); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func isUnique(err error) bool {
	var pe interface{ SQLState() string }
	return errors.As(err, &pe) && pe.SQLState() == "23505"
}

// CreateVenue adds a venue. One with the same name and address is a
// conflict that names it, so the caller can use it instead.
func (s *Service) CreateVenue(ctx context.Context, slug string, in VenueInput) (VenueView, error) {
	c, err := s.locationBySlug(ctx, slug)
	if err != nil {
		return VenueView{}, err
	}
	if err := in.clean(); err != nil {
		return VenueView{}, err
	}
	var v VenueView
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `INSERT INTO venues (location_id, name, address, yelp_url, map_url)
			VALUES ($1, $2, $3, $4, $5) ON CONFLICT (location_id, name, address) DO NOTHING
			RETURNING id, name, address, yelp_url, map_url, photo_asset`,
			c.ID, in.Name, in.Address, in.Yelp, in.Map).Scan(&v.ID, &v.Name, &v.Address, &v.Yelp, &v.Map, &v.PhotoID)
		if errors.Is(err, pgx.ErrNoRows) {
			var id string
			tx.QueryRow(ctx, `SELECT id FROM venues WHERE location_id = $1 AND name = $2 AND address = $3`, c.ID, in.Name, in.Address).Scan(&id)
			return apierr.Conflict("%s at that address already exists as venue %s; use that venueId.", in.Name, id)
		}
		if err != nil {
			return err
		}
		return audit.Write(ctx, tx, "venue.created", "venue:"+v.ID, map[string]any{"name": in.Name})
	})
	return v, err
}

// VenuePatch is changes to a venue; a field left out keeps its value.
type VenuePatch struct {
	Name    *string `json:"name,omitempty"`
	Address *string `json:"address,omitempty"`
	Yelp    *string `json:"yelp,omitempty" jsonschema:"https URL; empty string clears"`
	Map     *string `json:"map,omitempty" jsonschema:"https URL; empty string clears"`
}

// UpdateVenue changes a venue. Its events change in calendars too, so
// each one's SEQUENCE goes up.
func (s *Service) UpdateVenue(ctx context.Context, id string, p VenuePatch) (VenueView, error) {
	notFound := apierr.NotFound("venue", "list_venues_admin gives the ids")
	if !isUUID(id) {
		return VenueView{}, notFound
	}
	var v VenueView
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var in VenueInput
		err := tx.QueryRow(ctx, `SELECT name, address, yelp_url, map_url FROM venues WHERE id = $1 FOR UPDATE`, id).
			Scan(&in.Name, &in.Address, &in.Yelp, &in.Map)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound
		}
		if err != nil {
			return err
		}
		for dst, src := range map[*string]*string{&in.Name: p.Name, &in.Address: p.Address, &in.Yelp: p.Yelp, &in.Map: p.Map} {
			if src != nil {
				*dst = *src
			}
		}
		if err := in.clean(); err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `UPDATE venues SET name = $2, address = $3, yelp_url = $4, map_url = $5, updated_at = now()
			WHERE id = $1 RETURNING id, name, address, yelp_url, map_url, photo_asset,
				(SELECT count(*) FROM events e WHERE e.venue_id = $1)`,
			id, in.Name, in.Address, in.Yelp, in.Map).Scan(&v.ID, &v.Name, &v.Address, &v.Yelp, &v.Map, &v.PhotoID, &v.Events)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `UPDATE events SET sequence = sequence + 1, updated_at = now() WHERE venue_id = $1
			RETURNING id, status`, id)
		if err != nil {
			return err
		}
		type ev struct{ id, status string }
		evs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ev, error) {
			var e ev
			return e, r.Scan(&e.id, &e.status)
		})
		if err != nil {
			return err
		}
		for _, e := range evs {
			if e.status != locations.Draft {
				if err := s.hook(ctx, tx, e.id, "update"); err != nil {
					return err
				}
			}
		}
		return audit.Write(ctx, tx, "venue.updated", "venue:"+id, map[string]any{"name": in.Name})
	})
	if isUnique(err) {
		return VenueView{}, &apierr.Error{Status: 409, Code: apierr.CodeConflict,
			Message: "Another venue already has that name and address.", Fields: map[string]string{"venue.name": "Another venue already has that name and address."}}
	}
	return v, err
}
