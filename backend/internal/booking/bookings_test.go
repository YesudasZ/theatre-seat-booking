package booking

import (
	"context"
	"errors"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// Tests for confirming a hold into a booking, and for cancelling a booking.
// Holding is the only way to book, so every booking here starts as a hold.

// A confirm turns every seat of the hold into a booked seat of one new
// booking, and answers with that booking and its reference.
func TestConfirmHold_ActiveHold_BooksEverySeat(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 4)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := seatIDs(t, theatreID, "A1", "A2")
	hold := mustHoldSeats(t, service, showID, seats)

	booking, created, err := service.ConfirmHold(t.Context(), hold.ID, testCustomerName, testPhone)
	if err != nil {
		t.Fatalf("confirming an active hold must succeed: %v", err)
	}

	if !created {
		t.Errorf("the first confirm of a hold must create the booking (created = true)")
	}
	referencePattern := regexp.MustCompile(`^BK-[23456789ABCDEFGHJKLMNPQRSTUVWXYZ]{6}$`)
	if !referencePattern.MatchString(booking.Reference) {
		t.Errorf("a reference is BK- and six characters that cannot be mistaken for one another (no 0, O, 1, I), got %q",
			booking.Reference)
	}
	if booking.Status != BookingConfirmed {
		t.Errorf("a new booking must be %q, got %q", BookingConfirmed, booking.Status)
	}
	if booking.CustomerName != testCustomerName || booking.Phone != testPhone {
		t.Errorf("the booking must keep the customer's details, want %q and %q, got %q and %q",
			testCustomerName, testPhone, booking.CustomerName, booking.Phone)
	}
	if got := sortedLabels(booking.Seats); !slices.Equal(got, []string{"A1", "A2"}) {
		t.Errorf("the booking must list the seats of the hold, want [A1 A2], got %v", got)
	}
	if booking.Show.ID != showID {
		t.Errorf("the booking must be for show %d, got show %d", showID, booking.Show.ID)
	}
	if booking.CancelledAt != nil || !booking.CanCancel {
		t.Errorf("a new booking of a show that has not started can be cancelled and has no cancel time, got can_cancel %v and cancelled_at %v",
			booking.CanCancel, booking.CancelledAt)
	}

	// In storage: one booking from the hold, both seats booked by it and
	// recorded as its active seats, and the hold marked as confirmed.
	if count := countBookingsOfHold(t, hold.ID); count != 1 {
		t.Errorf("the hold must have exactly one booking, found %d", count)
	}
	if booked := countSeatsBookedBy(t, showID, seats, booking.Reference); booked != 2 {
		t.Errorf("both seats must be stored as booked by the booking, %d are", booked)
	}
	if active := countBookingSeats(t, booking.Reference, true); active != 2 {
		t.Errorf("the booking must record its 2 seats as active, found %d", active)
	}
	if status := storedHoldStatus(t, hold.ID); status != HoldConfirmed {
		t.Errorf("the hold must be stored as %q, got %q", HoldConfirmed, status)
	}
}

// Edge case E3: a double click or a retry confirms the same hold again. It gets
// the same booking back, with created = false, and nothing new is made.
func TestConfirmHold_SameHoldTwice_ReturnsTheSameBooking(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 3)
	showID := newShow(t, theatreID, 2*time.Hour)
	hold := mustHoldSeats(t, service, showID, seatIDs(t, theatreID, "A1", "A2"))
	ctx := t.Context()

	first, firstCreated, err := service.ConfirmHold(ctx, hold.ID, testCustomerName, testPhone)
	if err != nil {
		t.Fatalf("the first confirm must succeed: %v", err)
	}
	second, secondCreated, err := service.ConfirmHold(ctx, hold.ID, testCustomerName, testPhone)
	if err != nil {
		t.Fatalf("confirming a confirmed hold again must return its booking, not an error: %v", err)
	}

	if !firstCreated || secondCreated {
		t.Errorf("only the first confirm creates the booking: want created true then false, got %v then %v",
			firstCreated, secondCreated)
	}
	if second.Reference != first.Reference {
		t.Errorf("the second confirm must return the same booking %q, got %q", first.Reference, second.Reference)
	}
	if count := countBookingsOfHold(t, hold.ID); count != 1 {
		t.Errorf("a hold must never become two bookings, found %d", count)
	}
}

