package booking

import (
	"context"
	"errors"
)

// CreateShow adds a show to a theatre, together with one show_seats row for
// every seat of the theatre. Two admins scheduling the same theatre at the
// same moment go one after the other, because the theatre row is locked
// first. A clash with another show of the theatre is SHOW_OVERLAP and names
// that show.
func (s *Service) CreateShow(ctx context.Context, input ShowInput) (Show, error) {
	return Show{}, errors.New("CreateShow: not implemented yet")
}
