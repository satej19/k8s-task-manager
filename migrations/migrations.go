// Package migrations embeds the versioned SQL files applied at startup.
package migrations

import "embed"

// FS contains every *.sql file in this directory.
//
//go:embed *.sql
var FS embed.FS
