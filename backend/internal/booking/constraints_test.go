package booking

import (
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// These tests go around the booking functions and write bad states straight
// into the tables, to show that the schema itself refuses them. The schema is
// the last line of defence: even code with a bug in it could not store a
// double booking. Each test checks which constraint refused the row.

// Two active bookings can never share a seat: the partial unique index
// booking_seats_one_active_per_seat refuses the second one.
func TestSchema_SecondActiveBookingOfASeat_IsRefused(t *testing.T) {
	pool := requireDatabase(t)
	t.Parallel()
	theatreID := newTheatre(t, 1, 2)
	showID := newShow(t, theatreID, 2*time.Hour)
	seat := seatIDs(t, theatreID, "A1")[0]
	firstBooking := insertRawBooking(t, showID, insertRawHold(t, showID))
	secondBooking := insertRawBooking(t, showID, insertRawHold(t, showID))
	ctx := t.Context()

	const insertSeat = `INSERT INTO booking_seats (booking_id, show_id, seat_id) VALUES ($1, $2, $3)`
	if _, err := pool.Exec(ctx, insertSeat, firstBooking, showID, seat); err != nil {
		t.Fatalf("the first active booking of a seat must be stored: %v", err)
	}
	_, err := pool.Exec(ctx, insertSeat, secondBooking, showID, seat)
	requireConstraintViolation(t, err, "23505", "booking_seats_one_active_per_seat",
		"a second active booking of the same seat")
}

// The index covers active rows only. Once a booking is cancelled its seat rows
// stay as history, and the seat can be booked again.
func TestSchema_CancelledBookingOfASeat_DoesNotBlockANewBooking(t *testing.T) {
	pool := requireDatabase(t)
	t.Parallel()
	theatreID := newTheatre(t, 1, 2)
	showID := newShow(t, theatreID, 2*time.Hour)
	seat := seatIDs(t, theatreID, "A1")[0]
	cancelledBooking := insertRawBooking(t, showID, insertRawHold(t, showID))
	newBooking := insertRawBooking(t, showID, insertRawHold(t, showID))
	ctx := t.Context()

	const insertSeat = `INSERT INTO booking_seats (booking_id, show_id, seat_id) VALUES ($1, $2, $3)`
	if _, err := pool.Exec(ctx, insertSeat, cancelledBooking, showID, seat); err != nil {
		t.Fatalf("the first booking of the seat must be stored: %v", err)
	}
	_, err := pool.Exec(ctx, `UPDATE booking_seats SET active = false WHERE booking_id = $1`, cancelledBooking)
	if err != nil {
		t.Fatalf("keep the first booking's seat as history: %v", err)
	}
	if _, err := pool.Exec(ctx, insertSeat, newBooking, showID, seat); err != nil {
		t.Errorf("a seat whose earlier booking is only history must be bookable again: %v", err)
	}
}

// A seat's status and its owner columns can never disagree: the CHECK
// show_seats_status_matches_owner refuses every mixed state.
func TestSchema_SeatStatusThatDisagreesWithItsOwner_IsRefused(t *testing.T) {
	pool := requireDatabase(t)
	t.Parallel()
	theatreID := newTheatre(t, 1, 2)
	showID := newShow(t, theatreID, 2*time.Hour)
	seat := seatIDs(t, theatreID, "A1")[0]
	holdID := insertRawHold(t, showID)
	bookingID := insertRawBooking(t, showID, insertRawHold(t, showID))

	// Every update starts from the seat as it is: available, with no owner.
	tests := []struct {
		name      string
		update    string
		arguments []any
	}{
		{"held, but without a hold",
			`UPDATE show_seats SET status = 'held' WHERE show_id = $1 AND seat_id = $2`,
			[]any{showID, seat}},
		{"held, but without an expiry",
			`UPDATE show_seats SET status = 'held', hold_id = $3::uuid WHERE show_id = $1 AND seat_id = $2`,
			[]any{showID, seat, holdID}},
		{"booked, but without a booking",
			`UPDATE show_seats SET status = 'booked' WHERE show_id = $1 AND seat_id = $2`,
			[]any{showID, seat}},
		{"available, but naming a hold",
			`UPDATE show_seats SET hold_id = $3::uuid, held_until = now() + interval '5 minutes'
			 WHERE show_id = $1 AND seat_id = $2`,
			[]any{showID, seat, holdID}},
		{"available, but naming a booking",
			`UPDATE show_seats SET booking_id = $3 WHERE show_id = $1 AND seat_id = $2`,
			[]any{showID, seat, bookingID}},
		{"held and booked at once",
			`UPDATE show_seats SET status = 'held', hold_id = $3::uuid, held_until = now() + interval '5 minutes', booking_id = $4
			 WHERE show_id = $1 AND seat_id = $2`,
			[]any{showID, seat, holdID, bookingID}},
		{"booked, but still naming a hold",
			`UPDATE show_seats SET status = 'booked', booking_id = $4, hold_id = $3::uuid, held_until = now() + interval '5 minutes'
			 WHERE show_id = $1 AND seat_id = $2`,
			[]any{showID, seat, holdID, bookingID}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := pool.Exec(t.Context(), test.update, test.arguments...)
			requireConstraintViolation(t, err, "23514", "show_seats_status_matches_owner", "a seat "+test.name)
		})
	}

	if free := countSeatsStoredAvailable(t, showID, []int64{seat}); free != 1 {
		t.Errorf("the refused updates must leave the seat available with no owner")
	}
}