// Edge case E4: two tabs (here twelve) confirm the same hold at the same
// moment. The hold row is locked first, so the confirms run one at a time: the
// first makes the booking, and every later one finds the hold confirmed and
// returns that same booking with created = false.
func TestConfirmHold_TwelveConfirmsOfOneHold_OneBookingForAll_Concurrent(t *testing.T) {
	service := newService(t, testHoldSeconds)
	theatreID := newTheatre(t, 1, 3)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := seatIDs(t, theatreID, "A1", "A2")
	hold := mustHoldSeats(t, service, showID, seats)
	ctx := testContext(t, 2*time.Minute)

	const tabs = 12
	bookings := make([]Booking, tabs)
	created := make([]bool, tabs)
	results := runTogether(tabs, func(tab int) error {
		booking, wasCreated, err := service.ConfirmHold(ctx, hold.ID, testCustomerName, testPhone)
		bookings[tab], created[tab] = booking, wasCreated
		return err
	})

	references := make(map[string]bool)
	creators := 0
	for tab, err := range results {
		if err != nil {
			t.Errorf("tab %d: every confirm of an active hold must succeed, the later ones with the same booking, got %v", tab, err)
			continue
		}
		references[bookings[tab].Reference] = true
		if created[tab] {
			creators++
		}
	}
	if len(references) != 1 {
		t.Errorf("every tab must get the same booking reference, got %d different ones: %v", len(references), references)
	}
	if creators != 1 {
		t.Errorf("exactly one of %d confirms must create the booking, %d say they did", tabs, creators)
	}

	// In storage: one booking for the hold, holding both seats.
	if count := countBookingsOfHold(t, hold.ID); count != 1 {
		t.Errorf("twelve confirms of one hold must make exactly one booking, found %d", count)
	}
	for reference := range references {
		if booked := countSeatsBookedBy(t, showID, seats, reference); booked != 2 {
			t.Errorf("both seats must be stored as booked by %s, %d are", reference, booked)
		}
		if active := countBookingSeats(t, reference, true); active != 2 {
			t.Errorf("booking %s must record its 2 seats as active, found %d", reference, active)
		}
	}
}

// Edge case E11: a confirm that comes after the hold's time is up is refused,
// nothing is booked, and the seats read as available.
func TestConfirmHold_AfterExpiry_IsRefusedAndBooksNothing(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 3)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := seatIDs(t, theatreID, "A1", "A2")
	hold := mustHoldSeats(t, service, showID, seats)
	expireHold(t, hold.ID)

	_, _, err := service.ConfirmHold(t.Context(), hold.ID, testCustomerName, testPhone)
	requireRuleError(t, err, CodeHoldExpired, "confirming a hold whose time is up must be refused")

	if count := countBookingsOfHold(t, hold.ID); count != 0 {
		t.Errorf("nothing may be booked from an expired hold, found %d bookings", count)
	}
	if status := storedHoldStatus(t, hold.ID); status == HoldConfirmed {
		t.Errorf("an expired hold must not be marked as confirmed")
	}
	statuses := seatStatusesOnMap(t, service, showID)
	for _, seat := range seats {
		if statuses[seat] != SeatAvailable {
			t.Errorf("seat %d of the expired hold must read as %q, got %q", seat, SeatAvailable, statuses[seat])
		}
	}
}

// Edge case E7, one after the other: a hold that was released (with "Change
// seats", in another tab) can no longer be confirmed.
func TestConfirmHold_ReleasedHold_IsRefusedAndBooksNothing(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 3)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := seatIDs(t, theatreID, "A1", "A2")
	hold := mustHoldSeats(t, service, showID, seats)
	ctx := t.Context()
	if err := service.ReleaseHold(ctx, hold.ID); err != nil {
		t.Fatalf("releasing an active hold must succeed: %v", err)
	}

	_, _, err := service.ConfirmHold(ctx, hold.ID, testCustomerName, testPhone)
	requireRuleError(t, err, CodeHoldExpired, "confirming a released hold must be refused")

	if count := countBookingsOfHold(t, hold.ID); count != 0 {
		t.Errorf("nothing may be booked from a released hold, found %d bookings", count)
	}
	if free := countSeatsStoredAvailable(t, showID, seats); free != 2 {
		t.Errorf("the released seats must stay available, %d of 2 are", free)
	}
}

