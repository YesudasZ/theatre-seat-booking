package booking

import (
	"math"
	"slices"
	"testing"
	"time"
)

// Tests for holding and releasing seats. Every test makes its own theatre and
// show, so no two tests share a seat and they can run in any order. The small
// helpers that all the booking tests use are in testhelpers_test.go.

// A hold takes every seat asked for, under one hold that lasts HoldSeconds by
// the database clock, and the seat map shows those seats as held.
func TestHoldSeats_FreeSeats_AreAllHeldForTheHoldLength(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 5)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := seatIDs(t, theatreID, "A4", "A2")
	ctx := t.Context()

	hold, err := service.HoldSeats(ctx, showID, seats)
	if err != nil {
		t.Fatalf("holding two free seats must succeed: %v", err)
	}

	if hold.Status != HoldActive {
		t.Errorf("a new hold must be %q, got %q", HoldActive, hold.Status)
	}
	if hold.Show.ID != showID {
		t.Errorf("the hold must be for show %d, got show %d", showID, hold.Show.ID)
	}
	if hold.BookingReference != nil {
		t.Errorf("a new hold has no booking yet, got reference %q", *hold.BookingReference)
	}
	wantSeats := sortHeldSeats([]HeldSeat{{ID: seats[0], Label: "A4"}, {ID: seats[1], Label: "A2"}})
	if got := sortHeldSeats(hold.Seats); !slices.Equal(got, wantSeats) {
		t.Errorf("the hold must list exactly the seats asked for, want %+v, got %+v", wantSeats, got)
	}

	// In storage: both seats are held by this hold and carry its expiry, which
	// is HoldSeconds after the hold was made, by the database clock.
	if held := countSeatsHeldBy(t, showID, seats, hold.ID); held != 2 {
		t.Errorf("both seats must be stored as held by the hold, %d are", held)
	}
	var expiresAt time.Time
	var lastsHoldSeconds bool
	err = requireDatabase(t).QueryRow(ctx,
		`SELECT expires_at, expires_at = created_at + make_interval(secs => $2::int)
		 FROM holds WHERE id = $1::uuid`,
		hold.ID, testHoldSeconds,
	).Scan(&expiresAt, &lastsHoldSeconds)
	if err != nil {
		t.Fatalf("read the stored hold: %v", err)
	}
	if !lastsHoldSeconds {
		t.Errorf("a hold must end exactly %d seconds after it was made, by the database clock", testHoldSeconds)
	}
	if !hold.ExpiresAt.Equal(expiresAt) {
		t.Errorf("the hold must report the expiry that is stored, %v, got %v", expiresAt, hold.ExpiresAt)
	}
	carryingExpiry := queryCount(t,
		`SELECT count(*) FROM show_seats WHERE show_id = $1 AND hold_id = $2::uuid AND held_until = $3`,
		showID, hold.ID, expiresAt)
	if carryingExpiry != 2 {
		t.Errorf("each held seat must carry the hold's expiry, %d of 2 do", carryingExpiry)
	}

	seatMap, err := service.GetSeatMap(ctx, showID)
	if err != nil {
		t.Fatalf("read the seat map: %v", err)
	}
	wantCounts := SeatCounts{Total: 5, Available: 3, Held: 2, Booked: 0}
	if seatMap.Counts != wantCounts {
		t.Errorf("the seat map must count the two seats as held, want %+v, got %+v", wantCounts, seatMap.Counts)
	}
}

