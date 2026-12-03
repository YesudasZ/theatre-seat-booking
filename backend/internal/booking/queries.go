package booking

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// The functions in this file only read, so none of them opens a transaction.
// Each statement sees the data as it was when that statement began. A
// function that runs several statements may see a change that another request
// commits in between; that is acceptable, because a read is only a snapshot
// for the screen, and every write checks the rules again under its own locks.
//
// Two rules hold for every query here:
//   - Whether a seat is free is read through the view show_seat_status, never
//     from show_seats directly. The view reports a seat whose hold has expired
//     as available, so no clean-up job has to run before the pages are right.
//     (The seats of a hold are the one exception; seatsOfHold says why.)
//   - Every time decision uses now(), the database clock, inside the SQL. The
//     clock of the Go process is never asked, so every copy of the API agrees
//     with the database about whether a show has started or a hold has expired.
//
// These functions use the pool, so each query runs on a connection of its
// own and not inside a caller's transaction. A write that answers with one of
// them must call it after its Commit: before that, the rows it wrote are not
// visible to other connections, and the request would hold two connections.
//
// Rows are read with plain rows.Next() / rows.Scan loops rather than
// pgx.CollectRows: every column goes into a named field on a visible line,
// with no generic helper and no callback in between.

// ListTheatres returns every theatre with its seat count, its layout and its
// upcoming shows, together with the database clock.
func (s *Service) ListTheatres(ctx context.Context) (TheatreList, error) {
	// 0 asks readTheatres for every theatre.
	theatres, err := s.readTheatres(ctx, 0)
	if err != nil {
		return TheatreList{}, err
	}
	serverTime, err := s.databaseTime(ctx)
	if err != nil {
		return TheatreList{}, err
	}
	return TheatreList{Theatres: theatres, ServerTime: serverTime}, nil
}

// GetTheatre returns one theatre, or THEATRE_NOT_FOUND.
func (s *Service) GetTheatre(ctx context.Context, theatreID int64) (Theatre, error) {
	// readTheatres takes 0 to mean "every theatre". Ids start at 1, so there
	// is no theatre 0 to find.
	if theatreID == 0 {
		return Theatre{}, theatreNotFound()
	}
	theatres, err := s.readTheatres(ctx, theatreID)
	if err != nil {
		return Theatre{}, err
	}
	if len(theatres) == 0 {
		return Theatre{}, theatreNotFound()
	}
	return theatres[0], nil
}

// theatreSummarySQL reads theatres with the numbers their cards show. $1 is a
// theatre id, or 0 for every theatre; $2 is the app time zone.
//
// WITH gives a name to a query, so the main SELECT can join it like a table:
//   - seat_totals has one row per theatre: its number of seats, and its last
//     grid row and grid column, which give the size of the layout.
//   - coming_shows has one row per theatre that still has shows to come
//     (starts_at > now()): how many, how many of them start today, and when
//     the first one starts. "Today" is counted in the app time zone, from the
//     start of today (worked out as in showsOfTheatreSQL) up to one day later.
//
// A theatre with no seats has no row in seat_totals, and one with no show to
// come has no row in coming_shows. The LEFT JOIN keeps the theatre anyway and
// gives NULL for the missing numbers; coalesce turns them into 0, because a Go
// int cannot hold NULL. next_show_at stays NULL, which pgx stores as a nil
// *time.Time and JSON sends as null.
//
// With $1 = 0 the left side of the OR is true for every row, so no theatre is
// filtered out. ::bigint gives $1 the type of the id columns.
const theatreSummarySQL = `
WITH seat_totals AS (
    SELECT theatre_id,
           count(*)      AS total_seats,
           max(grid_row) AS grid_rows,
           max(grid_col) AS grid_cols
    FROM seats
    GROUP BY theatre_id
),
coming_shows AS (
    SELECT theatre_id,
           count(*) AS upcoming_shows,
           count(*) FILTER (
               WHERE starts_at < (date_trunc('day', now() AT TIME ZONE $2) AT TIME ZONE $2) + interval '1 day'
           ) AS shows_today,
           min(starts_at) AS next_show_at
    FROM shows
    WHERE starts_at > now()
    GROUP BY theatre_id
)
SELECT t.id, t.name, t.location,
       coalesce(seat_totals.total_seats, 0),
       coalesce(seat_totals.grid_rows, 0),
       coalesce(seat_totals.grid_cols, 0),
       coalesce(coming_shows.upcoming_shows, 0),
       coalesce(coming_shows.shows_today, 0),
       coming_shows.next_show_at
FROM theatres t
LEFT JOIN seat_totals ON seat_totals.theatre_id = t.id
LEFT JOIN coming_shows ON coming_shows.theatre_id = t.id
WHERE $1::bigint = 0 OR t.id = $1
ORDER BY t.id`

