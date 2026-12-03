// The id of a booking's card on the My bookings page. The cancel dialog finds the
// card by it, to move focus there once the dialog has closed.
export function bookingCardId(reference: string): string {
  return `booking-${reference}`
}
