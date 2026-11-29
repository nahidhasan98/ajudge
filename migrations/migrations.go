// Package migrations embeds the SQL schema migrations (goose format) so the
// binary can migrate the database on start.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
