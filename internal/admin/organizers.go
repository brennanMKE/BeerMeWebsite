package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/brennanMKE/BeerMeWebsite/internal/apierr"
	"github.com/brennanMKE/BeerMeWebsite/internal/audit"
	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
	"github.com/brennanMKE/BeerMeWebsite/internal/paging"
)

// OrganizerView is an organizer, or an invitation not yet taken up.
type OrganizerView struct {
	ID           string     `json:"id"`
	Email        string     `json:"email"`
	Name         string     `json:"name"`
	IsAdmin      bool       `json:"isAdmin"`
	Status       string     `json:"status" jsonschema:"active, invited (has not signed in yet) or disabled"`
	CreatedAt    time.Time  `json:"createdAt"`
	LastSignInAt *time.Time `json:"lastSignInAt"`
}

const organizerCols = `id, email, display_name, is_admin, created_at, last_sign_in_at,
	CASE WHEN disabled_at IS NOT NULL THEN 'disabled' WHEN subject IS NULL THEN 'invited' ELSE 'active' END`

func scanOrganizer(row pgx.Row) (OrganizerView, error) {
	var o OrganizerView
	err := row.Scan(&o.ID, &o.Email, &o.Name, &o.IsAdmin, &o.CreatedAt, &o.LastSignInAt, &o.Status)
	return o, err
}

