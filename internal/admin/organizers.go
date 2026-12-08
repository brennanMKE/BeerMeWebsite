package admin

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/brennanMKE/BeerMeWebsite/internal/apierr"
	"github.com/brennanMKE/BeerMeWebsite/internal/audit"
	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
	"github.com/brennanMKE/BeerMeWebsite/internal/paging"
)

// OrganizerView is an organizer, or an email invitation from before invite
// links that no one has taken up. It names people, never by email address.
type OrganizerView struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	IsAdmin      bool       `json:"isAdmin"`
	Status       string     `json:"status" jsonschema:"active, invited (an email invitation not yet taken up) or disabled"`
	CreatedAt    time.Time  `json:"createdAt"`
	LastSignInAt *time.Time `json:"lastSignInAt"`
}

const organizerCols = `id, display_name, is_admin, created_at, last_sign_in_at,
	CASE WHEN disabled_at IS NOT NULL THEN 'disabled' WHEN subject IS NULL THEN 'invited' ELSE 'active' END`

func scanOrganizer(row pgx.Row) (OrganizerView, error) {
	var o OrganizerView
	err := row.Scan(&o.ID, &o.Name, &o.IsAdmin, &o.CreatedAt, &o.LastSignInAt, &o.Status)
	o.Name = personName(o.Name, "Unnamed organizer")
	return o, err
}

// ListOrganizers lists everyone who is or was an organizer, and old email
// invitations not yet taken up.
func (s *Service) ListOrganizers(ctx context.Context) ([]OrganizerView, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+organizerCols+` FROM organizers
		ORDER BY disabled_at IS NOT NULL, subject IS NULL, lower(display_name), created_at`)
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
		var name string
		var invited, admin, disabled bool
		err := tx.QueryRow(ctx, `SELECT display_name, subject IS NULL, is_admin, disabled_at IS NOT NULL FROM organizers WHERE id = $1 FOR UPDATE`, id).
			Scan(&name, &invited, &admin, &disabled)
		name = personName(name, "That organizer")
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound
		}
		if err != nil {
			return err
		}
		if disabled {
			return apierr.Conflict("%s is already removed.", name)
		}
		if admin && !invited {
			var others int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM organizers WHERE is_admin AND disabled_at IS NULL
				AND subject IS NOT NULL AND id <> $1`, id).Scan(&others); err != nil {
				return err
			}
			if others == 0 {
				return apierr.Conflict("%s is the last admin; make another admin first.", name)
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
		return audit.Write(ctx, tx, "organizer."+res.Result, "organizer:"+id, nil)
	})
	return res, err
}

// AuditEntry is one line of the audit log.
type AuditEntry struct {
	ID      int64           `json:"id"`
	At      time.Time       `json:"at"`
	Action  string          `json:"action"`
	Subject string          `json:"subject"`
	Actor   string          `json:"actor" jsonschema:"the organizer's name, or empty for the system"`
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
	rows, err := s.Pool.Query(ctx, `SELECT l.id, l.at, l.action, l.subject, coalesce(o.display_name, ''), o.id IS NOT NULL, l.via, l.api_key_name, l.detail
		FROM audit_log l LEFT JOIN organizers o ON o.id = l.actor
		WHERE $1::bigint = 0 OR l.id < $1::bigint ORDER BY l.id DESC LIMIT $2`, after.ID, size+1)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var e AuditEntry
		var hasActor bool
		if err := rows.Scan(&e.ID, &e.At, &e.Action, &e.Subject, &e.Actor, &hasActor, &e.Via, &e.KeyName, &e.Detail); err != nil {
			return nil, nil, err
		}
		if hasActor {
			e.Actor = personName(e.Actor, "An organizer")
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
