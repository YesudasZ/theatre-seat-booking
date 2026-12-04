// Package httpapi is the HTTP layer of the API: it decodes requests, calls the
// booking package, and encodes the answers. Every rule and every SQL statement
// lives in booking; nothing here talks to the database.
package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"matinee/internal/booking"
)

// Error codes that come from the HTTP layer itself, not from a booking rule.
const (
	codeBadRequest       = "BAD_REQUEST"
	codeNotFound         = "NOT_FOUND"
	codeMethodNotAllowed = "METHOD_NOT_ALLOWED"
	codeInternalError    = "INTERNAL_ERROR"
)

// maxBodyBytes is the largest request body the API reads. Every real request
// is a few hundred bytes; the limit stops a client from making the server read
// an endless body.
const maxBodyBytes = 1 << 20 // 1 MB

// errorBody is the JSON every non-2xx answer carries: {"error": {...}}.
type errorBody struct {
	Error errorDetails `json:"error"`
}

type errorDetails struct {
	Code     string                 `json:"code"`
	Message  string                 `json:"message"`
	Seats    []booking.SeatConflict `json:"seats,omitempty"`
	Fields   map[string]string      `json:"fields,omitempty"`
	Overlaps *booking.Overlap       `json:"overlaps,omitempty"`
}

// writeJSON sends a value as JSON with the given status code.
func writeJSON(w http.ResponseWriter, status int, value any) {
	// The header must be set before WriteHeader, which sends all headers.
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	err := json.NewEncoder(w).Encode(value)
	if err != nil {
		// The status is already sent, so a failure here can only be logged.
		slog.Warn("write response", "error", err)
	}
}

// writeError turns an error from the booking package into the API's answer.
// A broken booking rule gets its own status code and message. Anything else is
// unexpected (a lost connection, a bug): its cause goes to the log only, and
// the client gets a generic 500, so no SQL or internal detail ever leaks.
func writeError(w http.ResponseWriter, r *http.Request, err error) {
	bookingError, ok := booking.AsError(err)
	if !ok {
		slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		writeErrorBody(w, http.StatusInternalServerError, codeInternalError, "Something went wrong on our side. Please try again.")
		return
	}
	status := statusFor(bookingError.Code)
	// A code without a row in statusFor is a bug in that table: it is logged
	// and answered like any other unexpected error, without its own message.
	if status == http.StatusInternalServerError {
		slog.Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		writeErrorBody(w, http.StatusInternalServerError, codeInternalError, "Something went wrong on our side. Please try again.")
		return
	}
	writeJSON(w, status, errorBody{Error: errorDetails{
		Code:     bookingError.Code,
		Message:  bookingError.Message,
		Seats:    bookingError.Seats,
		Fields:   bookingError.Fields,
		Overlaps: bookingError.Overlaps,
	}})
}

// writeErrorBody sends one of the HTTP layer's own errors.
func writeErrorBody(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorBody{Error: errorDetails{Code: code, Message: message}})
}

// writeBadRequest answers a request that is not well-formed.
func writeBadRequest(w http.ResponseWriter) {
	writeErrorBody(w, http.StatusBadRequest, codeBadRequest, "Something went wrong with that request. Please try again.")
}

// statusFor is the one table that maps a booking error code to an HTTP status.
//
//	404: the thing does not exist (or is not yours: a wrong phone gets 404 too)
//	409: the request is fine, but the current state of a seat, show or booking forbids it
//	410: the hold existed and is gone for good
//	422: the request is well-formed, but its values break a rule
func statusFor(code string) int {
	switch code {
	case booking.CodeTheatreNotFound, booking.CodeShowNotFound, booking.CodeHoldNotFound, booking.CodeBookingNotFound:
		return http.StatusNotFound
	case booking.CodeSeatsUnavailable, booking.CodeShowStarted, booking.CodeAlreadyCancelled,
		booking.CodeShowOverlap, booking.CodeHoldAlreadyConfirmed:
		return http.StatusConflict
	case booking.CodeHoldExpired:
		return http.StatusGone
	case booking.CodeValidationFailed, booking.CodeNoSeats, booking.CodeTooManySeats,
		booking.CodeDuplicateSeats, booking.CodeInvalidSeats:
		return http.StatusUnprocessableEntity
	default:
		// A code without a row here is a bug in this table, so it is treated
		// like any other unexpected error.
		return http.StatusInternalServerError
	}
}

// decodeJSON reads the request body into destination. It refuses a body over
// 1 MB, a field the API does not know, and anything after the first JSON value,
// so a typo in a field name is an error instead of a silently ignored field.
func decodeJSON(w http.ResponseWriter, r *http.Request, destination any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	err := decoder.Decode(destination)
	if err != nil {
		return fmt.Errorf("decode request body: %w", err)
	}
	// A second Decode must find the end of the body: {"a":1}{"b":2} is two
	// values, not one request.
	err = decoder.Decode(&struct{}{})
	if !errors.Is(err, io.EOF) {
		return errors.New("request body holds more than one JSON value")
	}
	return nil
}

// pathID reads a numeric id from the path, for example {showID} in
// /api/shows/{showID}. ok is false when it is not a positive whole number.
func pathID(r *http.Request, name string) (id int64, ok bool) {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}
