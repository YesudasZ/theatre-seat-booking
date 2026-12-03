package booking

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// ConfirmHold turns an active hold into a booking. Confirming the same hold
// again returns the same booking with created set to false, so a double click
// or a retry never books twice.
func (s *Service) ConfirmHold(ctx context.Context, holdID, customerName, phone string) (booking Booking, created bool, err error) {
	name, normalisedPhone, err := validateConfirmation(holdID, customerName, phone)
	if err != nil {
		return Booking{}, false, err
	}

	reference, created, err := s.confirmHoldInTransaction(ctx, holdID, name, normalisedPhone)
	if err != nil {
		return Booking{}, false, err
	}

	// The transaction has ended and its locks are released. Reading the
	// booking back gives a new booking and a repeated one the same shape.
	booking, err = s.GetBooking(ctx, reference)
	if err != nil {
		return Booking{}, false, err
	}
	return booking, created, nil
}

// validateConfirmation checks a confirmation before the database is asked.
// It reports every wrong field at once, so the form can mark them all, and
// returns the name trimmed and the phone number normalised, as they are stored.
func validateConfirmation(holdID, customerName, phone string) (name, normalisedPhone string, err error) {
	fields := map[string]string{}
	// Text that is not a UUID would make PostgreSQL answer with an error, so
	// it never reaches the database.
	if !ValidHoldID(holdID) {
		fields["hold_id"] = fieldHoldID
	}
	name, nameOK := ValidateName(customerName)
	if !nameOK {
		fields["customer_name"] = fieldCustomerName
	}
	normalisedPhone, phoneOK := NormalisePhone(phone)
	if !phoneOK {
		fields["phone"] = fieldPhone
	}
	if len(fields) > 0 {
		return "", "", validationFailed(fields)
	}
	return name, normalisedPhone, nil
}

// referenceAttempts is how many new references a confirmation tries before it
// gives up. A clash is already very unlikely, so five in a row means
// something is broken.
const referenceAttempts = 5

