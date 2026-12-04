package booking

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"matinee/internal/database"
)

// The tests of this package run against a real PostgreSQL, because the row
// locks, the constraints and now() are exactly what they test. The
// environment variable TEST_DATABASE_URL points at a throwaway database;
// docker-compose.test.yml starts one. Without it, the database tests are
// skipped and only the tests that need no database run.

// testPool is set once by TestMain, before any test runs. A package-level
// variable is the usual way for TestMain to hand something to the tests.
var testPool *pgxpool.Pool

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

// runTests is separate from TestMain so that its deferred pool.Close runs
// before os.Exit, which would skip it.
func runTests(m *testing.M) int {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		fmt.Println("TEST_DATABASE_URL is not set: the database tests are skipped")
		return m.Run()
	}

	ctx := context.Background()
	pool, err := database.Connect(ctx, databaseURL)
	if err != nil {
		fmt.Println("connect to the test database:", err)
		return 1
	}
	defer pool.Close()

	err = database.Migrate(ctx, pool)
	if err != nil {
		fmt.Println("migrate the test database:", err)
		return 1
	}

	testPool = pool
	return m.Run()
}

// testHoldSeconds is the hold length in the tests: five minutes, longer than
// any test runs, so no hold ends by itself during a test. A test that needs an
// expired hold moves its expiry into the past with expireHold; no test waits
// for the clock.
const testHoldSeconds = 300

// databaseNow reads the database clock, which decides whether a start is in
// the future.
func databaseNow(t *testing.T) time.Time {
	t.Helper()
	var now time.Time
	err := requireDatabase(t).QueryRow(t.Context(), `SELECT now()`).Scan(&now)
	if err != nil {
		t.Fatalf("read the database clock: %v", err)
	}
	return now
}

// futureSlot returns a start two days from now by the database clock, on a
// whole hour.
func futureSlot(t *testing.T) time.Time {
	t.Helper()
	return databaseNow(t).Add(48 * time.Hour).Truncate(time.Hour)
}

// requireDatabase skips the calling test when there is no test database.
func requireDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()
	if testPool == nil {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	return testPool
}

// newService returns a Service on the test database. holdSeconds is the hold
// length; at most 10 seats per booking; the app time zone is Asia/Kolkata.
func newService(t *testing.T, holdSeconds int) *Service {
	t.Helper()
	pool := requireDatabase(t)
	return NewService(pool, Settings{
		HoldSeconds:        holdSeconds,
		MaxSeatsPerBooking: 10,
		Timezone:           "Asia/Kolkata",
	})
}

// newTheatre creates a theatre with `rows` rows (A, B, C, …) of seatsPerRow
// seats each, drawn without aisles, and returns its id. Every test gets its
// own theatre, with a name made unique by a random UUID, so tests never share
// seats, not even when the suite runs again on the same database.
func newTheatre(t *testing.T, rows, seatsPerRow int) int64 {
	t.Helper()
	pool := requireDatabase(t)
	ctx := context.Background()

	var theatreID int64
	err := pool.QueryRow(ctx,
		`INSERT INTO theatres (name, location)
		 VALUES ($1 || ' ' || gen_random_uuid(), 'Test location')
		 RETURNING id`,
		t.Name(),
	).Scan(&theatreID)
	if err != nil {
		t.Fatalf("insert theatre: %v", err)
	}

	// chr(64 + 1) is "A": row 1 is A, row 2 is B, and so on.
	_, err = pool.Exec(ctx,
		`INSERT INTO seats (theatre_id, row_label, seat_number, grid_row, grid_col)
		 SELECT $1, chr(64 + r), n, r, n
		 FROM generate_series(1, $2::int) AS r, generate_series(1, $3::int) AS n`,
		theatreID, rows, seatsPerRow,
	)
	if err != nil {
		t.Fatalf("insert seats: %v", err)
	}
	return theatreID
}

