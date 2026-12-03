package booking

import (
	"fmt"
	"maps"
	"math"
	"strings"
	"testing"
	"time"
)

// Tests for creating shows. A theatre has one screen, so its shows may not
// overlap. Every test makes its own theatre, so the slots of one test never
// clash with another's.

// A show in a free slot is created together with its inventory: one
// show_seats row for every seat of the theatre, each one available.
func TestCreateShow_FreeSlot_CreatesTheShowWithOneRowPerSeat(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 3, 4)
	startsAt := futureSlot(t)

	show, err := service.CreateShow(t.Context(), showInputAt(theatreID, "Paper Boats", startsAt, 150))
	if err != nil {
		t.Fatalf("creating a show in a free slot must succeed: %v", err)
	}

	if show.MovieTitle != "Paper Boats" || show.Theatre.ID != theatreID {
		t.Errorf("the show must be Paper Boats in theatre %d, got %q in theatre %d",
			theatreID, show.MovieTitle, show.Theatre.ID)
	}
	if !show.StartsAt.Equal(startsAt) || !show.EndsAt.Equal(startsAt.Add(150*time.Minute)) {
		t.Errorf("the show must run 150 minutes from %v, got %v to %v", startsAt, show.StartsAt, show.EndsAt)
	}
	if show.Started {
		t.Errorf("a show in the future has not started")
	}

	rows := queryCount(t, `SELECT count(*) FROM show_seats WHERE show_id = $1`, show.ID)
	availableSeatsOfTheatre := queryCount(t,
		`SELECT count(*) FROM show_seats ss JOIN seats s ON s.id = ss.seat_id
		 WHERE ss.show_id = $1 AND s.theatre_id = $2 AND ss.status = 'available'`,
		show.ID, theatreID)
	if rows != 12 || availableSeatsOfTheatre != 12 {
		t.Errorf("a new show must get one available row for each of the theatre's 12 seats; it has %d rows, %d of them available seats of its theatre",
			rows, availableSeatsOfTheatre)
	}
}

// Edge cases E46 and E8: a show that overlaps another show of the theatre in
// any way is refused, and the answer names the show it clashes with, so the
// admin page can say "This overlaps with Paper Boats".
func TestCreateShow_OverlappingShow_IsRefusedAndNamesTheClash(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 2)
	startsAt := futureSlot(t)
	existing, err := service.CreateShow(t.Context(), showInputAt(theatreID, "Paper Boats", startsAt, 150))
	if err != nil {
		t.Fatalf("creating the first show must succeed: %v", err)
	}

	tests := []struct {
		name            string
		startsAt        time.Time
		durationMinutes int
	}{
		{"the same start", startsAt, 60},
		{"starts while it runs", startsAt.Add(60 * time.Minute), 150},
		{"ends while it runs", startsAt.Add(-60 * time.Minute), 90},
		{"ends one minute after it starts", startsAt.Add(-59 * time.Minute), 60},
		{"lies inside it", startsAt.Add(30 * time.Minute), 60},
		{"covers it", startsAt.Add(-30 * time.Minute), 240},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := showInputAt(theatreID, "Signal Lost", test.startsAt, test.durationMinutes)
			_, err := service.CreateShow(t.Context(), input)
			bookingError := requireRuleError(t, err, CodeShowOverlap,
				"a show that overlaps another show of the theatre must be refused")
			clash := bookingError.Overlaps
			if clash == nil {
				t.Fatalf("%s must name the show it clashes with, got none", CodeShowOverlap)
			}
			if clash.MovieTitle != existing.MovieTitle || !clash.StartsAt.Equal(existing.StartsAt) || !clash.EndsAt.Equal(existing.EndsAt) {
				t.Errorf("%s must name %q (%v to %v), got %q (%v to %v)", CodeShowOverlap,
					existing.MovieTitle, existing.StartsAt, existing.EndsAt, clash.MovieTitle, clash.StartsAt, clash.EndsAt)
			}
		})
	}

	if count := queryCount(t, `SELECT count(*) FROM shows WHERE theatre_id = $1`, theatreID); count != 1 {
		t.Errorf("refused shows must not be stored: want 1 show in the theatre, found %d", count)
	}
}

// Edge case E47: a show may start exactly when the previous one ends, and end
// exactly when the next one starts. A show occupies [start, end).
func TestCreateShow_BackToBackShows_AreAllowed(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 2)
	startsAt := futureSlot(t)
	ctx := t.Context()

	if _, err := service.CreateShow(ctx, showInputAt(theatreID, "Paper Boats", startsAt, 120)); err != nil {
		t.Fatalf("creating the first show must succeed: %v", err)
	}
	if _, err := service.CreateShow(ctx, showInputAt(theatreID, "Signal Lost", startsAt.Add(120*time.Minute), 60)); err != nil {
		t.Errorf("a show that starts exactly when the previous one ends must be allowed: %v", err)
	}
	if _, err := service.CreateShow(ctx, showInputAt(theatreID, "Second Innings", startsAt.Add(-60*time.Minute), 60)); err != nil {
		t.Errorf("a show that ends exactly when the next one starts must be allowed: %v", err)
	}
	if count := queryCount(t, `SELECT count(*) FROM shows WHERE theatre_id = $1`, theatreID); count != 3 {
		t.Errorf("all three back-to-back shows must be stored, found %d", count)
	}
}