// Edge case E12: the hold runs out while its confirm is already under way, and
// in that moment another user takes one of its seats. The confirm's
// transaction began while the hold was live, and now() is the time a
// transaction began, so to the confirm the hold still looks valid. Only the
// count of the seats it still holds can tell. The confirm must reject the
// whole booking, and never book the one seat it still has.
//
// The test makes that order happen without sleeping. A transaction of the
// test's own locks the hold row; ConfirmHold begins and waits for that lock;
// the hold's expiry is moved to a moment after the confirm began; another
// user takes seat A2; and only then is the lock released.
func TestConfirmHold_LostSeatAfterExpiry_RejectsTheWholeBooking_Concurrent(t *testing.T) {
	service := newService(t, testHoldSeconds)
	pool := requireDatabase(t)
	theatreID := newTheatre(t, 1, 3)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := seatIDs(t, theatreID, "A1", "A2")
	ctx := testContext(t, time.Minute)

	hold := mustHoldSeats(t, service, showID, seats)

	// 1. The test's own transaction locks the hold row.
	lockTransaction, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin the locking transaction: %v", err)
	}
	// Unlocks the row if the test stops early; does nothing after Commit.
	defer lockTransaction.Rollback(ctx)
	var lockPID int32
	err = lockTransaction.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&lockPID)
	if err != nil {
		t.Fatalf("read the process id of the locking session: %v", err)
	}
	_, err = lockTransaction.Exec(ctx, `SELECT 1 FROM holds WHERE id = $1::uuid FOR UPDATE`, hold.ID)
	if err != nil {
		t.Fatalf("lock the hold row: %v", err)
	}

	// 2. The confirm begins its transaction while the hold is live, and then
	// has to wait for the hold row. The test waits until the database shows
	// that the confirm is waiting for exactly that lock.
	type confirmResult struct {
		booking Booking
		err     error
	}
	confirmed := make(chan confirmResult, 1)
	go func() {
		booking, _, err := service.ConfirmHold(ctx, hold.ID, testCustomerName, testPhone)
		confirmed <- confirmResult{booking: booking, err: err}
	}()
	var confirmPID int32
	for confirmPID == 0 {
		select {
		case result := <-confirmed:
			t.Fatalf("ConfirmHold must lock the hold row before anything else and wait for it, but it finished without waiting: %s",
				describeError(result.err))
		case <-ctx.Done():
			t.Fatalf("ConfirmHold never waited for the locked hold row: %v", ctx.Err())
		case <-time.After(5 * time.Millisecond):
		}
		err = pool.QueryRow(ctx,
			`SELECT pid FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid))`, lockPID,
		).Scan(&confirmPID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("look for the waiting confirm: %v", err)
		}
	}

	// 3. The hold runs out now: after the confirm's transaction began, and
	// before the second user comes. The hold row can only be changed inside the
	// locking transaction, which owns its lock.
	var expiredAt time.Time
	err = lockTransaction.QueryRow(ctx,
		`UPDATE holds SET expires_at = clock_timestamp() WHERE id = $1::uuid RETURNING expires_at`, hold.ID,
	).Scan(&expiredAt)
	if err != nil {
		t.Fatalf("move the hold's expiry: %v", err)
	}
	_, err = pool.Exec(ctx,
		`UPDATE show_seats SET held_until = $3 WHERE show_id = $1 AND hold_id = $2::uuid`,
		showID, hold.ID, expiredAt)
	if err != nil {
		t.Fatalf("move the expiry of the held seats: %v", err)
	}
	var confirmBeganBeforeExpiry bool
	err = pool.QueryRow(ctx,
		`SELECT xact_start < $2 FROM pg_stat_activity WHERE pid = $1`, confirmPID, expiredAt,
	).Scan(&confirmBeganBeforeExpiry)
	if err != nil {
		t.Fatalf("read when the confirm's transaction began: %v", err)
	}
	if !confirmBeganBeforeExpiry {
		t.Fatalf("test setup: the confirm's transaction must begin before the hold expires")
	}

	// 4. A second user takes A2, which reads as free because its hold has
	// expired. HoldSeats locks only seat rows, so it must not wait for the
	// locked hold row.
	secondContext, cancelSecond := context.WithTimeout(ctx, 15*time.Second)
	second, err := service.HoldSeats(secondContext, showID, seats[1:2])
	cancelSecond()
	if err != nil {
		t.Fatalf("a seat whose hold has expired must be free for another user, without waiting for the old hold's row: %v", err)
	}

	// 5. The confirm goes on, with its clock from before the expiry.
	if err := lockTransaction.Commit(ctx); err != nil {
		t.Fatalf("unlock the hold row: %v", err)
	}
	var result confirmResult
	select {
	case result = <-confirmed:
	case <-ctx.Done():
		t.Fatalf("ConfirmHold did not finish after the hold row was unlocked: %v", ctx.Err())
	}

	if result.err == nil {
		t.Fatalf("a confirm whose hold lost a seat after its expiry must be refused as a whole, but it booked %v as %s",
			result.booking.Seats, result.booking.Reference)
	}
	requireRuleError(t, result.err, CodeHoldExpired,
		"a confirm whose hold lost a seat after its expiry must be refused as a whole")
	if count := countBookingsOfHold(t, hold.ID); count != 0 {
		t.Errorf("nothing may be booked from the hold, found %d bookings", count)
	}
	booked := queryCount(t, `SELECT count(*) FROM show_seats WHERE show_id = $1 AND status = 'booked'`, showID)
	if booked != 0 {
		t.Errorf("no seat may be booked, not even A1, which the hold still had; %d are", booked)
	}
	if rows := queryCount(t, `SELECT count(*) FROM booking_seats WHERE show_id = $1`, showID); rows != 0 {
		t.Errorf("no booking_seats row may be written, found %d", rows)
	}
	if held := countSeatsHeldBy(t, showID, seats[1:2], second.ID); held != 1 {
		t.Errorf("A2 must stay held by the second user")
	}
}