// readTheatres reads the theatre with the given id, or every theatre when
// theatreID is 0, in id order, each with its numbers and its layout.
func (s *Service) readTheatres(ctx context.Context, theatreID int64) ([]Theatre, error) {
	rows, err := s.pool.Query(ctx, theatreSummarySQL, theatreID, s.settings.Timezone)
	if err != nil {
		return nil, fmt.Errorf("list theatres: %w", err)
	}
	// Close gives the connection back to the pool. rows.Next closes the rows
	// by itself after the last row, but a return from inside the loop would
	// leave them open without this.
	defer rows.Close()

	// An empty slice and not nil: encoding/json sends a nil slice as null and
	// an empty one as [], and the API promises a list.
	theatres := make([]Theatre, 0)
	for rows.Next() {
		// Cells starts empty for the same reason: a theatre without seats
		// must send "cells": [].
		theatre := Theatre{Layout: Layout{Cells: make([][2]int, 0)}}
		err = rows.Scan(
			&theatre.ID, &theatre.Name, &theatre.Location, &theatre.TotalSeats,
			&theatre.Layout.Rows, &theatre.Layout.Cols,
			&theatre.UpcomingShows, &theatre.ShowsToday, &theatre.NextShowAt,
		)
		if err != nil {
			return nil, fmt.Errorf("read theatre: %w", err)
		}
		theatres = append(theatres, theatre)
	}
	// rows.Next returns false both after the last row and when something went
	// wrong half-way (a lost connection, for example). Err tells the two apart.
	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("list theatres: %w", err)
	}

	err = s.addLayoutCells(ctx, theatreID, theatres)
	if err != nil {
		return nil, err
	}
	return theatres, nil
}

