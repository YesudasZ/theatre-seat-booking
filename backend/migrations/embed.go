// Package migrations holds the SQL files that create the database schema.
package migrations

import "embed"

// FS holds every .sql file of this folder. The compiler copies the files into
// the binary, so the server needs no migration files on disk when it runs.
//
// The project keeps no other package-level variables. This one cannot be
// avoided: go:embed only works on a variable declared at package level, never
// on a local one.
//
//go:embed *.sql
var FS embed.FS
