package httpapi

import (
	"testing"

	"matinee/internal/booking"
)

func TestConfirmedBookingToSend_FirstConfirm_KeepsTheFullPhone(t *testing.T) {
	stored := booking.Booking{Reference: "BK-ABC123", CustomerName: "Asha Nair", Phone: "9876543210"}

	sent := confirmedBookingToSend(stored, true)

	if sent.Phone != "9876543210" {
		t.Errorf("phone = %q, want the full number: the caller has just typed it", sent.Phone)
	}
}

// A repeated confirm may come from someone else who has the hold id, so it must
// not show more of the phone number than the ticket page does.
func TestConfirmedBookingToSend_RepeatedConfirm_MasksThePhoneAsTheTicketDoes(t *testing.T) {
	stored := booking.Booking{Reference: "BK-ABC123", CustomerName: "Asha Nair", Phone: "9876543210"}

	sent := confirmedBookingToSend(stored, false)

	if sent.Phone != "••••••3210" || sent.Phone != maskPhone(stored.Phone) {
		t.Errorf("phone = %q, want %q, as GET /api/bookings/{reference} shows it", sent.Phone, "••••••3210")
	}
	if sent.Reference != stored.Reference || sent.CustomerName != stored.CustomerName {
		t.Errorf("got %+v, want the same booking apart from the phone", sent)
	}
}