// addLayoutCells fills in Layout.Cells of the given theatres: [grid_row,
// grid_col] of every seat, in drawing order. theatreID filters the seats the
// same way as in readTheatres (0 means every theatre). It changes the slice it
// is given: a slice shares its elements with the caller, so the caller sees
// the cells.
func (s *Service) addLayoutCells(ctx context.Context, theatreID int64, theatres []Theatre) error {
	// Where each theatre sits in the slice, by id, so that every cell below
	// can be added to its own theatre.
	positions := make(map[int64]int, len(theatres))
	for position, theatre := range theatres {
		positions[theatre.ID] = position
	}

	rows, err := s.pool.Query(ctx,
		`SELECT theatre_id, grid_row, grid_col
		 FROM seats
		 WHERE $1::bigint = 0 OR theatre_id = $1
		 ORDER BY theatre_id, grid_row, grid_col`,
		theatreID,
	)
	if err != nil {
		return fmt.Errorf("list layout cells: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var seatTheatreID int64
		var cell [2]int
		err = rows.Scan(&seatTheatreID, &cell[0], &cell[1])
		if err != nil {
			return fmt.Errorf("read layout cell: %w", err)
		}
		position, found := positions[seatTheatreID]
		if !found {
			// A theatre created after the first query has seats, but it is
			// not in the list. Its cells are left out.
			continue
		}
		// Written through theatres[position]: a struct in Go is a value, so a
		// copy of the theatre (such as the loop variable of a range loop)
		// would receive the cell, and the theatre in the slice would not.
		theatres[position].Layout.Cells = append(theatres[position].Layout.Cells, cell)
	}
	err = rows.Err()
	if err != nil {
		return fmt.Errorf("list layout cells: %w", err)
	}
	return nil
}

// ListShows returns a theatre's shows from the start of today (app time zone)
// for seven days, with free seats, or THEATRE_NOT_FOUND.
func (s *Service) ListShows(ctx context.Context, theatreID int64) (TheatreShows, error) {
	theatre, err := s.getTheatreRef(ctx, theatreID)
	if err != nil {
		return TheatreShows{}, err
	}

	rows, err := s.pool.Query(ctx, showsOfTheatreSQL, theatreID, s.settings.Timezone)
	if err != nil {
		return TheatreShows{}, fmt.Errorf("list shows of theatre %d: %w", theatreID, err)
	}
	defer rows.Close()

	shows := make([]ShowSummary, 0)
	for rows.Next() {
		var show ShowSummary
		err = rows.Scan(
			&show.ID, &show.MovieTitle, &show.StartsAt, &show.EndsAt, &show.Started,
			&show.TotalSeats, &show.AvailableSeats,
		)
		if err != nil {
			return TheatreShows{}, fmt.Errorf("read show of theatre %d: %w", theatreID, err)
		}
		shows = append(shows, show)
	}
	err = rows.Err()
	if err != nil {
		return TheatreShows{}, fmt.Errorf("list shows of theatre %d: %w", theatreID, err)
	}

	serverTime, err := s.databaseTime(ctx)
	if err != nil {
		return TheatreShows{}, err
	}
	return TheatreShows{
		Theatre:    theatre,
		Timezone:   s.settings.Timezone,
		ServerTime: serverTime,
		Shows:      shows,
	}, nil
}

// showsOfTheatreSQL lists the shows of theatre $1 from the start of today in
// the app time zone ($2) for seven days, in start order, each with its seats
// counted through show_seat_status, so a seat whose hold expired counts as
// available. Shows that started earlier today stay in the list with
// started = true, so the page can show them as closed.
//
// The start of today is worked out by PostgreSQL in three steps:
//
//	now() AT TIME ZONE $2    the date and time the clocks of the app time zone show now
//	date_trunc('day', ...)   the same date at 00:00
//	(...) AT TIME ZONE $2    that 00:00 in the app time zone, as a moment in time
//
// AT TIME ZONE works in both directions: applied to a moment in time
// (timestamptz) it gives the clock reading in that zone, and applied to a clock
// reading (timestamp) it gives the moment in time.
//
// GROUP BY sh.id turns the seat rows of each show into one row. The other sh
// columns may still be selected, because sh.id is the primary key of shows:
// each group has exactly one value for them.
const showsOfTheatreSQL = `
SELECT sh.id, sh.movie_title, sh.starts_at, sh.ends_at,
       sh.starts_at <= now()                           AS started,
       count(*)                                        AS total_seats,
       count(*) FILTER (WHERE st.status = 'available') AS available_seats
FROM shows sh JOIN show_seat_status st ON st.show_id = sh.id
WHERE sh.theatre_id = $1
  AND sh.starts_at >= (date_trunc('day', now() AT TIME ZONE $2) AT TIME ZONE $2)
  AND sh.starts_at <  (date_trunc('day', now() AT TIME ZONE $2) AT TIME ZONE $2) + interval '7 days'
GROUP BY sh.id ORDER BY sh.starts_at`

// getTheatreRef returns the short form of a theatre, or THEATRE_NOT_FOUND.
func (s *Service) getTheatreRef(ctx context.Context, theatreID int64) (TheatreRef, error) {
	var theatre TheatreRef
	err := s.pool.QueryRow(ctx,
		`SELECT id, name, location FROM theatres WHERE id = $1`,
		theatreID,
	).Scan(&theatre.ID, &theatre.Name, &theatre.Location)
	// QueryRow reports "no row" through Scan, as pgx.ErrNoRows.
	if errors.Is(err, pgx.ErrNoRows) {
		return TheatreRef{}, theatreNotFound()
	}
	if err != nil {
		return TheatreRef{}, fmt.Errorf("get theatre %d: %w", theatreID, err)
	}
	return theatre, nil
}

// GetSeatMap returns the seats of a show with their status right now, or
// SHOW_NOT_FOUND.
func (s *Service) GetSeatMap(ctx context.Context, showID int64) (SeatMap, error) {
	show, err := s.getShow(ctx, showID)
	if err != nil {
		return SeatMap{}, err
	}
	seats, err := s.seatsOfShow(ctx, showID)
	if err != nil {
		return SeatMap{}, err
	}
	serverTime, err := s.databaseTime(ctx)
	if err != nil {
		return SeatMap{}, err
	}
	return SeatMap{
		Show:   show,
		Seats:  seats,
		Counts: countSeats(seats),
		Limits: Limits{
			MaxSeatsPerBooking: s.settings.MaxSeatsPerBooking,
			HoldSeconds:        s.settings.HoldSeconds,
		},
		ServerTime: serverTime,
	}, nil
}

// seatsOfShow returns every seat of a show with its status right now, in
// drawing order: row by row from the screen, each row from left to right.
func (s *Service) seatsOfShow(ctx context.Context, showID int64) ([]MapSeat, error) {
	// Through show_seat_status, never show_seats: the view reports a seat
	// whose hold has expired as available, so the map is right without any
	// clean-up job.
	rows, err := s.pool.Query(ctx,
		`SELECT s.id, s.row_label, s.seat_number, s.grid_row, s.grid_col, st.status
		 FROM show_seat_status st JOIN seats s ON s.id = st.seat_id
		 WHERE st.show_id = $1 ORDER BY s.grid_row, s.grid_col`,
		showID,
	)
	if err != nil {
		return nil, fmt.Errorf("list seats of show %d: %w", showID, err)
	}
	defer rows.Close()

	seats := make([]MapSeat, 0)
	for rows.Next() {
		var seat MapSeat
		err = rows.Scan(&seat.ID, &seat.Row, &seat.Number, &seat.GridRow, &seat.GridCol, &seat.Status)
		if err != nil {
			return nil, fmt.Errorf("read seat of show %d: %w", showID, err)
		}
		seats = append(seats, seat)
	}
	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("list seats of show %d: %w", showID, err)
	}
	return seats, nil
}

