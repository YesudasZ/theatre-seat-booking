package booking

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The stress test: many users doing random things to one small show at the
// same moment. Only answers that the booking rules allow may come back, and
// afterwards the stored data must still obey every rule of the system.

const (
	stressWorkers             = 40
	stressOperationsPerWorker = 120
	// A worker that acts on a hold or a booking picks one of the latest few,
	// so the workers keep racing on live rows instead of on holds that were
	// settled long ago.
	stressRecentChoices = 16
)

// Forty workers each do 120 random operations (hold, confirm, release,
// cancel, and letting a hold run out) on one show of 30 seats. Workers act on
// each other's holds and bookings too, so they also race on the same rows.
func TestStress_RandomMixedOperations_KeepEveryRule_Concurrent(t *testing.T) {
	if testing.Short() {
		t.Skip("the stress test does not run with -short")
	}
	service := newService(t, testHoldSeconds)
	theatreID := newTheatre(t, 3, 10)
	showID := newShow(t, theatreID, 2*time.Hour)
	ctx := testContext(t, 4*time.Minute)

	run := &stressRun{
		service: service,
		pool:    requireDatabase(t),
		showID:  showID,
		seats:   allSeatsOfTheatre(t, theatreID),
	}
	results := runTogether(stressWorkers, func(worker int) error {
		for operation := range stressOperationsPerWorker {
			err := run.randomOperation(ctx, worker)
			if err != nil {
				return fmt.Errorf("worker %d, operation %d: %w", worker, operation, err)
			}
		}
		return nil
	})
	for _, err := range results {
		if err != nil {
			t.Errorf("under load, only the answers the booking rules allow may come back: %v", err)
		}
	}
	t.Logf("%d holds made, %d bookings made, %d bookings cancelled, %d requests refused by a booking rule",
		run.holdsMade.Load(), run.bookingsMade.Load(), run.cancellations.Load(), run.refusals.Load())
	if run.holdsMade.Load() == 0 || run.bookingsMade.Load() == 0 || run.cancellations.Load() == 0 {
		t.Errorf("the run must make holds, bookings and cancellations, or it proves nothing")
	}

	checkStoredRules(t, showID)

	// The answers agree with the data: every success left exactly one row behind.
	if stored := queryCount(t, `SELECT count(*) FROM holds WHERE show_id = $1`, showID); stored != int(run.holdsMade.Load()) {
		t.Errorf("every hold that was answered with success must be stored, and only those: %d answered, %d stored",
			run.holdsMade.Load(), stored)
	}
	if stored := queryCount(t, `SELECT count(*) FROM bookings WHERE show_id = $1`, showID); stored != int(run.bookingsMade.Load()) {
		t.Errorf("every confirm that answered created = true must have stored one booking, and only those: %d answered, %d stored",
			run.bookingsMade.Load(), stored)
	}
	cancelled := queryCount(t, `SELECT count(*) FROM bookings WHERE show_id = $1 AND status = 'cancelled'`, showID)
	if cancelled != int(run.cancellations.Load()) {
		t.Errorf("every cancel that was answered with success must have cancelled one booking: %d answered, %d cancelled",
			run.cancellations.Load(), cancelled)
	}
}

