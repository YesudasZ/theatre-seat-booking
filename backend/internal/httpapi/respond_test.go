package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"matinee/internal/booking"
)

// These tests need no database and no server. They call the response helpers
// and the router directly and read what was written from an
// httptest.ResponseRecorder.
//
// Error codes are written out as text instead of using the booking constants:
// the text is what clients rely on, so changing it must break a test.

func TestStatusFor_EveryBookingCode_AnswersItsDocumentedStatus(t *testing.T) {
	tests := []struct {
		code string
		want int
	}{
		{"THEATRE_NOT_FOUND", http.StatusNotFound},
		{"SHOW_NOT_FOUND", http.StatusNotFound},
		{"HOLD_NOT_FOUND", http.StatusNotFound},
		{"BOOKING_NOT_FOUND", http.StatusNotFound},
		{"SEATS_UNAVAILABLE", http.StatusConflict},
		{"SHOW_STARTED", http.StatusConflict},
		{"ALREADY_CANCELLED", http.StatusConflict},
		{"SHOW_OVERLAP", http.StatusConflict},
		{"HOLD_ALREADY_CONFIRMED", http.StatusConflict},
		{"HOLD_EXPIRED", http.StatusGone},
		{"VALIDATION_FAILED", http.StatusUnprocessableEntity},
		{"NO_SEATS", http.StatusUnprocessableEntity},
		{"TOO_MANY_SEATS", http.StatusUnprocessableEntity},
		{"DUPLICATE_SEATS", http.StatusUnprocessableEntity},
		{"INVALID_SEATS", http.StatusUnprocessableEntity},
	}
	for _, test := range tests {
		t.Run(test.code, func(t *testing.T) {
			got := statusFor(test.code)
			if got != test.want {
				t.Errorf("%s answers %d, want %d", test.code, got, test.want)
			}
		})
	}
}

func TestStatusFor_CodeWithoutARow_Answers500(t *testing.T) {
	// A code missing from the table can only come from a bug, and a bug is a
	// 500. Codes are exact text, so the lower-case spelling is unknown too.
	for _, code := range []string{"", "SOMETHING_NEW", "hold_not_found"} {
		got := statusFor(code)
		if got != http.StatusInternalServerError {
			t.Errorf("%q answers %d, want 500", code, got)
		}
	}
}

func TestWriteError_BookingError_AnswersItsStatusCodeAndMessage(t *testing.T) {
	tests := []struct {
		name        string
		err         error
		wantStatus  int
		wantCode    string
		wantMessage string
	}{
		{
			name:        "something that does not exist",
			err:         &booking.Error{Code: "BOOKING_NOT_FOUND", Message: "No booking matches that reference and phone number."},
			wantStatus:  http.StatusNotFound,
			wantCode:    "BOOKING_NOT_FOUND",
			wantMessage: "No booking matches that reference and phone number.",
		},
		{
			name:        "a state that forbids the request",
			err:         &booking.Error{Code: "ALREADY_CANCELLED", Message: "This booking was already cancelled."},
			wantStatus:  http.StatusConflict,
			wantCode:    "ALREADY_CANCELLED",
			wantMessage: "This booking was already cancelled.",
		},
		{
			name:        "a hold that is gone for good",
			err:         &booking.Error{Code: "HOLD_EXPIRED", Message: "Your hold ended before the booking was confirmed."},
			wantStatus:  http.StatusGone,
			wantCode:    "HOLD_EXPIRED",
			wantMessage: "Your hold ended before the booking was confirmed.",
		},
		{
			name:        "values that break a rule",
			err:         &booking.Error{Code: "NO_SEATS", Message: "Select at least one seat."},
			wantStatus:  http.StatusUnprocessableEntity,
			wantCode:    "NO_SEATS",
			wantMessage: "Select at least one seat.",
		},
		{
			// Booking functions may add context with %w; the rule must still
			// be recognised under it.
			name:        "a booking error wrapped with context",
			err:         fmt.Errorf("confirm hold: %w", &booking.Error{Code: "SHOW_STARTED", Message: "This show has already started."}),
			wantStatus:  http.StatusConflict,
			wantCode:    "SHOW_STARTED",
			wantMessage: "This show has already started.",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			writeError(recorder, httptest.NewRequest(http.MethodPost, "/api/bookings", nil), test.err)

			if recorder.Code != test.wantStatus {
				t.Errorf("the status is %d, want %d", recorder.Code, test.wantStatus)
			}
			checkJSONContentType(t, recorder)
			object := readErrorObject(t, recorder)
			code := textField(t, object, "code")
			if code != test.wantCode {
				t.Errorf("error.code is %q, want %q", code, test.wantCode)
			}
			message := textField(t, object, "message")
			if message != test.wantMessage {
				t.Errorf("error.message is %q, want %q", message, test.wantMessage)
			}
		})
	}
}

