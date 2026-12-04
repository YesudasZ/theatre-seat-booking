package httpapi

import "net/http"

// The GET handlers. Each one reads its ids from the path or the query string,
// calls one booking function and sends the answer in the shape of the API
// contract. Stubs for now: each answers 501 until it is written.

// GET /api/theatres
func (h *handlers) listTheatres(w http.ResponseWriter, r *http.Request) {
	writeErrorBody(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "Not implemented yet.")
}

// GET /api/theatres/{theatreID}
func (h *handlers) getTheatre(w http.ResponseWriter, r *http.Request) {
	writeErrorBody(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "Not implemented yet.")
}

// GET /api/theatres/{theatreID}/shows
func (h *handlers) listTheatreShows(w http.ResponseWriter, r *http.Request) {
	writeErrorBody(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "Not implemented yet.")
}

// GET /api/shows/{showID}
func (h *handlers) getSeatMap(w http.ResponseWriter, r *http.Request) {
	writeErrorBody(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "Not implemented yet.")
}

// GET /api/holds/{holdID}
func (h *handlers) getHold(w http.ResponseWriter, r *http.Request) {
	writeErrorBody(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "Not implemented yet.")
}

// GET /api/bookings/{reference}
func (h *handlers) getBooking(w http.ResponseWriter, r *http.Request) {
	writeErrorBody(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "Not implemented yet.")
}

// GET /api/bookings?phone=
func (h *handlers) listBookingsByPhone(w http.ResponseWriter, r *http.Request) {
	writeErrorBody(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "Not implemented yet.")
}

// GET /api/admin/shows?theatre_id=
func (h *handlers) listAdminShows(w http.ResponseWriter, r *http.Request) {
	writeErrorBody(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "Not implemented yet.")
}
