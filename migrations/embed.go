// Package migrations embeds the SQL migrations, so tests and tools apply exactly the files in this folder.
package migrations

import "embed"

// FS holds every *.sql migration in goose format.
//
//go:embed *.sql
var FS embed.FS