// Edge case E1: sixty users ask for the same seat at the same moment. Their
// requests queue on the seat's row lock; the first one holds the seat, and
// every later one sees that hold and is told which seat is gone.
func TestHoldSeats_SixtyUsersOneSeat_ExactlyOneWins_Concurrent(t *testing.T) {
	service := newService(t, testHoldSeconds)
	theatreID := newTheatre(t, 1, 5)
	showID := newShow(t, theatreID, 2*time.Hour)
	seat := seatIDs(t, theatreID, "A3")
	ctx := testContext(t, 2*time.Minute)

	const users = 60
	holds := make([]Hold, users)
	results := runTogether(users, func(user int) error {
		hold, err := service.HoldSeats(ctx, showID, seat)
		holds[user] = hold
		return err
	})

	winner := -1
	winners := 0
	wantConflicts := []SeatConflict{{ID: seat[0], Label: "A3", Status: SeatHeld}}
	for user, err := range results {
		if err == nil {
			winner = user
			winners++
			continue
		}
		bookingError, ok := AsError(err)
		if !ok || bookingError.Code != CodeSeatsUnavailable {
			t.Errorf("user %d: a user who loses the seat must get %s and nothing else, got %v",
				user, CodeSeatsUnavailable, err)
			continue
		}
		if !slices.Equal(bookingError.Seats, wantConflicts) {
			t.Errorf("user %d: %s must name seat A3 as held, got %+v", user, CodeSeatsUnavailable, bookingError.Seats)
		}
	}
	if winners != 1 {
		t.Fatalf("exactly one of %d users must get the seat, %d did", users, winners)
	}

	// The database agrees: the show has one hold, the winner's, and it holds the seat.
	if count := queryCount(t, `SELECT count(*) FROM holds WHERE show_id = $1`, showID); count != 1 {
		t.Errorf("the users who lost must leave nothing behind: want 1 hold for the show, found %d", count)
	}
	if held := countSeatsHeldBy(t, showID, seat, holds[winner].ID); held != 1 {
		t.Errorf("seat A3 must be stored as held by the winner's hold")
	}
}

// Edge case E2: overlapping three-seat requests, listed in opposite orders
// (A5–A7, A7–A5, A7–A9, A9–A7), 24 at the same moment, for 40 rounds. The ids
// reach PostgreSQL as one array, so their order in the request never decides
// the lock order; ORDER BY seat_id in HoldSeats does. The test checks the
// outcome: no deadlock or other error, and since every request contains A7,
// exactly one winner per round, holding all three of its seats, while every
// other request holds none of its seats (no partial hold) and is told
// exactly which of its seats the winner took.
func TestHoldSeats_OverlappingRequestsInOppositeOrders_OneWinsWholeNoDeadlock_Concurrent(t *testing.T) {
	service := newService(t, testHoldSeconds)
	theatreID := newTheatre(t, 1, 10)
	ctx := testContext(t, 2*time.Minute)

	labels := []string{"A5", "A6", "A7", "A8", "A9"}
	ids := seatIDs(t, theatreID, labels...)
	idOf := make(map[string]int64, len(labels))
	labelOf := make(map[int64]string, len(labels))
	for i, label := range labels {
		idOf[label] = ids[i]
		labelOf[ids[i]] = label
	}
	patterns := [][]string{
		{"A5", "A6", "A7"},
		{"A7", "A6", "A5"},
		{"A7", "A8", "A9"},
		{"A9", "A8", "A7"},
	}

	const rounds = 40
	const requestsPerRound = 24
	for round := range rounds {
		// A new show every round gives fresh seats. Shows of one theatre must
		// not overlap, so they are two hours apart.
		showID := newShow(t, theatreID, time.Duration(round+1)*2*time.Hour)
		requests := make([][]int64, requestsPerRound)
		for i := range requests {
			for _, label := range patterns[i%len(patterns)] {
				requests[i] = append(requests[i], idOf[label])
			}
		}

		holds := make([]Hold, requestsPerRound)
		results := runTogether(requestsPerRound, func(i int) error {
			hold, err := service.HoldSeats(ctx, showID, requests[i])
			holds[i] = hold
			return err
		})

		winner := -1
		winners := 0
		for i, err := range results {
			if err == nil {
				winner = i
				winners++
			}
		}
		if winners != 1 {
			t.Errorf("round %d: exactly one of the overlapping requests must win, %d did", round, winners)
			continue
		}
		won := requests[winner]

		for i, err := range results {
			if i == winner {
				continue
			}
			bookingError, ok := AsError(err)
			if !ok || bookingError.Code != CodeSeatsUnavailable {
				t.Errorf("round %d, request %d: a losing request must get %s and nothing else (a deadlock would show up here), got %v",
					round, i, CodeSeatsUnavailable, err)
				continue
			}
			var want []SeatConflict
			for _, seat := range requests[i] {
				if slices.Contains(won, seat) {
					want = append(want, SeatConflict{ID: seat, Label: labelOf[seat], Status: SeatHeld})
				}
			}
			want = sortConflicts(want)
			if got := sortConflicts(bookingError.Seats); !slices.Equal(got, want) {
				t.Errorf("round %d, request %d: the error must name exactly the asked-for seats the winner holds, want %+v, got %+v",
					round, i, want, got)
			}
		}

		// In storage: one hold, holding all three of the winner's seats, and no
		// other seat of the show taken.
		if count := queryCount(t, `SELECT count(*) FROM holds WHERE show_id = $1`, showID); count != 1 {
			t.Errorf("round %d: losing requests must leave nothing behind: want 1 hold for the show, found %d", round, count)
		}
		if held := countSeatsHeldBy(t, showID, won, holds[winner].ID); held != len(won) {
			t.Errorf("round %d: the winner must hold all %d of its seats, it holds %d", round, len(won), held)
		}
		taken := queryCount(t, `SELECT count(*) FROM show_seats WHERE show_id = $1 AND status <> 'available'`, showID)
		if taken != len(won) {
			t.Errorf("round %d: only the winner's %d seats may be taken, %d are", round, len(won), taken)
		}
	}
}

