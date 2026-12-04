// Package seed fills an empty database with demo data, so the app has
// theatres and shows to work with right after the first start.
package seed

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"matinee/internal/booking"
)

const (
	// Shows are created for today and the six days after it.
	daysToSeed = 7
	// How long every demo show lasts.
	showDurationMinutes = 150
)

// insertShowSQL creates one show. PostgreSQL works out the start time, in the
// app time zone ($1), in four steps:
//
//	now() AT TIME ZONE $1      what the clocks in the app time zone show now
//	date_trunc('day', ...)     the same day at 00:00, the start of today there
//	+ make_interval(...)       plus $2 days, plus the time of day ($3 hours, $4 minutes)
//	(...) AT TIME ZONE $1      that clock time in the app time zone, as a moment in time
//
// The days and the time of day are added while the value is still a clock
// time in the app time zone. Only the last step turns it into a moment in
// time, which is what a timestamptz column stores. That is why 10:00 means
// 10:00 on the clocks of that zone on every one of the seven days.
//
// "Today" comes from now(), the clock of the database, never from the clock
// of the Go process: the database clock is the only one this app trusts.
// now() is the time at which the transaction started, and every show is
// inserted in that one transaction, so every show is counted from the same
// "today" even when the seed runs across midnight.
//
// The start time is given the name "slot" because it is needed twice: once
// as starts_at, and once to work out ends_at.
//
// The casts (::int, ::bigint, ::text) tell PostgreSQL the type of each
// parameter, so it does not have to work the types out by itself.
const insertShowSQL = `
WITH slot AS (
    SELECT (date_trunc('day', now() AT TIME ZONE $1)
            + make_interval(days => $2::int, hours => $3::int, mins => $4::int)
           ) AT TIME ZONE $1 AS starts_at
)
INSERT INTO shows (theatre_id, movie_title, starts_at, ends_at)
SELECT $5::bigint, $6::text, slot.starts_at, slot.starts_at + make_interval(mins => $7::int)
FROM slot
RETURNING id`

// insertShowSeatsSQL creates the seats of one show: one show_seats row for
// every seat of the show's theatre. A new row is 'available', the default of
// its status column.
const insertShowSeatsSQL = `
INSERT INTO show_seats (show_id, seat_id)
SELECT $1::bigint, id FROM seats WHERE theatre_id = $2`

// insertedRows counts the rows the seed has written, for its log line.
type insertedRows struct {
	theatres  int64
	seats     int64
	shows     int64
	showSeats int64
}

