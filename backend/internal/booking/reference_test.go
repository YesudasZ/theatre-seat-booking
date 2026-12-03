package booking

import (
	"regexp"
	"strings"
	"testing"
)

func TestNewReference(t *testing.T) {
	// The expected characters are written out again here, so the test does
	// not just compare the code with itself. 0, O, 1 and I are left out on
	// purpose.
	const alphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

	references := []string{}
	for range 1000 {
		reference, err := NewReference()
		if err != nil {
			t.Fatalf("NewReference: %v", err)
		}
		references = append(references, reference)
	}

	t.Run("format", func(t *testing.T) {
		format := regexp.MustCompile("^BK-[" + alphabet + "]{6}$")
		for _, reference := range references {
			if !format.MatchString(reference) {
				t.Fatalf("reference %q is not BK- followed by six of %s", reference, alphabet)
			}
		}
	})

	t.Run("every character of the alphabet is used", func(t *testing.T) {
		// 1,000 references hold 6,000 random characters. The chance that one
		// of the 32 never shows up by bad luck is below 10^-80, so a failure
		// here means the code only reaches part of the alphabet.
		seen := map[rune]bool{}
		for _, reference := range references {
			for _, character := range strings.TrimPrefix(reference, "BK-") {
				seen[character] = true
			}
		}
		for _, character := range alphabet {
			if !seen[character] {
				t.Errorf("character %q never appeared in %d references", character, len(references))
			}
		}
	})

	t.Run("not all the same", func(t *testing.T) {
		different := map[string]bool{}
		for _, reference := range references {
			different[reference] = true
		}
		if len(different) < 2 {
			t.Errorf("all %d references are %q", len(references), references[0])
		}
	})
}