func TestWriteError_BookingError_SendsOnlyTheExtrasItCarries(t *testing.T) {
	startsAt := time.Date(2026, 12, 5, 13, 0, 0, 0, time.UTC)
	tests := []struct {
		name     string
		err      *booking.Error
		wantKeys []string // in alphabetical order
	}{
		{
			name:     "no extras",
			err:      &booking.Error{Code: "HOLD_NOT_FOUND", Message: "We couldn't find that checkout session."},
			wantKeys: []string{"code", "message"},
		},
		{
			name: "seats",
			err: &booking.Error{
				Code:    "SEATS_UNAVAILABLE",
				Message: "Some of the seats you picked are no longer available.",
				Seats:   []booking.SeatConflict{{ID: 105, Label: "A5", Status: "booked"}},
			},
			wantKeys: []string{"code", "message", "seats"},
		},
		{
			name: "fields",
			err: &booking.Error{
				Code:    "VALIDATION_FAILED",
				Message: "Some of the details are not valid.",
				Fields:  map[string]string{"phone": "Enter a valid 10-digit mobile number, e.g. 98765 43210."},
			},
			wantKeys: []string{"code", "fields", "message"},
		},
		{
			name: "overlaps",
			err: &booking.Error{
				Code:     "SHOW_OVERLAP",
				Message:  "This overlaps with Paper Boats in this theatre.",
				Overlaps: &booking.Overlap{MovieTitle: "Paper Boats", StartsAt: startsAt, EndsAt: startsAt.Add(150 * time.Minute)},
			},
			wantKeys: []string{"code", "message", "overlaps"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			writeError(recorder, httptest.NewRequest(http.MethodPost, "/api/shows/12/holds", nil), test.err)

			object := readErrorObject(t, recorder)
			gotKeys := slices.Sorted(maps.Keys(object))
			if !slices.Equal(gotKeys, test.wantKeys) {
				t.Errorf("the error object has the keys %v, want %v\nbody: %s", gotKeys, test.wantKeys, recorder.Body.String())
			}
		})
	}
}

func TestWriteError_SeatsUnavailable_ListsEachSeatWithItsLabelAndStatus(t *testing.T) {
	// The seat page names the taken seats ("Seat A5 was just taken") and tells
	// a held seat from a booked one, so every entry needs its label and status.
	type seat struct {
		ID     int64  `json:"id"`
		Label  string `json:"label"`
		Status string `json:"status"`
	}
	err := &booking.Error{
		Code:    "SEATS_UNAVAILABLE",
		Message: "Some of the seats you picked are no longer available.",
		Seats: []booking.SeatConflict{
			{ID: 105, Label: "A5", Status: "booked"},
			{ID: 106, Label: "A6", Status: "held"},
		},
	}
	recorder := httptest.NewRecorder()
	writeError(recorder, httptest.NewRequest(http.MethodPost, "/api/shows/12/holds", nil), err)

	var seats []seat
	decodeRawField(t, readErrorObject(t, recorder), "seats", &seats)
	want := []seat{{ID: 105, Label: "A5", Status: "booked"}, {ID: 106, Label: "A6", Status: "held"}}
	if !slices.Equal(seats, want) {
		t.Errorf("error.seats is %+v, want %+v", seats, want)
	}
}

func TestWriteError_ValidationFailed_NamesEachWrongField(t *testing.T) {
	problems := map[string]string{
		"customer_name": "Enter your name (2–80 characters).",
		"phone":         "Enter a valid 10-digit mobile number, e.g. 98765 43210.",
	}
	err := &booking.Error{Code: "VALIDATION_FAILED", Message: "Some of the details are not valid.", Fields: problems}
	recorder := httptest.NewRecorder()
	writeError(recorder, httptest.NewRequest(http.MethodPost, "/api/bookings", nil), err)

	var fields map[string]string
	decodeRawField(t, readErrorObject(t, recorder), "fields", &fields)
	if !maps.Equal(fields, problems) {
		t.Errorf("error.fields is %v, want %v", fields, problems)
	}
}