// ListOrganizers lists everyone who is, was or is invited to be an organizer.
func (s *Service) ListOrganizers(ctx context.Context) ([]OrganizerView, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+organizerCols+` FROM organizers
		ORDER BY disabled_at IS NOT NULL, lower(email)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OrganizerView{}
	for rows.Next() {
		o, err := scanOrganizer(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// Invite is a new organizer.
type Invite struct {
	Email   string `json:"email" jsonschema:"the address they sign in to accounts.beerbeerbeer.me with"`
	Name    string `json:"name,omitempty"`
	IsAdmin bool   `json:"isAdmin,omitempty" jsonschema:"may manage organizers too"`
}

// InviteOrganizer lets email become an organizer: the first sign-in with
// that verified address claims the invitation (auth.SignIn). Inviting a
// disabled organizer enables them again.
func (s *Service) InviteOrganizer(ctx context.Context, in Invite) (OrganizerView, error) {
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if a, err := mail.ParseAddress(email); err != nil || a.Address != email {
		return OrganizerView{}, apierr.Field("email", "Give one email address, such as someone@example.com.")
	}
	inviter, _ := auth.OrganizerFrom(ctx)
	var o OrganizerView
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var inviterID *string
		if inviter != nil {
			inviterID = &inviter.ID
		}
		var disabled bool
		err := tx.QueryRow(ctx, `SELECT disabled_at IS NOT NULL FROM organizers WHERE lower(email) = $1 FOR UPDATE`, email).Scan(&disabled)
		action := "organizer.invited"
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			o, err = scanOrganizer(tx.QueryRow(ctx, `INSERT INTO organizers (email, display_name, is_admin, invited_by)
				VALUES ($1, $2, $3, $4) RETURNING `+organizerCols, email, strings.TrimSpace(in.Name), in.IsAdmin, inviterID))
		case err != nil:
		case disabled:
			action = "organizer.enabled"
			o, err = scanOrganizer(tx.QueryRow(ctx, `UPDATE organizers SET disabled_at = NULL, is_admin = $2
				WHERE lower(email) = $1 RETURNING `+organizerCols, email, in.IsAdmin))
		default:
			return apierr.Conflict("%s is already an organizer or invited; list_organizers shows them.", email)
		}
		if err != nil {
			return err
		}
		return audit.Write(ctx, tx, action, "organizer:"+o.ID, map[string]any{"email": email, "is_admin": in.IsAdmin})
	})
	return o, err
}

// RemoveResult says what removing did.
type RemoveResult struct {
	ID     string `json:"id"`
	Result string `json:"result" jsonschema:"deleted (an invitation no one took up) or disabled (signed out of /admin and every API key stops working)"`
}

// RemoveOrganizer withdraws an invitation, or disables an organizer: they
// can no longer use /admin and their API keys stop working. The last
// active admin, and the caller themself, cannot be removed.
func (s *Service) RemoveOrganizer(ctx context.Context, id string) (RemoveResult, error) {
	notFound := apierr.NotFound("organizer", "list_organizers gives the ids")
	if !isUUID(id) {
		return RemoveResult{}, notFound
	}
	if me, ok := auth.OrganizerFrom(ctx); ok && me.ID == id {
		return RemoveResult{}, apierr.Conflict("You can't remove yourself; ask another admin.")
	}
	res := RemoveResult{ID: id}
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var email string
		var invited, admin, disabled bool
		err := tx.QueryRow(ctx, `SELECT email, subject IS NULL, is_admin, disabled_at IS NOT NULL FROM organizers WHERE id = $1 FOR UPDATE`, id).
			Scan(&email, &invited, &admin, &disabled)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound
		}
		if err != nil {
			return err
		}
		if disabled {
			return apierr.Conflict("%s is already disabled.", email)
		}
		if admin && !invited {
			var others int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM organizers WHERE is_admin AND disabled_at IS NULL
				AND subject IS NOT NULL AND id <> $1`, id).Scan(&others); err != nil {
				return err
			}
			if others == 0 {
				return apierr.Conflict("%s is the last admin; make another admin first.", email)
			}
		}
		if invited {
			res.Result = "deleted"
			if _, err := tx.Exec(ctx, `UPDATE organizers SET invited_by = NULL WHERE invited_by = $1`, id); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM organizers WHERE id = $1`, id); err != nil {
				return err
			}
		} else {
			res.Result = "disabled"
			if _, err := tx.Exec(ctx, `UPDATE organizers SET disabled_at = now() WHERE id = $1`, id); err != nil {
				return err
			}
		}
		return audit.Write(ctx, tx, "organizer."+res.Result, "organizer:"+id, map[string]any{"email": email})
	})
	return res, err
}

// AuditEntry is one line of the audit log.
type AuditEntry struct {
	ID      int64           `json:"id"`
	At      time.Time       `json:"at"`
	Action  string          `json:"action"`
	Subject string          `json:"subject"`
	Actor   string          `json:"actor" jsonschema:"the organizer's email, or empty for the system"`
	Via     string          `json:"via" jsonschema:"session, api_key, mcp or upload; empty before API keys"`
	KeyName string          `json:"keyName,omitempty" jsonschema:"the API key's name, when one was used"`
	Detail  json.RawMessage `json:"detail,omitempty"`
}

// AuditLog pages the audit log, newest first. Detail is left out unless
// asked for.
func (s *Service) AuditLog(ctx context.Context, p paging.Page, detail bool) ([]AuditEntry, *string, error) {
	size, err := p.Size()
	if err != nil {
		return nil, nil, err
	}
	var after struct {
		ID int64 `json:"id"`
	}
	if p.Cursor != "" {
		if err := paging.Decode(p.Cursor, &after); err != nil {
			return nil, nil, err
		}
	}
	rows, err := s.Pool.Query(ctx, `SELECT l.id, l.at, l.action, l.subject, coalesce(o.email, ''), l.via, l.api_key_name, l.detail
		FROM audit_log l LEFT JOIN organizers o ON o.id = l.actor
		WHERE $1::bigint = 0 OR l.id < $1::bigint ORDER BY l.id DESC LIMIT $2`, after.ID, size+1)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var e AuditEntry
		if err := rows.Scan(&e.ID, &e.At, &e.Action, &e.Subject, &e.Actor, &e.Via, &e.KeyName, &e.Detail); err != nil {
			return nil, nil, err
		}
		if len(out) == size {
			return out, paging.Encode(map[string]int64{"id": out[len(out)-1].ID}), nil
		}
		if !detail || string(e.Detail) == "{}" {
			e.Detail = nil
		}
		out = append(out, e)
	}
	return out, nil, rows.Err()
}
