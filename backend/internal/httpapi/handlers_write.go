package httpapi

import "net/http"

// The handlers that change something. Each one decodes its body strictly,
// calls one booking function (which checks every rule) and sends the answer
// with the status code the API contract names. Stubs for now: each answers 501
// until it is written.

// POST /api/shows/{showID}/holds
func (h *handlers) createHold(w http.ResponseWriter, r *http.Request) {
	writeErrorBody(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "Not implemented yet.")
}

// DELETE /api/holds/{holdID}
func (h *handlers) releaseHold(w http.ResponseWriter, r *http.Request) {
	writeErrorBody(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "Not implemented yet.")
}

// POST /api/bookings
func (h *handlers) createBooking(w http.ResponseWriter, r *http.Request) {
	writeErrorBody(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "Not implemented yet.")
}

// POST /api/bookings/{reference}/cancel
func (h *handlers) cancelBooking(w http.ResponseWriter, r *http.Request) {
	writeErrorBody(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "Not implemented yet.")
}

// POST /api/admin/shows
func (h *handlers) createShow(w http.ResponseWriter, r *http.Request) {
	writeErrorBody(w, http.StatusNotImplemented, "NOT_IMPLEMENTED", "Not implemented yet.")
}
