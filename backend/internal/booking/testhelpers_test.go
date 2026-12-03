package booking

import (
	"context"
	"fmt"
	"os"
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
