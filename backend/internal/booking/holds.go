package booking

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// HoldSeats holds the given seats of a show for Settings.HoldSeconds. It is
// all or nothing: if any seat is not free, nothing is held and the error
// (SEATS_UNAVAILABLE) lists every seat that is not free.
func (s *Service) HoldSeats(ctx context.Context, showID int64, seatIDs []int64) (Hold, error) {
	// Checked before the database is asked. It also refuses a seat listed
	// twice, which the row counts in the transaction rely on.
	err := ValidateSeatIDs(seatIDs, s.settings.MaxSeatsPerBooking)
	if err != nil {
		return Hold{}, err
	}

	holdID, err := s.holdSeatsInTransaction(ctx, showID, seatIDs)
	if err != nil {
		return Hold{}, err
	}

	// Read the new hold back, so that every hold the API returns has one shape.
	return s.GetHold(ctx, holdID)
}

// holdSeatsInTransaction does the database work of HoldSeats in one
// transaction and returns the id of the new hold.
func (s *Service) holdSeatsInTransaction(ctx context.Context, showID int64, seatIDs []int64) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin hold: %w", err)
	}
	// On any early return this undoes everything; after Commit it does nothing.
	defer tx.Rollback(ctx)

	err = checkShowNotStarted(ctx, tx, showID)
	if err != nil {
		return "", err
	}

	// Lock the requested seats, always in seat_id order. Two requests that
	// want some of the same seats then lock them in the same order: the second
	// waits for the first, and the two can never each hold a seat the other is
	// waiting for (a deadlock). After waiting, it reads each row as the first
	// one committed it. ORDER BY makes seat_id order a guarantee, whatever
	// plan PostgreSQL picks to find the rows.
	// FOR UPDATE OF ss locks only the show_seats rows. A seats row is shared by
	// every show of the theatre; locking it would make holds for other shows wait.
	// ANY($2) takes the whole list as one array parameter.
	rows, err := tx.Query(ctx, `
		SELECT ss.seat_id,
		       s.row_label || s.seat_number AS label,
		       ss.status,
		       (ss.status = 'held' AND ss.held_until <= now()) AS hold_expired
		FROM show_seats ss
		JOIN seats s ON s.id = ss.seat_id
		WHERE ss.show_id = $1 AND ss.seat_id = ANY($2)
		ORDER BY ss.seat_id
		FOR UPDATE OF ss`,
		showID, seatIDs,
	)
	if err != nil {
		return "", fmt.Errorf("lock seats of show %d: %w", showID, err)
	}
	lockedSeats, err := readLockedSeats(rows)
	if err != nil {
		return "", fmt.Errorf("lock seats of show %d: %w", showID, err)
	}

	// A seat id that is not part of this show has no row. The list has no
	// duplicates, so fewer rows than ids means at least one such seat.
	if len(lockedSeats) < len(seatIDs) {
		return "", invalidSeats()
	}
	// All or nothing: one seat that is not free refuses the whole request.
	// Nothing has been changed yet, and returning rolls the transaction back,
	// which releases the locks.
	conflicts := unavailableSeats(lockedSeats)
	if len(conflicts) > 0 {
		return "", seatsUnavailable(conflicts)
	}

	// The expiry is set by the database clock, now(), the one clock every
	// time decision uses.
	var holdID string
	var expiresAt time.Time
	err = tx.QueryRow(ctx, `
		INSERT INTO holds (show_id, seat_count, expires_at)
		VALUES ($1, $2, now() + make_interval(secs => $3::int))
		RETURNING id, expires_at`,
		showID, len(seatIDs), s.settings.HoldSeconds,
	).Scan(&holdID, &expiresAt)
	if err != nil {
		return "", fmt.Errorf("insert hold: %w", err)
	}

	// Claim the seats. The WHERE repeats the "is free" rule (available, or
	// held by a hold that has run out), so this statement can never take a
	// booked seat or one under a live hold, even without the lock above.
	// held_until is a copy of the hold's expiry, so a read can tell a live
	// hold from an expired one by looking at the seat alone.
	tag, err := tx.Exec(ctx, `
		UPDATE show_seats
		SET status = 'held', hold_id = $1, held_until = $2
		WHERE show_id = $3 AND seat_id = ANY($4)
		  AND (status = 'available' OR (status = 'held' AND held_until <= now()))`,
		holdID, expiresAt, showID, seatIDs,
	)
	if err != nil {
		return "", fmt.Errorf("claim seats for hold %s: %w", holdID, err)
	}
	// Every requested seat is locked by this transaction and was free, so
	// every one must have changed. Any other count is a bug: the error rolls
	// everything back, so a hold never gets only some of its seats.
	if tag.RowsAffected() != int64(len(seatIDs)) {
		return "", fmt.Errorf("claim seats for hold %s: %d rows changed, want %d", holdID, tag.RowsAffected(), len(seatIDs))
	}

	err = tx.Commit(ctx)
	if err != nil {
		return "", fmt.Errorf("commit hold: %w", err)
	}
	return holdID, nil
}