// One hold can never become two bookings: bookings.hold_id is unique.
func TestSchema_SecondBookingForOneHold_IsRefused(t *testing.T) {
	pool := requireDatabase(t)
	t.Parallel()
	theatreID := newTheatre(t, 1, 2)
	showID := newShow(t, theatreID, 2*time.Hour)
	holdID := insertRawHold(t, showID)
	insertRawBooking(t, showID, holdID)

	_, err := pool.Exec(t.Context(),
		`INSERT INTO bookings (reference, show_id, hold_id, customer_name, phone)
		 VALUES ('TEST-' || gen_random_uuid(), $1, $2::uuid, 'Test Customer', '9876543210')`,
		showID, holdID)
	requireConstraintViolation(t, err, "23505", "bookings_hold_id_key", "a second booking for the same hold")
}

// A seat exists exactly once per show: the primary key of show_seats refuses a
// second row for it.
func TestSchema_SecondRowForASeatOfAShow_IsRefused(t *testing.T) {
	pool := requireDatabase(t)
	t.Parallel()
	theatreID := newTheatre(t, 1, 2)
	showID := newShow(t, theatreID, 2*time.Hour)
	seat := seatIDs(t, theatreID, "A1")[0]

	_, err := pool.Exec(t.Context(), `INSERT INTO show_seats (show_id, seat_id) VALUES ($1, $2)`, showID, seat)
	requireConstraintViolation(t, err, "23505", "show_seats_pkey", "a second row for seat A1 of the same show")
}

// A theatre has one screen: the exclusion constraint shows_no_overlap refuses
// a show that overlaps another show of the theatre, even when it is written
// without going through the booking code.
func TestSchema_OverlappingShowsInOneTheatre_AreRefused(t *testing.T) {
	requireDatabase(t)
	t.Parallel()
	theatreID := newTheatre(t, 1, 1)
	startsAt := futureSlot(t)

	if err := insertRawShow(t, theatreID, startsAt, startsAt.Add(2*time.Hour)); err != nil {
		t.Fatalf("the first show must be stored: %v", err)
	}
	err := insertRawShow(t, theatreID, startsAt.Add(time.Hour), startsAt.Add(3*time.Hour))
	requireConstraintViolation(t, err, "23P01", "shows_no_overlap", "a show that overlaps another show of the theatre")
}

// The exclusion constraint refuses only real overlaps in one theatre. A show
// occupies [start, end), so back to back is allowed, and so is the same time
// in another theatre.
func TestSchema_ShowsThatDoNotOverlapInOneTheatre_AreAllowed(t *testing.T) {
	requireDatabase(t)
	t.Parallel()
	theatreID := newTheatre(t, 1, 1)
	otherTheatreID := newTheatre(t, 1, 1)
	startsAt := futureSlot(t)

	if err := insertRawShow(t, theatreID, startsAt, startsAt.Add(2*time.Hour)); err != nil {
		t.Fatalf("the first show must be stored: %v", err)
	}
	if err := insertRawShow(t, theatreID, startsAt.Add(2*time.Hour), startsAt.Add(4*time.Hour)); err != nil {
		t.Errorf("a show that starts exactly when the previous one ends must be stored: %v", err)
	}
	if err := insertRawShow(t, otherTheatreID, startsAt, startsAt.Add(2*time.Hour)); err != nil {
		t.Errorf("a show at the same time in another theatre must be stored: %v", err)
	}
}

// requireConstraintViolation stops the test unless err is the PostgreSQL error
// with the given SQLSTATE, raised by the named constraint. what names the bad
// state that was written, so that a failure reads as a sentence.
func requireConstraintViolation(t *testing.T, err error, sqlState, constraint, what string) {
	t.Helper()
	if err == nil {
		t.Fatalf("%s was stored, but constraint %s must refuse it", what, constraint)
	}
	var postgresError *pgconn.PgError
	if !errors.As(err, &postgresError) {
		t.Fatalf("%s: want a PostgreSQL error from %s, got %v", what, constraint, err)
	}
	if postgresError.Code != sqlState || postgresError.ConstraintName != constraint {
		t.Fatalf("%s: want SQLSTATE %s from constraint %s, got SQLSTATE %s from %q: %s",
			what, sqlState, constraint, postgresError.Code, postgresError.ConstraintName, postgresError.Message)
	}
}

// insertRawHold stores a one-seat hold directly, without holding any seat, and
// returns its id.
func insertRawHold(t *testing.T, showID int64) string {
	t.Helper()
	var holdID string
	err := requireDatabase(t).QueryRow(t.Context(),
		`INSERT INTO holds (show_id, seat_count, expires_at)
		 VALUES ($1, 1, now() + interval '5 minutes')
		 RETURNING id::text`,
		showID,
	).Scan(&holdID)
	if err != nil {
		t.Fatalf("insert a hold: %v", err)
	}
	return holdID
}

// insertRawBooking stores a booking for a hold directly, and returns its id.
// The reference only has to be unique.
func insertRawBooking(t *testing.T, showID int64, holdID string) int64 {
	t.Helper()
	var bookingID int64
	err := requireDatabase(t).QueryRow(t.Context(),
		`INSERT INTO bookings (reference, show_id, hold_id, customer_name, phone)
		 VALUES ('TEST-' || gen_random_uuid(), $1, $2::uuid, 'Test Customer', '9876543210')
		 RETURNING id`,
		showID, holdID,
	).Scan(&bookingID)
	if err != nil {
		t.Fatalf("insert a booking: %v", err)
	}
	return bookingID
}

// insertRawShow stores a show directly, without its show_seats rows, and
// returns the database's answer.
func insertRawShow(t *testing.T, theatreID int64, startsAt, endsAt time.Time) error {
	t.Helper()
	_, err := requireDatabase(t).Exec(t.Context(),
		`INSERT INTO shows (theatre_id, movie_title, starts_at, ends_at) VALUES ($1, 'Raw show', $2, $3)`,
		theatreID, startsAt, endsAt)
	return err
}
