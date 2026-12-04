package booking

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// CreateShow adds a show to a theatre, together with one show_seats row for
// every seat of the theatre. Two admins scheduling the same theatre at the
// same moment go one after the other, because the theatre row is locked
// first. A clash with another show of the theatre is SHOW_OVERLAP and names
// that show.
func (s *Service) CreateShow(ctx context.Context, input ShowInput) (Show, error) {
	// Checked before the database is asked: title, duration, a readable start.
	startsAt, err := ValidateShowInput(input)
	if err != nil {
		return Show{}, err
	}
	// Stored trimmed: the same text whose length was just checked.
	title := strings.TrimSpace(input.MovieTitle)

	showID, err := s.createShowInTransaction(ctx, input.TheatreID, title, startsAt, input.DurationMinutes)
	if isExclusionViolation(err) {
		return Show{}, s.overlapAfterRefusal(ctx, input.TheatreID, startsAt, input.DurationMinutes, err)
	}
	if err != nil {
		return Show{}, err
	}

	// Read the new show back, so that it has the shape of every show.
	return s.getShow(ctx, showID)
}

// createShowInTransaction does the database work of CreateShow in one
// transaction and returns the id of the new show.
func (s *Service) createShowInTransaction(ctx context.Context, theatreID int64, title string, startsAt time.Time, durationMinutes int) (int64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin create show: %w", err)
	}
	// On any early return this undoes everything; after Commit it does nothing.
	defer tx.Rollback(ctx)

	// Lock the theatre row first, so two admins scheduling the same theatre go
	// one at a time, and the second one's overlap check below sees the first
	// one's show. Without this lock, clashing inserts at the same moment can
	// make PostgreSQL report a deadlock to some of them instead of the
	// overlap: the data stays correct, but the answer would be a 500.
	// Scan(nil): only whether the row exists matters, not its value.
	err = tx.QueryRow(ctx, `SELECT 1 FROM theatres WHERE id = $1 FOR UPDATE`, theatreID).Scan(nil)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, theatreNotFound()
	}
	if err != nil {
		return 0, fmt.Errorf("lock theatre %d: %w", theatreID, err)
	}

	// "In the future" is decided by the database clock, like every time rule.
	var startsInPast bool
	err = tx.QueryRow(ctx, `SELECT $1::timestamptz <= now()`, startsAt).Scan(&startsInPast)
	if err != nil {
		return 0, fmt.Errorf("compare start of show with now: %w", err)
	}
	if startsInPast {
		return 0, validationFailed(map[string]string{"starts_at": fieldStartsAtPast})
	}

	// Look for a clash first, so the answer can name the show it clashes with.
	overlap, found, err := scanOverlap(tx.QueryRow(ctx, overlapQuery, theatreID, startsAt, durationMinutes))
	if err != nil {
		return 0, err
	}
	if found {
		return 0, showOverlap(overlap)
	}

	// The EXCLUDE constraint shows_no_overlap is what keeps the data right.
	// While we hold the theatre lock, no other transaction can finish adding
	// a show to this theatre: the foreign-key check of its INSERT needs a KEY
	// SHARE lock on the same theatre row and waits for ours. So the check
	// above has seen every show, and SQLSTATE 23P01 is not expected here. It
	// could only come from a show whose times were changed outside the app;
	// CreateShow still turns it into SHOW_OVERLAP.
	var showID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO shows (theatre_id, movie_title, starts_at, ends_at)
		VALUES ($1, $2, $3::timestamptz, $3::timestamptz + make_interval(mins => $4::int))
		RETURNING id`,
		theatreID, title, startsAt, durationMinutes,
	).Scan(&showID)
	if err != nil {
		return 0, fmt.Errorf("insert show: %w", err)
	}

	// The show's inventory: one row per seat of the theatre. These are the
	// rows that holds, bookings and cancellations lock.
	_, err = tx.Exec(ctx,
		`INSERT INTO show_seats (show_id, seat_id) SELECT $1::bigint, id FROM seats WHERE theatre_id = $2`,
		showID, theatreID,
	)
	if err != nil {
		return 0, fmt.Errorf("insert seats of show %d: %w", showID, err)
	}

	err = tx.Commit(ctx)
	if err != nil {
		return 0, fmt.Errorf("commit show: %w", err)
	}
	return showID, nil
}

// overlapQuery finds a show of the theatre whose time overlaps the new show.
// tstzrange(start, end) includes its start but not its end, the same rule as
// the EXCLUDE constraint, so a show may start exactly when another one ends.
const overlapQuery = `
	SELECT movie_title, starts_at, ends_at FROM shows
	WHERE theatre_id = $1
	  AND tstzrange(starts_at, ends_at) && tstzrange($2::timestamptz, $2::timestamptz + make_interval(mins => $3::int))
	ORDER BY starts_at LIMIT 1`

// scanOverlap reads the answer to overlapQuery. found is false when no show
// clashes.
func scanOverlap(row pgx.Row) (overlap Overlap, found bool, err error) {
	err = row.Scan(&overlap.MovieTitle, &overlap.StartsAt, &overlap.EndsAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Overlap{}, false, nil
	}
	if err != nil {
		return Overlap{}, false, fmt.Errorf("look for an overlapping show: %w", err)
	}
	return overlap, true, nil
}

// isExclusionViolation reports whether err is PostgreSQL refusing a row
// because of an EXCLUDE constraint (SQLSTATE 23P01). The only one on shows is
// shows_no_overlap.
func isExclusionViolation(err error) bool {
	var pgError *pgconn.PgError
	return errors.As(err, &pgError) && pgError.Code == "23P01"
}

// overlapAfterRefusal answers an insert that the EXCLUDE constraint refused,
// with the show it clashed with. After an error PostgreSQL refuses every
// further statement of that transaction, and it has been rolled back by now,
// so the clashing show is looked up outside it, on the pool.
func (s *Service) overlapAfterRefusal(ctx context.Context, theatreID int64, startsAt time.Time, durationMinutes int, refusal error) error {
	overlap, found, err := scanOverlap(s.pool.QueryRow(ctx, overlapQuery, theatreID, startsAt, durationMinutes))
	if err != nil {
		return err
	}
	// Shows are never deleted, so the show that clashed is still there. Not
	// finding it would be a bug, answered like any unexpected error.
	if !found {
		return fmt.Errorf("create show: refused as an overlap, but no overlapping show found: %w", refusal)
	}
	return showOverlap(overlap)
}

// checkShowNotStarted answers SHOW_NOT_FOUND for a show that does not exist
// and SHOW_STARTED for one that has started: holding, booking and cancelling
// all close when the show starts.
func checkShowNotStarted(ctx context.Context, tx pgx.Tx, showID int64) error {
	// now() is the database clock, the one clock every time decision uses, so
	// the clock of the machine running the API never matters.
	var started bool
	err := tx.QueryRow(ctx, `SELECT starts_at <= now() FROM shows WHERE id = $1`, showID).Scan(&started)
	if errors.Is(err, pgx.ErrNoRows) {
		return showNotFound()
	}
	if err != nil {
		return fmt.Errorf("read start of show %d: %w", showID, err)
	}
	if started {
		return showStarted()
	}
	return nil
}
