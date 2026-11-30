// Package migrations holds the SQL migrations, applied in name order on start.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