// Edge cases E26, E27 and E28: an empty list, more than ten seats, or the same
// seat twice is refused with its own code, and nothing is held.
func TestHoldSeats_InvalidSeatList_IsRefusedWithItsOwnCode(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 2, 10)
	showID := newShow(t, theatreID, 2*time.Hour)
	all := allSeatsOfTheatre(t, theatreID)

	tests := []struct {
		name  string
		seats []int64
		want  string
	}{
		{"no list at all", nil, CodeNoSeats},
		{"an empty list", []int64{}, CodeNoSeats},
		{"eleven seats, one more than the limit of ten", all[:11], CodeTooManySeats},
		{"the same seat twice", []int64{all[0], all[1], all[0]}, CodeDuplicateSeats},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.HoldSeats(t.Context(), showID, test.seats)
			requireRuleError(t, err, test.want, "an invalid list of seats must be refused with its own code")
		})
	}

	if count := queryCount(t, `SELECT count(*) FROM holds WHERE show_id = $1`, showID); count != 0 {
		t.Errorf("a refused request must hold nothing, found %d holds", count)
	}
}

// Edge case E27, the limit itself: ten seats in one hold are allowed.
func TestHoldSeats_TenSeats_AreAllowed(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 2, 10)
	showID := newShow(t, theatreID, 2*time.Hour)
	ten := allSeatsOfTheatre(t, theatreID)[:10]

	hold, err := service.HoldSeats(t.Context(), showID, ten)
	if err != nil {
		t.Fatalf("holding ten seats, the limit, must succeed: %v", err)
	}
	if held := countSeatsHeldBy(t, showID, ten, hold.ID); held != 10 {
		t.Errorf("all ten seats must be stored as held by the hold, %d are", held)
	}
}

