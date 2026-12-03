package booking

import (
	"context"
	"errors"
)

// ConfirmHold turns an active hold into a booking. Confirming the same hold
// again returns the same booking with created set to false, so a double click
// or a retry never books twice.
func (s *Service) ConfirmHold(ctx context.Context, holdID, customerName, phone string) (booking Booking, created bool, err error) {
	return Booking{}, false, errors.New("ConfirmHold: not implemented yet")
}

// CancelBooking cancels a booking when the phone number matches it; its seats
// are free again at once. A wrong phone number gets the same answer as an
// unknown reference, so the answer never reveals that a booking exists.
func (s *Service) CancelBooking(ctx context.Context, reference, phone string) (Booking, error) {
	return Booking{}, errors.New("CancelBooking: not implemented yet")
}
