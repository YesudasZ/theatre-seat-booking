// Package booking holds every booking rule and every SQL statement the API
// runs: holding seats, confirming a hold into a booking, releasing a hold,
// cancelling a booking, creating shows, and the read queries behind the pages.
//
// Every write is one transaction that locks the rows it will change in one
// fixed order: the parent row first (holds, bookings or theatres), then the
// show_seats rows by ascending seat_id. Because every transaction takes its
// locks in the same order, two of them can never wait for each other in a
// circle, so they cannot deadlock.
package booking

import "github.com/jackc/pgx/v5/pgxpool"

// Service runs the booking rules against the database.
type Service struct {
	pool     *pgxpool.Pool
	settings Settings
}

// NewService returns a Service that uses the given pool and limits.
func NewService(pool *pgxpool.Pool, settings Settings) *Service {
	return &Service{pool: pool, settings: settings}
}
