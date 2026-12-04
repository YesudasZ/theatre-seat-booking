package booking

import (
	"maps"
	"strings"
	"testing"
	"time"
)

// The tests in this file need no database, so they always run, also when
// TEST_DATABASE_URL is not set.

func TestNormalisePhone(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		wantPhone string
		wantOK    bool
	}{
		{"ten digits", "9876543210", "9876543210", true},
		{"country code with a space and a dash", "+91 98765-43210", "9876543210", true},
		{"country code without spaces", "+919876543210", "9876543210", true},
		{"country code without the plus", "919876543210", "9876543210", true},
		{"leading zero", "09876543210", "9876543210", true},
		{"brackets", "(98765) 43210", "9876543210", true},
		{"dots", "98765.43210", "9876543210", true},
		{"spaces around", "  98765 43210  ", "9876543210", true},
		{"first digit 6", "6123456789", "6123456789", true},
		{"ten digits that start with 91", "9123456789", "9123456789", true},
		{"country code before a number that starts with 91", "+91 91234 56789", "9123456789", true},

		{"too short", "12345", "", false},
		{"first digit 5", "5876543210", "", false},
		{"ten digits that start with 0", "0987654321", "", false},
		{"eleven digits without a leading zero", "98765432101", "", false},
		{"too long", "98765432101234", "", false},
		{"letters", "98765abcde", "", false},
		{"words", "call me", "", false},
		{"empty", "", "", false},
		{"only separators", " - . ( ) ", "", false},
		{"plus without 91", "+9876543210", "", false},
		{"only one prefix is removed", "+91 09876543210", "", false},
		{"digits of another script", "९८७६५४३२१०", "", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			phone, ok := NormalisePhone(test.input)
			if phone != test.wantPhone || ok != test.wantOK {
				t.Errorf("NormalisePhone(%q) = %q, %v; want %q, %v",
					test.input, phone, ok, test.wantPhone, test.wantOK)
			}
		})
	}
}

func TestValidateName(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantName string
		wantOK   bool
	}{
		{"plain name", "Asha Nair", "Asha Nair", true},
		{"spaces around are trimmed", "  Asha Nair  ", "Asha Nair", true},
		{"newline at the end is trimmed", "Asha Nair\n", "Asha Nair", true},
		{"two characters", "Al", "Al", true},
		{"80 characters", strings.Repeat("a", 80), strings.Repeat("a", 80), true},
		{"Malayalam", "അനിൽ കുമാർ", "അനിൽ കുമാർ", true},
		{"Hindi", "आशा नायर", "आशा नायर", true},
		{"emoji", "Asha 🎬", "Asha 🎬", true},
		// Woman, zero width joiner, laptop: one emoji made of three
		// characters. The joiner is a format character, not a control
		// character, so it is allowed.
		{"emoji with a zero width joiner", "Asha \U0001F469\U0000200D\U0001F4BB", "Asha \U0001F469\U0000200D\U0001F4BB", true},
		// 240 bytes: a check that counted bytes would refuse this name.
		{"80 Malayalam letters", strings.Repeat("അ", 80), strings.Repeat("അ", 80), true},

		{"empty", "", "", false},
		{"only spaces", "     ", "", false},
		{"one character", "A", "", false},
		{"one character between spaces", "  A  ", "", false},
		// 4 bytes: a check that counted bytes would accept this name.
		{"one emoji", "🎬", "", false},
		{"81 characters", strings.Repeat("a", 81), "", false},
		{"81 Malayalam letters", strings.Repeat("അ", 81), "", false},
		{"tab inside", "Asha\tNair", "", false},
		{"newline inside", "Asha\nNair", "", false},
		{"NUL character", "Asha\x00Nair", "", false},
		{"DEL character", "Asha\x7fNair", "", false},
		{"control character outside ASCII", "Asha\u009bNair", "", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			name, ok := ValidateName(test.input)
			if name != test.wantName || ok != test.wantOK {
				t.Errorf("ValidateName(%q) = %q, %v; want %q, %v",
					test.input, name, ok, test.wantName, test.wantOK)
			}
		})
	}
}