// countSeats counts a show's seats by status. It counts the very rows the
// seat map is drawn from, so the numbers always agree with the map.
func countSeats(seats []MapSeat) SeatCounts {
	counts := SeatCounts{Total: len(seats)}
	for _, seat := range seats {
		// A Go switch runs only the case that matches; it never falls through
		// to the next one, so no break is needed.
		switch seat.Status {
		case SeatAvailable:
			counts.Available++
		case SeatHeld:
			counts.Held++
		case SeatBooked:
			counts.Booked++
		}
	}
	return counts
}

// getShow returns one show with its theatre, or SHOW_NOT_FOUND. The seat map,
// holds and CreateShow use it, so a show always has the same shape. Bookings
// read the same columns in their own query (see scanBooking), because "my
// bookings" needs all of its shows in one query.
func (s *Service) getShow(ctx context.Context, showID int64) (Show, error) {
	var show Show
	// started is decided with now(), the database clock: booking and
	// cancelling close at starts_at, and the database says when that is.
	err := s.pool.QueryRow(ctx,
		`SELECT sh.id, sh.movie_title, sh.starts_at, sh.ends_at, sh.starts_at <= now(),
		        t.id, t.name, t.location
		 FROM shows sh
		 JOIN theatres t ON t.id = sh.theatre_id
		 WHERE sh.id = $1`,
		showID,
	).Scan(
		&show.ID, &show.MovieTitle, &show.StartsAt, &show.EndsAt, &show.Started,
		&show.Theatre.ID, &show.Theatre.Name, &show.Theatre.Location,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Show{}, showNotFound()
	}
	if err != nil {
		return Show{}, fmt.Errorf("get show %d: %w", showID, err)
	}
	return show, nil
}