// Edge case E7: a confirm and a release of the same hold arrive together (two
// tabs). Both lock the hold row first, so one runs after the other, and only
// two endings exist. If a confirm went first, the hold is booked: every
// confirm returns the one booking, and every release is refused with
// HOLD_ALREADY_CONFIRMED. If a release went first, the hold is released: every
// release succeeds, and every confirm gets HOLD_EXPIRED. Each round sends two
// confirms and two releases and checks the stored data against the answers.
func TestConfirmHold_RacingRelease_EndsOneWayOrTheOther_Concurrent(t *testing.T) {
	service := newService(t, testHoldSeconds)
	theatreID := newTheatre(t, 1, 2)
	seats := seatIDs(t, theatreID, "A1", "A2")
	ctx := testContext(t, 2*time.Minute)

	const rounds = 30
	confirmFirst, releaseFirst := 0, 0
	for round := range rounds {
		// A new show every round, two hours apart so they do not overlap.
		showID := newShow(t, theatreID, time.Duration(round+1)*2*time.Hour)
		hold := mustHoldSeats(t, service, showID, seats)

		// Requests 0 and 2 confirm; requests 1 and 3 release.
		const requests = 4
		bookings := make([]Booking, requests)
		created := make([]bool, requests)
		results := runTogether(requests, func(i int) error {
			if i%2 == 1 {
				return service.ReleaseHold(ctx, hold.ID)
			}
			booking, wasCreated, err := service.ConfirmHold(ctx, hold.ID, testCustomerName, testPhone)
			bookings[i], created[i] = booking, wasCreated
			return err
		})

		if results[0] == nil || results[2] == nil {
			confirmFirst++
			for _, i := range []int{0, 2} {
				if results[i] != nil {
					t.Errorf("round %d: once a confirm went first, every confirm must return the booking; request %d got %v",
						round, i, results[i])
				}
			}
			if results[0] == nil && results[2] == nil {
				if bookings[0].Reference != bookings[2].Reference {
					t.Errorf("round %d: both confirms must return the same booking, got %q and %q",
						round, bookings[0].Reference, bookings[2].Reference)
				}
				if created[0] == created[2] {
					t.Errorf("round %d: exactly one of the two confirms must create the booking", round)
				}
			}
			for _, i := range []int{1, 3} {
				if codeOf(results[i]) != CodeHoldAlreadyConfirmed {
					t.Errorf("round %d: a release after the confirm must get %s; request %d got %s",
						round, CodeHoldAlreadyConfirmed, i, describeError(results[i]))
				}
			}
			if status := storedHoldStatus(t, hold.ID); status != HoldConfirmed {
				t.Errorf("round %d: the hold must be stored as %q, got %q", round, HoldConfirmed, status)
			}
			if count := countBookingsOfHold(t, hold.ID); count != 1 {
				t.Errorf("round %d: the hold must have exactly one booking, found %d", round, count)
			}
			booked := queryCount(t, `SELECT count(*) FROM show_seats WHERE show_id = $1 AND status = 'booked'`, showID)
			if booked != 2 {
				t.Errorf("round %d: both seats must be booked, %d are", round, booked)
			}
			continue
		}

		releaseFirst++
		for _, i := range []int{1, 3} {
			if results[i] != nil {
				t.Errorf("round %d: once a release went first, every release must succeed; request %d got %v",
					round, i, results[i])
			}
		}
		for _, i := range []int{0, 2} {
			if codeOf(results[i]) != CodeHoldExpired {
				t.Errorf("round %d: a confirm after the release must get %s; request %d got %s",
					round, CodeHoldExpired, i, describeError(results[i]))
			}
		}
		if status := storedHoldStatus(t, hold.ID); status != HoldReleased {
			t.Errorf("round %d: the hold must be stored as %q, got %q", round, HoldReleased, status)
		}
		if count := countBookingsOfHold(t, hold.ID); count != 0 {
			t.Errorf("round %d: a released hold must have no booking, found %d", round, count)
		}
		if free := countSeatsStoredAvailable(t, showID, seats); free != 2 {
			t.Errorf("round %d: both seats must be available again, %d are", round, free)
		}
	}
	t.Logf("a confirm went first in %d rounds, a release in %d", confirmFirst, releaseFirst)
}

// Edge case E19: confirming a hold id that no hold has.
func TestConfirmHold_UnknownHold_IsNotFound(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()

	_, _, err := service.ConfirmHold(t.Context(), unknownHoldID(t), testCustomerName, testPhone)
	requireRuleError(t, err, CodeHoldNotFound, "confirming a hold that does not exist")
}

// Edge case E21: booking closes when the show starts, even for a hold that was
// made before it started.
func TestConfirmHold_ShowHasStarted_IsRefusedAndBooksNothing(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 3)
	showID := newShow(t, theatreID, 2*time.Hour)
	hold := mustHoldSeats(t, service, showID, seatIDs(t, theatreID, "A1"))
	startShow(t, showID)

	_, _, err := service.ConfirmHold(t.Context(), hold.ID, testCustomerName, testPhone)
	requireRuleError(t, err, CodeShowStarted, "confirming a hold for a show that has started must be refused")

	if count := countBookingsOfHold(t, hold.ID); count != 0 {
		t.Errorf("nothing may be booked for a show that has started, found %d bookings", count)
	}
	if status := storedHoldStatus(t, hold.ID); status == HoldConfirmed {
		t.Errorf("the hold must not be marked as confirmed")
	}
}