func TestWriteError_ShowOverlap_NamesTheShowItClashesWith(t *testing.T) {
	startsAt := time.Date(2026, 12, 5, 13, 0, 0, 0, time.UTC)
	endsAt := startsAt.Add(150 * time.Minute)
	err := &booking.Error{
		Code:     "SHOW_OVERLAP",
		Message:  "This overlaps with Paper Boats in this theatre.",
		Overlaps: &booking.Overlap{MovieTitle: "Paper Boats", StartsAt: startsAt, EndsAt: endsAt},
	}
	recorder := httptest.NewRecorder()
	writeError(recorder, httptest.NewRequest(http.MethodPost, "/api/admin/shows", nil), err)

	var overlaps struct {
		MovieTitle string `json:"movie_title"`
		StartsAt   string `json:"starts_at"`
		EndsAt     string `json:"ends_at"`
	}
	decodeRawField(t, readErrorObject(t, recorder), "overlaps", &overlaps)
	if overlaps.MovieTitle != "Paper Boats" {
		t.Errorf("error.overlaps.movie_title is %q, want %q", overlaps.MovieTitle, "Paper Boats")
	}
	checkSameMoment(t, "error.overlaps.starts_at", overlaps.StartsAt, startsAt)
	checkSameMoment(t, "error.overlaps.ends_at", overlaps.EndsAt, endsAt)
}

func TestWriteError_UnexpectedError_Answers500WithoutItsCause(t *testing.T) {
	captureLogs(t)
	tests := []struct {
		name  string
		err   error
		leaks []string // pieces of the cause that must not reach the client
	}{
		{
			name:  "a database error",
			err:   errors.New(`ERROR: relation "bookings" does not exist (SQLSTATE 42P01)`),
			leaks: []string{"relation", "bookings", "SQLSTATE", "42P01"},
		},
		{
			name:  "a wrapped connection error",
			err:   fmt.Errorf("confirm hold: lock seats: %w", errors.New("read tcp 172.18.0.3:5432: connection reset by peer")),
			leaks: []string{"confirm hold", "lock seats", "172.18.0.3", "connection reset"},
		},
		{
			name:  "a timeout",
			err:   fmt.Errorf("list theatres: %w", context.DeadlineExceeded),
			leaks: []string{"list theatres", "deadline"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			writeError(recorder, httptest.NewRequest(http.MethodPost, "/api/bookings", nil), test.err)

			if recorder.Code != http.StatusInternalServerError {
				t.Errorf("the status is %d, want 500", recorder.Code)
			}
			checkJSONContentType(t, recorder)
			object := readErrorObject(t, recorder)
			gotKeys := slices.Sorted(maps.Keys(object))
			if !slices.Equal(gotKeys, []string{"code", "message"}) {
				t.Errorf("the error object has the keys %v, want only code and message", gotKeys)
			}
			code := textField(t, object, "code")
			if code != "INTERNAL_ERROR" {
				t.Errorf("error.code is %q, want INTERNAL_ERROR", code)
			}
			if textField(t, object, "message") == "" {
				t.Error("error.message is empty, want a message that is safe to show")
			}
			body := strings.ToLower(recorder.Body.String())
			for _, leak := range test.leaks {
				if strings.Contains(body, strings.ToLower(leak)) {
					t.Errorf("the body gives away %q from the cause: %s", leak, recorder.Body.String())
				}
			}
		})
	}
}

func TestWriteError_UnexpectedError_LogsItsCause(t *testing.T) {
	logs := captureLogs(t)
	cause := errors.New("read tcp 172.18.0.3:5432: connection reset by peer")

	writeError(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/api/bookings", nil), fmt.Errorf("confirm hold: %w", cause))

	if !strings.Contains(logs.String(), "connection reset by peer") {
		t.Errorf("the log does not name the cause; it holds:\n%s", logs.String())
	}
}

func TestWriteError_BookingCodeWithoutAStatus_AnswersAGeneric500AndLogsIt(t *testing.T) {
	logs := captureLogs(t)
	recorder := httptest.NewRecorder()
	unmapped := &booking.Error{Code: "SOME_NEW_CODE", Message: "a message that must not reach the client"}

	writeError(recorder, httptest.NewRequest(http.MethodGet, "/api/theatres", nil), unmapped)

	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("want status 500 for a code the status table does not know, got %d", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), `"code":"INTERNAL_ERROR"`) || strings.Contains(recorder.Body.String(), "must not reach") {
		t.Errorf("want the generic INTERNAL_ERROR body without the error's own message, got %s", recorder.Body.String())
	}
	if !strings.Contains(logs.String(), "SOME_NEW_CODE") {
		t.Errorf("the log does not name the unmapped code; it holds:\n%s", logs.String())
	}
}