// GetHold returns a hold in whatever state it is, or HOLD_NOT_FOUND.
func (s *Service) GetHold(ctx context.Context, holdID string) (Hold, error) {
	// pgx sends the id to PostgreSQL as text, and PostgreSQL answers text that
	// is not a UUID with an error. Such text cannot name a hold, so it gets
	// the same answer as an unknown hold instead of an internal error.
	if !ValidHoldID(holdID) {
		return Hold{}, holdNotFound()
	}

	var hold Hold
	var showID int64
	// "expired" is never stored. An active hold whose expiry time has passed
	// on the database clock is expired: the rule the seat view applies to
	// seats. Only a confirmed hold has a booking; for every other hold the
	// LEFT JOIN finds none and gives NULL, which pgx stores as a nil *string
	// and JSON sends as null.
	err := s.pool.QueryRow(ctx,
		`SELECT h.id, h.show_id,
		        CASE WHEN h.status = 'active' AND h.expires_at <= now() THEN 'expired'
		             ELSE h.status
		        END,
		        h.expires_at,
		        b.reference
		 FROM holds h
		 LEFT JOIN bookings b ON b.hold_id = h.id
		 WHERE h.id = $1`,
		holdID,
	).Scan(&hold.ID, &showID, &hold.Status, &hold.ExpiresAt, &hold.BookingReference)
	if errors.Is(err, pgx.ErrNoRows) {
		return Hold{}, holdNotFound()
	}
	if err != nil {
		return Hold{}, fmt.Errorf("get hold %s: %w", holdID, err)
	}

	hold.Show, err = s.getShow(ctx, showID)
	if err != nil {
		return Hold{}, err
	}
	hold.Seats, err = s.seatsOfHold(ctx, hold.ID, showID, hold.Status)
	if err != nil {
		return Hold{}, err
	}
	hold.ServerTime, err = s.databaseTime(ctx)
	if err != nil {
		return Hold{}, err
	}
	return hold, nil
}

// seatsOfHold returns the seats a hold stands for, in drawing order, each with
// its label ("A5"). These queries read the tables and not show_seat_status:
// the view has no hold_id column, so it cannot tell which hold a seat is in.
func (s *Service) seatsOfHold(ctx context.Context, holdID string, showID int64, status string) ([]HeldSeat, error) {
	// Declared before the if, so that both branches fill the same variables.
	var rows pgx.Rows
	var err error
	if status == HoldConfirmed {
		// Confirming moved the seats from the hold to the booking, so
		// show_seats no longer names the hold. booking_seats keeps what the
		// booking bought, even after it is cancelled.
		rows, err = s.pool.Query(ctx,
			`SELECT s.id, s.row_label || s.seat_number
			 FROM bookings b
			 JOIN booking_seats bs ON bs.booking_id = b.id
			 JOIN seats s ON s.id = bs.seat_id
			 WHERE b.hold_id = $1
			 ORDER BY s.grid_row, s.grid_col`,
			holdID,
		)
	} else {
		// Active, expired or released: the seats whose show_seats row still
		// names this hold. An expired hold keeps a seat until someone else
		// takes it; a released hold has none left. The show_id condition lets
		// PostgreSQL use the primary key (show_id, seat_id) to find the rows.
		rows, err = s.pool.Query(ctx,
			`SELECT s.id, s.row_label || s.seat_number
			 FROM show_seats ss
			 JOIN seats s ON s.id = ss.seat_id
			 WHERE ss.show_id = $1 AND ss.hold_id = $2 AND ss.status = 'held'
			 ORDER BY s.grid_row, s.grid_col`,
			showID, holdID,
		)
	}
	if err != nil {
		return nil, fmt.Errorf("list seats of hold %s: %w", holdID, err)
	}
	defer rows.Close()

	seats := make([]HeldSeat, 0)
	for rows.Next() {
		var seat HeldSeat
		err = rows.Scan(&seat.ID, &seat.Label)
		if err != nil {
			return nil, fmt.Errorf("read seat of hold %s: %w", holdID, err)
		}
		seats = append(seats, seat)
	}
	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("list seats of hold %s: %w", holdID, err)
	}
	return seats, nil
}

