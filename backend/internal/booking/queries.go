package booking

import (
	"context"
	"errors"
)

// ListTheatres returns every theatre with its seat count, its layout and its
// upcoming shows, together with the database clock.
func (s *Service) ListTheatres(ctx context.Context) (TheatreList, error) {
	return TheatreList{}, errors.New("ListTheatres: not implemented yet")
}

// GetTheatre returns one theatre, or THEATRE_NOT_FOUND.
func (s *Service) GetTheatre(ctx context.Context, theatreID int64) (Theatre, error) {
	return Theatre{}, errors.New("GetTheatre: not implemented yet")
}

// ListShows returns a theatre's shows from the start of today (app time zone)
// for seven days, with free seats, or THEATRE_NOT_FOUND.
func (s *Service) ListShows(ctx context.Context, theatreID int64) (TheatreShows, error) {
	return TheatreShows{}, errors.New("ListShows: not implemented yet")
}

// GetSeatMap returns the seats of a show with their status right now, or
// SHOW_NOT_FOUND.
func (s *Service) GetSeatMap(ctx context.Context, showID int64) (SeatMap, error) {
	return SeatMap{}, errors.New("GetSeatMap: not implemented yet")
}

// GetHold returns a hold in whatever state it is, or HOLD_NOT_FOUND.
func (s *Service) GetHold(ctx context.Context, holdID string) (Hold, error) {
	return Hold{}, errors.New("GetHold: not implemented yet")
}

// GetBooking returns a booking by its reference, or BOOKING_NOT_FOUND.
func (s *Service) GetBooking(ctx context.Context, reference string) (Booking, error) {
	return Booking{}, errors.New("GetBooking: not implemented yet")
}

// ListBookingsByPhone returns the bookings of a phone number, newest first,
// at most 50. An invalid phone number is VALIDATION_FAILED.
func (s *Service) ListBookingsByPhone(ctx context.Context, phone string) (BookingsByPhone, error) {
	return BookingsByPhone{}, errors.New("ListBookingsByPhone: not implemented yet")
}

// ListAdminShows returns every show, past ones included, in start order.
// theatreID 0 means every theatre; an unknown theatre is THEATRE_NOT_FOUND.
func (s *Service) ListAdminShows(ctx context.Context, theatreID int64) ([]AdminShow, error) {
	return nil, errors.New("ListAdminShows: not implemented yet")
}