// Edge case E29: a seat that is not part of this show (a seat of another
// theatre, or no seat at all) makes the whole request invalid, and the valid
// seat asked for with it is not held either.
func TestHoldSeats_SeatNotInThisShow_IsInvalidAndHoldsNothing(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 3)
	otherTheatreID := newTheatre(t, 1, 3)
	showID := newShow(t, theatreID, 2*time.Hour)
	ownSeat := seatIDs(t, theatreID, "A1")[0]
	otherTheatreSeat := seatIDs(t, otherTheatreID, "A2")[0]

	tests := []struct {
		name  string
		seats []int64
	}{
		{"a seat of another theatre", []int64{ownSeat, otherTheatreSeat}},
		{"a seat id that does not exist", []int64{ownSeat, math.MaxInt64}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.HoldSeats(t.Context(), showID, test.seats)
			requireRuleError(t, err, CodeInvalidSeats, "a request with a seat that is not part of the show must be refused")
		})
	}

	if count := queryCount(t, `SELECT count(*) FROM holds WHERE show_id = $1`, showID); count != 0 {
		t.Errorf("a refused request must hold nothing, found %d holds", count)
	}
	if free := countSeatsStoredAvailable(t, showID, []int64{ownSeat}); free != 1 {
		t.Errorf("the valid seat asked for together with an invalid one must stay available")
	}
}

// Edge case E24: holding seats of a show that does not exist.
func TestHoldSeats_UnknownShow_IsNotFound(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 2)
	seats := seatIDs(t, theatreID, "A1")

	_, err := service.HoldSeats(t.Context(), math.MaxInt64, seats)
	requireRuleError(t, err, CodeShowNotFound, "holding seats of a show that does not exist must be refused")
}

// Edge case E21: booking closes when the show starts, so its seats can no
// longer be held.
func TestHoldSeats_ShowHasStarted_IsRefusedAndHoldsNothing(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 3)
	showID := newShow(t, theatreID, -10*time.Minute)
	seats := seatIDs(t, theatreID, "A1")

	_, err := service.HoldSeats(t.Context(), showID, seats)
	requireRuleError(t, err, CodeShowStarted, "holding seats of a show that has started must be refused")

	if count := queryCount(t, `SELECT count(*) FROM holds WHERE show_id = $1`, showID); count != 0 {
		t.Errorf("a refused request must hold nothing, found %d holds", count)
	}
}

// Edge case E13: a seat someone else is holding is refused and reported as
// held, so the page can say that someone is checking it out. A hold is all or
// nothing: the free seat asked for with it is not held either.
func TestHoldSeats_SeatHeldBySomeoneElse_IsUnavailableAsHeld(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 3)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := seatIDs(t, theatreID, "A1", "A2")
	first := mustHoldSeats(t, service, showID, seats[:1])

	_, err := service.HoldSeats(t.Context(), showID, seats)
	bookingError := requireRuleError(t, err, CodeSeatsUnavailable, "a seat held by someone else must be refused")

	want := []SeatConflict{{ID: seats[0], Label: "A1", Status: SeatHeld}}
	if !slices.Equal(bookingError.Seats, want) {
		t.Errorf("the error must name A1 as held, want %+v, got %+v", want, bookingError.Seats)
	}
	if free := countSeatsStoredAvailable(t, showID, seats[1:]); free != 1 {
		t.Errorf("A2 must stay available: a refused request holds nothing")
	}
	if held := countSeatsHeldBy(t, showID, seats[:1], first.ID); held != 1 {
		t.Errorf("A1 must still be held by the first user")
	}
}

// Edge case E5: the seat map was stale and the seat has been booked since. The
// request is refused and the seat is reported as booked.
func TestHoldSeats_BookedSeat_IsUnavailableAsBooked(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 3)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := seatIDs(t, theatreID, "A2")
	booking := mustBookSeats(t, service, showID, seats)

	_, err := service.HoldSeats(t.Context(), showID, seats)
	bookingError := requireRuleError(t, err, CodeSeatsUnavailable, "a booked seat must be refused")

	want := []SeatConflict{{ID: seats[0], Label: "A2", Status: SeatBooked}}
	if !slices.Equal(bookingError.Seats, want) {
		t.Errorf("the error must name A2 as booked, want %+v, got %+v", want, bookingError.Seats)
	}
	if booked := countSeatsBookedBy(t, showID, seats, booking.Reference); booked != 1 {
		t.Errorf("A2 must still be booked by the first booking")
	}
}