// Seed writes the demo theatres, their seats and a week of shows into an
// empty database, then makes demo bookings through the booking service. A
// database that already has theatres is left as it is.
//
// timezone is the app time zone. It decides what "today" and "10:00" mean
// for the show times. PostgreSQL does that work; Go only passes the name on.
// maxSeatsPerBooking is the API's limit, which the demo bookings respect.
func Seed(ctx context.Context, pool *pgxpool.Pool, service *booking.Service, timezone string, maxSeatsPerBooking int) error {
	// One transaction for theatres, seats and shows: either all of them are
	// stored or none. The check below only looks at theatres, so a seed that
	// stopped half-way and kept its theatres would never be finished by a
	// later start. The demo bookings come after the Commit, each in its own
	// transaction; if the first start stops while they are made, the ones
	// still missing are not made by a later start either.
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}
	// Rollback undoes everything when Seed returns before the Commit at the
	// end, on an error or on the early return below. After a successful
	// Commit there is nothing left to undo and the call changes nothing.
	defer tx.Rollback(ctx)

	// The demo data is only for a database that is still empty. On every later
	// start the theatres are already there: inserting them again would break
	// the unique theatre name and stop the server.
	var alreadySeeded bool
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM theatres)`).Scan(&alreadySeeded)
	if err != nil {
		return fmt.Errorf("look for existing theatres: %w", err)
	}
	if alreadySeeded {
		slog.Info("seed skipped: the database already has theatres")
		return nil
	}

	// The helpers add to these counts after each INSERT that worked, so the
	// log line reports what was really written and not what was planned.
	var inserted insertedRows
	for _, demoTheatre := range demoTheatres() {
		err = seedTheatre(ctx, tx, timezone, demoTheatre, &inserted)
		if err != nil {
			return fmt.Errorf("seed theatre %q: %w", demoTheatre.name, err)
		}
	}

	err = tx.Commit(ctx)
	if err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	// Logged after the Commit, because nothing is stored for good before it.
	slog.Info("demo data seeded",
		"theatres", inserted.theatres,
		"seats", inserted.seats,
		"shows", inserted.shows,
		"show_seats", inserted.showSeats,
	)

	// The bookings come after the Commit: they go through the booking
	// service, which opens transactions of its own and must see the shows.
	return seedBookings(ctx, pool, service, timezone, maxSeatsPerBooking)
}

// seedTheatre inserts one theatre, then its seats, then its shows. The order
// matters: seats and shows point at the theatre, and the seats of a show are
// copied from the seats of its theatre.
func seedTheatre(ctx context.Context, tx pgx.Tx, timezone string, demoTheatre theatre, inserted *insertedRows) error {
	// RETURNING id hands back the id PostgreSQL gave the new row. The seats and
	// the shows need it to point at this theatre.
	var theatreID int64
	err := tx.QueryRow(ctx,
		`INSERT INTO theatres (name, location) VALUES ($1, $2) RETURNING id`,
		demoTheatre.name, demoTheatre.location,
	).Scan(&theatreID)
	if err != nil {
		return fmt.Errorf("insert theatre: %w", err)
	}
	inserted.theatres++

	err = insertSeats(ctx, tx, theatreID, demoTheatre.rowBlocks, inserted)
	if err != nil {
		return err
	}
	return insertShows(ctx, tx, timezone, theatreID, demoTheatre, inserted)
}

// insertSeats inserts every seat of one theatre, row by row from the screen
// to the back.
func insertSeats(ctx context.Context, tx pgx.Tx, theatreID int64, rowBlocks []rowBlock, inserted *insertedRows) error {
	for _, block := range rowBlocks {
		for rowIndex, rowLabel := range block.rowLabels {
			gridRow := block.firstGridRow + rowIndex
			for seatIndex, gridColumn := range block.gridColumns {
				// People count seats from 1. A Go slice counts from 0.
				seatNumber := seatIndex + 1
				_, err := tx.Exec(ctx,
					`INSERT INTO seats (theatre_id, row_label, seat_number, grid_row, grid_col)
					 VALUES ($1, $2, $3, $4, $5)`,
					theatreID, rowLabel, seatNumber, gridRow, gridColumn,
				)
				if err != nil {
					return fmt.Errorf("insert seat %s%d: %w", rowLabel, seatNumber, err)
				}
				inserted.seats++
			}
		}
	}
	return nil
}

// insertShows inserts the shows of one theatre for the coming week, each one
// together with its show seats.
func insertShows(ctx context.Context, tx pgx.Tx, timezone string, theatreID int64, demoTheatre theatre, inserted *insertedRows) error {
	titles := movieTitles()
	// dayOffset 0 is today. Its shows are inserted even when their start time
	// has already passed, on purpose: the app then also has shows that have
	// started. Nothing here keeps a show out of the past, because that rule is
	// for shows that people create, not for demo data.
	for dayOffset := 0; dayOffset < daysToSeed; dayOffset++ {
		for showIndex, startTime := range demoTheatre.showTimes {
			// The film is picked by a fixed rule, with nothing random, so every
			// new database gets the same programme.
			//
			// Each day the theatre begins one title further down the list.
			// showIndex%2 is 0 for the first and third show of a day and 1 for
			// the second and fourth, so the 10:00 and 16:30 shows share one
			// title and the 13:15 and 19:45 shows share the next one. The last
			// "% len(titles)" starts again at the top when the end of the list
			// is passed. Over the seven days every theatre shows all six films.
			titleIndex := (demoTheatre.firstTitleIndex + dayOffset + showIndex%2) % len(titles)

			var showID int64
			err := tx.QueryRow(ctx, insertShowSQL,
				timezone, dayOffset, startTime.hour, startTime.minute,
				theatreID, titles[titleIndex], showDurationMinutes,
			).Scan(&showID)
			if err != nil {
				return fmt.Errorf("insert show on day %d at %02d:%02d: %w", dayOffset, startTime.hour, startTime.minute, err)
			}
			inserted.shows++

			// The command tag is PostgreSQL's answer to a statement. It says
			// how many rows this INSERT wrote: one for each seat of the theatre.
			commandTag, err := tx.Exec(ctx, insertShowSeatsSQL, showID, theatreID)
			if err != nil {
				return fmt.Errorf("insert show seats of show %d: %w", showID, err)
			}
			inserted.showSeats += commandTag.RowsAffected()
		}
	}
	return nil
}
