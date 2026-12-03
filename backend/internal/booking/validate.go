package booking

import (
	"errors"
	"time"
)

// NormalisePhone turns an Indian mobile number written in any common way
// ("+91 98765-43210", "09876543210") into its 10 digits. ok is false when the
// input is not such a number.
func NormalisePhone(input string) (phone string, ok bool) {
	return "", false
}

// ValidateName trims a customer's name and checks it: 2 to 80 characters, no
// control characters, any script. ok is false when the name is not usable.
func ValidateName(input string) (name string, ok bool) {
	return "", false
}

// ValidHoldID reports whether holdID looks like a hold id (a UUID), so that
// text that cannot be one never reaches the database.
func ValidHoldID(holdID string) bool {
	return false
}

// ValidateSeatIDs checks a list of seats to hold before the database is
// asked: NO_SEATS, TOO_MANY_SEATS (more than maxSeats) or DUPLICATE_SEATS.
func ValidateSeatIDs(seatIDs []int64, maxSeats int) error {
	return errors.New("ValidateSeatIDs: not implemented yet")
}

// ValidateShowInput checks an admin's new show before the database is asked
// and returns its start time. Problems are VALIDATION_FAILED with one entry
// per field. Whether the start is in the future is decided later, by the
// database clock.
func ValidateShowInput(input ShowInput) (startsAt time.Time, err error) {
	return time.Time{}, errors.New("ValidateShowInput: not implemented yet")
}
