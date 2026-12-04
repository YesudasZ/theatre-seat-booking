// Command server starts the Matinee HTTP API.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"matinee/internal/booking"
	"matinee/internal/config"
	"matinee/internal/database"
	"matinee/internal/httpapi"
	"matinee/internal/seed"
)

const (
	// How long requests that are already running may take to finish once the
	// server was asked to stop. It is shorter than the 10 seconds Docker waits
	// after SIGTERM before it kills the container, so the server can still log
	// the problem and exit by itself when a request does not finish in time.
	shutdownTimeout = 8 * time.Second
	// How long the health check waits for the database. Without a limit, one
	// health request could hang for as long as the database stays silent.
	healthPingTimeout = 2 * time.Second
)

// main only reports how run ended. os.Exit ends the process at once and skips
// every deferred call, so all the work and all the clean-up live in run.
func main() {
	err := run()
	if err != nil {
		slog.Error("server stopped with an error", "error", err)
		os.Exit(1)
	}
	slog.Info("server stopped")
}

// run wires the server together and blocks until it has stopped:
// settings, database (connect, check the time zone, migrate, seed), routes,
// serve, graceful shutdown.
func run() error {
	settings, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	// ctx is cancelled when the process is asked to stop. SIGINT is Ctrl+C in a
	// terminal; SIGTERM is what "docker compose stop" sends. Without this, Go
	// would end the process immediately and cut off requests that are running.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := database.Connect(ctx, settings.DatabaseURL)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	// defer runs pool.Close when run returns, whichever path it takes below.
	// On the normal path that is after Shutdown has let the running requests
	// finish, so they keep their database connections until the end.
	defer pool.Close()

	// The time zone is checked before anything else uses it, so a typing
	// mistake in APP_TIMEZONE stops the start-up here with its own message.
	err = database.CheckTimezone(ctx, pool, settings.AppTimezone)
	if err != nil {
		return fmt.Errorf("check time zone: %w", err)
	}

	// The API creates its own tables when it starts, so "docker compose up"
	// needs no separate step for the database schema.
	err = database.Migrate(ctx, pool)
	if err != nil {
		return fmt.Errorf("migrate database: %w", err)
	}

	// Every booking rule lives in the booking service. The seed uses it too,
	// so the demo bookings follow exactly the rules a user's booking does.
	service := booking.NewService(pool, booking.Settings{
		HoldSeconds:        settings.HoldSeconds,
		MaxSeatsPerBooking: settings.MaxSeatsPerBooking,
		Timezone:           settings.AppTimezone,
	})

	// The demo data comes after the migrations, because it needs the tables.
	if settings.SeedDemoData {
		err = seed.Seed(ctx, pool, service, settings.AppTimezone, settings.MaxSeatsPerBooking)
		if err != nil {
			return fmt.Errorf("seed demo data: %w", err)
		}
	} else {
		slog.Info("seed skipped: SEED_DEMO_DATA is switched off")
	}

	server := &http.Server{
		Addr:    ":" + settings.HTTPPort,
		Handler: httpapi.NewRouter(service, healthHandler(pool)),
		// Time limits, so a slow or stuck client cannot hold a connection open
		// for ever: reading the request headers, reading the whole request,
		// writing the answer, and an idle kept-alive connection between requests.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	// Logged just before ListenAndServe, because that call does not return while
	// the server runs. If the port cannot be opened, an error line follows at once.
	slog.Info("server listening", "address", server.Addr)

	// ListenAndServe blocks for as long as the server runs, so it gets its own
	// goroutine and hands its result back through a channel. The channel has
	// room for one value, so the goroutine can always deliver it and end, even
	// when nothing reads the value after a stop signal.
	serverStopped := make(chan error, 1)
	go func() {
		serverStopped <- server.ListenAndServe()
	}()

	// Wait here until one of two things happens.
	select {
	case serveError := <-serverStopped:
		// The server ended by itself, for example because the port is in use.
		return fmt.Errorf("http server: %w", serveError)
	case <-ctx.Done():
		// A stop signal arrived: go on to the graceful shutdown below.
	}

	// Stop catching the signals now. From here on a second Ctrl+C ends the
	// process at once instead of being ignored while Shutdown waits.
	stop()

	// Shutdown stops accepting new requests and waits for the running ones.
	// It needs a fresh context: ctx is already cancelled and would end the
	// wait immediately. The timeout keeps one stuck request from blocking the
	// exit forever.
	shutdownContext, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	err = server.Shutdown(shutdownContext)
	if err != nil {
		return fmt.Errorf("shut down http server: %w", err)
	}
	return nil
}

// healthResponse is the body of GET /api/health. A struct is used instead of a
// map because its fields are written in the order they are declared here. The
// keys of a map would be sorted by name, which puts "database" first.
type healthResponse struct {
	Status   string `json:"status"`
	Database string `json:"database"`
}

// healthHandler answers GET /api/health: can the API reach the database now?
func healthHandler(pool *pgxpool.Pool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// The limit is derived from the request context, so the ping also stops
		// when the client gives up before the two seconds are over.
		ctx, cancel := context.WithTimeout(r.Context(), healthPingTimeout)
		defer cancel()

		statusCode := http.StatusOK
		response := healthResponse{Status: "ok", Database: "ok"}
		err := pool.Ping(ctx)
		if err != nil {
			// The cause goes to the log only. The client just learns that the
			// database is unreachable, not why: the cause can name internal hosts.
			slog.Error("health check: database did not answer", "error", err)
			statusCode = http.StatusServiceUnavailable
			response = healthResponse{Status: "unavailable", Database: "unreachable"}
		}

		// The header must be set before WriteHeader, which sends all headers.
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(statusCode)
		err = json.NewEncoder(w).Encode(response)
		if err != nil {
			// The status is already sent, so a failure here can only be logged.
			slog.Warn("health check: write response", "error", err)
		}
	}
}
