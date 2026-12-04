package seed

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"matinee/internal/booking"
)

// seatsPerDemoBooking is how many seats one demo booking takes when a show is
// filled up, unless MAX_SEATS_PER_BOOKING is lower: then that limit is used.
const seatsPerDemoBooking = 4

// demoBooking describes bookings the demo makes on one show. Either seatCount
// (that many free seats, front rows first, split into several bookings) or
// seatLabels (exactly these seats, one booking) is set.
type demoBooking struct {
	theatre    string
	dayOffset  int
	startTime  showTime
	seatCount  int
	seatLabels []string
	name       string
	phone      string
	// cancel cancels the booking again, so "My bookings" also shows a
	// cancelled one.
	cancel bool
}

// demoBookings returns the bookings that make the demo look used. All of them
// are on shows from tomorrow on, which have not started whatever the time of
// the first start.
func demoBookings() []demoBooking {
	afternoon := showTime{hour: 13, minute: 15}
	lateAfternoon := showTime{hour: 16, minute: 30}
	evening := showTime{hour: 19, minute: 45}
	guest := "Demo guest"
	guestPhone := "9000000001"

	return []demoBooking{
		// Filling fast: 85 of Lakeside's 100 seats, tomorrow evening.
		{theatre: "Lakeside Cinema", dayOffset: 1, startTime: evening, seatCount: 85, name: guest, phone: guestPhone},
		// Sold out: all 24 seats of Studio 24, tomorrow.
		{theatre: "Studio 24", dayOffset: 1, startTime: afternoon, seatCount: 24, name: guest, phone: guestPhone},
		// A few shows partly booked.
		{theatre: "Hilltop Talkies", dayOffset: 1, startTime: lateAfternoon, seatCount: 30, name: guest, phone: guestPhone},
		{theatre: "Lakeside Cinema", dayOffset: 2, startTime: afternoon, seatCount: 15, name: guest, phone: guestPhone},
		{theatre: "Hilltop Talkies", dayOffset: 3, startTime: evening, seatCount: 35, name: guest, phone: guestPhone},
		// The demo customer of "My bookings": two upcoming bookings and one
		// cancelled one.
		{theatre: "Lakeside Cinema", dayOffset: 2, startTime: evening, seatLabels: []string{"E5", "E6"}, name: "Asha Nair", phone: "9876543210"},
		{theatre: "Hilltop Talkies", dayOffset: 4, startTime: afternoon, seatLabels: []string{"D6", "D7", "D8"}, name: "Asha Nair", phone: "9876543210"},
		{theatre: "Studio 24", dayOffset: 3, startTime: afternoon, seatLabels: []string{"B3", "B4"}, name: "Asha Nair", phone: "9876543210", cancel: true},
	}
}

// seedBookings makes the demo bookings through the booking service: hold,
// then confirm, exactly like a user. So the demo data follows every booking
// rule, and the seed has no booking SQL of its own.
func seedBookings(ctx context.Context, pool *pgxpool.Pool, service *booking.Service, timezone string, maxSeatsPerBooking int) error {
	// A group larger than the API's limit would be refused (TOO_MANY_SEATS)
	// and stop the first start.
	groupSize := min(seatsPerDemoBooking, maxSeatsPerBooking)
	bookingsMade := 0
	for _, demo := range demoBookings() {
		showID, err := findShow(ctx, pool, timezone, demo)
		if err != nil {
			return err
		}
		seatIDs, err := findSeats(ctx, pool, showID, demo)
		if err != nil {
			return err
		}

		// Booked in groups of at most groupSize seats.
		for start := 0; start < len(seatIDs); start += groupSize {
			end := min(start+groupSize, len(seatIDs))
			hold, err := service.HoldSeats(ctx, showID, seatIDs[start:end])
			if err != nil {
				return fmt.Errorf("hold demo seats on show %d: %w", showID, err)
			}
			made, _, err := service.ConfirmHold(ctx, hold.ID, demo.name, demo.phone)
			if err != nil {
				return fmt.Errorf("confirm demo hold on show %d: %w", showID, err)
			}
			if demo.cancel {
				_, err = service.CancelBooking(ctx, made.Reference, demo.phone)
				if err != nil {
					return fmt.Errorf("cancel demo booking %s: %w", made.Reference, err)
				}
			}
			bookingsMade++
		}
	}
	slog.Info("demo bookings made", "bookings", bookingsMade)
	return nil
}

// findShow returns the id of the demo show: the theatre's show that starts on
// that day at that time, in the app time zone (the same arithmetic as
// insertShowSQL in seed.go).
func findShow(ctx context.Context, pool *pgxpool.Pool, timezone string, demo demoBooking) (int64, error) {
	var showID int64
	err := pool.QueryRow(ctx,
		`SELECT sh.id
		 FROM shows sh JOIN theatres t ON t.id = sh.theatre_id
		 WHERE t.name = $1
		   AND sh.starts_at = (date_trunc('day', now() AT TIME ZONE $2)
		                       + make_interval(days => $3::int, hours => $4::int, mins => $5::int)
		                      ) AT TIME ZONE $2`,
		demo.theatre, timezone, demo.dayOffset, demo.startTime.hour, demo.startTime.minute,
	).Scan(&showID)
	if err != nil {
		return 0, fmt.Errorf("find the demo show of %s on day %d: %w", demo.theatre, demo.dayOffset, err)
	}
	return showID, nil
}

// findSeats returns the seat ids a demo booking takes: the seats it names, or
// that many free seats in drawing order (front row first).
func findSeats(ctx context.Context, pool *pgxpool.Pool, showID int64, demo demoBooking) ([]int64, error) {
	var rows pgx.Rows
	var err error
	if len(demo.seatLabels) > 0 {
		rows, err = pool.Query(ctx,
			`SELECT s.id FROM seats s JOIN shows sh ON sh.theatre_id = s.theatre_id
			 WHERE sh.id = $1 AND s.row_label || s.seat_number = ANY($2)
			 ORDER BY s.grid_row, s.grid_col`,
			showID, demo.seatLabels,
		)
	} else {
		rows, err = pool.Query(ctx,
			`SELECT st.seat_id FROM show_seat_status st JOIN seats s ON s.id = st.seat_id
			 WHERE st.show_id = $1 AND st.status = 'available'
			 ORDER BY s.grid_row, s.grid_col
			 LIMIT $2`,
			showID, demo.seatCount,
		)
	}
	if err != nil {
		return nil, fmt.Errorf("find demo seats on show %d: %w", showID, err)
	}
	// Close gives the connection back to the pool when the function returns.
	defer rows.Close()

	seatIDs := make([]int64, 0)
	for rows.Next() {
		var seatID int64
		err = rows.Scan(&seatID)
		if err != nil {
			return nil, fmt.Errorf("read demo seat on show %d: %w", showID, err)
		}
		seatIDs = append(seatIDs, seatID)
	}
	// rows.Next stops both at the end and on an error; Err tells them apart.
	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("read demo seats on show %d: %w", showID, err)
	}
	return seatIDs, nil
}