// Edge case E2: when some seats of a request are taken, the error lists every
// one of them with its status, and the free seats of the request are not held.
func TestHoldSeats_SomeSeatsTaken_ListsEveryTakenSeatAndHoldsNothing(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 4)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := seatIDs(t, theatreID, "A1", "A2", "A3")
	mustHoldSeats(t, service, showID, seats[0:1])
	mustBookSeats(t, service, showID, seats[2:3])

	_, err := service.HoldSeats(t.Context(), showID, []int64{seats[2], seats[1], seats[0]})
	bookingError := requireRuleError(t, err, CodeSeatsUnavailable, "a request with taken seats must be refused")

	want := sortConflicts([]SeatConflict{
		{ID: seats[0], Label: "A1", Status: SeatHeld},
		{ID: seats[2], Label: "A3", Status: SeatBooked},
	})
	if got := sortConflicts(bookingError.Seats); !slices.Equal(got, want) {
		t.Errorf("the error must list every taken seat with its status, want %+v, got %+v", want, got)
	}
	if free := countSeatsStoredAvailable(t, showID, seats[1:2]); free != 1 {
		t.Errorf("A2 was free and must stay available: a refused request holds nothing")
	}
	if count := queryCount(t, `SELECT count(*) FROM holds WHERE show_id = $1`, showID); count != 2 {
		t.Errorf("the refused request must not add a hold: want the 2 earlier holds, found %d", count)
	}
}

// Edge case E10: when a hold's time is up, its seats read as available at
// once. No job runs to make that so: the stored rows still name the hold, and
// the seat map reads them through the expiry time.
func TestHoldSeats_ExpiredHold_SeatsReadAsAvailableWithoutCleanup(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 3)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := seatIDs(t, theatreID, "A1", "A2")
	hold := mustHoldSeats(t, service, showID, seats)

	expireHold(t, hold.ID)

	statuses := seatStatusesOnMap(t, service, showID)
	for _, seat := range seats {
		if statuses[seat] != SeatAvailable {
			t.Errorf("seat %d of an expired hold must read as %q, got %q", seat, SeatAvailable, statuses[seat])
		}
	}
	if held := countSeatsHeldBy(t, showID, seats, hold.ID); held != 2 {
		t.Errorf("expiry needs no cleanup: the stored rows may still name the expired hold, but %d of 2 do", held)
	}
}

// Edge case E10: once a hold's time is up, anyone can take its seats.
func TestHoldSeats_ExpiredHold_SeatsCanBeHeldByAnotherUser(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 3)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := seatIDs(t, theatreID, "A1", "A2")
	first := mustHoldSeats(t, service, showID, seats)
	expireHold(t, first.ID)

	second, err := service.HoldSeats(t.Context(), showID, seats)
	if err != nil {
		t.Fatalf("the seats of an expired hold must be free for the next user: %v", err)
	}
	if held := countSeatsHeldBy(t, showID, seats, second.ID); held != 2 {
		t.Errorf("both seats must now be stored as held by the second user's hold, %d are", held)
	}
}