// bookingByReferenceSQL reads one booking with its show, the show's theatre
// and the labels of its seats. The seats come from booking_seats, which keeps
// them after a cancellation, so a cancelled booking still lists its seats.
//
// array_agg collects the labels of one booking's seats ("A5", "A6") into one
// text array, in drawing order; pgx reads that array into a []string. GROUP
// BY b.id, sh.id, t.id makes one row per booking; the other columns of those
// three tables may be selected because each of these ids is its table's
// primary key.
const bookingByReferenceSQL = `
SELECT b.reference, b.status, b.customer_name, b.phone, b.created_at, b.cancelled_at,
       sh.id, sh.movie_title, sh.starts_at, sh.ends_at, (sh.starts_at <= now()) AS show_started,
       t.id, t.name, t.location,
       array_agg(s.row_label || s.seat_number ORDER BY s.grid_row, s.grid_col) AS seats
FROM bookings b
JOIN shows sh ON sh.id = b.show_id
JOIN theatres t ON t.id = sh.theatre_id
JOIN booking_seats bs ON bs.booking_id = b.id
JOIN seats s ON s.id = bs.seat_id
WHERE b.reference = $1
GROUP BY b.id, sh.id, t.id`

// GetBooking returns a booking by its reference, or BOOKING_NOT_FOUND. The
// phone number comes back in full; masking it is the HTTP layer's job.
func (s *Service) GetBooking(ctx context.Context, reference string) (Booking, error) {
	// A reference comes from the address bar. Text that cannot be one is not
	// found, and never reaches PostgreSQL (which refuses a NUL character).
	if !ValidReference(reference) {
		return Booking{}, bookingNotFound()
	}
	row := s.pool.QueryRow(ctx, bookingByReferenceSQL, reference)
	booking, err := scanBooking(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Booking{}, bookingNotFound()
	}
	if err != nil {
		return Booking{}, fmt.Errorf("get booking %q: %w", reference, err)
	}
	return booking, nil
}

// bookingsByPhoneSQL reads the same columns as bookingByReferenceSQL, so that
// scanBooking can read the rows of both, for the bookings of one phone number:
// newest first, at most 50 (there is no paging). The index bookings_phone_idx
// on (phone, created_at DESC) exists for this lookup.
const bookingsByPhoneSQL = `
SELECT b.reference, b.status, b.customer_name, b.phone, b.created_at, b.cancelled_at,
       sh.id, sh.movie_title, sh.starts_at, sh.ends_at, (sh.starts_at <= now()) AS show_started,
       t.id, t.name, t.location,
       array_agg(s.row_label || s.seat_number ORDER BY s.grid_row, s.grid_col) AS seats
FROM bookings b
JOIN shows sh ON sh.id = b.show_id
JOIN theatres t ON t.id = sh.theatre_id
JOIN booking_seats bs ON bs.booking_id = b.id
JOIN seats s ON s.id = bs.seat_id
WHERE b.phone = $1
GROUP BY b.id, sh.id, t.id
ORDER BY b.created_at DESC LIMIT 50`

// ListBookingsByPhone returns the bookings of a phone number, newest first,
// at most 50. An invalid phone number is VALIDATION_FAILED.
func (s *Service) ListBookingsByPhone(ctx context.Context, phone string) (BookingsByPhone, error) {
	// Bookings store the phone number in its normalised form (10 digits), so
	// the lookup uses that form too: "+91 98765 43210" finds 9876543210.
	normalisedPhone, ok := NormalisePhone(phone)
	if !ok {
		return BookingsByPhone{}, validationFailed(map[string]string{"phone": fieldPhone})
	}

	// The phone number stays out of the error texts below: errors end up in
	// the log, and a phone number is personal data.
	rows, err := s.pool.Query(ctx, bookingsByPhoneSQL, normalisedPhone)
	if err != nil {
		return BookingsByPhone{}, fmt.Errorf("list bookings by phone: %w", err)
	}
	defer rows.Close()

	bookings := make([]Booking, 0)
	for rows.Next() {
		var booking Booking
		booking, err = scanBooking(rows)
		if err != nil {
			return BookingsByPhone{}, fmt.Errorf("read booking: %w", err)
		}
		bookings = append(bookings, booking)
	}
	err = rows.Err()
	if err != nil {
		return BookingsByPhone{}, fmt.Errorf("list bookings by phone: %w", err)
	}
	return BookingsByPhone{Phone: normalisedPhone, Bookings: bookings}, nil
}