// Edge cases E30 and E31, and a hold id that cannot be one: the details are
// checked before anything is booked. The error names the one field that is
// wrong, with the text the page shows under it, and the hold stays as it was.
func TestConfirmHold_InvalidDetails_NameTheWrongField(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 2)
	showID := newShow(t, theatreID, 2*time.Hour)
	hold := mustHoldSeats(t, service, showID, seatIDs(t, theatreID, "A1"))

	tests := []struct {
		name         string
		holdID       string
		customerName string
		phone        string
		wantField    string
		wantMessage  string
	}{
		{"an empty name", hold.ID, "", testPhone, "customer_name", fieldCustomerName},
		{"a name of one character", hold.ID, "A", testPhone, "customer_name", fieldCustomerName},
		{"a name of only spaces", hold.ID, "     ", testPhone, "customer_name", fieldCustomerName},
		{"one character inside spaces, trimmed first", hold.ID, "  A  ", testPhone, "customer_name", fieldCustomerName},
		{"a name of 81 characters", hold.ID, strings.Repeat("a", 81), testPhone, "customer_name", fieldCustomerName},
		{"a name with a control character", hold.ID, "Asha\nNair", testPhone, "customer_name", fieldCustomerName},
		{"an empty phone", hold.ID, testCustomerName, "", "phone", fieldPhone},
		{"a phone with letters", hold.ID, testCustomerName, "98765abcde", "phone", fieldPhone},
		{"a phone that is too short", hold.ID, testCustomerName, "98765", "phone", fieldPhone},
		{"a phone that is too long", hold.ID, testCustomerName, "98765432101234", "phone", fieldPhone},
		{"a phone that starts with 5", hold.ID, testCustomerName, "5876543210", "phone", fieldPhone},
		{"a hold id that is not a UUID", "not-a-hold", testCustomerName, testPhone, "hold_id", fieldHoldID},
		{"an empty hold id", "", testCustomerName, testPhone, "hold_id", fieldHoldID},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, _, err := service.ConfirmHold(t.Context(), test.holdID, test.customerName, test.phone)
			bookingError := requireRuleError(t, err, CodeValidationFailed,
				"invalid details must be refused before anything is booked")
			if got := validationFields(bookingError); !slices.Equal(got, []string{test.wantField}) {
				t.Errorf("the error must name only the field %q, got %v", test.wantField, got)
			}
			if got := bookingError.Fields[test.wantField]; got != test.wantMessage {
				t.Errorf("field %q must say %q, got %q", test.wantField, test.wantMessage, got)
			}
		})
	}

	if count := countBookingsOfHold(t, hold.ID); count != 0 {
		t.Errorf("a refused confirm must book nothing, found %d bookings", count)
	}
	if status := storedHoldStatus(t, hold.ID); status != HoldActive {
		t.Errorf("a refused confirm must leave the hold %q, got %q", HoldActive, status)
	}
}

// Edge case E36: a name may be written in any script, with emoji too, and its
// length is counted in characters, not bytes. Spaces around it are trimmed
// before it is stored.
func TestConfirmHold_NameInAnyScript_IsAccepted(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 6)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := allSeatsOfTheatre(t, theatreID)

	tests := []struct {
		name         string
		customerName string
		wantStored   string
	}{
		{"Malayalam", "ആശ നായർ", "ആശ നായർ"},
		{"Hindi", "आशा नायर", "आशा नायर"},
		{"an emoji", "Asha 🎬", "Asha 🎬"},
		{"80 Malayalam letters, which are 240 bytes", strings.Repeat("അ", 80), strings.Repeat("അ", 80)},
		{"spaces around the name", "  Asha Nair  ", "Asha Nair"},
	}
	for i, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			hold := mustHoldSeats(t, service, showID, seats[i:i+1])
			booking, _, err := service.ConfirmHold(t.Context(), hold.ID, test.customerName, testPhone)
			if err != nil {
				t.Fatalf("the name %q must be accepted: %v", test.customerName, err)
			}
			if booking.CustomerName != test.wantStored {
				t.Errorf("the booking must name %q, got %q", test.wantStored, booking.CustomerName)
			}
			var stored string
			err = requireDatabase(t).QueryRow(t.Context(),
				`SELECT customer_name FROM bookings WHERE reference = $1`, booking.Reference,
			).Scan(&stored)
			if err != nil {
				t.Fatalf("read the stored name: %v", err)
			}
			if stored != test.wantStored {
				t.Errorf("the stored name must be %q, got %q", test.wantStored, stored)
			}
		})
	}
}

