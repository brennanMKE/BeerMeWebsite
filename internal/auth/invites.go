package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"

	"github.com/Kolonnade/Portiko/rp"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Organizer invites (docs/invites.md). An admin makes a single-use link,
// /join/<code>; the first signed-in account to use it becomes an organizer.
// The invite is bound to that account's Portiko subject, never to an email
// address. internal/admin makes, lists and revokes them; this file reads
// and redeems them, since redeeming happens at sign-in, before there is an
// organizer to act as.

// NewInviteCode returns a fresh invite code and the hash to store.
func NewInviteCode() (code string, hash []byte, err error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	code = base64.RawURLEncoding.EncodeToString(b)
	return code, InviteHash(code), nil
}

// InviteHash is what is stored for a code.
func InviteHash(code string) []byte {
	h := sha256.Sum256([]byte(code))
	return h[:]
}

// InviteLive is the SQL condition on an invite row `i` that lets it be
// used: not revoked, used or expired, and made by someone who is still an
// active admin.
const InviteLive = `i.revoked_at IS NULL AND i.used_at IS NULL AND i.expires_at > now()
	AND EXISTS (SELECT 1 FROM organizers c WHERE c.id = i.created_by AND c.is_admin AND c.disabled_at IS NULL)`

// InviteInfo is what the join page shows about a usable invite. It never
// names an email address.
type InviteInfo struct {
	Inviter string `json:"inviter"`
	Note    string `json:"note,omitempty"`
	IsAdmin bool   `json:"isAdmin"`
}

// ErrInviteInvalid is an invite that cannot be used: unknown, used,
// revoked, expired, or made by someone who is no longer an admin.
var ErrInviteInvalid = errors.New("auth: the invite can't be used")

// LookupInvite describes a usable invite.
func LookupInvite(ctx context.Context, pool *pgxpool.Pool, code string) (InviteInfo, error) {
	var in InviteInfo
	if code == "" {
		return in, ErrInviteInvalid
	}
	err := pool.QueryRow(ctx, `SELECT o.display_name, i.note, i.is_admin
		FROM organizer_invites i JOIN organizers o ON o.id = i.created_by
		WHERE i.token_hash = $1 AND `+InviteLive, InviteHash(code)).Scan(&in.Inviter, &in.Note, &in.IsAdmin)
	if errors.Is(err, pgx.ErrNoRows) {
		return in, ErrInviteInvalid
	}
	if in.Inviter = notEmail(in.Inviter); in.Inviter == "" {
		in.Inviter = "An organizer"
	}
	return in, err
}

// JoinResult says what redeeming an invite did.
type JoinResult string

const (
	Joined    JoinResult = "joined"     // a new organizer, or a disabled one enabled again
	MadeAdmin JoinResult = "made_admin" // an organizer the admin invite made an admin
	Already   JoinResult = "already"    // already an organizer; the invite was not used
)

// ErrEmailTaken is a sign-in whose address belongs to another organizer
// account, which the unique email index refuses.
var ErrEmailTaken = errors.New("auth: another organizer account has this email address")