func TestValidHoldID(t *testing.T) {
	tests := []struct {
		name   string
		holdID string
		want   bool
	}{
		{"lower case", "0d6f3a52-8c1e-4b7a-9f2d-1e2b3c4d5e6f", true},
		{"upper case", "0D6F3A52-8C1E-4B7A-9F2D-1E2B3C4D5E6F", true},
		{"mixed case", "0d6F3a52-8C1e-4b7A-9f2D-1e2B3c4D5e6F", true},
		{"all zeros", "00000000-0000-0000-0000-000000000000", true},

		{"empty", "", false},
		{"a word", "abc", false},
		{"a number", "42", false},
		// PostgreSQL would read the next three forms as UUIDs, but the API
		// never hands them out.
		{"no dashes", "0d6f3a528c1e4b7a9f2d1e2b3c4d5e6f", false},
		{"braces", "{0d6f3a52-8c1e-4b7a-9f2d-1e2b3c4d5e6f}", false},
		{"upper case without dashes", "0D6F3A528C1E4B7A9F2D1E2B3C4D5E6F", false},
		{"one digit short", "0d6f3a5-8c1e-4b7a-9f2d-1e2b3c4d5e6f", false},
		{"one digit too many", "0d6f3a52-8c1e-4b7a-9f2d-1e2b3c4d5e6f0", false},
		{"dash in the wrong place", "0d6f3a5-28c1e-4b7a-9f2d-1e2b3c4d5e6f", false},
		{"not hexadecimal", "0d6f3a52-8c1e-4b7a-9f2d-1e2b3c4d5e6g", false},
		{"trailing newline", "0d6f3a52-8c1e-4b7a-9f2d-1e2b3c4d5e6f\n", false},
		{"space in front", " 0d6f3a52-8c1e-4b7a-9f2d-1e2b3c4d5e6f", false},
		{"SQL", "' OR '1'='1", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := ValidHoldID(test.holdID)
			if got != test.want {
				t.Errorf("ValidHoldID(%q) = %v; want %v", test.holdID, got, test.want)
			}
		})
	}
}

func TestValidateSeatIDs(t *testing.T) {
	tests := []struct {
		name     string
		seatIDs  []int64
		maxSeats int
		wantCode string // "" means no error
	}{
		{"one seat", []int64{5}, 10, ""},
		{"exactly the limit", []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, 10, ""},
		// Whether a seat exists is for the database to say.
		{"seats that may not exist", []int64{0, -1, 999999}, 10, ""},

		{"no list", nil, 10, CodeNoSeats},
		{"empty list", []int64{}, 10, CodeNoSeats},
		{"one over the limit", []int64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}, 10, CodeTooManySeats},
		{"the limit comes from the argument", []int64{1, 2, 3, 4, 5}, 4, CodeTooManySeats},
		{"same seat twice in a row", []int64{5, 5}, 10, CodeDuplicateSeats},
		{"same seat twice, apart", []int64{5, 6, 7, 5}, 10, CodeDuplicateSeats},
		{"too many is reported before duplicates", []int64{5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5}, 10, CodeTooManySeats},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := ValidateSeatIDs(test.seatIDs, test.maxSeats)
			if test.wantCode == "" {
				if err != nil {
					t.Errorf("ValidateSeatIDs(%v, %d) = %v; want no error", test.seatIDs, test.maxSeats, err)
				}
				return
			}
			if codeOf(err) != test.wantCode {
				t.Errorf("ValidateSeatIDs(%v, %d) = %v; want %s", test.seatIDs, test.maxSeats, err, test.wantCode)
			}
		})
	}
}