func TestWriteBadRequest_AnswersBadRequestInTheEnvelope(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeBadRequest(recorder)

	if recorder.Code != http.StatusBadRequest {
		t.Errorf("the status is %d, want 400", recorder.Code)
	}
	checkJSONContentType(t, recorder)
	object := readErrorObject(t, recorder)
	code := textField(t, object, "code")
	if code != "BAD_REQUEST" {
		t.Errorf("error.code is %q, want BAD_REQUEST", code)
	}
	if textField(t, object, "message") == "" {
		t.Error("error.message is empty, want a message that is safe to show")
	}
}

func TestDecodeJSON_WellFormedBody_IsDecoded(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"compact", `{"seat_ids":[105,106]}`},
		{"with spaces and a final newline", "{ \"seat_ids\": [ 105, 106 ] }\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			seatIDs, err := decodeExampleHoldBody(test.body)
			if err != nil {
				t.Fatalf("%q was refused: %v", test.body, err)
			}
			if !slices.Equal(seatIDs, []int64{105, 106}) {
				t.Errorf("%q gave the seat ids %v, want [105 106]", test.body, seatIDs)
			}
		})
	}
}

func TestDecodeJSON_BodyThatIsNotOneKnownJSONValue_IsRefused(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"malformed JSON", `{bad`},
		{"a body cut off in the middle", `{"seat_ids": [105,`},
		{"an empty body", ``},
		{"a list instead of an object", `[105, 106]`},
		{"text where a list belongs", `{"seat_ids": "A5"}`},
		{"text inside the list", `{"seat_ids": ["105"]}`},
		{"a fraction", `{"seat_ids": [10.5]}`},
		{"a number too large for an id", `{"seat_ids": [9223372036854775808]}`},
		{"an unknown field", `{"seat_ids": [105], "seat_labels": ["A5"]}`},
		{"two JSON values", `{"seat_ids": [105]} {"seat_ids": [106]}`},
		{"text after the value", `{"seat_ids": [105]} thanks`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := decodeExampleHoldBody(test.body)
			if err == nil {
				t.Errorf("%q was accepted, want an error", test.body)
			}
		})
	}
}

func TestDecodeJSON_BodyJustUnderOneMegabyte_IsAccepted(t *testing.T) {
	// 1,000,000 bytes is under the limit whether a megabyte is counted as
	// 1,000,000 or as 1,048,576 bytes.
	seatIDs, err := decodeExampleHoldBody(paddedExampleHoldBody(1_000_000))
	if err != nil {
		t.Fatalf("a body of 1,000,000 bytes was refused: %v", err)
	}
	if !slices.Equal(seatIDs, []int64{105}) {
		t.Errorf("the padded body gave the seat ids %v, want [105]", seatIDs)
	}
}

func TestDecodeJSON_BodyOverOneMegabyte_IsRefused(t *testing.T) {
	// 1,048,577 bytes is over the limit however a megabyte is counted. The
	// body is otherwise valid, so its size is the only reason to refuse it.
	_, err := decodeExampleHoldBody(paddedExampleHoldBody(1<<20 + 1))
	if err == nil {
		t.Error("a body of 1,048,577 bytes was accepted, want an error")
	}
}

func TestPathID_PositiveWholeNumber_IsRead(t *testing.T) {
	tests := []struct {
		value string
		want  int64
	}{
		{"1", 1},
		{"42", 42},
		{"9223372036854775807", 9223372036854775807},
	}
	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/shows/x", nil)
			request.SetPathValue("showID", test.value)

			id, ok := pathID(request, "showID")
			if !ok || id != test.want {
				t.Errorf("pathID read %q as %d, %v; want %d, true", test.value, id, ok, test.want)
			}
		})
	}
}

func TestPathID_AnythingElse_IsRefused(t *testing.T) {
	// Ids start at 1, so 0 and negative numbers can never name anything.
	values := []string{"abc", "", "0", "-1", "4.2", "1e3", "12abc", " 42", "9223372036854775808"}
	for _, value := range values {
		t.Run(value, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/shows/x", nil)
			request.SetPathValue("showID", value)

			id, ok := pathID(request, "showID")
			if ok {
				t.Errorf("pathID accepted %q as %d, want it refused", value, id)
			}
		})
	}
}

