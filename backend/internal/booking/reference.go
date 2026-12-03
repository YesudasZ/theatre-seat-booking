package booking

import "crypto/rand"

// referenceAlphabet is the 32 characters a reference is made of: the digits
// 2 to 9 and the letters A to Z without I and O, which are easy to mistake for
// 1 and 0. ValidReference uses it too.
const referenceAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

// NewReference returns a new booking reference such as "BK-7Q4X2M": "BK-"
// and six characters that cannot be mistaken for one another (no 0, O, 1, I).
// The error is always nil, because crypto/rand never returns one (see below).
func NewReference() (string, error) {
	// crypto/rand, not math/rand: a reference alone is enough to look a
	// booking up, so new references must not be predictable from old ones.
	// rand.Read never returns an error: it fills the whole slice, or crashes
	// the program if the operating system cannot supply random bytes. That is
	// why its results are not checked.
	randomBytes := make([]byte, 6)
	rand.Read(randomBytes)

	reference := []byte("BK-")
	for _, randomByte := range randomBytes {
		// A byte has 256 possible values and 256 = 8 × 32, so randomByte % 32
		// picks each of the 32 characters for exactly 8 of those values:
		// every character has the same chance.
		reference = append(reference, referenceAlphabet[randomByte%32])
	}

	// 32^6 is about 1.07 billion different references. Two bookings can still
	// draw the same one; the UNIQUE constraint on bookings.reference catches
	// that.
	return string(reference), nil
}