// confirmHoldInTransaction does the database work of ConfirmHold in one
// transaction. customerName and phone are already checked: trimmed and
// normalised. It returns the booking's reference, and created = false when
// the hold had been confirmed before.
func (s *Service) confirmHoldInTransaction(ctx context.Context, holdID, customerName, phone string) (reference string, created bool, err error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", false, fmt.Errorf("begin confirm: %w", err)
	}
	// On any early return this undoes everything; after Commit it does nothing.
	defer tx.Rollback(ctx)

	// Lock the hold first, then its seats: the order every write follows. Two
	// confirms of one hold (a double click, two tabs), or a confirm and a
	// release, then run one after the other, and the second sees what the
	// first one committed. Whether the hold has run out is decided by the
	// database clock, now(), the same clock that set expires_at.
	var showID int64
	var seatCount int
	var status string
	var expired bool
	err = tx.QueryRow(ctx, `
		SELECT show_id, seat_count, status, (expires_at <= now()) AS expired
		FROM holds WHERE id = $1 FOR UPDATE`,
		holdID,
	).Scan(&showID, &seatCount, &status, &expired)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, holdNotFound()
	}
	if err != nil {
		return "", false, fmt.Errorf("lock hold %s: %w", holdID, err)
	}

	if status == HoldConfirmed {
		// Confirmed before (a retry or a second click): answer with that same
		// booking. bookings.hold_id is unique, so a hold has at most one.
		err = tx.QueryRow(ctx, `SELECT reference FROM bookings WHERE hold_id = $1`, holdID).Scan(&reference)
		if err != nil {
			return "", false, fmt.Errorf("find booking of hold %s: %w", holdID, err)
		}
		return reference, false, nil
	}
	// A released hold and an expired one are both gone for good.
	if status == HoldReleased || expired {
		return "", false, holdExpired()
	}

	// Booking closes when the show starts.
	err = checkShowNotStarted(ctx, tx, showID)
	if err != nil {
		return "", false, err
	}

	// Lock the seats that still carry this hold, in seat_id order like every
	// write.
	rows, err := tx.Query(ctx, `
		SELECT seat_id FROM show_seats
		WHERE show_id = $1 AND hold_id = $2 AND status = 'held'
		ORDER BY seat_id FOR UPDATE`,
		showID, holdID,
	)
	if err != nil {
		return "", false, fmt.Errorf("lock seats of hold %s: %w", holdID, err)
	}
	lockedCount, err := countRows(rows)
	if err != nil {
		return "", false, fmt.Errorf("lock seats of hold %s: %w", holdID, err)
	}
	// now() is fixed when the transaction starts. A confirm that started just
	// before the hold ran out may reach this point only after someone else
	// took one of its lapsed seats, which then no longer carries this hold.
	// Fewer seats than the hold was made for refuses the whole booking: never
	// a partial one.
	if lockedCount != seatCount {
		return "", false, holdExpired()
	}

	bookingID, reference, err := insertBooking(ctx, tx, showID, holdID, customerName, phone)
	if err != nil {
		return "", false, err
	}

	// Held becomes booked. The WHERE repeats "still held by this hold", so no
	// other seat can be booked by mistake.
	tag, err := tx.Exec(ctx, `
		UPDATE show_seats
		SET status = 'booked', booking_id = $1, hold_id = NULL, held_until = NULL
		WHERE show_id = $2 AND hold_id = $3 AND status = 'held'`,
		bookingID, showID, holdID,
	)
	if err != nil {
		return "", false, fmt.Errorf("book seats of hold %s: %w", holdID, err)
	}
	// The seats are locked and were counted above, so exactly seat_count rows
	// must change. Any other count is a bug: the error rolls everything back.
	if tag.RowsAffected() != int64(seatCount) {
		return "", false, fmt.Errorf("book seats of hold %s: %d rows changed, want %d", holdID, tag.RowsAffected(), seatCount)
	}

	// Record what was bought. The unique index booking_seats_one_active_per_seat
	// is the last guard: a second active booking of a seat would fail here.
	_, err = tx.Exec(ctx, `
		INSERT INTO booking_seats (booking_id, show_id, seat_id)
		SELECT $1::bigint, show_id, seat_id FROM show_seats WHERE show_id = $2 AND booking_id = $1::bigint`,
		bookingID, showID,
	)
	if err != nil {
		return "", false, fmt.Errorf("record seats of booking %s: %w", reference, err)
	}

	_, err = tx.Exec(ctx, `UPDATE holds SET status = 'confirmed' WHERE id = $1`, holdID)
	if err != nil {
		return "", false, fmt.Errorf("mark hold %s confirmed: %w", holdID, err)
	}

	err = tx.Commit(ctx)
	if err != nil {
		return "", false, fmt.Errorf("commit booking: %w", err)
	}
	return reference, true, nil
}

// insertBooking creates the booking row under a new random reference and
// returns the booking's id and reference.
func insertBooking(ctx context.Context, tx pgx.Tx, showID int64, holdID, customerName, phone string) (int64, string, error) {
	for attempt := 1; attempt <= referenceAttempts; attempt++ {
		reference, err := NewReference()
		if err != nil {
			return 0, "", fmt.Errorf("new booking reference: %w", err)
		}

		// ON CONFLICT (reference) DO NOTHING: a reference that is already taken
		// returns no row instead of an error. An error would abort the whole
		// transaction; no row lets us simply try another reference.
		var bookingID int64
		err = tx.QueryRow(ctx, `
			INSERT INTO bookings (reference, show_id, hold_id, customer_name, phone)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (reference) DO NOTHING
			RETURNING id`,
			reference, showID, holdID, customerName, phone,
		).Scan(&bookingID)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return 0, "", fmt.Errorf("insert booking: %w", err)
		}
		return bookingID, reference, nil
	}
	return 0, "", fmt.Errorf("insert booking: all %d references tried were taken", referenceAttempts)
}

