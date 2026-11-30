package apikeys

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
)

// TicketPrefix marks an upload ticket's secret.
const TicketPrefix = "bmu_"

// TicketLifetime is how long an upload ticket can be used.
const TicketLifetime = 10 * time.Minute

// ErrTicket covers an unknown, used, expired or mismatched ticket alike.
var ErrTicket = errors.New("apikeys: invalid upload ticket")

// Ticket is a claimed upload ticket: who may upload, to which location,
// with which alt text.
type Ticket struct {
	ID         string
	LocationID string
	AltText    string
	Principal  *auth.Principal
}

// CreateTicket makes a single-use ticket for the context's caller to upload
// one image to a location. It returns the ticket id (for the URL), its
// secret (for the Authorization header) and its expiry.
func (s *Store) CreateTicket(ctx context.Context, p *auth.Principal, locationID, alt string) (string, string, time.Time, error) {
	secret, err := Generate(TicketPrefix)
	if err != nil {
		return "", "", time.Time{}, fmt.Errorf("apikeys: ticket: %w", err)
	}
	now := s.now()
	exp := now.Add(TicketLifetime)
	var keyID *string
	if p.KeyID != "" {
		keyID = &p.KeyID
	}
	var id string
	err = s.Pool.QueryRow(ctx, `INSERT INTO upload_tickets (secret_hash, location_id, organizer_id, api_key_id, alt_text, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`, Hash(secret), locationID, p.Organizer.ID, keyID, alt, now, exp).Scan(&id)
	return id, secret, exp, err
}

// ClaimTicket marks a ticket used and returns it, if secret matches its
// hash (in constant time), it is unused and unexpired, and its organizer
// and key are still active. Release it if the upload then fails.
func (s *Store) ClaimTicket(ctx context.Context, id, secret string) (*Ticket, error) {
	if !isUUID(id) || len(secret) != len(TicketPrefix)+43 {
		return nil, ErrTicket
	}
	now := s.now()
	var hash []byte
	var t Ticket
	var o auth.Organizer
	var keyID, keyName *string
	err := s.Pool.QueryRow(ctx, `SELECT t.secret_hash, t.location_id, t.alt_text, o.id, o.email, o.display_name, o.is_admin, k.id, k.name
		FROM upload_tickets t JOIN organizers o ON o.id = t.organizer_id
		LEFT JOIN api_keys k ON k.id = t.api_key_id
		WHERE t.id = $1 AND t.used_at IS NULL AND t.expires_at > $2 AND o.disabled_at IS NULL
		  AND (t.api_key_id IS NULL OR (k.revoked_at IS NULL AND k.expires_at > $2))`, id, now).
		Scan(&hash, &t.LocationID, &t.AltText, &o.ID, &o.Email, &o.DisplayName, &o.IsAdmin, &keyID, &keyName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrTicket
	}
	if err != nil {
		return nil, err
	}
	if !Equal(secret, hash) {
		return nil, ErrTicket
	}
	tag, err := s.Pool.Exec(ctx, `UPDATE upload_tickets SET used_at = $2 WHERE id = $1 AND used_at IS NULL`, id, now)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, ErrTicket
	}
	t.ID = id
	t.Principal = &auth.Principal{Organizer: &o, Via: "upload", Scopes: []string{ImagesWrite}}
	if keyID != nil {
		t.Principal.KeyID, t.Principal.KeyName = *keyID, *keyName
	}
	return &t, nil
}

// ReleaseTicket makes a claimed ticket usable again after a failed upload.
func (s *Store) ReleaseTicket(ctx context.Context, id string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE upload_tickets SET used_at = NULL WHERE id = $1 AND asset_id IS NULL`, id)
	return err
}

// FinishTicket records the asset a ticket uploaded.
func (s *Store) FinishTicket(ctx context.Context, id, assetID string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE upload_tickets SET asset_id = $2 WHERE id = $1`, id, assetID)
	return err
}

func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
				return false
			}
		}
	}
	return true
}