// newShow creates a 60-minute show in the theatre that starts startsIn from
// now on the database clock, with its show_seats rows, and returns its id. A
// negative startsIn gives a show that has already started. Shows of one
// theatre must not overlap, so a test that needs several shows in one
// theatre spaces them at least an hour apart.
func newShow(t *testing.T, theatreID int64, startsIn time.Duration) int64 {
	t.Helper()
	pool := requireDatabase(t)
	ctx := context.Background()

	var showID int64
	err := pool.QueryRow(ctx,
		`INSERT INTO shows (theatre_id, movie_title, starts_at, ends_at)
		 VALUES ($1, 'Test show', now() + make_interval(secs => $2),
		         now() + make_interval(secs => $2) + interval '60 minutes')
		 RETURNING id`,
		theatreID, startsIn.Seconds(),
	).Scan(&showID)
	if err != nil {
		t.Fatalf("insert show: %v", err)
	}

	_, err = pool.Exec(ctx,
		`INSERT INTO show_seats (show_id, seat_id) SELECT $1::bigint, id FROM seats WHERE theatre_id = $2`,
		showID, theatreID,
	)
	if err != nil {
		t.Fatalf("insert show seats: %v", err)
	}
	return showID
}

// seatIDs returns the ids of the named seats ("A1", "B3") of a theatre, in the
// order they are named.
func seatIDs(t *testing.T, theatreID int64, labels ...string) []int64 {
	t.Helper()
	pool := requireDatabase(t)
	ids := make([]int64, 0, len(labels))
	for _, label := range labels {
		var seatID int64
		err := pool.QueryRow(context.Background(),
			`SELECT id FROM seats WHERE theatre_id = $1 AND row_label || seat_number = $2`,
			theatreID, label,
		).Scan(&seatID)
		if err != nil {
			t.Fatalf("seat %s: %v", label, err)
		}
		ids = append(ids, seatID)
	}
	return ids
}

// runTogether starts n goroutines that all wait for one signal and then call
// fn(i) at the same moment, so their requests really meet in the database.
// It returns the n results, result i from fn(i).
func runTogether(n int, fn func(i int) error) []error {
	start := make(chan struct{})
	results := make([]error, n)
	var waitGroup sync.WaitGroup
	for i := range n {
		waitGroup.Go(func() {
			<-start // every goroutine blocks here until start is closed
			results[i] = fn(i)
		})
	}
	close(start) // releases all of them at once
	waitGroup.Wait()
	return results
}

// expireHold moves a hold's expiry, and the copy of it on its seats, one
// second into the past: the same state as when HOLD_SECONDS have passed.
func expireHold(t *testing.T, holdID string) {
	t.Helper()
	pool := requireDatabase(t)
	ctx := context.Background()
	_, err := pool.Exec(ctx, `UPDATE holds SET expires_at = now() - interval '1 second' WHERE id = $1`, holdID)
	if err != nil {
		t.Fatalf("expire hold: %v", err)
	}
	_, err = pool.Exec(ctx, `UPDATE show_seats SET held_until = now() - interval '1 second' WHERE hold_id = $1`, holdID)
	if err != nil {
		t.Fatalf("expire held seats: %v", err)
	}
}

// startShow moves a show's start one minute into the past, so that it has
// started. The show keeps its length.
func startShow(t *testing.T, showID int64) {
	t.Helper()
	pool := requireDatabase(t)
	_, err := pool.Exec(context.Background(),
		`UPDATE shows
		 SET starts_at = now() - interval '1 minute',
		     ends_at   = now() - interval '1 minute' + (ends_at - starts_at)
		 WHERE id = $1`,
		showID,
	)
	if err != nil {
		t.Fatalf("start show: %v", err)
	}
}

// codeOf returns the booking error code of err, or "" when err is nil or is
// not a booking rule error.
func codeOf(err error) string {
	bookingError, ok := AsError(err)
	if !ok {
		return ""
	}
	return bookingError.Code
}

// Helpers shared by the booking tests of this package. They stop the test at
// once when something fails (t.Fatalf), so they may only be called from the
// test's own goroutine, never from inside runTogether.

