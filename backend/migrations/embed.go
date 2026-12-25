package migrations

import "embed"

// Files holds all SQL migration files built into the binary.
//go:embed *.sql
var Files embed.FS