// CancelBooking cancels a booking when the phone number matches it; its seats
// are free again at once. A wrong phone number gets the same answer as an
// unknown reference, so the answer never reveals that a booking exists.
func (s *Service) CancelBooking(ctx context.Context, reference, phone string) (Booking, error) {
	// Bookings store the phone normalised, so "+91 98765 43210" has to become
	// "9876543210" before it can match.
	normalisedPhone, ok := NormalisePhone(phone)
	if !ok {
		return Booking{}, validationFailed(map[string]string{"phone": fieldPhone})
	}
	// The reference comes from the address bar: text that cannot be one is
	// simply not found, and never reaches PostgreSQL.
	if !ValidReference(reference) {
		return Booking{}, bookingNotFound()
	}

	err := s.cancelBookingInTransaction(ctx, reference, normalisedPhone)
	if err != nil {
		return Booking{}, err
	}

	// Read the booking back, so the answer has the shape of every booking.
	return s.GetBooking(ctx, reference)
}

// cancelBookingInTransaction does the database work of CancelBooking in one
// transaction. phone is already normalised.
func (s *Service) cancelBookingInTransaction(ctx context.Context, reference, phone string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin cancel: %w", err)
	}
	// On any early return this undoes everything; after Commit it does nothing.
	defer tx.Rollback(ctx)

	// Lock the booking first, then its seats: the order every write follows.
	// Two cancels of one booking then run one after the other, and the second
	// sees that it is cancelled.
	var bookingID, showID int64
	var status, bookingPhone string
	err = tx.QueryRow(ctx,
		`SELECT id, show_id, status, phone FROM bookings WHERE reference = $1 FOR UPDATE`,
		reference,
	).Scan(&bookingID, &showID, &status, &bookingPhone)
	if errors.Is(err, pgx.ErrNoRows) {
		return bookingNotFound()
	}
	if err != nil {
		return fmt.Errorf("lock booking %s: %w", reference, err)
	}
	// The same answer as an unknown reference: whoever does not know the
	// phone number cannot even learn that the booking exists.
	if bookingPhone != phone {
		return bookingNotFound()
	}
	if status == BookingCancelled {
		return alreadyCancelled()
	}

	// Cancelling closes when the show starts, like booking.
	err = checkShowNotStarted(ctx, tx, showID)
	if err != nil {
		return err
	}

	// Lock the booking's seats in seat_id order like every write. A hold that
	// asks for one of them meanwhile waits until this transaction ends, and
	// then reads the seat as free.
	rows, err := tx.Query(ctx, `
		SELECT seat_id FROM show_seats
		WHERE show_id = $1 AND booking_id = $2 ORDER BY seat_id FOR UPDATE`,
		showID, bookingID,
	)
	if err != nil {
		return fmt.Errorf("lock seats of booking %s: %w", reference, err)
	}
	lockedCount, err := countRows(rows)
	if err != nil {
		return fmt.Errorf("lock seats of booking %s: %w", reference, err)
	}

	// The WHERE repeats "still owned by this booking", so no other seat is freed.
	tag, err := tx.Exec(ctx,
		`UPDATE show_seats SET status = 'available', booking_id = NULL WHERE show_id = $1 AND booking_id = $2`,
		showID, bookingID,
	)
	if err != nil {
		return fmt.Errorf("free seats of booking %s: %w", reference, err)
	}
	// These are exactly the rows locked above, and no one else can change them
	// while we hold the locks. Any other count is a bug: the error rolls back.
	if tag.RowsAffected() != int64(lockedCount) {
		return fmt.Errorf("free seats of booking %s: %d rows changed, want %d", reference, tag.RowsAffected(), lockedCount)
	}

	// The booking keeps its seats as history. active = false takes them out of
	// the partial unique index, so the seats can be booked again.
	_, err = tx.Exec(ctx, `UPDATE booking_seats SET active = false WHERE booking_id = $1`, bookingID)
	if err != nil {
		return fmt.Errorf("deactivate seats of booking %s: %w", reference, err)
	}

	// cancelled_at comes from the database clock, like every other time.
	_, err = tx.Exec(ctx, `UPDATE bookings SET status = 'cancelled', cancelled_at = now() WHERE id = $1`, bookingID)
	if err != nil {
		return fmt.Errorf("mark booking %s cancelled: %w", reference, err)
	}

	err = tx.Commit(ctx)
	if err != nil {
		return fmt.Errorf("commit cancel: %w", err)
	}
	return nil
}