// The customer details used to confirm a hold when a test does not care about them.
const (
	testCustomerName = "Asha Nair"
	testPhone        = "9876543210"
)

// testContext is t.Context() with a time limit. A concurrency test uses it,
// so that a request stuck behind a lock that is never released (or waiting
// for a connection the pool never gets back) fails the test with an error,
// instead of hanging the whole run.
func testContext(t *testing.T, limit time.Duration) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), limit)
	t.Cleanup(cancel)
	return ctx
}

// mustHoldSeats holds free seats and stops the test if that fails.
func mustHoldSeats(t *testing.T, service *Service, showID int64, seats []int64) Hold {
	t.Helper()
	hold, err := service.HoldSeats(t.Context(), showID, seats)
	if err != nil {
		t.Fatalf("holding free seats must succeed: %v", err)
	}
	return hold
}

// mustConfirmHold confirms an active hold and stops the test if that fails.
func mustConfirmHold(t *testing.T, service *Service, holdID string) Booking {
	t.Helper()
	booking, _, err := service.ConfirmHold(t.Context(), holdID, testCustomerName, testPhone)
	if err != nil {
		t.Fatalf("confirming an active hold must succeed: %v", err)
	}
	return booking
}

// mustBookSeats books free seats the only way there is: hold them, then
// confirm the hold.
func mustBookSeats(t *testing.T, service *Service, showID int64, seats []int64) Booking {
	t.Helper()
	hold := mustHoldSeats(t, service, showID, seats)
	return mustConfirmHold(t, service, hold.ID)
}

// requireRuleError stops the test unless err is a booking rule error with the
// wanted code, and returns that error for further checks. rule says what is
// being checked, so that a failure reads as a sentence.
func requireRuleError(t *testing.T, err error, wantCode, rule string) *Error {
	t.Helper()
	bookingError, ok := AsError(err)
	if !ok || bookingError.Code != wantCode {
		t.Fatalf("%s: want %s, got %s", rule, wantCode, describeError(err))
	}
	return bookingError
}

// describeError writes a nil error as "no error" in failure messages.
func describeError(err error) string {
	if err == nil {
		return "no error"
	}
	return err.Error()
}

// validationFields returns, sorted, the fields a VALIDATION_FAILED error
// complains about.
func validationFields(bookingError *Error) []string {
	return slices.Sorted(maps.Keys(bookingError.Fields))
}

// sortConflicts returns the seats of a SEATS_UNAVAILABLE error in seat id
// order, so that two lists compare equal whatever order they came in.
func sortConflicts(conflicts []SeatConflict) []SeatConflict {
	sorted := slices.Clone(conflicts)
	slices.SortFunc(sorted, func(a, b SeatConflict) int { return cmp.Compare(a.ID, b.ID) })
	return sorted
}

// sortHeldSeats does the same for the seats of a hold.
func sortHeldSeats(seats []HeldSeat) []HeldSeat {
	sorted := slices.Clone(seats)
	slices.SortFunc(sorted, func(a, b HeldSeat) int { return cmp.Compare(a.ID, b.ID) })
	return sorted
}

// queryCount runs a SELECT count(*) query on the test database.
func queryCount(t *testing.T, query string, arguments ...any) int {
	t.Helper()
	var count int
	err := requireDatabase(t).QueryRow(t.Context(), query, arguments...).Scan(&count)
	if err != nil {
		t.Fatalf("count rows: %v\nquery: %s", err, query)
	}
	return count
}

// countSeatsHeldBy counts how many of the seats are stored as held by the hold.
func countSeatsHeldBy(t *testing.T, showID int64, seats []int64, holdID string) int {
	t.Helper()
	return queryCount(t,
		`SELECT count(*) FROM show_seats
		 WHERE show_id = $1 AND seat_id = ANY($2) AND status = 'held' AND hold_id = $3::uuid`,
		showID, seats, holdID)
}

