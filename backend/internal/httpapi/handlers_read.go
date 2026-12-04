package httpapi

import (
	"net/http"
	"strconv"

	"matinee/internal/booking"
)

// The GET handlers. Each one reads its ids from the path or the query string,
// calls one booking function and sends the answer in the shape of the API
// contract. They share three habits:
//
//   - An id that cannot name anything (a path id that is not a positive
//     number, a hold id that is not a UUID) is answered 400 BAD_REQUEST at
//     once: the request is malformed, which is not the same as a well-formed
//     id that names nothing (404). The booking package and the database are
//     not asked at all.
//   - Every booking call gets r.Context(). The server cancels that context
//     when the client goes away, so the queries for a closed tab stop early.
//   - Every error from the booking package goes to writeError as it is. Its
//     one table turns a rule's code into the status code, and any other error
//     into a generic 500, so no handler picks a status for a booking rule.
//
// Where the API wraps an answer in a small object, such as {"hold": …}, a map
// with that one key builds it. The other answers already have the API's shape
// in the booking package and go out as they are.

// GET /api/theatres
func (h *handlers) listTheatres(w http.ResponseWriter, r *http.Request) {
	theatreList, err := h.service.ListTheatres(r.Context())
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, theatreList)
}

// GET /api/theatres/{theatreID}
func (h *handlers) getTheatre(w http.ResponseWriter, r *http.Request) {
	theatreID, ok := pathID(r, "theatreID")
	if !ok {
		writeBadRequest(w)
		return
	}
	theatre, err := h.service.GetTheatre(r.Context(), theatreID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"theatre": theatre})
}

// GET /api/theatres/{theatreID}/shows
func (h *handlers) listTheatreShows(w http.ResponseWriter, r *http.Request) {
	theatreID, ok := pathID(r, "theatreID")
	if !ok {
		writeBadRequest(w)
		return
	}
	theatreShows, err := h.service.ListShows(r.Context(), theatreID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, theatreShows)
}

// GET /api/shows/{showID}
func (h *handlers) getSeatMap(w http.ResponseWriter, r *http.Request) {
	showID, ok := pathID(r, "showID")
	if !ok {
		writeBadRequest(w)
		return
	}
	seatMap, err := h.service.GetSeatMap(r.Context(), showID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, seatMap)
}

// GET /api/holds/{holdID}
func (h *handlers) getHold(w http.ResponseWriter, r *http.Request) {
	// The API hands out hold ids as UUIDs, so any other text is a malformed
	// request rather than an unknown hold.
	holdID := r.PathValue("holdID")
	if !booking.ValidHoldID(holdID) {
		writeBadRequest(w)
		return
	}
	hold, err := h.service.GetHold(r.Context(), holdID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"hold": hold})
}

// GET /api/bookings/{reference}
func (h *handlers) getBooking(w http.ResponseWriter, r *http.Request) {
	// The reference is passed on as it is. Text that cannot be a reference is
	// simply not found by the booking package (404), like an unknown one.
	fullBooking, err := h.service.GetBooking(r.Context(), r.PathValue("reference"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	// Anyone who has the reference (a shared link, a screenshot of the
	// ticket) can open this page, so it shows only the end of the phone
	// number. Assigning a struct copies all of its fields: the mask changes
	// only the copy that is sent, and fullBooking keeps the number as stored.
	maskedBooking := fullBooking
	maskedBooking.Phone = maskPhone(fullBooking.Phone)
	writeJSON(w, http.StatusOK, map[string]any{"booking": maskedBooking})
}

// GET /api/bookings?phone=
func (h *handlers) listBookingsByPhone(w http.ResponseWriter, r *http.Request) {
	// A missing phone parameter reads as "", which the booking package refuses
	// like any other invalid number (422 VALIDATION_FAILED), so there is no
	// check here. The answer is not masked: the caller has just typed that
	// phone number.
	bookingsByPhone, err := h.service.ListBookingsByPhone(r.Context(), r.URL.Query().Get("phone"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, bookingsByPhone)
}

// GET /api/admin/shows?theatre_id=
func (h *handlers) listAdminShows(w http.ResponseWriter, r *http.Request) {
	// 0 asks the booking package for the shows of every theatre, and stays 0
	// when theatre_id is left out. Has tells a missing theatre_id apart from
	// one that is present but empty, which is malformed like any other value
	// that is not a positive number.
	var theatreID int64
	query := r.URL.Query()
	if query.Has("theatre_id") {
		parsedID, err := strconv.ParseInt(query.Get("theatre_id"), 10, 64)
		if err != nil || parsedID <= 0 {
			writeBadRequest(w)
			return
		}
		theatreID = parsedID
	}
	shows, err := h.service.ListAdminShows(r.Context(), theatreID)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"shows": shows})
}

// maskPhone keeps only the last four digits of a phone number: "9876543210"
// becomes "••••••3210". The owner of the booking still recognises the number;
// anyone else learns too little to call it.
func maskPhone(phone string) string {
	// A stored number is ten ASCII digits (a CHECK constraint on bookings
	// makes sure), so counting bytes, as len does, is counting digits. The
	// guard only stops a broken row from crashing the request: slicing before
	// the start of a string panics in Go.
	if len(phone) < 4 {
		return "••••••"
	}
	return "••••••" + phone[len(phone)-4:]
}