func TestRouter_UnknownPathUnderAPI_AnswersJSON404(t *testing.T) {
	captureLogs(t)
	router := NewRouter(nil, http.NotFoundHandler())
	tests := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/"},
		{http.MethodGet, "/api/nope"},
		{http.MethodPost, "/api/nope"},
		{http.MethodGet, "/api/movies"},
		{http.MethodGet, "/api/admin"},
		{http.MethodGet, "/api/theatres/1/seats"},
		{http.MethodGet, "/api/shows/12/holds/7"},
		{http.MethodPost, "/api/bookings/BK-7Q4X2M/refund"},
	}
	for _, test := range tests {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			recorder := sendToRouter(router, test.method, test.path)

			if recorder.Code != http.StatusNotFound {
				t.Errorf("%s %s answered %d, want 404", test.method, test.path, recorder.Code)
			}
			checkJSONContentType(t, recorder)
			code := textField(t, readErrorObject(t, recorder), "code")
			if code != "NOT_FOUND" {
				t.Errorf("error.code is %q, want NOT_FOUND", code)
			}
		})
	}
}

func TestRouter_KnownPathWithAnotherMethod_AnswersJSON405WithAllow(t *testing.T) {
	captureLogs(t)
	router := NewRouter(nil, http.NotFoundHandler())
	tests := []struct {
		method      string
		path        string
		wantAllowed []string // the methods the API has for this path
	}{
		{http.MethodPost, "/api/health", []string{"GET"}},
		{http.MethodDelete, "/api/theatres", []string{"GET"}},
		{http.MethodOptions, "/api/theatres", []string{"GET"}},
		{http.MethodPost, "/api/theatres/1", []string{"GET"}},
		{http.MethodPut, "/api/theatres/1/shows", []string{"GET"}},
		{http.MethodDelete, "/api/shows/12", []string{"GET"}},
		{http.MethodGet, "/api/shows/12/holds", []string{"POST"}},
		{http.MethodPost, "/api/holds/0d6f3a52-8c1e-4b7a-9f2d-1e2b3c4d5e6f", []string{"GET", "DELETE"}},
		{http.MethodPut, "/api/bookings", []string{"GET", "POST"}},
		{http.MethodDelete, "/api/bookings/BK-7Q4X2M", []string{"GET"}},
		{http.MethodGet, "/api/bookings/BK-7Q4X2M/cancel", []string{"POST"}},
		{http.MethodPatch, "/api/admin/shows", []string{"GET", "POST"}},
	}
	for _, test := range tests {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			recorder := sendToRouter(router, test.method, test.path)

			if recorder.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s answered %d, want 405", test.method, test.path, recorder.Code)
			}
			checkJSONContentType(t, recorder)
			code := textField(t, readErrorObject(t, recorder), "code")
			if code != "METHOD_NOT_ALLOWED" {
				t.Errorf("error.code is %q, want METHOD_NOT_ALLOWED", code)
			}
			allow := recorder.Header().Get("Allow")
			allowed := methodsInAllowHeader(allow)
			for _, method := range test.wantAllowed {
				if !slices.Contains(allowed, method) {
					t.Errorf("the Allow header %q does not list %s", allow, method)
				}
			}
			if slices.Contains(allowed, test.method) {
				t.Errorf("the Allow header %q lists %s, the method that was just refused", allow, test.method)
			}
		})
	}
}

func TestRouter_GetHealth_ReachesTheHealthHandlerItIsGiven(t *testing.T) {
	captureLogs(t)
	reached := false
	health := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		w.WriteHeader(http.StatusOK)
	})

	recorder := sendToRouter(NewRouter(nil, health), http.MethodGet, "/api/health")

	if !reached {
		t.Fatalf("GET /api/health did not reach the health handler; the router answered %d %s", recorder.Code, recorder.Body.String())
	}
	if recorder.Code != http.StatusOK {
		t.Errorf("GET /api/health answered %d, want the health handler's 200", recorder.Code)
	}
}

