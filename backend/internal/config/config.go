// Package config reads the settings of the API from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config holds every setting of the API. Each one has a default, so no
// variable is required. The default DatabaseURL expects PostgreSQL on
// localhost:5432; Docker Compose always sets its own URL.
type Config struct {
	// DatabaseURL contains the database password, so it must never be logged.
	DatabaseURL        string
	HTTPPort           string
	HoldSeconds        int
	MaxSeatsPerBooking int
	// AppTimezone stays plain text on purpose: it is only handed to PostgreSQL
	// as a query parameter, and PostgreSQL does the time zone work. The Go code
	// therefore needs no time zone data of its own.
	AppTimezone  string
	SeedDemoData bool
}

// Load reads the settings from the environment. A variable that is unset or
// empty gets its default. A number or switch that cannot be read is an error,
// so that typing mistake stops the server at start-up. The three text settings
// are not checked here: a wrong value shows up where it is used (pgx for the
// URL, the HTTP server for the port, PostgreSQL for the time zone).
func Load() (Config, error) {
	holdSeconds, err := positiveIntFromEnv("HOLD_SECONDS", 300)
	if err != nil {
		return Config{}, err
	}
	maxSeatsPerBooking, err := positiveIntFromEnv("MAX_SEATS_PER_BOOKING", 10)
	if err != nil {
		return Config{}, err
	}
	seedDemoData, err := boolFromEnv("SEED_DEMO_DATA", true)
	if err != nil {
		return Config{}, err
	}

	settings := Config{
		DatabaseURL:        stringFromEnv("DATABASE_URL", "postgres://matinee:matinee@localhost:5432/matinee?sslmode=disable"),
		HTTPPort:           stringFromEnv("HTTP_PORT", "8080"),
		HoldSeconds:        holdSeconds,
		MaxSeatsPerBooking: maxSeatsPerBooking,
		AppTimezone:        stringFromEnv("APP_TIMEZONE", "Asia/Kolkata"),
		SeedDemoData:       seedDemoData,
	}
	return settings, nil
}

// stringFromEnv returns the environment variable called name, or defaultValue
// when that variable is unset or empty.
func stringFromEnv(name string, defaultValue string) string {
	value := os.Getenv(name)
	if value == "" {
		return defaultValue
	}
	return value
}

// positiveIntFromEnv reads a whole number greater than 0.
func positiveIntFromEnv(name string, defaultValue int) (int, error) {
	value := os.Getenv(name)
	if value == "" {
		return defaultValue, nil
	}
	number, err := strconv.Atoi(value)
	if err != nil {
		// The wrapped strconv error quotes the value and says what is wrong
		// with it: "invalid syntax" or "value out of range".
		return 0, fmt.Errorf("%s must be a whole number: %w", name, err)
	}
	if number <= 0 {
		return 0, fmt.Errorf("%s must be greater than 0, but it is %d", name, number)
	}
	return number, nil
}

// boolFromEnv reads a switch. It accepts what strconv.ParseBool accepts:
// 1, t, true, 0, f, false, and the same words with capital letters.
func boolFromEnv(name string, defaultValue bool) (bool, error) {
	value := os.Getenv(name)
	if value == "" {
		return defaultValue, nil
	}
	enabled, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false: %w", name, err)
	}
	return enabled, nil
}