// Edge case E45: a show must start in the future, by the database clock. A
// start in the past is a problem with the starts_at field.
func TestCreateShow_StartInThePast_IsRefusedOnStartsAt(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 2)
	startsAt := databaseNow(t).Add(-time.Hour).Truncate(time.Minute)

	_, err := service.CreateShow(t.Context(), showInputAt(theatreID, "Paper Boats", startsAt, 150))
	bookingError := requireRuleError(t, err, CodeValidationFailed, "a show that starts in the past must be refused")

	want := map[string]string{"starts_at": fieldStartsAtPast}
	if !maps.Equal(bookingError.Fields, want) {
		t.Errorf("the error must be about starts_at only, want %v, got %v", want, bookingError.Fields)
	}
	if count := queryCount(t, `SELECT count(*) FROM shows WHERE theatre_id = $1`, theatreID); count != 0 {
		t.Errorf("a refused show must not be stored, found %d", count)
	}
}

// Edge case E50: a show for a theatre that does not exist.
func TestCreateShow_UnknownTheatre_IsNotFound(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()

	_, err := service.CreateShow(t.Context(), showInputAt(math.MaxInt64, "Paper Boats", futureSlot(t), 150))
	requireRuleError(t, err, CodeTheatreNotFound, "creating a show in a theatre that does not exist must be refused")
}

// Edge case E48: every theatre has its own screen, so the same time in another
// theatre is allowed.
func TestCreateShow_SameTimeInAnotherTheatre_IsAllowed(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	firstTheatreID := newTheatre(t, 1, 2)
	secondTheatreID := newTheatre(t, 1, 2)
	startsAt := futureSlot(t)
	ctx := t.Context()

	if _, err := service.CreateShow(ctx, showInputAt(firstTheatreID, "Paper Boats", startsAt, 150)); err != nil {
		t.Fatalf("creating the first show must succeed: %v", err)
	}
	if _, err := service.CreateShow(ctx, showInputAt(secondTheatreID, "Paper Boats", startsAt, 150)); err != nil {
		t.Errorf("the same time in another theatre must be allowed: %v", err)
	}
}

// Edge case E49: an empty title, a title over 120 characters, a duration
// outside 30 to 300 minutes, or a start that is not a date is refused field
// by field, each with the text the admin page shows under that field, and
// nothing is stored.
func TestCreateShow_InvalidInput_IsRefusedFieldByField(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 2)
	valid := showInputAt(theatreID, "Paper Boats", futureSlot(t), 150)

	tests := []struct {
		name       string
		change     func(input *ShowInput)
		wantFields map[string]string
	}{
		{"an empty title",
			func(input *ShowInput) { input.MovieTitle = "" },
			map[string]string{"movie_title": fieldMovieTitle}},
		{"a title of only spaces",
			func(input *ShowInput) { input.MovieTitle = "    " },
			map[string]string{"movie_title": fieldMovieTitle}},
		{"a title of 121 characters",
			func(input *ShowInput) { input.MovieTitle = strings.Repeat("x", 121) },
			map[string]string{"movie_title": fieldMovieTitle}},
		{"a duration of 29 minutes",
			func(input *ShowInput) { input.DurationMinutes = 29 },
			map[string]string{"duration_minutes": fieldDuration}},
		{"a duration of 301 minutes",
			func(input *ShowInput) { input.DurationMinutes = 301 },
			map[string]string{"duration_minutes": fieldDuration}},
		{"a start that is not a date",
			func(input *ShowInput) { input.StartsAt = "tomorrow evening" },
			map[string]string{"starts_at": fieldStartsAtInvalid}},
		{"no start at all",
			func(input *ShowInput) { input.StartsAt = "" },
			map[string]string{"starts_at": fieldStartsAtInvalid}},
		{"an empty title and a duration of 10 minutes, both reported",
			func(input *ShowInput) { input.MovieTitle = ""; input.DurationMinutes = 10 },
			map[string]string{"movie_title": fieldMovieTitle, "duration_minutes": fieldDuration}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := valid
			test.change(&input)
			_, err := service.CreateShow(t.Context(), input)
			bookingError := requireRuleError(t, err, CodeValidationFailed, "an invalid show must be refused")
			if !maps.Equal(bookingError.Fields, test.wantFields) {
				t.Errorf("the error must name exactly the wrong fields, each with its text, want %v, got %v",
					test.wantFields, bookingError.Fields)
			}
		})
	}

	if count := queryCount(t, `SELECT count(*) FROM shows WHERE theatre_id = $1`, theatreID); count != 0 {
		t.Errorf("refused shows must not be stored, found %d", count)
	}
}