// Edge case E32: a phone number written in any common way is stored as its ten
// digits, so it can be found again whichever way it is typed later.
func TestConfirmHold_PhoneInAnotherFormat_IsStoredAsTenDigits(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 5)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := allSeatsOfTheatre(t, theatreID)

	for i, phone := range []string{"+91 98765-43210", "09876543210", "919876543210", "98765 43210"} {
		t.Run(phone, func(t *testing.T) {
			hold := mustHoldSeats(t, service, showID, seats[i:i+1])
			booking, _, err := service.ConfirmHold(t.Context(), hold.ID, testCustomerName, phone)
			if err != nil {
				t.Fatalf("the phone %q must be accepted: %v", phone, err)
			}
			if booking.Phone != "9876543210" {
				t.Errorf("the phone %q must be stored as 9876543210, got %q", phone, booking.Phone)
			}
			var stored string
			err = requireDatabase(t).QueryRow(t.Context(),
				`SELECT phone FROM bookings WHERE reference = $1`, booking.Reference,
			).Scan(&stored)
			if err != nil {
				t.Fatalf("read the stored phone: %v", err)
			}
			if stored != "9876543210" {
				t.Errorf("the stored phone must be 9876543210, got %q", stored)
			}
		})
	}
}

// Edge case E37: cancelling frees the seats at once, in storage, on the seat
// map and for the next user. The booking is kept as cancelled with its seats
// listed, so "My bookings" still shows what was bought.
func TestCancelBooking_ConfirmedBooking_FreesSeatsAndKeepsHistory(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 3)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := seatIDs(t, theatreID, "A1", "A2")
	booking := mustBookSeats(t, service, showID, seats)
	ctx := t.Context()

	cancelled, err := service.CancelBooking(ctx, booking.Reference, testPhone)
	if err != nil {
		t.Fatalf("cancelling a confirmed booking with its own phone number must succeed: %v", err)
	}

	if cancelled.Reference != booking.Reference || cancelled.Status != BookingCancelled {
		t.Errorf("the answer must be booking %s as %q, got %s as %q",
			booking.Reference, BookingCancelled, cancelled.Reference, cancelled.Status)
	}
	if cancelled.CancelledAt == nil || cancelled.CanCancel {
		t.Errorf("a cancelled booking has a cancel time and cannot be cancelled again, got cancelled_at %v and can_cancel %v",
			cancelled.CancelledAt, cancelled.CanCancel)
	}
	if got := sortedLabels(cancelled.Seats); !slices.Equal(got, []string{"A1", "A2"}) {
		t.Errorf("a cancelled booking must still list its seats, want [A1 A2], got %v", got)
	}

	// Kept as history.
	stored, err := service.GetBooking(ctx, booking.Reference)
	if err != nil {
		t.Fatalf("a cancelled booking must still be found: %v", err)
	}
	if stored.Status != BookingCancelled || !slices.Equal(sortedLabels(stored.Seats), []string{"A1", "A2"}) {
		t.Errorf("the stored booking must be cancelled with seats [A1 A2], got %q with %v", stored.Status, stored.Seats)
	}
	if history := countBookingSeats(t, booking.Reference, false); history != 2 {
		t.Errorf("the booking must keep its 2 seats as history (inactive rows), found %d", history)
	}
	if active := countBookingSeats(t, booking.Reference, true); active != 0 {
		t.Errorf("a cancelled booking must have no active seats, found %d", active)
	}

	// The seats are free at once.
	if free := countSeatsStoredAvailable(t, showID, seats); free != 2 {
		t.Errorf("both seats must be stored as available, %d are", free)
	}
	statuses := seatStatusesOnMap(t, service, showID)
	for _, seat := range seats {
		if statuses[seat] != SeatAvailable {
			t.Errorf("seat %d must read as %q on the seat map, got %q", seat, SeatAvailable, statuses[seat])
		}
	}
	if _, err := service.HoldSeats(ctx, showID, seats); err != nil {
		t.Errorf("the seats of a cancelled booking must be free for the next user at once: %v", err)
	}
}

// Edge case E38: cancelling a booking that is already cancelled is refused.
func TestCancelBooking_Twice_IsRefusedTheSecondTime(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 2)
	showID := newShow(t, theatreID, 2*time.Hour)
	booking := mustBookSeats(t, service, showID, seatIDs(t, theatreID, "A1"))
	ctx := t.Context()

	if _, err := service.CancelBooking(ctx, booking.Reference, testPhone); err != nil {
		t.Fatalf("the first cancel must succeed: %v", err)
	}
	_, err := service.CancelBooking(ctx, booking.Reference, testPhone)
	requireRuleError(t, err, CodeAlreadyCancelled, "cancelling a cancelled booking must be refused")
}

