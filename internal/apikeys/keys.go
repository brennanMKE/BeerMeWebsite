// Package apikeys owns API keys (docs/api.md): bearer keys an organizer
// makes for an agent or a script, with scopes, an expiry and revocation,
// and the single-use upload tickets the MCP server hands out. Only the
// SHA-256 of a key is stored, and a presented key is compared with a stored
// hash in constant time.
package apikeys

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/brennanMKE/BeerMeWebsite/internal/apierr"
	"github.com/brennanMKE/BeerMeWebsite/internal/audit"
	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
)

const (
	// Prefix marks every API key, so it can be routed before any lookup and
	// found by secret scanners.
	Prefix = "bm_"
	// Length is len(Prefix) plus 43 characters of unpadded base64url over
	// 32 random bytes.
	Length = 46
	// DisplayLength is how much of a key is kept in the clear: shown in the
	// list, and the index it is looked up by before the hash compare.
	DisplayLength = 12
	// DefaultLifetime is a new key's expiry when none is asked for.
	DefaultLifetime = 90 * 24 * time.Hour
	// MaxLifetime is the longest expiry a key may have.
	MaxLifetime = 365 * 24 * time.Hour
	// LastUsedInterval is the least time between last_used_at writes for one
	// key, so a busy client is not a write per request.
	LastUsedInterval = time.Minute
)

// ErrInvalid covers a malformed, unknown, revoked or expired key, and one
// whose organizer is disabled, alike: callers cannot tell them apart.
var ErrInvalid = errors.New("apikeys: invalid key")

// Generate returns a new secret with prefix: prefix and 32 random bytes in
// unpadded base64url.
func Generate(prefix string) (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return prefix + base64.RawURLEncoding.EncodeToString(b[:]), nil
}

// Hash is the SHA-256 of a secret. The secret has 256 bits of entropy, so a
// slow KDF adds nothing.
func Hash(secret string) []byte {
	sum := sha256.Sum256([]byte(secret))
	return sum[:]
}

// Equal compares a presented secret with a stored hash in constant time.
func Equal(secret string, hash []byte) bool {
	return subtle.ConstantTimeCompare(Hash(secret), hash) == 1
}

// LooksLikeKey reports whether s has an API key's shape.
func LooksLikeKey(s string) bool {
	return strings.HasPrefix(s, Prefix) && len(s) == Length
}

