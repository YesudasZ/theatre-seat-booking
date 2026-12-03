package database

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"matinee/migrations"
)

// Migrate brings the database schema up to date. It runs every migration file
// this database has not seen yet, in the order of the numbers in the file
// names. On a database that is already up to date it changes nothing.
//
// goose remembers the files it has run in a table of its own,
// goose_db_version. It runs a file and writes that file's row into the table
// in one transaction, so a file that fails half-way leaves nothing behind.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	// goose does not know pgx. It talks to a database through database/sql,
	// the general database interface of the standard library. OpenDBFromPool
	// builds such a handle on top of our pool: every connection goose uses is
	// borrowed from the pool and given back, so no second set of connections
	// is opened.
	sqlDatabase := stdlib.OpenDBFromPool(pool)
	// Closing the handle does not close the pool. It stops the background
	// goroutine that database/sql starts for every handle it opens.
	defer sqlDatabase.Close()

	// The provider is an ordinary value that holds the dialect, the handle and
	// the files. goose also has older functions (SetDialect, SetBaseFS, Up)
	// that keep these in package-level variables. They are not used, because
	// this project has no global state.
	//
	// NewProvider only lists the embedded files. It does not use the database
	// yet, so an error here is about the files.
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDatabase, migrations.FS)
	if err != nil {
		return fmt.Errorf("read migration files: %w", err)
	}

	// Up runs the files that are still missing and returns one result for
	// each. The provider prints nothing unless it is told to, so the log lines
	// are written here.
	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	if len(results) == 0 {
		slog.Info("database schema is already up to date")
		return nil
	}
	for _, result := range results {
		slog.Info("migration applied", "file", result.Source.Path)
	}
	return nil
}