func TestValidateShowInput(t *testing.T) {
	const goodTitle = "Paper Boats"
	const goodStart = "2026-12-05T18:30:00+05:30"
	const goodDuration = 150

	tests := []struct {
		name       string
		title      string
		startsAt   string
		duration   int
		wantFields map[string]string // nil means the input is valid
	}{
		{"valid", goodTitle, goodStart, goodDuration, nil},
		{"fractional seconds in UTC, as JavaScript writes them", goodTitle, "2026-12-05T13:00:00.000Z", goodDuration, nil},
		// The database clock decides later whether the start is in the future.
		{"start in the past", goodTitle, "2000-01-01T10:00:00+05:30", goodDuration, nil},
		{"one character title", "X", goodStart, goodDuration, nil},
		{"120 character title", strings.Repeat("a", 120), goodStart, goodDuration, nil},
		{"120 Malayalam letters", strings.Repeat("അ", 120), goodStart, goodDuration, nil},
		{"spaces around a 120 character title", "  " + strings.Repeat("a", 120) + "  ", goodStart, goodDuration, nil},
		{"duration 30", goodTitle, goodStart, 30, nil},
		{"duration 300", goodTitle, goodStart, 300, nil},

		{"empty title", "", goodStart, goodDuration, map[string]string{"movie_title": fieldMovieTitle}},
		{"title of only spaces", "   ", goodStart, goodDuration, map[string]string{"movie_title": fieldMovieTitle}},
		{"121 character title", strings.Repeat("a", 121), goodStart, goodDuration, map[string]string{"movie_title": fieldMovieTitle}},
		// PostgreSQL cannot store a NUL character; without this rule it would be a 500.
		{"title with a NUL character", "Paper\x00Boats", goodStart, goodDuration, map[string]string{"movie_title": fieldMovieTitle}},
		{"title with a line break", "Paper\nBoats", goodStart, goodDuration, map[string]string{"movie_title": fieldMovieTitle}},
		{"duration 29", goodTitle, goodStart, 29, map[string]string{"duration_minutes": fieldDuration}},
		{"duration 301", goodTitle, goodStart, 301, map[string]string{"duration_minutes": fieldDuration}},
		{"duration 0", goodTitle, goodStart, 0, map[string]string{"duration_minutes": fieldDuration}},
		{"negative duration", goodTitle, goodStart, -150, map[string]string{"duration_minutes": fieldDuration}},
		{"empty start", goodTitle, "", goodDuration, map[string]string{"starts_at": fieldStartsAtInvalid}},
		{"start in words", goodTitle, "tomorrow evening", goodDuration, map[string]string{"starts_at": fieldStartsAtInvalid}},
		{"start without seconds or offset", goodTitle, "2026-12-05T18:30", goodDuration, map[string]string{"starts_at": fieldStartsAtInvalid}},
		{"start without offset", goodTitle, "2026-12-05T18:30:00", goodDuration, map[string]string{"starts_at": fieldStartsAtInvalid}},
		{"space instead of T", goodTitle, "2026-12-05 18:30:00+05:30", goodDuration, map[string]string{"starts_at": fieldStartsAtInvalid}},
		{"month 13", goodTitle, "2026-13-05T18:30:00+05:30", goodDuration, map[string]string{"starts_at": fieldStartsAtInvalid}},
		{"30 February", goodTitle, "2026-02-30T18:30:00+05:30", goodDuration, map[string]string{"starts_at": fieldStartsAtInvalid}},
		// The show would end in the year 10000, which JSON cannot write.
		{"ends after the year 9999", goodTitle, "9999-12-31T23:00:00Z", goodDuration, map[string]string{"starts_at": fieldStartsAtInvalid}},
		{"ends just before the year 10000", goodTitle, "9999-12-31T20:00:00Z", goodDuration, nil},
		{"every field wrong at once", "  ", "next Friday", 0, map[string]string{
			"movie_title":      fieldMovieTitle,
			"duration_minutes": fieldDuration,
			"starts_at":        fieldStartsAtInvalid,
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			input := ShowInput{
				TheatreID:       1,
				MovieTitle:      test.title,
				StartsAt:        test.startsAt,
				DurationMinutes: test.duration,
			}
			startsAt, err := ValidateShowInput(input)

			if test.wantFields == nil {
				if err != nil {
					t.Errorf("ValidateShowInput(%+v) = %v; want no error", input, err)
				}
				return
			}

			bookingError, ok := AsError(err)
			if !ok || bookingError.Code != CodeValidationFailed {
				t.Fatalf("ValidateShowInput(%+v) = %v; want %s", input, err, CodeValidationFailed)
			}
			if !maps.Equal(bookingError.Fields, test.wantFields) {
				t.Errorf("fields = %v; want %v", bookingError.Fields, test.wantFields)
			}
			if !startsAt.IsZero() {
				t.Errorf("startsAt = %v; want the zero time together with an error", startsAt)
			}
		})
	}
}

func TestValidReference(t *testing.T) {
	tests := []struct {
		name      string
		reference string
		want      bool
	}{
		{"a reference as the API hands them out", "BK-7Q4X2M", true},
		{"every character of the alphabet is allowed", "BK-23HJNP", true},
		{"lower case", "bk-7q4x2m", false},
		{"the letter O, never used", "BK-7Q4X2O", false},
		{"the digit 1, never used", "BK-7Q4X21", false},
		{"five characters", "BK-7Q4X2", false},
		{"seven characters", "BK-7Q4X2MM", false},
		{"no prefix", "7Q4X2M", false},
		{"empty", "", false},
		// PostgreSQL refuses a NUL character with an error; it must be "not found".
		{"a NUL character", "BK-7Q4\x002M", false},
		{"a line break after a good reference", "BK-7Q4X2M\n", false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := ValidReference(test.reference); got != test.want {
				t.Errorf("ValidReference(%q) = %v; want %v", test.reference, got, test.want)
			}
		})
	}
}

func TestValidateShowInputReturnsStartTime(t *testing.T) {
	input := ShowInput{
		TheatreID:       1,
		MovieTitle:      "Paper Boats",
		StartsAt:        "2026-12-05T18:30:00+05:30",
		DurationMinutes: 150,
	}
	startsAt, err := ValidateShowInput(input)
	if err != nil {
		t.Fatalf("ValidateShowInput: %v", err)
	}

	// 18:30 in India (UTC+05:30) is 13:00 UTC. Equal compares the moment, not
	// the time zone the value is written in.
	want := time.Date(2026, time.December, 5, 13, 0, 0, 0, time.UTC)
	if !startsAt.Equal(want) {
		t.Errorf("startsAt = %v; want %v", startsAt, want)
	}
}
