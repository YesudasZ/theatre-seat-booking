package booking

import (
	"errors"
	"fmt"
	"time"
)

// Error codes the booking rules can return. The HTTP layer turns each code
// into a status code; the codes themselves are part of the API.
const (
	CodeTheatreNotFound      = "THEATRE_NOT_FOUND"
	CodeShowNotFound         = "SHOW_NOT_FOUND"
	CodeHoldNotFound         = "HOLD_NOT_FOUND"
	CodeBookingNotFound      = "BOOKING_NOT_FOUND"
	CodeSeatsUnavailable     = "SEATS_UNAVAILABLE"
	CodeShowStarted          = "SHOW_STARTED"
	CodeAlreadyCancelled     = "ALREADY_CANCELLED"
	CodeShowOverlap          = "SHOW_OVERLAP"
	CodeHoldAlreadyConfirmed = "HOLD_ALREADY_CONFIRMED"
	CodeHoldExpired          = "HOLD_EXPIRED"
	CodeValidationFailed     = "VALIDATION_FAILED"
	CodeNoSeats              = "NO_SEATS"
	CodeTooManySeats         = "TOO_MANY_SEATS"
	CodeDuplicateSeats       = "DUPLICATE_SEATS"
	CodeInvalidSeats         = "INVALID_SEATS"
)

// Error is a broken booking rule: something the user can be told about. Any
// other error a booking function returns is unexpected (a lost connection, a
// bug) and must not be shown to the user.
type Error struct {
	Code     string
	Message  string
	Seats    []SeatConflict    // only with SEATS_UNAVAILABLE
	Fields   map[string]string // only with VALIDATION_FAILED: field name → problem
	Overlaps *Overlap          // only with SHOW_OVERLAP
}

func (e *Error) Error() string {
	return e.Code + ": " + e.Message
}

// SeatConflict names a seat that could not be held and says why.
type SeatConflict struct {
	ID     int64  `json:"id"`
	Label  string `json:"label"`
	Status string `json:"status"` // held or booked
}

// Overlap is the show that a new show would clash with.
type Overlap struct {
	MovieTitle string    `json:"movie_title"`
	StartsAt   time.Time `json:"starts_at"`
	EndsAt     time.Time `json:"ends_at"`
}

// AsError reports whether err is (or wraps) a booking rule error, and returns it.
func AsError(err error) (*Error, bool) {
	var bookingError *Error
	if errors.As(err, &bookingError) {
		return bookingError, true
	}
	return nil, false
}

// One constructor per code. They return the plain error type, so that a
// function that returns error never hands back a nil *Error, which Go would
// count as a non-nil error.

func theatreNotFound() error {
	return &Error{Code: CodeTheatreNotFound, Message: "That theatre doesn't exist."}
}

func showNotFound() error {
	return &Error{Code: CodeShowNotFound, Message: "We couldn't find that show."}
}

func holdNotFound() error {
	return &Error{Code: CodeHoldNotFound, Message: "We couldn't find that checkout session."}
}

func bookingNotFound() error {
	return &Error{Code: CodeBookingNotFound, Message: "No booking matches that reference and phone number."}
}

func seatsUnavailable(seats []SeatConflict) error {
	return &Error{
		Code:    CodeSeatsUnavailable,
		Message: "Some of the seats you picked are no longer available.",
		Seats:   seats,
	}
}

func showStarted() error {
	return &Error{Code: CodeShowStarted, Message: "This show has already started."}
}

func alreadyCancelled() error {
	return &Error{Code: CodeAlreadyCancelled, Message: "This booking was already cancelled."}
}

func showOverlap(overlap Overlap) error {
	return &Error{
		Code:     CodeShowOverlap,
		Message:  fmt.Sprintf("This overlaps with %s in this theatre.", overlap.MovieTitle),
		Overlaps: &overlap,
	}
}

func holdAlreadyConfirmed() error {
	return &Error{Code: CodeHoldAlreadyConfirmed, Message: "These seats are already booked."}
}

func holdExpired() error {
	return &Error{Code: CodeHoldExpired, Message: "Your hold ended before the booking was confirmed."}
}

// validationFailed takes one problem per field, for example
// {"phone": "Enter a valid 10-digit mobile number."}.
func validationFailed(fields map[string]string) error {
	return &Error{Code: CodeValidationFailed, Message: "Some of the details are not valid.", Fields: fields}
}

func noSeats() error {
	return &Error{Code: CodeNoSeats, Message: "Select at least one seat."}
}

func tooManySeats(maxSeats int) error {
	return &Error{Code: CodeTooManySeats, Message: fmt.Sprintf("You can book up to %d seats at a time.", maxSeats)}
}

func duplicateSeats() error {
	return &Error{Code: CodeDuplicateSeats, Message: "A seat was selected twice."}
}

func invalidSeats() error {
	return &Error{Code: CodeInvalidSeats, Message: "Some of those seats don't exist in this hall."}
}

// Field problems for VALIDATION_FAILED. The texts are the ones the UI shows.
const (
	fieldCustomerName    = "Enter your name (2–80 characters)."
	fieldPhone           = "Enter a valid 10-digit mobile number, e.g. 98765 43210."
	fieldMovieTitle      = "Enter a movie name (up to 120 characters)."
	fieldStartsAtInvalid = "Enter a valid date and time."
	fieldStartsAtPast    = "Start time must be in the future."
	fieldDuration        = "Duration must be between 30 and 300 minutes."
	fieldHoldID          = "Choose your seats again: this checkout session is not valid."
)