// checkStoredRules checks the stored data of a show against every rule of
// the booking system. Each query counts the rows that break one rule, so each
// must find none.
func checkStoredRules(t *testing.T, showID int64) {
	t.Helper()
	rules := []struct {
		rule  string
		query string
	}{
		{"no seat is in two active bookings", `
			SELECT count(*) FROM (
				SELECT seat_id FROM booking_seats WHERE show_id = $1 AND active
				GROUP BY seat_id HAVING count(*) > 1
			) AS doubled`},
		{"every booked seat has exactly one active booking_seats row, of the confirmed booking that owns the seat", `
			SELECT count(*) FROM show_seats ss
			WHERE ss.show_id = $1 AND ss.status = 'booked'
			  AND (SELECT count(*) FROM booking_seats bs JOIN bookings b ON b.id = bs.booking_id
			       WHERE bs.show_id = ss.show_id AND bs.seat_id = ss.seat_id AND bs.active
			         AND b.status = 'confirmed' AND b.id = ss.booking_id) <> 1`},
		{"every active booking_seats row is a seat booked by that booking", `
			SELECT count(*) FROM booking_seats bs
			JOIN show_seats ss ON ss.show_id = bs.show_id AND ss.seat_id = bs.seat_id
			WHERE bs.show_id = $1 AND bs.active
			  AND (ss.status <> 'booked' OR ss.booking_id <> bs.booking_id)`},
		{"every held seat belongs to an active hold of this show and carries that hold's expiry", `
			SELECT count(*) FROM show_seats ss LEFT JOIN holds h ON h.id = ss.hold_id
			WHERE ss.show_id = $1 AND ss.status = 'held'
			  AND (h.id IS NULL OR h.show_id <> ss.show_id OR h.status <> 'active' OR ss.held_until <> h.expires_at)`},
		{"every confirmed booking has exactly as many seats as its hold had", `
			SELECT count(*) FROM bookings b JOIN holds h ON h.id = b.hold_id
			WHERE b.show_id = $1 AND b.status = 'confirmed'
			  AND ((SELECT count(*) FROM booking_seats bs WHERE bs.booking_id = b.id AND bs.active) <> h.seat_count
			    OR (SELECT count(*) FROM show_seats ss WHERE ss.booking_id = b.id AND ss.status = 'booked') <> h.seat_count)`},
		{"no live hold is partial: an active hold that has not expired holds all of its seats", `
			SELECT count(*) FROM holds h
			WHERE h.show_id = $1 AND h.status = 'active' AND h.expires_at > now()
			  AND (SELECT count(*) FROM show_seats ss WHERE ss.hold_id = h.id AND ss.status = 'held') <> h.seat_count`},
		{"a cancelled booking holds no seat, and keeps all of its seats as history", `
			SELECT count(*) FROM bookings b JOIN holds h ON h.id = b.hold_id
			WHERE b.show_id = $1 AND b.status = 'cancelled'
			  AND (EXISTS (SELECT 1 FROM show_seats ss WHERE ss.booking_id = b.id)
			    OR EXISTS (SELECT 1 FROM booking_seats bs WHERE bs.booking_id = b.id AND bs.active)
			    OR (SELECT count(*) FROM booking_seats bs WHERE bs.booking_id = b.id) <> h.seat_count)`},
		{"every booking comes from a confirmed hold, and every confirmed hold has exactly one booking", `
			SELECT (SELECT count(*) FROM bookings b JOIN holds h ON h.id = b.hold_id
			        WHERE b.show_id = $1 AND h.status <> 'confirmed')
			     + (SELECT count(*) FROM holds h
			        WHERE h.show_id = $1 AND h.status = 'confirmed'
			          AND (SELECT count(*) FROM bookings b WHERE b.hold_id = h.id) <> 1)`},
	}
	for _, rule := range rules {
		if broken := queryCount(t, rule.query, showID); broken != 0 {
			t.Errorf("%s: %d rows break this rule", rule.rule, broken)
		}
	}
}

// stressRun is what the workers of one stress test share: the holds and
// bookings made so far, which any worker may act on, and counts of what
// happened.
type stressRun struct {
	service *Service
	pool    *pgxpool.Pool
	showID  int64
	seats   []int64

	mutex    sync.Mutex // guards holds and bookings
	holds    []stressHold
	bookings []stressBooking

	holdsMade     atomic.Int64
	bookingsMade  atomic.Int64
	cancellations atomic.Int64
	refusals      atomic.Int64 // answers that were booking rule errors, all of them allowed
}

type stressHold struct {
	id        string
	seatCount int
}

type stressBooking struct {
	reference string
	phone     string
}

// randomOperation does one thing a user could do, picked at random. Holding
// is the most common, as on the real site. The others act on a hold or a
// booking that some worker made earlier; while there is none yet, the worker
// holds seats instead.
func (run *stressRun) randomOperation(ctx context.Context, worker int) error {
	switch roll := rand.IntN(100); {
	case roll < 35:
		return run.holdRandomSeats(ctx)
	case roll < 60:
		return run.confirmRandomHold(ctx, worker)
	case roll < 72:
		return run.releaseRandomHold(ctx)
	case roll < 87:
		return run.cancelRandomBooking(ctx)
	default:
		return run.expireRandomHold(ctx)
	}
}

func (run *stressRun) holdRandomSeats(ctx context.Context) error {
	seatCount := 1 + rand.IntN(4)
	picked := make([]int64, 0, seatCount)
	for _, index := range rand.Perm(len(run.seats))[:seatCount] {
		picked = append(picked, run.seats[index])
	}

	hold, err := run.service.HoldSeats(ctx, run.showID, picked)
	if err != nil {
		bookingError, ok := AsError(err)
		if ok && bookingError.Code == CodeSeatsUnavailable {
			if len(bookingError.Seats) == 0 {
				return fmt.Errorf("SEATS_UNAVAILABLE must name at least one seat")
			}
			for _, conflict := range bookingError.Seats {
				if !slices.Contains(picked, conflict.ID) {
					return fmt.Errorf("SEATS_UNAVAILABLE named seat %d, which was not asked for", conflict.ID)
				}
			}
		}
		return run.refusedAs(err, CodeSeatsUnavailable)
	}
	if len(hold.Seats) != seatCount {
		return fmt.Errorf("a hold of %d seats came back with %d seats", seatCount, len(hold.Seats))
	}
	run.holdsMade.Add(1)
	run.mutex.Lock()
	run.holds = append(run.holds, stressHold{id: hold.ID, seatCount: seatCount})
	run.mutex.Unlock()
	return nil
}

