package admin

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/brennanMKE/BeerMeWebsite/internal/apierr"
	"github.com/brennanMKE/BeerMeWebsite/internal/audit"
	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
)

// InviteView is an organizer invite (docs/invites.md). People are named,
// never shown by email address.
type InviteView struct {
	ID        string     `json:"id"`
	Note      string     `json:"note"`
	IsAdmin   bool       `json:"isAdmin"`
	CreatedBy string     `json:"createdBy" jsonschema:"the name of the admin who made it"`
	CreatedAt time.Time  `json:"createdAt"`
	ExpiresAt time.Time  `json:"expiresAt"`
	Status    string     `json:"status" jsonschema:"open, used, revoked or expired"`
	UsedBy    string     `json:"usedBy,omitempty" jsonschema:"the name of the organizer who used it"`
	UsedAt    *time.Time `json:"usedAt,omitempty"`
}

const inviteCols = `i.id, i.note, i.is_admin, coalesce(c.display_name, ''), i.created_at, i.expires_at,
	CASE WHEN i.used_at IS NOT NULL THEN 'used' WHEN i.revoked_at IS NOT NULL THEN 'revoked'
		WHEN i.expires_at <= now() THEN 'expired' ELSE 'open' END,
	coalesce(u.display_name, ''), i.used_at`

const inviteFrom = ` FROM organizer_invites i
	LEFT JOIN organizers c ON c.id = i.created_by
	LEFT JOIN organizers u ON u.id = i.used_by`

func scanInvite(row pgx.Row) (InviteView, error) {
	var v InviteView
	err := row.Scan(&v.ID, &v.Note, &v.IsAdmin, &v.CreatedBy, &v.CreatedAt, &v.ExpiresAt, &v.Status, &v.UsedBy, &v.UsedAt)
	v.CreatedBy = personName(v.CreatedBy, "An organizer")
	if v.UsedAt != nil {
		v.UsedBy = personName(v.UsedBy, "an organizer")
	}
	return v, err
}

// personName is a display name fit to show: never an email address.
func personName(name, otherwise string) string {
	if name = strings.TrimSpace(name); name == "" || strings.Contains(name, "@") {
		return otherwise
	}
	return name
}

// ListInvites lists invites, newest first: open ones, and the rest from the
// last 90 days.
func (s *Service) ListInvites(ctx context.Context) ([]InviteView, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+inviteCols+inviteFrom+`
		WHERE i.created_at > now() - interval '90 days' OR (`+auth.InviteLive+`)
		ORDER BY i.created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InviteView{}
	for rows.Next() {
		v, err := scanInvite(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// NewInvite is an invite to make.
type NewInvite struct {
	Note    string `json:"note,omitempty" jsonschema:"who it is for, so you can tell your invites apart; shown on the join page"`
	IsAdmin bool   `json:"isAdmin,omitempty" jsonschema:"the organizer it makes may manage organizers too"`
	Days    int    `json:"days,omitempty" jsonschema:"days it can be used, 1 to 30; default 7"`
}

// CreatedInvite is a new invite and its link, which is shown only here.
type CreatedInvite struct {
	Invite InviteView `json:"invite"`
	URL    string     `json:"url" jsonschema:"the link to send; it is not shown again"`
}

// CreateInvite makes a single-use invite link. Only an admin can.
func (s *Service) CreateInvite(ctx context.Context, baseURL string, in NewInvite) (CreatedInvite, error) {
	me, ok := auth.OrganizerFrom(ctx)
	if !ok || !me.IsAdmin {
		return CreatedInvite{}, apierr.Forbidden("Only an admin can invite organizers.")
	}
	note := strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(note) > 200 {
		return CreatedInvite{}, apierr.Field("note", "Keep the note to 200 characters.")
	}
	if strings.Contains(note, "@") {
		return CreatedInvite{}, apierr.Field("note", "Name the person rather than giving an email address: the note is shown on the join page.")
	}
	days := in.Days
	if days == 0 {
		days = 7
	}
	if days < 1 || days > 30 {
		return CreatedInvite{}, apierr.Field("days", "An invite lasts 1 to 30 days.")
	}
	code, hash, err := auth.NewInviteCode()
	if err != nil {
		return CreatedInvite{}, err
	}
	var out CreatedInvite
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var id string
		if err := tx.QueryRow(ctx, `INSERT INTO organizer_invites (token_hash, created_by, note, is_admin, expires_at)
			VALUES ($1, $2, $3, $4, now() + make_interval(days => $5)) RETURNING id`, hash, me.ID, note, in.IsAdmin, days).Scan(&id); err != nil {
			return err
		}
		v, err := scanInvite(tx.QueryRow(ctx, `SELECT `+inviteCols+inviteFrom+` WHERE i.id = $1`, id))
		if err != nil {
			return err
		}
		out = CreatedInvite{Invite: v, URL: strings.TrimRight(baseURL, "/") + "/join/" + code}
		return audit.Write(ctx, tx, "invite.created", "invite:"+id, map[string]any{"is_admin": in.IsAdmin, "days": days})
	})
	return out, err
}

// RevokeInvite stops an open invite at once.
func (s *Service) RevokeInvite(ctx context.Context, id string) (InviteView, error) {
	notFound := apierr.NotFound("invite", "list_invites gives the ids")
	if !isUUID(id) {
		return InviteView{}, notFound
	}
	if me, ok := auth.OrganizerFrom(ctx); !ok || !me.IsAdmin {
		return InviteView{}, apierr.Forbidden("Only an admin can revoke invites.")
	}
	var v InviteView
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var used, revoked bool
		err := tx.QueryRow(ctx, `SELECT used_at IS NOT NULL, revoked_at IS NOT NULL FROM organizer_invites WHERE id = $1 FOR UPDATE`, id).
			Scan(&used, &revoked)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound
		}
		if err != nil {
			return err
		}
		if used {
			return apierr.Conflict("That invite has been used; remove the organizer instead.")
		}
		if !revoked {
			if _, err := tx.Exec(ctx, `UPDATE organizer_invites SET revoked_at = now() WHERE id = $1`, id); err != nil {
				return err
			}
			if err := audit.Write(ctx, tx, "invite.revoked", "invite:"+id, nil); err != nil {
				return err
			}
		}
		v, err = scanInvite(tx.QueryRow(ctx, `SELECT `+inviteCols+inviteFrom+` WHERE i.id = $1`, id))
		return err
	})
	return v, err
}