// scanBooking reads one row of bookingByReferenceSQL or bookingsByPhoneSQL.
// pgx.Row is anything that has a Scan method: the single row QueryRow
// returns, and also the rows of Query, one at a time inside a rows.Next()
// loop. That is how GetBooking and ListBookingsByPhone share this function.
func scanBooking(row pgx.Row) (Booking, error) {
	var booking Booking
	err := row.Scan(
		&booking.Reference, &booking.Status, &booking.CustomerName, &booking.Phone,
		&booking.CreatedAt, &booking.CancelledAt,
		&booking.Show.ID, &booking.Show.MovieTitle, &booking.Show.StartsAt, &booking.Show.EndsAt,
		&booking.Show.Started,
		&booking.Show.Theatre.ID, &booking.Show.Theatre.Name, &booking.Show.Theatre.Location,
		&booking.Seats,
	)
	if err != nil {
		return Booking{}, err
	}
	// Cancelling closes when the show starts, as booking does.
	booking.CanCancel = booking.Status == BookingConfirmed && !booking.Show.Started
	return booking, nil
}

// adminShowsSQL lists shows for the admin table, past ones included, in start
// order, each with its seats counted through show_seat_status. $1 is a
// theatre id, or 0 for every theatre (then the left side of the OR is true for
// every row). Two theatres can start a show at the same minute; ordering by
// theatre_id next keeps those shows in the same order on every load.
const adminShowsSQL = `
SELECT sh.id, sh.theatre_id, t.name, sh.movie_title, sh.starts_at, sh.ends_at,
       sh.starts_at <= now()                           AS started,
       count(*)                                        AS total_seats,
       count(*) FILTER (WHERE st.status = 'available') AS available_seats
FROM shows sh
JOIN theatres t ON t.id = sh.theatre_id
JOIN show_seat_status st ON st.show_id = sh.id
WHERE $1::bigint = 0 OR sh.theatre_id = $1
GROUP BY sh.id, t.id
ORDER BY sh.starts_at, sh.theatre_id`

// ListAdminShows returns every show, past ones included, in start order.
// theatreID 0 means every theatre; an unknown theatre is THEATRE_NOT_FOUND.
func (s *Service) ListAdminShows(ctx context.Context, theatreID int64) ([]AdminShow, error) {
	// Without this check an unknown theatre would look like a theatre that
	// has no shows.
	if theatreID != 0 {
		_, err := s.getTheatreRef(ctx, theatreID)
		if err != nil {
			return nil, err
		}
	}

	rows, err := s.pool.Query(ctx, adminShowsSQL, theatreID)
	if err != nil {
		return nil, fmt.Errorf("list admin shows: %w", err)
	}
	defer rows.Close()

	shows := make([]AdminShow, 0)
	for rows.Next() {
		var show AdminShow
		err = rows.Scan(
			&show.ID, &show.TheatreID, &show.TheatreName, &show.MovieTitle,
			&show.StartsAt, &show.EndsAt, &show.Started,
			&show.TotalSeats, &show.AvailableSeats,
		)
		if err != nil {
			return nil, fmt.Errorf("read admin show: %w", err)
		}
		shows = append(shows, show)
	}
	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("list admin shows: %w", err)
	}
	return shows, nil
}

// databaseTime reads the database clock. Every server_time in the API comes
// from here and not from the clock of the Go process, so the browser measures
// its own clock against the clock that decides when a hold expires.
func (s *Service) databaseTime(ctx context.Context) (time.Time, error) {
	var serverTime time.Time
	err := s.pool.QueryRow(ctx, `SELECT now()`).Scan(&serverTime)
	if err != nil {
		return time.Time{}, fmt.Errorf("read the database clock: %w", err)
	}
	return serverTime, nil
}
