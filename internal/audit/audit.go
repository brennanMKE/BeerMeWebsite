// Package audit writes the audit log: who changed what, and through which
// route (a browser session, an API key over REST or MCP, or an upload
// ticket). Every change writes its entry in the same transaction.
package audit

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/brennanMKE/BeerMeWebsite/internal/auth"
)

// Execer is a transaction or a pool.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Write records action on subject ("event:<id>") by the context's caller.
func Write(ctx context.Context, tx Execer, action, subject string, detail map[string]any) error {
	var actor, keyID *string
	keyName, via := "", ""
	if p, ok := auth.PrincipalFrom(ctx); ok {
		actor, via = &p.Organizer.ID, p.Via
		if p.KeyID != "" {
			keyID, keyName = &p.KeyID, p.KeyName
		}
	}
	if detail == nil {
		detail = map[string]any{}
	}
	d, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO audit_log (actor, action, subject, detail, api_key_id, api_key_name, via)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`, actor, action, subject, d, keyID, keyName, via)
	return err
}