// Key is an api_keys row. It never holds the secret.
type Key struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix" jsonschema:"the key's first 12 characters"`
	Scopes     []string   `json:"scopes"`
	CreatedAt  time.Time  `json:"createdAt"`
	ExpiresAt  time.Time  `json:"expiresAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
	RevokedAt  *time.Time `json:"revokedAt"`
	Status     string     `json:"status" jsonschema:"active, expired or revoked"`
}

func (k *Key) setStatus(now time.Time) {
	switch {
	case k.RevokedAt != nil:
		k.Status = "revoked"
	case !now.Before(k.ExpiresAt):
		k.Status = "expired"
	default:
		k.Status = "active"
	}
}

// Store reads and writes api_keys and upload_tickets.
type Store struct {
	Pool *pgxpool.Pool
	Now  func() time.Time // nil is time.Now
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

const keyCols = `id, name, prefix, scopes, created_at, expires_at, last_used_at, revoked_at`

func scanKey(row pgx.Row, now time.Time) (Key, error) {
	var k Key
	err := row.Scan(&k.ID, &k.Name, &k.Prefix, &k.Scopes, &k.CreatedAt, &k.ExpiresAt, &k.LastUsedAt, &k.RevokedAt)
	k.setStatus(now)
	return k, err
}

// NewKey is what an organizer asks for.
type NewKey struct {
	Name          string
	Scopes        []string
	Preset        string
	ExpiresInDays int // 0 is DefaultLifetime
}

// Create makes a key for o and returns it with its secret, which is never
// stored or shown again. The audit log records it.
func (s *Store) Create(ctx context.Context, o *auth.Organizer, in NewKey) (Key, string, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > 80 {
		return Key{}, "", apierr.Field("name", "Give the key a name of 1 to 80 characters, such as \"Claude Code on my laptop\".")
	}
	scopes := in.Scopes
	if in.Preset != "" {
		if len(scopes) > 0 {
			return Key{}, "", apierr.Field("preset", "Give a preset or a list of scopes, not both.")
		}
		if scopes = Preset(in.Preset, o.IsAdmin); scopes == nil {
			return Key{}, "", apierr.Field("preset", "The preset must be %q or %q.", PresetReadOnly, PresetAll)
		}
	}
	if len(scopes) == 0 {
		return Key{}, "", apierr.Field("scopes", "Choose at least one scope, or the %q or %q preset.", PresetReadOnly, PresetAll)
	}
	for _, sc := range scopes {
		if !IsKnown(sc) {
			return Key{}, "", apierr.Field("scopes", "%q is not a scope. Scopes: %s.", sc, strings.Join(Known, ", "))
		}
		if sc == OrganizersAdmin && !o.IsAdmin {
			return Key{}, "", apierr.Field("scopes", "Only an admin organizer can make a key with organizers:admin.")
		}
	}
	scopes = Normalize(scopes)
	life := DefaultLifetime
	if in.ExpiresInDays != 0 {
		life = time.Duration(in.ExpiresInDays) * 24 * time.Hour
		if in.ExpiresInDays < 1 || life > MaxLifetime {
			return Key{}, "", apierr.Field("expiresInDays", "A key lasts 1 to 365 days (90 by default).")
		}
	}
	secret, err := Generate(Prefix)
	if err != nil {
		return Key{}, "", fmt.Errorf("apikeys: generate: %w", err)
	}
	now := s.now()
	var k Key
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		k, err = scanKey(tx.QueryRow(ctx, `INSERT INTO api_keys (organizer_id, name, prefix, key_hash, scopes, created_at, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING `+keyCols,
			o.ID, name, secret[:DisplayLength], Hash(secret), scopes, now, now.Add(life)), now)
		if err != nil {
			return err
		}
		return audit.Write(ctx, tx, "api_key.created", "api_key:"+k.ID, map[string]any{"name": name, "scopes": scopes, "expires_at": k.ExpiresAt})
	})
	var pe interface{ SQLState() string }
	if errors.As(err, &pe) && pe.SQLState() == "23505" {
		return Key{}, "", apierr.Field("name", "You already have an active key named %q. Pick another name, or revoke that key first.", name)
	}
	if err != nil {
		return Key{}, "", err
	}
	return k, secret, nil
}

// List returns o's keys, active ones first, newest first.
func (s *Store) List(ctx context.Context, organizerID string) ([]Key, error) {
	now := s.now()
	rows, err := s.Pool.Query(ctx, `SELECT `+keyCols+` FROM api_keys WHERE organizer_id = $1
		ORDER BY (revoked_at IS NOT NULL OR expires_at <= $2), created_at DESC`, organizerID, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Key{}
	for rows.Next() {
		k, err := scanKey(rows, now)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// Revoke ends one of o's keys at once.
func (s *Store) Revoke(ctx context.Context, organizerID, id string) (Key, error) {
	now := s.now()
	var k Key
	if !isUUID(id) {
		return k, apierr.NotFound("active key", "list_api_keys shows your keys")
	}
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		k, err = scanKey(tx.QueryRow(ctx, `UPDATE api_keys SET revoked_at = $3
			WHERE id = $1 AND organizer_id = $2 AND revoked_at IS NULL RETURNING `+keyCols, id, organizerID, now), now)
		if errors.Is(err, pgx.ErrNoRows) {
			return apierr.NotFound("active key", "list_api_keys shows your keys; a revoked key stays revoked")
		}
		if err != nil {
			return err
		}
		return audit.Write(ctx, tx, "api_key.revoked", "api_key:"+k.ID, map[string]any{"name": k.Name})
	})
	return k, err
}

// Resolve finds the active key secret belongs to and its organizer, who
// must be active too. The key is looked up by its clear prefix and its hash
// compared in constant time. last_used_at is written at most once per
// LastUsedInterval.
func (s *Store) Resolve(ctx context.Context, secret string) (*auth.Principal, error) {
	if !LooksLikeKey(secret) {
		return nil, ErrInvalid
	}
	now := s.now()
	rows, err := s.Pool.Query(ctx, `SELECT k.id, k.name, k.key_hash, k.scopes, k.expires_at, k.last_used_at,
			o.id, o.email, o.display_name, o.is_admin
		FROM api_keys k JOIN organizers o ON o.id = k.organizer_id
		WHERE k.prefix = $1 AND k.revoked_at IS NULL AND k.expires_at > $2
		  AND o.disabled_at IS NULL AND o.subject IS NOT NULL`, secret[:DisplayLength], now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var found *auth.Principal
	var lastUsed *time.Time
	for rows.Next() {
		var p auth.Principal
		var o auth.Organizer
		var hash []byte
		var exp time.Time
		var lu *time.Time
		if err := rows.Scan(&p.KeyID, &p.KeyName, &hash, &p.Scopes, &exp, &lu, &o.ID, &o.Email, &o.DisplayName, &o.IsAdmin); err != nil {
			return nil, err
		}
		if Equal(secret, hash) && found == nil {
			p.Organizer, p.ExpiresAt, p.Via = &o, &exp, "api_key"
			found, lastUsed = &p, lu
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if found == nil {
		return nil, ErrInvalid
	}
	if !found.Organizer.IsAdmin {
		// An organizer who lost admin keeps their key, without that scope.
		found.Scopes = intersect(found.Scopes, ForOrganizer(false))
	}
	if lastUsed == nil || now.Sub(*lastUsed) >= LastUsedInterval {
		if _, err := s.Pool.Exec(ctx, `UPDATE api_keys SET last_used_at = $2 WHERE id = $1`, found.KeyID, now); err != nil {
			return nil, err
		}
	}
	return found, nil
}

func intersect(a, b []string) []string {
	var out []string
	for _, s := range a {
		for _, t := range b {
			if s == t {
				out = append(out, s)
			}
		}
	}
	return out
}
