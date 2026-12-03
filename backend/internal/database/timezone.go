package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CheckTimezone asks PostgreSQL once whether it knows the time zone name.
//
// The Go code never works with the zone itself. The name is only ever handed
// to SQL as a parameter (AT TIME ZONE $1), so PostgreSQL is the one that must
// know it. Asking at start-up means a typing mistake in APP_TIMEZONE stops the
// server at once with a clear message, instead of failing requests later.
func CheckTimezone(ctx context.Context, pool *pgxpool.Pool, timezone string) error {
	// Exec is enough: the row that comes back is of no interest, only whether
	// PostgreSQL accepts the name.
	_, err := pool.Exec(ctx, "SELECT now() AT TIME ZONE $1", timezone)
	if err == nil {
		return nil
	}

	// A *pgconn.PgError is an error message that PostgreSQL itself sent back:
	// the server was reached and said no, and the zone name is the only part
	// of this query it can object to. Every other error (a lost connection, a
	// start-up that is being cancelled) says nothing about the zone, so it
	// must not put the blame on the setting.
	var postgresError *pgconn.PgError
	if errors.As(err, &postgresError) {
		return fmt.Errorf("APP_TIMEZONE: PostgreSQL does not know the time zone %q: %w", timezone, err)
	}
	return fmt.Errorf("run the time zone query: %w", err)
}
