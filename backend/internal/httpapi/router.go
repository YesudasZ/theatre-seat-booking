package httpapi

import (
	"net/http"

	"matinee/internal/booking"
)

// handlers holds what every handler needs: the booking service.
type handlers struct {
	service *booking.Service
}

// NewRouter returns the handler for every route of the API. health answers
// GET /api/health; it lives in main because it pings the database pool
// directly, which this package never touches.
//
// Each path is registered twice. "GET /api/theatres" serves the method the API
// supports. The same path without a method catches every other method and
// answers 405 in JSON. The standard library would answer 405 by itself, but in
// plain text, and every answer of this API is JSON. A pattern with a method is
// more specific, so it always wins over the one without.
func NewRouter(service *booking.Service, health http.Handler) http.Handler {
	api := &handlers{service: service}
	mux := http.NewServeMux()

	mux.Handle("GET /api/health", health)
	mux.HandleFunc("/api/health", methodNotAllowed("GET"))

	mux.HandleFunc("GET /api/theatres", api.listTheatres)
	mux.HandleFunc("/api/theatres", methodNotAllowed("GET"))
	mux.HandleFunc("GET /api/theatres/{theatreID}", api.getTheatre)
	mux.HandleFunc("/api/theatres/{theatreID}", methodNotAllowed("GET"))
	mux.HandleFunc("GET /api/theatres/{theatreID}/shows", api.listTheatreShows)
	mux.HandleFunc("/api/theatres/{theatreID}/shows", methodNotAllowed("GET"))

	mux.HandleFunc("GET /api/shows/{showID}", api.getSeatMap)
	mux.HandleFunc("/api/shows/{showID}", methodNotAllowed("GET"))
	mux.HandleFunc("POST /api/shows/{showID}/holds", api.createHold)
	mux.HandleFunc("/api/shows/{showID}/holds", methodNotAllowed("POST"))

	mux.HandleFunc("GET /api/holds/{holdID}", api.getHold)
	mux.HandleFunc("DELETE /api/holds/{holdID}", api.releaseHold)
	mux.HandleFunc("/api/holds/{holdID}", methodNotAllowed("GET, DELETE"))

	mux.HandleFunc("GET /api/bookings", api.listBookingsByPhone)
	mux.HandleFunc("POST /api/bookings", api.createBooking)
	mux.HandleFunc("/api/bookings", methodNotAllowed("GET, POST"))
	mux.HandleFunc("GET /api/bookings/{reference}", api.getBooking)
	mux.HandleFunc("/api/bookings/{reference}", methodNotAllowed("GET"))
	mux.HandleFunc("POST /api/bookings/{reference}/cancel", api.cancelBooking)
	mux.HandleFunc("/api/bookings/{reference}/cancel", methodNotAllowed("POST"))

	mux.HandleFunc("GET /api/admin/shows", api.listAdminShows)
	mux.HandleFunc("POST /api/admin/shows", api.createShow)
	mux.HandleFunc("/api/admin/shows", methodNotAllowed("GET, POST"))

	// Every other path under /api/: a JSON 404 instead of the plain-text one.
	mux.HandleFunc("/api/", notFound)

	// The request log is outermost, so it also records the 500 that
	// recoverPanics writes for a handler that panicked.
	return logRequests(recoverPanics(mux))
}

// methodNotAllowed answers 405 for a known path asked with a method it does
// not support. The Allow header lists the methods it does support.
func methodNotAllowed(allowed string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Allow", allowed)
		writeErrorBody(w, http.StatusMethodNotAllowed, codeMethodNotAllowed, "This address does not support that method.")
	}
}

// notFound answers 404 for a path the API does not have.
func notFound(w http.ResponseWriter, r *http.Request) {
	writeErrorBody(w, http.StatusNotFound, codeNotFound, "There is nothing at this address.")
}
