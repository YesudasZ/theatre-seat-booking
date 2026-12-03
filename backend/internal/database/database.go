// Package database opens the connection pool to PostgreSQL.
package database

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Docker Compose already starts the API only after the database passes its
// health check. The API waits a little by itself as well, because that check
// does not help when the API runs without Compose, or when the database is
// restarting at the moment the API starts.
const (
	maxConnectAttempts = 30
	// One attempt may take this long at most. Without a limit, a database that
	// accepts the connection but never answers would hold a single attempt for
	// two minutes (a limit pgx sets by itself) and print nothing meanwhile.
	attemptTimeout = 5 * time.Second
	retryDelay     = 1 * time.Second
)

// Connect opens a connection pool and waits until the database answers.
// It gives up after maxConnectAttempts attempts (about three minutes at the
// very most), or as soon as ctx is cancelled.
func Connect(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	// New only reads the URL. It opens no connection, so a database that is
	// not up yet is noticed by the first Ping below, not here. The text of
	// this error repeats the URL, with the password masked by pgx.
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("read database URL: %w", err)
	}

	for attempt := 1; attempt <= maxConnectAttempts; attempt++ {
		attemptContext, cancel := context.WithTimeout(ctx, attemptTimeout)
		err = pool.Ping(attemptContext)
		// Released here and not with defer: a defer only runs when Connect
		// returns, and the loop makes a new context on every round.
		cancel()
		if err == nil {
			return pool, nil
		}
		// Only the attempt number and the error are logged, never the URL:
		// the URL contains the password.
		slog.Warn("database is not answering yet", "attempt", attempt, "error", err)

		// That was the last attempt, so there is nothing left to wait for.
		if attempt == maxConnectAttempts {
			break
		}

		// Wait before the next attempt, but stop at once when ctx is cancelled
		// (the process was asked to quit). Whichever happens first wins.
		select {
		case <-ctx.Done():
			pool.Close()
			return nil, fmt.Errorf("stopped while waiting for the database: %w", ctx.Err())
		case <-time.After(retryDelay):
		}
	}

	// The pool is of no use without a database, so release what it holds.
	pool.Close()
	return nil, fmt.Errorf("database did not answer after %d attempts: %w", maxConnectAttempts, err)
}