// Edge cases E15, E10, E14 and E3: the checkout page loads a hold by its id and
// acts on its status, so the status must say what happened to the hold.
func TestGetHold_ReportsWhatHappenedToTheHold(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 4)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := seatIDs(t, theatreID, "A1", "A2", "A3", "A4")

	active := mustHoldSeats(t, service, showID, seats[0:1])
	expired := mustHoldSeats(t, service, showID, seats[1:2])
	expireHold(t, expired.ID)
	released := mustHoldSeats(t, service, showID, seats[2:3])
	if err := service.ReleaseHold(t.Context(), released.ID); err != nil {
		t.Fatalf("releasing an active hold must succeed: %v", err)
	}
	confirmed := mustHoldSeats(t, service, showID, seats[3:4])
	booking := mustConfirmHold(t, service, confirmed.ID)
	// A released or confirmed hold keeps its status after its five minutes are
	// over: it must not turn into "expired". Moving their expiry into the past
	// too makes the test fail if the status ignored the stored one.
	expireHold(t, released.ID)
	expireHold(t, confirmed.ID)

	tests := []struct {
		name          string
		holdID        string
		wantStatus    string
		wantReference string   // "" when the hold has no booking
		wantSeats     []string // the seats the hold still names
	}{
		{"a hold within its time is active", active.ID, HoldActive, "", []string{"A1"}},
		{"a hold past its time is expired, though no job has run", expired.ID, HoldExpired, "", []string{"A2"}},
		{"a released hold is released and names no seats", released.ID, HoldReleased, "", []string{}},
		{"a confirmed hold is confirmed and names its booking and seats", confirmed.ID, HoldConfirmed, booking.Reference, []string{"A4"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			hold, err := service.GetHold(t.Context(), test.holdID)
			if err != nil {
				t.Fatalf("reading an existing hold must succeed in any state: %v", err)
			}
			if hold.Status != test.wantStatus {
				t.Errorf("want status %q, got %q", test.wantStatus, hold.Status)
			}
			gotReference := ""
			if hold.BookingReference != nil {
				gotReference = *hold.BookingReference
			}
			if gotReference != test.wantReference {
				t.Errorf("want booking reference %q, got %q", test.wantReference, gotReference)
			}
			gotSeats := []string{}
			for _, seat := range hold.Seats {
				gotSeats = append(gotSeats, seat.Label)
			}
			if !slices.Equal(gotSeats, test.wantSeats) {
				t.Errorf("want seats %v, got %v", test.wantSeats, gotSeats)
			}
		})
	}
}

// Edge case E19: an id that is not a hold, whether or not it looks like one, is
// not found; text that is not a UUID must not reach the database as one.
func TestGetHold_UnknownOrMalformedID_IsNotFound(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()

	tests := []struct {
		name   string
		holdID string
	}{
		{"a well-formed id that no hold has", unknownHoldID(t)},
		{"text that is not an id", "not-a-hold"},
		{"a number", "12345"},
		{"nothing", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := service.GetHold(t.Context(), test.holdID)
			requireRuleError(t, err, CodeHoldNotFound, "reading a hold that does not exist")
		})
	}
}

// Edge case E14: "Change seats" releases the hold. Its seats are free at once:
// in storage, on the seat map, and for whoever asks next.
func TestReleaseHold_ActiveHold_FreesItsSeatsAtOnce(t *testing.T) {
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

	if status := storedHoldStatus(t, hold.ID); status != HoldReleased {
		t.Errorf("a released hold must be stored as %q, got %q", HoldReleased, status)
	}
	if free := countSeatsStoredAvailable(t, showID, seats); free != 2 {
		t.Errorf("both seats must be stored as available at once, %d are", free)
	}
	statuses := seatStatusesOnMap(t, service, showID)
	for _, seat := range seats {
		if statuses[seat] != SeatAvailable {
			t.Errorf("released seat %d must read as %q on the seat map, got %q", seat, SeatAvailable, statuses[seat])
		}
	}
	if _, err := service.HoldSeats(ctx, showID, seats); err != nil {
		t.Errorf("released seats must be free for the next user at once: %v", err)
	}
}