func TestRouter_HandlerThatPanics_AnswersAGenericJSON500(t *testing.T) {
	logs := captureLogs(t)
	panicking := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic(`password authentication failed for user "matinee"`)
	})

	recorder := sendToRouter(NewRouter(nil, panicking), http.MethodGet, "/api/health")

	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("a panicking handler answered %d, want 500", recorder.Code)
	}
	checkJSONContentType(t, recorder)
	code := textField(t, readErrorObject(t, recorder), "code")
	if code != "INTERNAL_ERROR" {
		t.Errorf("error.code is %q, want INTERNAL_ERROR", code)
	}
	if strings.Contains(recorder.Body.String(), "password") {
		t.Errorf("the body gives away the panic: %s", recorder.Body.String())
	}
	if !strings.Contains(logs.String(), "password authentication failed") {
		t.Errorf("the log does not name the panic; it holds:\n%s", logs.String())
	}
}

// readErrorObject decodes an error answer and returns the object inside
// {"error": {...}}, one raw JSON value per key, so a test can check which keys
// are there as well as what they hold.
func readErrorObject(t *testing.T, recorder *httptest.ResponseRecorder) map[string]json.RawMessage {
	t.Helper()
	var envelope map[string]map[string]json.RawMessage
	err := json.Unmarshal(recorder.Body.Bytes(), &envelope)
	if err != nil {
		t.Fatalf("the body is not a JSON error envelope: %v\nbody: %s", err, recorder.Body.String())
	}
	object, ok := envelope["error"]
	if !ok || len(envelope) != 1 {
		t.Fatalf(`the body must hold one key, "error"; it is %s`, recorder.Body.String())
	}
	return object
}

// textField reads one text value of the error object, such as its "code".
func textField(t *testing.T, object map[string]json.RawMessage, key string) string {
	t.Helper()
	var text string
	err := json.Unmarshal(object[key], &text)
	if err != nil {
		t.Fatalf("error.%s is missing or not text: %v", key, err)
	}
	return text
}

// decodeRawField decodes one value of the error object, such as "seats",
// into destination.
func decodeRawField(t *testing.T, object map[string]json.RawMessage, key string, destination any) {
	t.Helper()
	err := json.Unmarshal(object[key], destination)
	if err != nil {
		t.Fatalf("error.%s cannot be read: %v", key, err)
	}
}

// checkJSONContentType fails the test when an answer is not marked as JSON.
func checkJSONContentType(t *testing.T, recorder *httptest.ResponseRecorder) {
	t.Helper()
	contentType := recorder.Header().Get("Content-Type")
	if !strings.HasPrefix(contentType, "application/json") {
		t.Errorf("Content-Type is %q, want application/json", contentType)
	}
}

// checkSameMoment fails the test when text is not an RFC 3339 time for the
// moment want.
func checkSameMoment(t *testing.T, name, text string, want time.Time) {
	t.Helper()
	got, err := time.Parse(time.RFC3339, text)
	if err != nil {
		t.Errorf("%s is %q, which is not an RFC 3339 time: %v", name, text, err)
		return
	}
	if !got.Equal(want) {
		t.Errorf("%s is %s, want %s", name, got, want)
	}
}

// captureLogs sends what the default slog logger writes during the test into
// a buffer, so a test can read it and the test output stays quiet. The
// previous logger is put back when the test ends.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	previous := slog.Default()
	var buffer bytes.Buffer
	slog.SetDefault(slog.New(slog.NewTextHandler(&buffer, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &buffer
}

// decodeExampleHoldBody runs decodeJSON on body the way a handler does, into
// the shape of a hold request: {"seat_ids": [...]}.
func decodeExampleHoldBody(body string) ([]int64, error) {
	var holdRequest struct {
		SeatIDs []int64 `json:"seat_ids"`
	}
	request := httptest.NewRequest(http.MethodPost, "/api/shows/12/holds", strings.NewReader(body))
	err := decodeJSON(httptest.NewRecorder(), request, &holdRequest)
	return holdRequest.SeatIDs, err
}

// paddedExampleHoldBody returns a valid hold request of exactly size bytes.
// The padding is spaces inside the object, so the decoder has to read every
// byte before the value ends.
func paddedExampleHoldBody(size int) string {
	start := `{"seat_ids": [105]`
	return start + strings.Repeat(" ", size-len(start)-1) + "}"
}

// sendToRouter sends one request without a body through router and returns
// what it answered.
func sendToRouter(router http.Handler, method, path string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(method, path, nil))
	return recorder
}

// methodsInAllowHeader splits an Allow header such as "GET, DELETE" into its
// methods.
func methodsInAllowHeader(allow string) []string {
	var methods []string
	for _, method := range strings.Split(allow, ",") {
		method = strings.TrimSpace(method)
		if method != "" {
			methods = append(methods, method)
		}
	}
	return methods
}