func (run *stressRun) confirmRandomHold(ctx context.Context, worker int) error {
	hold, ok := run.randomHold()
	if !ok {
		return run.holdRandomSeats(ctx)
	}
	// Every worker books under its own valid phone number.
	phone := fmt.Sprintf("9%09d", worker)

	booking, created, err := run.service.ConfirmHold(ctx, hold.id, fmt.Sprintf("Stress worker %d", worker), phone)
	if err != nil {
		// Expired, released, or it lost a seat after it expired.
		return run.refusedAs(err, CodeHoldExpired)
	}
	// A repeated confirm may return a booking that has been cancelled since;
	// the seats of a confirmed booking are checked here, history elsewhere.
	if booking.Status == BookingConfirmed && len(booking.Seats) != hold.seatCount {
		return fmt.Errorf("hold %s of %d seats became booking %s of %d seats: a partial booking",
			hold.id, hold.seatCount, booking.Reference, len(booking.Seats))
	}
	if created {
		run.bookingsMade.Add(1)
		run.mutex.Lock()
		run.bookings = append(run.bookings, stressBooking{reference: booking.Reference, phone: phone})
		run.mutex.Unlock()
	}
	return nil
}

func (run *stressRun) releaseRandomHold(ctx context.Context) error {
	hold, ok := run.randomHold()
	if !ok {
		return run.holdRandomSeats(ctx)
	}
	err := run.service.ReleaseHold(ctx, hold.id)
	if err != nil {
		return run.refusedAs(err, CodeHoldAlreadyConfirmed)
	}
	return nil
}

func (run *stressRun) cancelRandomBooking(ctx context.Context) error {
	booking, ok := run.randomBooking()
	if !ok {
		return run.holdRandomSeats(ctx)
	}
	cancelled, err := run.service.CancelBooking(ctx, booking.reference, booking.phone)
	if err != nil {
		return run.refusedAs(err, CodeAlreadyCancelled)
	}
	if cancelled.Status != BookingCancelled {
		return fmt.Errorf("cancelling %s answered with status %q", booking.reference, cancelled.Status)
	}
	run.cancellations.Add(1)
	return nil
}

func (run *stressRun) expireRandomHold(ctx context.Context) error {
	hold, ok := run.randomHold()
	if !ok {
		return run.holdRandomSeats(ctx)
	}
	return expireHoldInLockOrder(ctx, run.pool, hold.id)
}

// randomHold picks one of the latest holds; false while there is none.
func (run *stressRun) randomHold() (stressHold, bool) {
	run.mutex.Lock()
	defer run.mutex.Unlock()
	if len(run.holds) == 0 {
		return stressHold{}, false
	}
	recent := run.holds[max(0, len(run.holds)-stressRecentChoices):]
	return recent[rand.IntN(len(recent))], true
}

// randomBooking picks one of the latest bookings; false while there is none.
func (run *stressRun) randomBooking() (stressBooking, bool) {
	run.mutex.Lock()
	defer run.mutex.Unlock()
	if len(run.bookings) == 0 {
		return stressBooking{}, false
	}
	recent := run.bookings[max(0, len(run.bookings)-stressRecentChoices):]
	return recent[rand.IntN(len(recent))], true
}

// refusedAs accepts err when it is a booking rule error with one of the
// allowed codes, and turns any other error into the one that fails the test.
func (run *stressRun) refusedAs(err error, allowed ...string) error {
	if slices.Contains(allowed, codeOf(err)) {
		run.refusals.Add(1)
		return nil
	}
	return fmt.Errorf("want one of %v, got %w", allowed, err)
}

// expireHoldInLockOrder does what expireHold does, but in one transaction
// that takes its locks in the same order as the booking functions: the hold
// row first, then its seats by seat_id. It runs alongside the booking
// functions, and another order could deadlock with them. Unlike expireHold it
// returns its error, because it runs outside the test's goroutine.
func expireHoldInLockOrder(ctx context.Context, pool *pgxpool.Pool, holdID string) error {
	transaction, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer transaction.Rollback(ctx) // does nothing after Commit

	var showID int64
	err = transaction.QueryRow(ctx,
		`SELECT show_id FROM holds WHERE id = $1::uuid AND status = 'active' FOR UPDATE`, holdID,
	).Scan(&showID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // confirmed or released: there is nothing left to expire
	}
	if err != nil {
		return fmt.Errorf("lock hold %s: %w", holdID, err)
	}
	_, err = transaction.Exec(ctx,
		`SELECT seat_id FROM show_seats
		 WHERE show_id = $1 AND hold_id = $2::uuid AND status = 'held'
		 ORDER BY seat_id FOR UPDATE`,
		showID, holdID)
	if err != nil {
		return fmt.Errorf("lock the seats of hold %s: %w", holdID, err)
	}
	// Both expiries get the same now(), so a held seat keeps carrying its
	// hold's expiry.
	_, err = transaction.Exec(ctx, `UPDATE holds SET expires_at = now() - interval '1 second' WHERE id = $1::uuid`, holdID)
	if err != nil {
		return fmt.Errorf("expire hold %s: %w", holdID, err)
	}
	_, err = transaction.Exec(ctx,
		`UPDATE show_seats SET held_until = now() - interval '1 second'
		 WHERE show_id = $1 AND hold_id = $2::uuid AND status = 'held'`,
		showID, holdID)
	if err != nil {
		return fmt.Errorf("expire the seats of hold %s: %w", holdID, err)
	}
	return transaction.Commit(ctx)
}