// Edge case E17: releasing a hold twice is harmless.
func TestReleaseHold_Twice_IsHarmless(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 3)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := seatIDs(t, theatreID, "A1", "A2")
	hold := mustHoldSeats(t, service, showID, seats)
	ctx := t.Context()

	if err := service.ReleaseHold(ctx, hold.ID); err != nil {
		t.Fatalf("the first release must succeed: %v", err)
	}
	if err := service.ReleaseHold(ctx, hold.ID); err != nil {
		t.Errorf("releasing a released hold again must be harmless, got %v", err)
	}
	if status := storedHoldStatus(t, hold.ID); status != HoldReleased {
		t.Errorf("the hold must stay %q, got %q", HoldReleased, status)
	}
	if free := countSeatsStoredAvailable(t, showID, seats); free != 2 {
		t.Errorf("both seats must stay available, %d are", free)
	}
}

// Edge case E17: releasing a hold whose time is already up is harmless, and
// gives its seats back in storage as well.
func TestReleaseHold_AfterExpiry_IsHarmless(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 3)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := seatIDs(t, theatreID, "A1", "A2")
	hold := mustHoldSeats(t, service, showID, seats)
	expireHold(t, hold.ID)

	if err := service.ReleaseHold(t.Context(), hold.ID); err != nil {
		t.Fatalf("releasing an expired hold must be harmless, got %v", err)
	}
	if status := storedHoldStatus(t, hold.ID); status != HoldReleased {
		t.Errorf("the hold must be stored as %q, got %q", HoldReleased, status)
	}
	if free := countSeatsStoredAvailable(t, showID, seats); free != 2 {
		t.Errorf("the seats the expired hold still had must be stored as available, %d of 2 are", free)
	}
}

// Releasing an expired hold frees only the seats it still has. A seat another
// user took after the expiry stays with that user.
func TestReleaseHold_AfterExpiry_LeavesSeatsTakenSinceAlone(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 3)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := seatIDs(t, theatreID, "A1", "A2")
	first := mustHoldSeats(t, service, showID, seats)
	expireHold(t, first.ID)
	second := mustHoldSeats(t, service, showID, seats[1:2])

	if err := service.ReleaseHold(t.Context(), first.ID); err != nil {
		t.Fatalf("releasing an expired hold must be harmless, got %v", err)
	}
	if free := countSeatsStoredAvailable(t, showID, seats[0:1]); free != 1 {
		t.Errorf("A1, which the expired hold still had, must be available after the release")
	}
	if held := countSeatsHeldBy(t, showID, seats[1:2], second.ID); held != 1 {
		t.Errorf("A2 was taken by another user after the expiry and must stay held by that user")
	}
}

// Edge case E18: a confirmed hold has become a booking. Releasing it is
// refused, and its seats stay booked.
func TestReleaseHold_ConfirmedHold_IsRefusedAndSeatsStayBooked(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 3)
	showID := newShow(t, theatreID, 2*time.Hour)
	seats := seatIDs(t, theatreID, "A1", "A2")
	hold := mustHoldSeats(t, service, showID, seats)
	booking := mustConfirmHold(t, service, hold.ID)

	err := service.ReleaseHold(t.Context(), hold.ID)
	requireRuleError(t, err, CodeHoldAlreadyConfirmed, "releasing a hold that became a booking must be refused")

	if booked := countSeatsBookedBy(t, showID, seats, booking.Reference); booked != 2 {
		t.Errorf("both seats must stay booked, %d are", booked)
	}
	if status := storedBookingStatus(t, booking.Reference); status != BookingConfirmed {
		t.Errorf("the booking must stay %q, got %q", BookingConfirmed, status)
	}
}

// Edge case E19: releasing an id that is not a hold, whether or not it looks
// like one, is not found.
func TestReleaseHold_UnknownOrMalformedID_IsNotFound(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()

	tests := []struct {
		name   string
		holdID string
	}{
		{"a well-formed id that no hold has", unknownHoldID(t)},
		{"text that is not an id", "not-a-hold"},
		{"a number", "12345"},
		{"nothing", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := service.ReleaseHold(t.Context(), test.holdID)
			requireRuleError(t, err, CodeHoldNotFound, "releasing a hold that does not exist")
		})
	}
}
