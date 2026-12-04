package booking

import "time"

// The types below are what the booking functions return. Their json tags give
// the field names of the API's JSON, so the HTTP layer can send them as they
// are, inside the small wrapper objects the API uses ({"hold": …}).

// Seat statuses, as stored in show_seats and as the API reports them.
const (
	SeatAvailable = "available"
	SeatHeld      = "held"
	SeatBooked    = "booked"
)

// Hold statuses. Only the first three are stored; "expired" is worked out from
// the time when a hold is read.
const (
	HoldActive    = "active"
	HoldConfirmed = "confirmed"
	HoldReleased  = "released"
	HoldExpired   = "expired"
)

// Booking statuses.
const (
	BookingConfirmed = "confirmed"
	BookingCancelled = "cancelled"
)

// Settings are the limits the booking rules need from the configuration.
type Settings struct {
	HoldSeconds        int
	MaxSeatsPerBooking int
	// Timezone is the app time zone. It decides where "today" begins.
	Timezone string
}

// Theatre is a venue with its one screen, as the theatre list shows it.
type Theatre struct {
	ID            int64      `json:"id"`
	Name          string     `json:"name"`
	Location      string     `json:"location"`
	TotalSeats    int        `json:"total_seats"`
	Layout        Layout     `json:"layout"`
	UpcomingShows int        `json:"upcoming_shows"` // shows that have not started yet
	ShowsToday    int        `json:"shows_today"`    // shows that start later today, app time zone
	NextShowAt    *time.Time `json:"next_show_at"`   // nil when no show is coming
}

// TheatreList is the theatre list with the server's clock, so the page can
// say "Today" by the server's calendar.
type TheatreList struct {
	Theatres   []Theatre `json:"theatres"`
	ServerTime time.Time `json:"server_time"`
}

// Layout is enough to draw a small picture of the hall: the size of the grid
// and the cells that hold a seat, each as [grid_row, grid_col].
type Layout struct {
	Rows  int      `json:"rows"`
	Cols  int      `json:"cols"`
	Cells [][2]int `json:"cells"`
}

// TheatreRef is the short form of a theatre, used inside other objects.
type TheatreRef struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Location string `json:"location"`
}

// Show is one screening, with the theatre it is in.
type Show struct {
	ID         int64      `json:"id"`
	MovieTitle string     `json:"movie_title"`
	StartsAt   time.Time  `json:"starts_at"`
	EndsAt     time.Time  `json:"ends_at"`
	Started    bool       `json:"started"`
	Theatre    TheatreRef `json:"theatre"`
}

// ShowSummary is one show in a theatre's list of shows, with its free seats.
type ShowSummary struct {
	ID             int64     `json:"id"`
	MovieTitle     string    `json:"movie_title"`
	StartsAt       time.Time `json:"starts_at"`
	EndsAt         time.Time `json:"ends_at"`
	Started        bool      `json:"started"`
	TotalSeats     int       `json:"total_seats"`
	AvailableSeats int       `json:"available_seats"`
}

// TheatreShows is a theatre's shows from the start of today for seven days.
type TheatreShows struct {
	Theatre    TheatreRef    `json:"theatre"`
	Timezone   string        `json:"timezone"`
	ServerTime time.Time     `json:"server_time"`
	Shows      []ShowSummary `json:"shows"`
}

// SeatMap is everything the seat page needs about one show.
type SeatMap struct {
	Show       Show       `json:"show"`
	Seats      []MapSeat  `json:"seats"`
	Counts     SeatCounts `json:"counts"`
	Limits     Limits     `json:"limits"`
	ServerTime time.Time  `json:"server_time"`
}

// MapSeat is one seat of a show: where to draw it and whether it is free.
type MapSeat struct {
	ID      int64  `json:"id"`
	Row     string `json:"row"`
	Number  int    `json:"number"`
	GridRow int    `json:"grid_row"`
	GridCol int    `json:"grid_col"`
	Status  string `json:"status"` // available, held or booked; an expired hold reads as available
}

// SeatCounts counts the seats of a show by status.
type SeatCounts struct {
	Total     int `json:"total"`
	Available int `json:"available"`
	Held      int `json:"held"`
	Booked    int `json:"booked"`
}

// Limits tells the seat page the rules it must respect before it asks.
type Limits struct {
	MaxSeatsPerBooking int `json:"max_seats_per_booking"`
	HoldSeconds        int `json:"hold_seconds"`
}

// Hold is a short reservation of seats made when the user goes to checkout.
type Hold struct {
	ID               string     `json:"id"`
	Status           string     `json:"status"` // active, expired, released or confirmed
	Show             Show       `json:"show"`
	Seats            []HeldSeat `json:"seats"`
	ExpiresAt        time.Time  `json:"expires_at"`
	ServerTime       time.Time  `json:"server_time"`
	BookingReference *string    `json:"booking_reference"` // set once the hold is confirmed
}

// HeldSeat is one seat of a hold.
type HeldSeat struct {
	ID    int64  `json:"id"`
	Label string `json:"label"`
}

// Booking is a confirmed purchase of seats. Cancelling changes its status; it
// is never deleted.
type Booking struct {
	Reference    string     `json:"reference"`
	Status       string     `json:"status"` // confirmed or cancelled
	CustomerName string     `json:"customer_name"`
	Phone        string     `json:"phone"`
	Seats        []string   `json:"seats"`
	Show         Show       `json:"show"`
	CreatedAt    time.Time  `json:"created_at"`
	CancelledAt  *time.Time `json:"cancelled_at"`
	CanCancel    bool       `json:"can_cancel"` // confirmed, and the show has not started
}

// BookingsByPhone is the answer to "my bookings": the phone number as it was
// understood, and its bookings, newest first.
type BookingsByPhone struct {
	Phone    string    `json:"phone"`
	Bookings []Booking `json:"bookings"`
}

// AdminShow is one row of the admin page's table of shows.
type AdminShow struct {
	ID             int64     `json:"id"`
	TheatreID      int64     `json:"theatre_id"`
	TheatreName    string    `json:"theatre_name"`
	MovieTitle     string    `json:"movie_title"`
	StartsAt       time.Time `json:"starts_at"`
	EndsAt         time.Time `json:"ends_at"`
	Started        bool      `json:"started"`
	TotalSeats     int       `json:"total_seats"`
	AvailableSeats int       `json:"available_seats"`
}

// ShowInput is what an admin sends to create a show. StartsAt stays text
// until it is checked, so that a date that cannot be read is reported as a
// problem with that field and not as a broken request.
type ShowInput struct {
	TheatreID       int64
	MovieTitle      string
	StartsAt        string // RFC 3339, for example 2026-12-05T18:30:00+05:30
	DurationMinutes int
}
