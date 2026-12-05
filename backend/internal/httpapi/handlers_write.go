package httpapi

import (
	"fmt"
	"net/http"

	"matinee/internal/booking"
)

// The handlers that change something. Each one decodes its body strictly,
// calls one booking function (which checks every rule) and sends the answer
// with the status code the API contract names. An answer with a body wraps its
// object in a named key, {"hold": …}, written here as a map with one entry.
//
// Two kinds of bad request get two answers. A body that cannot be decoded
// (broken JSON, a wrong type, an unknown field) is 400 BAD_REQUEST: the
// request itself is broken, so no rule was even looked at. A body that decodes
// but whose values break a rule (no seats, a bad phone number, a date that
// cannot be read) is answered by the booking package with 422 or 409 and a
// code the page has a message for.

// createHoldRequest is the body of POST /api/shows/{showID}/holds. A json tag
// names the JSON key a field is read from.
type createHoldRequest struct {
	SeatIDs []int64 `json:"seat_ids"`
}

// POST /api/shows/{showID}/holds
func (h *handlers) createHold(w http.ResponseWriter, r *http.Request) {
	showID, ok := pathID(r, "showID")
	if !ok {
		writeBadRequest(w)
		return
	}
	var request createHoldRequest
	err := decodeJSON(w, r, &request)
	if err != nil {
		writeBadRequest(w)
		return
	}

	hold, err := h.service.HoldSeats(r.Context(), showID, request.SeatIDs)
	if err != nil {
		writeError(w, r, err)
		return
	}
	// 201 Created: HTTP names the address of a new resource in the Location
	// header, here GET /api/holds/{id}. A header must be set before writeJSON:
	// that sends the status and the headers, and a header set later is lost.
	w.Header().Set("Location", "/api/holds/"+hold.ID)
	writeJSON(w, http.StatusCreated, map[string]any{"hold": hold})
}

// DELETE /api/holds/{holdID}
func (h *handlers) releaseHold(w http.ResponseWriter, r *http.Request) {
	// A hold id is a UUID. Other text is a broken address, not a missing hold,
	// so it is 400 and the database is never asked.
	holdID := r.PathValue("holdID")
	if !booking.ValidHoldID(holdID) {
		writeBadRequest(w)
		return
	}

	err := h.service.ReleaseHold(r.Context(), holdID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	// 204 No Content: the seats are free and there is nothing to send back, so
	// only the status goes out. A hold that was already released, or has run
	// out, also ends here, so releasing twice is harmless.
	w.WriteHeader(http.StatusNoContent)
}

// createBookingRequest is the body of POST /api/bookings.
type createBookingRequest struct {
	HoldID       string `json:"hold_id"`
	CustomerName string `json:"customer_name"`
	Phone        string `json:"phone"`
}

// POST /api/bookings
func (h *handlers) createBooking(w http.ResponseWriter, r *http.Request) {
	var request createBookingRequest
	err := decodeJSON(w, r, &request)
	if err != nil {
		writeBadRequest(w)
		return
	}

	// The hold id comes in the body, not the address, so the booking package
	// checks it with the name and the phone: a bad one is a field problem (422).
	confirmedBooking, created, err := h.service.ConfirmHold(r.Context(), request.HoldID, request.CustomerName, request.Phone)
	if err != nil {
		writeError(w, r, err)
		return
	}
	answer := confirmedBookingToSend(confirmedBooking, created)
	if !created {
		// This hold was confirmed before: a double click, or a retry after the
		// first answer was lost. Nothing new was created, so it is 200 with that
		// same booking and no Location, and the page shows the ticket either way.
		writeJSON(w, http.StatusOK, map[string]any{"booking": answer})
		return
	}
	w.Header().Set("Location", "/api/bookings/"+answer.Reference)
	writeJSON(w, http.StatusCreated, map[string]any{"booking": answer})
}

// confirmedBookingToSend returns the booking that POST /api/bookings sends
// back. The first confirm gets the phone number in full: the caller has just
// typed it. A repeat may come from anyone who has the hold id, with any name
// and phone, so it gets the phone masked, as GET /api/bookings/{reference}
// masks it.
func confirmedBookingToSend(confirmed booking.Booking, created bool) booking.Booking {
	if created {
		return confirmed
	}
	confirmed.Phone = maskPhone(confirmed.Phone)
	return confirmed
}

// cancelBookingRequest is the body of POST /api/bookings/{reference}/cancel.
type cancelBookingRequest struct {
	Phone string `json:"phone"`
}

// POST /api/bookings/{reference}/cancel
func (h *handlers) cancelBooking(w http.ResponseWriter, r *http.Request) {
	var request cancelBookingRequest
	err := decodeJSON(w, r, &request)
	if err != nil {
		writeBadRequest(w)
		return
	}

	// The reference is not checked here: the booking package answers 404 for
	// text that cannot be a reference, the same as for an unknown one.
	cancelledBooking, err := h.service.CancelBooking(r.Context(), r.PathValue("reference"), request.Phone)
	if err != nil {
		writeError(w, r, err)
		return
	}
	// 200 with the booking, now cancelled: nothing was created and nothing was
	// deleted, so neither 201 nor 204 fits. The phone was just typed, so it is
	// not masked.
	writeJSON(w, http.StatusOK, map[string]any{"booking": cancelledBooking})
}

// createShowRequest is the body of POST /api/admin/shows.
type createShowRequest struct {
	TheatreID  int64  `json:"theatre_id"`
	MovieTitle string `json:"movie_title"`
	// Text, not time.Time. A time.Time field would make a date that cannot be
	// read fail the decoding, a 400 for the whole request. As text it reaches
	// the booking package, which answers 422 with a message for this field.
	StartsAt        string `json:"starts_at"`
	DurationMinutes int    `json:"duration_minutes"`
}

// POST /api/admin/shows
func (h *handlers) createShow(w http.ResponseWriter, r *http.Request) {
	var request createShowRequest
	err := decodeJSON(w, r, &request)
	if err != nil {
		writeBadRequest(w)
		return
	}

	show, err := h.service.CreateShow(r.Context(), booking.ShowInput{
		TheatreID:       request.TheatreID,
		MovieTitle:      request.MovieTitle,
		StartsAt:        request.StartsAt,
		DurationMinutes: request.DurationMinutes,
	})
	if err != nil {
		writeError(w, r, err)
		return
	}
	// %d writes the id as text: + in Go joins only strings.
	w.Header().Set("Location", fmt.Sprintf("/api/shows/%d", show.ID))
	writeJSON(w, http.StatusCreated, map[string]any{"show": show})
}
