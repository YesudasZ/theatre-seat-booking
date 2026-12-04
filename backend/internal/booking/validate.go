package booking

import (
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// NormalisePhone turns an Indian mobile number written in any common way
// ("+91 98765-43210", "09876543210") into its 10 digits. ok is false when the
// input is not such a number.
func NormalisePhone(input string) (phone string, ok bool) {
	// Spaces, dashes, dots and brackets only group the digits for the eye;
	// none of them is part of the number. NewReplacer takes (old, new) pairs,
	// so each of these characters is replaced with nothing.
	separators := strings.NewReplacer(" ", "", "-", "", ".", "", "(", "", ")", "")
	compact := separators.Replace(input)

	switch {
	case strings.HasPrefix(compact, "+91"):
		// +91 is India's country code.
		compact = strings.TrimPrefix(compact, "+91")
	case len(compact) == 12 && strings.HasPrefix(compact, "91"):
		// The country code without its plus, recognised only in a 12-digit
		// number: a 10-digit mobile number can itself start with 91.
		compact = strings.TrimPrefix(compact, "91")
	case len(compact) == 11 && strings.HasPrefix(compact, "0"):
		// 0 is India's trunk prefix, which many people write in front of a
		// mobile number.
		compact = strings.TrimPrefix(compact, "0")
	}

	// The same pattern as the CHECK constraint on bookings.phone, so a number
	// accepted here is never refused by the database: Indian mobile numbers
	// have ten digits and start with 6, 7, 8 or 9. The pattern is compiled on
	// each call; that takes microseconds and needs no package-level variable.
	mobileNumber := regexp.MustCompile(`^[6-9][0-9]{9}$`)
	if !mobileNumber.MatchString(compact) {
		return "", false
	}
	return compact, true
}

// ValidateName trims a customer's name and checks it: 2 to 80 characters, no
// control characters, any script. ok is false when the name is not usable.
func ValidateName(input string) (name string, ok bool) {
	// Spaces, tabs and newlines around a name are not part of it.
	trimmed := strings.TrimSpace(input)

	// Count characters, not bytes: in UTF-8 a Malayalam or Hindi letter takes
	// three bytes and most emoji four, so len(trimmed) would count too many.
	// PostgreSQL's char_length, which the CHECK constraint on
	// bookings.customer_name uses, also counts characters.
	length := utf8.RuneCountInString(trimmed)
	if length < 2 || length > 80 {
		return "", false
	}

	// Tabs, newlines and other control characters have no place in a name
	// shown on a ticket, and PostgreSQL cannot store the NUL character at all.
	for _, character := range trimmed {
		if unicode.IsControl(character) {
			return "", false
		}
	}
	return trimmed, true
}

// ValidHoldID reports whether holdID looks like a hold id (a UUID), so that
// text that cannot be one never reaches the database.
func ValidHoldID(holdID string) bool {
	// PostgreSQL answers text that is not a UUID with an error, which would
	// look like a failure of the server. Only the canonical form is accepted,
	// 8-4-4-4-12 hexadecimal digits, because that is how the API hands out
	// hold ids.
	uuidPattern := regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	return uuidPattern.MatchString(holdID)
}

// ValidReference reports whether reference looks like a booking reference
// ("BK-" and six characters of the reference alphabet). A reference comes from
// the address bar, so it can hold anything, even a NUL character, which
// PostgreSQL answers with an error. Anything else is simply not found.
func ValidReference(reference string) bool {
	referencePattern := regexp.MustCompile(`^BK-[` + referenceAlphabet + `]{6}$`)
	return referencePattern.MatchString(reference)
}

// ValidateSeatIDs checks a list of seats to hold before the database is
// asked: NO_SEATS, TOO_MANY_SEATS (more than maxSeats) or DUPLICATE_SEATS.
func ValidateSeatIDs(seatIDs []int64, maxSeats int) error {
	if len(seatIDs) == 0 {
		return noSeats()
	}
	// The length is checked before the list is searched for duplicates, so a
	// list that is too long is refused without being read.
	if len(seatIDs) > maxSeats {
		return tooManySeats(maxSeats)
	}

	// A repeated id matches only one row in the database, which would then
	// look like a request for a seat that does not exist. The map is the set
	// of ids seen so far.
	seen := map[int64]bool{}
	for _, seatID := range seatIDs {
		if seen[seatID] {
			return duplicateSeats()
		}
		seen[seatID] = true
	}

	// Whether every seat belongs to the show is checked by the database, when
	// the seats are locked.
	return nil
}

// ValidateShowInput checks an admin's new show before the database is asked
// and returns its start time. Problems are VALIDATION_FAILED with one entry
// per field. Whether the start is in the future is decided later, by the
// database clock.
func ValidateShowInput(input ShowInput) (startsAt time.Time, err error) {
	// Every problem is collected before answering, so the form can mark all
	// wrong fields at once instead of one per attempt.
	problems := map[string]string{}

	// Characters after trimming, the way the CHECK constraint on
	// shows.movie_title counts them. Control characters are refused as in a
	// name: PostgreSQL cannot store the NUL character at all, and would answer
	// with an error instead of a validation message.
	title := strings.TrimSpace(input.MovieTitle)
	titleLength := utf8.RuneCountInString(title)
	if titleLength < 1 || titleLength > 120 || strings.IndexFunc(title, unicode.IsControl) >= 0 {
		problems["movie_title"] = fieldMovieTitle
	}

	if input.DurationMinutes < 30 || input.DurationMinutes > 300 {
		problems["duration_minutes"] = fieldDuration
	}

	// RFC 3339 text always carries its offset ("+05:30" or "Z"), so it names
	// one exact moment whatever time zone the admin's browser is in.
	parsedStartsAt, parseError := time.Parse(time.RFC3339, input.StartsAt)
	if parseError != nil {
		problems["starts_at"] = fieldStartsAtInvalid
	}
	// A show must end by the year 9999. PostgreSQL would store a later end,
	// but JSON times (RFC 3339) have four-digit years, so the API could never
	// send that show again: every list that includes it would fail.
	showEnd := parsedStartsAt.UTC().Add(time.Duration(input.DurationMinutes) * time.Minute)
	if parseError == nil && showEnd.Year() > 9999 {
		problems["starts_at"] = fieldStartsAtInvalid
	}

	if len(problems) > 0 {
		return time.Time{}, validationFailed(problems)
	}

	// A start in the past is not refused here on purpose. CreateShow compares
	// it with now() in SQL, because every time rule uses the database clock,
	// never this server's clock.
	return parsedStartsAt, nil
}
