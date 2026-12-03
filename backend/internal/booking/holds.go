package booking

import (
	"context"
	"errors"
)

// HoldSeats holds the given seats of a show for Settings.HoldSeconds. It is
// all or nothing: if any seat is not free, nothing is held and the error
// (SEATS_UNAVAILABLE) lists every seat that is not free.
func (s *Service) HoldSeats(ctx context.Context, showID int64, seatIDs []int64) (Hold, error) {
	return Hold{}, errors.New("HoldSeats: not implemented yet")
}

// ReleaseHold gives the seats of a hold back at once. Releasing a hold that is
// already released, or that has expired, is not an error.
func (s *Service) ReleaseHold(ctx context.Context, holdID string) error {
	return errors.New("ReleaseHold: not implemented yet")
}