// Edge case E38, at the same moment: eight tabs cancel one booking together.
// The booking row is locked first, so the cancels run one at a time: the first
// cancels the booking, and every later one finds it cancelled.
func TestCancelBooking_EightCancelsOfOneBooking_ExactlyOneCancels_Concurrent(t *testing.T) {
	service := newService(t, testHoldSeconds)
	theatreID := newTheatre(t, 1, 3)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := seatIDs(t, theatreID, "A1", "A2")
	booking := mustBookSeats(t, service, showID, seats)
	ctx := testContext(t, 2*time.Minute)

	const tabs = 8
	results := runTogether(tabs, func(int) error {
		_, err := service.CancelBooking(ctx, booking.Reference, testPhone)
		return err
	})

	cancels := 0
	for tab, err := range results {
		switch {
		case err == nil:
			cancels++
		case codeOf(err) == CodeAlreadyCancelled:
		default:
			t.Errorf("tab %d: a cancel that comes second must get %s and nothing else, got %v",
				tab, CodeAlreadyCancelled, err)
		}
	}
	if cancels != 1 {
		t.Errorf("exactly one of %d simultaneous cancels must cancel the booking, %d did", tabs, cancels)
	}
	if status := storedBookingStatus(t, booking.Reference); status != BookingCancelled {
		t.Errorf("the booking must be stored as %q, got %q", BookingCancelled, status)
	}
	if free := countSeatsStoredAvailable(t, showID, seats); free != 2 {
		t.Errorf("both seats must be available, %d are", free)
	}
	if active := countBookingSeats(t, booking.Reference, true); active != 0 {
		t.Errorf("a cancelled booking must have no active seats, found %d", active)
	}
}

// Edge case E39: a wrong phone number gets the same answer as a reference that
// does not exist, so the answer never reveals that a booking exists. The
// booking is untouched.
func TestCancelBooking_WrongPhoneOrUnknownReference_IsNotFound(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 2)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := seatIDs(t, theatreID, "A1")
	booking := mustBookSeats(t, service, showID, seats)

	tests := []struct {
		name      string
		reference string
		phone     string
	}{
		{"the right reference with someone else's phone", booking.Reference, "9123456789"},
		{"a reference that no booking has", unknownReference(t), testPhone},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.CancelBooking(t.Context(), test.reference, test.phone)
			requireRuleError(t, err, CodeBookingNotFound,
				"a cancel must name an existing booking and its own phone number")
		})
	}

	if status := storedBookingStatus(t, booking.Reference); status != BookingConfirmed {
		t.Errorf("the booking must stay %q, got %q", BookingConfirmed, status)
	}
	if booked := countSeatsBookedBy(t, showID, seats, booking.Reference); booked != 1 {
		t.Errorf("the seat must stay booked")
	}
}

// Edge case E32: the phone number given to cancel may be written in any common
// way; it is normalised before it is compared.
func TestCancelBooking_PhoneInAnotherFormat_StillMatches(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 2)
	showID := newShow(t, theatreID, 2*time.Hour)
	booking := mustBookSeats(t, service, showID, seatIDs(t, theatreID, "A1"))

	cancelled, err := service.CancelBooking(t.Context(), booking.Reference, "+91 98765-43210")
	if err != nil {
		t.Fatalf("+91 98765-43210 is the same number as %s and must match: %v", testPhone, err)
	}
	if cancelled.Status != BookingCancelled {
		t.Errorf("the booking must be cancelled, got %q", cancelled.Status)
	}
}

// Edge case E31 when cancelling: text that is not a phone number at all is a
// validation error on the phone field, not "not found".
func TestCancelBooking_InvalidPhone_IsRefusedOnThePhoneField(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 2)
	showID := newShow(t, theatreID, 2*time.Hour)
	booking := mustBookSeats(t, service, showID, seatIDs(t, theatreID, "A1"))

	_, err := service.CancelBooking(t.Context(), booking.Reference, "12345")
	bookingError := requireRuleError(t, err, CodeValidationFailed, "a cancel with a phone that is not a phone number")
	if got := validationFields(bookingError); !slices.Equal(got, []string{"phone"}) {
		t.Errorf("the error must name only the field \"phone\", got %v", got)
	}
	if got := bookingError.Fields["phone"]; got != fieldPhone {
		t.Errorf("the phone field must say %q, got %q", fieldPhone, got)
	}
	if status := storedBookingStatus(t, booking.Reference); status != BookingConfirmed {
		t.Errorf("the booking must stay %q, got %q", BookingConfirmed, status)
	}
}

// Edge case E40: cancelling closes when the show starts. The booking and its
// seats stay as they are.
func TestCancelBooking_ShowHasStarted_IsRefused(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 3)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := seatIDs(t, theatreID, "A1", "A2")
	booking := mustBookSeats(t, service, showID, seats)
	startShow(t, showID)

	_, err := service.CancelBooking(t.Context(), booking.Reference, testPhone)
	requireRuleError(t, err, CodeShowStarted, "cancelling a booking for a show that has started must be refused")

	if status := storedBookingStatus(t, booking.Reference); status != BookingConfirmed {
		t.Errorf("the booking must stay %q, got %q", BookingConfirmed, status)
	}
	if booked := countSeatsBookedBy(t, showID, seats, booking.Reference); booked != 2 {
		t.Errorf("both seats must stay booked, %d are", booked)
	}
}