// RedeemInvite makes the signed-in account (subject) an organizer with the
// invite code. It spends the invite only when it changes something: an
// organizer who already has what it gives keeps it for someone else. The
// invite is spent by one conditional UPDATE in the same transaction, so of
// two people racing for one link exactly one gets in.
func RedeemInvite(ctx context.Context, pool *pgxpool.Pool, code, subject, email, name string) (JoinResult, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	name = notEmail(strings.TrimSpace(name))
	if subject == "" || email == "" {
		return "", errors.New("auth: the session carries no subject or email")
	}
	var res JoinResult
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		var inviteID, createdBy string
		var makesAdmin bool
		err := tx.QueryRow(ctx, `SELECT i.id, i.created_by, i.is_admin FROM organizer_invites i
			WHERE i.token_hash = $1 AND `+InviteLive, InviteHash(code)).Scan(&inviteID, &createdBy, &makesAdmin)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInviteInvalid
		}
		if err != nil {
			return err
		}

		var id string
		var isAdmin, disabled bool
		err = tx.QueryRow(ctx, `SELECT id, is_admin, disabled_at IS NOT NULL FROM organizers WHERE subject = $1 FOR UPDATE`, subject).
			Scan(&id, &isAdmin, &disabled)
		action := "organizer.joined"
		switch {
		case err == nil && !disabled && (isAdmin || !makesAdmin):
			res = Already
			return nil
		case err == nil:
			res = Joined
			if disabled {
				action = "organizer.enabled"
			} else {
				res, action = MadeAdmin, "organizer.made_admin"
			}
			_, err = tx.Exec(ctx, `UPDATE organizers SET disabled_at = NULL, is_admin = is_admin OR $2 WHERE id = $1`, id, makesAdmin)
		case errors.Is(err, pgx.ErrNoRows):
			res = Joined
			// An email invitation from before invite links, else a new row.
			err = tx.QueryRow(ctx, `UPDATE organizers SET subject = $1, last_sign_in_at = now(), is_admin = is_admin OR $3,
					display_name = CASE WHEN $4 <> '' THEN $4 ELSE display_name END
				WHERE lower(email) = $2 AND subject IS NULL RETURNING id`, subject, email, makesAdmin, name).Scan(&id)
			if errors.Is(err, pgx.ErrNoRows) {
				err = tx.QueryRow(ctx, `INSERT INTO organizers (subject, email, display_name, is_admin, invited_by, last_sign_in_at)
					VALUES ($1, $2, $3, $4, $5, now()) ON CONFLICT (lower(email)) DO NOTHING RETURNING id`,
					subject, email, name, makesAdmin, createdBy).Scan(&id)
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrEmailTaken
				}
			}
		}
		if err != nil {
			return err
		}

		tag, err := tx.Exec(ctx, `UPDATE organizer_invites i SET used_by = $2, used_at = now()
			WHERE i.id = $1 AND `+InviteLive, inviteID, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrInviteInvalid // used, revoked or expired since it was read
		}
		_, err = tx.Exec(ctx, `INSERT INTO audit_log (actor, action, subject, detail, via)
			VALUES ($1, $2, $3, jsonb_build_object('invite', $4::text, 'invited_by', $5::text, 'is_admin', $6::boolean), 'session')`,
			id, action, "organizer:"+id, inviteID, createdBy, makesAdmin)
		return err
	})
	if err != nil {
		return "", err
	}
	return res, nil
}

// JoinView is what the join page shows: where the person stands with the
// invite they opened. It names no email address.
type JoinView struct {
	State         string      `json:"state"` // invalid, signin, ready, already, taken, unavailable
	Invite        *InviteInfo `json:"invite,omitempty"`
	Name          string      `json:"name,omitempty"` // the signed-in person
	SignInEnabled bool        `json:"signInEnabled"`
}

// Join describes the invite code for r's person; run it under Optional.
// taken asks it to say the last try failed because the account's address
// belongs to another organizer.
func (a *Auth) Join(r *http.Request, code string, taken bool) JoinView {
	v := JoinView{SignInEnabled: a.Enabled()}
	if a.state.Load() == nil {
		v.State = "unavailable"
		return v
	}
	info, err := LookupInvite(r.Context(), a.pool, code)
	if err != nil {
		if !errors.Is(err, ErrInviteInvalid) {
			a.log.Error("invite lookup", "err", err)
		}
		v.State = "invalid"
		return v
	}
	v.Invite = &info
	s, ok := rp.SessionFrom(r.Context())
	if !ok {
		v.State = "signin"
		return v
	}
	v.Name = notEmail(s.Name)
	o, err := a.OrganizerBySubject(r.Context(), s.Subject)
	switch {
	case taken:
		v.State = "taken"
	case err == nil && (o.IsAdmin || !info.IsAdmin):
		v.State = "already"
	default:
		v.State = "ready"
	}
	return v
}

// Redeem uses the invite code for r's signed-in person; run it under
// Optional. ok is false when no one is signed in.
func (a *Auth) Redeem(r *http.Request, code string) (res JoinResult, ok bool, err error) {
	s, signedIn := rp.SessionFrom(r.Context())
	if a.state.Load() == nil || !signedIn {
		return "", false, nil
	}
	res, err = RedeemInvite(r.Context(), a.pool, code, s.Subject, s.Email, s.Name)
	return res, true, err
}
