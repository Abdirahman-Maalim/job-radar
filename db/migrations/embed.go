// Package migrations holds versioned SQL schema changes, embedded into the binary.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