// Edge case E41: the seats of a cancelled booking can be booked again, and the
// old booking keeps its seats as history.
func TestConfirmHold_SeatsOfACancelledBooking_CanBeBookedAgain(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 3)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := seatIDs(t, theatreID, "A1", "A2")
	ctx := t.Context()
	old := mustBookSeats(t, service, showID, seats)
	if _, err := service.CancelBooking(ctx, old.Reference, testPhone); err != nil {
		t.Fatalf("cancelling a confirmed booking must succeed: %v", err)
	}

	rebooked := mustBookSeats(t, service, showID, seats)

	if rebooked.Reference == old.Reference {
		t.Errorf("booking the seats again must make a new booking, got the old reference %s", old.Reference)
	}
	if booked := countSeatsBookedBy(t, showID, seats, rebooked.Reference); booked != 2 {
		t.Errorf("both seats must be booked by the new booking, %d are", booked)
	}
	if active := countBookingSeats(t, rebooked.Reference, true); active != 2 {
		t.Errorf("the new booking must record its 2 seats as active, found %d", active)
	}
	if history := countBookingSeats(t, old.Reference, false); history != 2 {
		t.Errorf("the old booking must keep its 2 seats as history, found %d", history)
	}
	stored, err := service.GetBooking(ctx, old.Reference)
	if err != nil {
		t.Fatalf("the old booking must still be found: %v", err)
	}
	if stored.Status != BookingCancelled || !slices.Equal(sortedLabels(stored.Seats), []string{"A1", "A2"}) {
		t.Errorf("the old booking must stay cancelled with seats [A1 A2], got %q with %v", stored.Status, stored.Seats)
	}
}

// Edge case E9: a cancel and a new hold for the same seats arrive together.
// The test checks that they always end consistently: the cancel succeeds,
// and the hold either sees both seats still booked and holds nothing, or
// holds both seats after the cancel. Nothing in between, and never an error
// of any other kind. (Why: the seat locks taken in seat_id order; see the
// comments in CancelBooking and HoldSeats.)
func TestCancelBooking_CancelAndNewHoldOnTheSameSeats_EndConsistently_Concurrent(t *testing.T) {
	service := newService(t, testHoldSeconds)
	theatreID := newTheatre(t, 1, 2)
	seats := seatIDs(t, theatreID, "A1", "A2")
	ctx := testContext(t, 2*time.Minute)
	bothBooked := sortConflicts([]SeatConflict{
		{ID: seats[0], Label: "A1", Status: SeatBooked},
		{ID: seats[1], Label: "A2", Status: SeatBooked},
	})

	const rounds = 20
	holdFirst, cancelFirst := 0, 0
	for round := range rounds {
		// A new show every round, two hours apart so they do not overlap.
		showID := newShow(t, theatreID, time.Duration(round+1)*2*time.Hour)
		booking := mustBookSeats(t, service, showID, seats)

		var newHold Hold
		results := runTogether(2, func(i int) error {
			if i == 0 {
				_, err := service.CancelBooking(ctx, booking.Reference, testPhone)
				return err
			}
			hold, err := service.HoldSeats(ctx, showID, seats)
			newHold = hold
			return err
		})
		cancelError, holdError := results[0], results[1]

		if cancelError != nil {
			t.Errorf("round %d: cancelling a booking must succeed even while someone asks for its seats: %v",
				round, cancelError)
			continue
		}
		switch {
		case holdError == nil:
			cancelFirst++
			if held := countSeatsHeldBy(t, showID, seats, newHold.ID); held != 2 {
				t.Errorf("round %d: a hold that came after the cancel must hold both freed seats, it holds %d", round, held)
			}
		case codeOf(holdError) == CodeSeatsUnavailable:
			holdFirst++
			bookingError, _ := AsError(holdError)
			if got := sortConflicts(bookingError.Seats); !slices.Equal(got, bothBooked) {
				t.Errorf("round %d: a hold that came before the cancel must see both seats still booked, want %+v, got %+v",
					round, bothBooked, got)
			}
			if free := countSeatsStoredAvailable(t, showID, seats); free != 2 {
				t.Errorf("round %d: after the cancel both seats must be available, %d are", round, free)
			}
		default:
			t.Errorf("round %d: the new hold may only succeed or get %s, got %v", round, CodeSeatsUnavailable, holdError)
		}

		if status := storedBookingStatus(t, booking.Reference); status != BookingCancelled {
			t.Errorf("round %d: the booking must be stored as %q, got %q", round, BookingCancelled, status)
		}
		if history := countBookingSeats(t, booking.Reference, false); history != 2 {
			t.Errorf("round %d: the cancelled booking must keep its 2 seats as history, found %d", round, history)
		}
	}
	t.Logf("the hold came first in %d rounds, the cancel in %d", holdFirst, cancelFirst)
}

// sortedLabels returns seat labels in sorted order, so that two lists compare
// equal whatever order they came in.
func sortedLabels(labels []string) []string {
	sorted := slices.Clone(labels)
	slices.Sort(sorted)
	return sorted
}

// unknownReference returns a well-formed booking reference that no booking
// has.
func unknownReference(t *testing.T) string {
	t.Helper()
	const alphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
	for {
		characters := make([]byte, 6)
		for i := range characters {
			characters[i] = alphabet[rand.IntN(len(alphabet))]
		}
		reference := "BK-" + string(characters)
		if queryCount(t, `SELECT count(*) FROM bookings WHERE reference = $1`, reference) == 0 {
			return reference
		}
	}
}