// Edge case E49, the limits themselves: a title of 1 or 120 characters and a
// duration of 30 or 300 minutes are allowed.
func TestCreateShow_LimitsOfTitleAndDuration_AreAllowed(t *testing.T) {
	service := newService(t, testHoldSeconds)
	t.Parallel()
	theatreID := newTheatre(t, 1, 2)
	slot := futureSlot(t)

	tests := []struct {
		name  string
		input ShowInput
	}{
		{"a title of 120 characters, 30 minutes long", showInputAt(theatreID, strings.Repeat("x", 120), slot, 30)},
		{"a title of one character, 300 minutes long", showInputAt(theatreID, "X", slot.Add(6*time.Hour), 300)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := service.CreateShow(t.Context(), test.input); err != nil {
				t.Errorf("a show at the limits must be allowed: %v", err)
			}
		})
	}
}

// Edge case E8: sixteen admins create a show in the same slot of one theatre
// at the same moment, for twenty rounds. The theatre row is locked first, so
// they go one after the other: exactly one show is created, and every other
// admin is told which show was created in its place. Never another error:
// without that lock PostgreSQL can answer some of them with "deadlock
// detected" instead.
func TestCreateShow_SixteenAdminsOneSlot_ExactlyOneShow_Concurrent(t *testing.T) {
	service := newService(t, testHoldSeconds)
	theatreID := newTheatre(t, 2, 5)
	firstSlot := futureSlot(t)
	ctx := testContext(t, 2*time.Minute)

	const rounds = 20
	const admins = 16
	const seatsPerShow = 10
	for round := range rounds {
		// Slots four hours apart, so the two-hour shows of different rounds
		// never overlap.
		startsAt := firstSlot.Add(time.Duration(round) * 4 * time.Hour)
		shows := make([]Show, admins)
		results := runTogether(admins, func(admin int) error {
			input := showInputAt(theatreID, fmt.Sprintf("Round %d, admin %d", round, admin), startsAt, 120)
			show, err := service.CreateShow(ctx, input)
			shows[admin] = show
			return err
		})

		winner := -1
		winners := 0
		for admin, err := range results {
			if err == nil {
				winner = admin
				winners++
			}
		}
		if winners != 1 {
			t.Errorf("round %d: exactly one of %d admins must create the show, %d did", round, admins, winners)
			continue
		}
		winningTitle := shows[winner].MovieTitle

		for admin, err := range results {
			if admin == winner {
				continue
			}
			bookingError, ok := AsError(err)
			if !ok || bookingError.Code != CodeShowOverlap {
				t.Errorf("round %d, admin %d: a losing admin must get %s and nothing else (a deadlock would show up here), got %v",
					round, admin, CodeShowOverlap, err)
				continue
			}
			if bookingError.Overlaps == nil || bookingError.Overlaps.MovieTitle != winningTitle {
				t.Errorf("round %d, admin %d: %s must name the show that was created, %q, got %+v",
					round, admin, CodeShowOverlap, winningTitle, bookingError.Overlaps)
			}
		}

		// In storage: one show in the slot, with its full inventory.
		inSlot := queryCount(t, `SELECT count(*) FROM shows WHERE theatre_id = $1 AND starts_at = $2`, theatreID, startsAt)
		if inSlot != 1 {
			t.Errorf("round %d: exactly one show may be stored in the slot, found %d", round, inSlot)
		}
		if rows := queryCount(t, `SELECT count(*) FROM show_seats WHERE show_id = $1`, shows[winner].ID); rows != seatsPerShow {
			t.Errorf("round %d: the show must have one row per seat (%d), found %d", round, seatsPerShow, rows)
		}
	}

	// The losing admins left nothing behind: no extra show, no stray seat row.
	if count := queryCount(t, `SELECT count(*) FROM shows WHERE theatre_id = $1`, theatreID); count != rounds {
		t.Errorf("want exactly %d shows in the theatre, one per round, found %d", rounds, count)
	}
	seatRows := queryCount(t,
		`SELECT count(*) FROM show_seats ss JOIN shows s ON s.id = ss.show_id WHERE s.theatre_id = $1`, theatreID)
	if seatRows != rounds*seatsPerShow {
		t.Errorf("want %d show_seats rows in the theatre, found %d", rounds*seatsPerShow, seatRows)
	}
}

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

// showInputAt is what the admin page sends for a new show: the start as RFC
// 3339 text with the +05:30 offset of India. A fixed zone, so that the tests
// need no time zone database.
func showInputAt(theatreID int64, movieTitle string, startsAt time.Time, durationMinutes int) ShowInput {
	india := time.FixedZone("IST", 5*60*60+30*60)
	return ShowInput{
		TheatreID:       theatreID,
		MovieTitle:      movieTitle,
		StartsAt:        startsAt.In(india).Format(time.RFC3339),
		DurationMinutes: durationMinutes,
	}
}
