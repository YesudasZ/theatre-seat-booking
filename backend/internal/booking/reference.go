package booking

import "errors"

// NewReference returns a new booking reference such as "BK-7Q4X2M": "BK-"
// and six characters that cannot be mistaken for one another (no 0, O, 1, I).
func NewReference() (string, error) {
	return "", errors.New("NewReference: not implemented yet")
}
