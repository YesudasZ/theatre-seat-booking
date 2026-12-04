package httpapi

import (
	"log/slog"
	"net/http"
	"time"
)

// statusRecorder remembers the status code a handler sends, so the request
// log can report it. Embedding http.ResponseWriter passes every other method
// through unchanged.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (recorder *statusRecorder) WriteHeader(status int) {
	recorder.status = status
	recorder.ResponseWriter.WriteHeader(status)
}

// logRequests writes one log line per request: method, path, status, duration.
func logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		// 200 until the handler says otherwise: a handler that only writes a
		// body never calls WriteHeader, and Go then sends 200.
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		slog.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", recorder.status,
			"duration", time.Since(started).Round(time.Microsecond),
		)
	})
}

// recoverPanics turns a panic in a handler into a logged error and a generic
// 500, instead of a dropped connection. The server keeps running either way
// (net/http recovers panics itself), but the client would get no answer.
func recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			recovered := recover()
			if recovered == nil {
				return
			}
			// http.ErrAbortHandler is how a handler deliberately stops a
			// response; it is not a bug and must keep its meaning.
			if recovered == http.ErrAbortHandler {
				panic(recovered)
			}
			slog.Error("handler panicked", "method", r.Method, "path", r.URL.Path, "panic", recovered)
			writeErrorBody(w, http.StatusInternalServerError, codeInternalError, "Something went wrong on our side. Please try again.")
		}()
		next.ServeHTTP(w, r)
	})
}