// ReleaseHold gives the seats of a hold back at once. Releasing a hold that is
// already released, or that has expired, is not an error.
func (s *Service) ReleaseHold(ctx context.Context, holdID string) error {
	// Text that is not a UUID would make PostgreSQL answer with an error, so
	// it never reaches the database. It cannot name a hold: HOLD_NOT_FOUND.
	if !ValidHoldID(holdID) {
		return holdNotFound()
	}
	return s.releaseHoldInTransaction(ctx, holdID)
}

// releaseHoldInTransaction does the database work of ReleaseHold in one
// transaction.
func (s *Service) releaseHoldInTransaction(ctx context.Context, holdID string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin release: %w", err)
	}
	// On any early return this undoes everything; after Commit it does nothing.
	defer tx.Rollback(ctx)

	// Lock the hold first, then its seats: the order every write follows. A
	// release and a confirm of the same hold then run one after the other,
	// and the second sees what the first one committed.
	var showID int64
	var status string
	err = tx.QueryRow(ctx, `SELECT show_id, status FROM holds WHERE id = $1 FOR UPDATE`, holdID).Scan(&showID, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return holdNotFound()
	}
	if err != nil {
		return fmt.Errorf("lock hold %s: %w", holdID, err)
	}
	if status == HoldConfirmed {
		return holdAlreadyConfirmed()
	}
	if status == HoldReleased {
		return nil // released before: its seats are already free
	}

	// Lock the seats that still carry this hold, in seat_id order like every
	// write. If the hold has expired, someone may have taken some of its seats
	// since; those have another owner now and are left alone.
	rows, err := tx.Query(ctx, `
		SELECT seat_id FROM show_seats
		WHERE show_id = $1 AND hold_id = $2 AND status = 'held'
		ORDER BY seat_id FOR UPDATE`,
		showID, holdID,
	)
	if err != nil {
		return fmt.Errorf("lock seats of hold %s: %w", holdID, err)
	}
	lockedCount, err := countRows(rows)
	if err != nil {
		return fmt.Errorf("lock seats of hold %s: %w", holdID, err)
	}

	// The WHERE repeats "still held by this hold", so no other seat is freed.
	tag, err := tx.Exec(ctx, `
		UPDATE show_seats SET status = 'available', hold_id = NULL, held_until = NULL
		WHERE show_id = $1 AND hold_id = $2 AND status = 'held'`,
		showID, holdID,
	)
	if err != nil {
		return fmt.Errorf("free seats of hold %s: %w", holdID, err)
	}
	// These are exactly the rows locked above, and no one else can change them
	// while we hold the locks. Any other count is a bug: the error rolls back.
	if tag.RowsAffected() != int64(lockedCount) {
		return fmt.Errorf("free seats of hold %s: %d rows changed, want %d", holdID, tag.RowsAffected(), lockedCount)
	}

	_, err = tx.Exec(ctx, `UPDATE holds SET status = 'released' WHERE id = $1`, holdID)
	if err != nil {
		return fmt.Errorf("mark hold %s released: %w", holdID, err)
	}

	err = tx.Commit(ctx)
	if err != nil {
		return fmt.Errorf("commit release: %w", err)
	}
	return nil
}

// lockedSeat is one row of the seat lock in HoldSeats.
type lockedSeat struct {
	id          int64
	label       string // what people read, such as "A5"
	status      string // as stored: available, held or booked
	holdExpired bool   // held, but by a hold that has run out
}

// readLockedSeats reads the rows of the seat lock in HoldSeats.
func readLockedSeats(rows pgx.Rows) ([]lockedSeat, error) {
	defer rows.Close()

	var seats []lockedSeat
	for rows.Next() {
		var seat lockedSeat
		err := rows.Scan(&seat.id, &seat.label, &seat.status, &seat.holdExpired)
		if err != nil {
			return nil, err
		}
		seats = append(seats, seat)
	}
	// Next stops both at the end and on an error; Err tells the two apart.
	err := rows.Err()
	if err != nil {
		return nil, err
	}
	return seats, nil
}

// unavailableSeats returns the seats that cannot be held: booked seats, and
// held seats whose hold is still running. A seat whose hold has run out is
// free: expiry is only the time comparison made in the lock query, and no
// job has to clear the seat first.
func unavailableSeats(seats []lockedSeat) []SeatConflict {
	var conflicts []SeatConflict
	for _, seat := range seats {
		taken := seat.status == SeatBooked || (seat.status == SeatHeld && !seat.holdExpired)
		if taken {
			conflicts = append(conflicts, SeatConflict{ID: seat.id, Label: seat.label, Status: seat.status})
		}
	}
	return conflicts
}

// countRows reads a result to the end and returns how many rows it had. The
// seat locks of release, confirm and cancel use it: there only the number of
// rows matters, and the locks they took last until the transaction ends.
func countRows(rows pgx.Rows) (int, error) {
	defer rows.Close()

	count := 0
	for rows.Next() {
		count++
	}
	// Next stops both at the end and on an error; Err tells the two apart.
	err := rows.Err()
	if err != nil {
		return 0, err
	}
	return count, nil
}