// countSeatsBookedBy counts how many of the seats are stored as booked by the
// booking with this reference.
func countSeatsBookedBy(t *testing.T, showID int64, seats []int64, reference string) int {
	t.Helper()
	return queryCount(t,
		`SELECT count(*) FROM show_seats ss JOIN bookings b ON b.id = ss.booking_id
		 WHERE ss.show_id = $1 AND ss.seat_id = ANY($2) AND ss.status = 'booked' AND b.reference = $3`,
		showID, seats, reference)
}

// countSeatsStoredAvailable counts how many of the seats are stored as
// available. The table's CHECK makes sure such a seat has no hold and no
// booking.
func countSeatsStoredAvailable(t *testing.T, showID int64, seats []int64) int {
	t.Helper()
	return queryCount(t,
		`SELECT count(*) FROM show_seats WHERE show_id = $1 AND seat_id = ANY($2) AND status = 'available'`,
		showID, seats)
}

// storedHoldStatus reads a hold's stored status: active, confirmed or released.
func storedHoldStatus(t *testing.T, holdID string) string {
	t.Helper()
	var status string
	err := requireDatabase(t).QueryRow(t.Context(), `SELECT status FROM holds WHERE id = $1::uuid`, holdID).Scan(&status)
	if err != nil {
		t.Fatalf("read the status of hold %s: %v", holdID, err)
	}
	return status
}

// storedBookingStatus reads a booking's stored status: confirmed or cancelled.
func storedBookingStatus(t *testing.T, reference string) string {
	t.Helper()
	var status string
	err := requireDatabase(t).QueryRow(t.Context(), `SELECT status FROM bookings WHERE reference = $1`, reference).Scan(&status)
	if err != nil {
		t.Fatalf("read the status of booking %s: %v", reference, err)
	}
	return status
}

// countBookingsOfHold counts the bookings made from a hold.
func countBookingsOfHold(t *testing.T, holdID string) int {
	t.Helper()
	return queryCount(t, `SELECT count(*) FROM bookings WHERE hold_id = $1::uuid`, holdID)
}

// countBookingSeats counts the booking_seats rows of a booking that are
// active (active = true) or kept only as history (active = false).
func countBookingSeats(t *testing.T, reference string, active bool) int {
	t.Helper()
	return queryCount(t,
		`SELECT count(*) FROM booking_seats bs JOIN bookings b ON b.id = bs.booking_id
		 WHERE b.reference = $1 AND bs.active = $2`,
		reference, active)
}

// seatStatusesOnMap returns the status of every seat of a show as the seat map
// shows it, by seat id.
func seatStatusesOnMap(t *testing.T, service *Service, showID int64) map[int64]string {
	t.Helper()
	seatMap, err := service.GetSeatMap(t.Context(), showID)
	if err != nil {
		t.Fatalf("read the seat map of show %d: %v", showID, err)
	}
	statuses := make(map[int64]string, len(seatMap.Seats))
	for _, seat := range seatMap.Seats {
		statuses[seat.ID] = seat.Status
	}
	return statuses
}

// allSeatsOfTheatre returns the ids of all seats of a theatre, row by row.
func allSeatsOfTheatre(t *testing.T, theatreID int64) []int64 {
	t.Helper()
	rows, err := requireDatabase(t).Query(t.Context(),
		`SELECT id FROM seats WHERE theatre_id = $1 ORDER BY grid_row, grid_col`, theatreID)
	if err != nil {
		t.Fatalf("read the seats of theatre %d: %v", theatreID, err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("read a seat id: %v", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read the seats of theatre %d: %v", theatreID, err)
	}
	return ids
}

// unknownHoldID returns a well-formed hold id that no hold has: a fresh random
// UUID.
func unknownHoldID(t *testing.T) string {
	t.Helper()
	var holdID string
	err := requireDatabase(t).QueryRow(t.Context(), `SELECT gen_random_uuid()::text`).Scan(&holdID)
	if err != nil {
		t.Fatalf("make a random hold id: %v", err)
	}
	return holdID
}
