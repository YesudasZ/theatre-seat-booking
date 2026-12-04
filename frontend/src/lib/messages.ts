import { ApiError, type ConflictSeat, type OverlappingShow } from '../api/client.ts'
import { formatPhone } from './phone.ts'
import { formatCountdown, formatTime } from './time.ts'

// The words for every error, and for the situations named below, live in this file.
// Pages never show the API's own message text: they pass the error to messageFor,
// or use one of the named texts.

// Where an error happened, for the codes whose words depend on it.
export type MessageOptions = {
  action?: 'hold' | 'confirm' | 'release' | 'cancel' | 'lookup' | 'create-show'
  // How many seats the user asked for, to tell "all taken" from "some taken".
  requestedSeats?: number
  // The seat limit from the seat map (limits.max_seats_per_booking), for TOO_MANY_SEATS.
  maxSeats?: number
}

// The API's default seat limit (MAX_SEATS_PER_BOOKING), used only when the page
// does not pass the real one in maxSeats.
const defaultMaxSeats = 10

// en-GB joins labels as "A5 and A6" and "A5, A6 and A7".
const seatList = new Intl.ListFormat('en-GB', { type: 'conjunction' })

// ---------- Errors in general

export const networkErrorText = "Can't reach the server. Check your connection."
export const serverErrorText = 'Something went wrong on our side. Please try again.'
export const badRequestText = 'Something went wrong with that request. Please try again.'

// ---------- Pages whose address names something that does not exist

export const pageNotFoundText = "We couldn't find that page."
export const theatreNotFoundText = "We couldn't find that theatre."
export const showNotFoundText = "We couldn't find that show."
export const bookingNotFoundText = "We couldn't find that booking."
export const checkoutNotFoundText = "We couldn't find that checkout session. Please pick your seats again."
// A checkout whose hold was released ("Change seats", or "Release seats" in another tab).
export const holdReleasedText = 'This hold was released.'

// Whether a failed page load means "nothing at this address": 404 for an unknown
// id, or 400 because the id in the address is not even a number or a UUID. Use it
// for query errors only; for a form, a 400 means the request was malformed.
export function isNotFound(error: unknown): boolean {
  return error instanceof ApiError && (error.status === 404 || error.code === 'BAD_REQUEST')
}

// ---------- The text for any error

export function messageFor(error: unknown, options: MessageOptions = {}): string {
  // Not an answer from the API: the connection failed, or nginx or the dev proxy
  // answered in its place because the API is down.
  if (!(error instanceof ApiError)) {
    return networkErrorText
  }
  switch (error.code) {
    case 'SEATS_UNAVAILABLE':
      return seatsUnavailableText(error.seats, options.requestedSeats)
    case 'SHOW_STARTED':
      return options.action === 'cancel'
        ? "This show has already started, so the booking can't be cancelled."
        : showStartedText
    case 'SHOW_OVERLAP':
      return showOverlapText(error.overlaps)
    case 'VALIDATION_FAILED': {
      const fields = Object.keys(error.fields)
      return fields.length > 0 ? fieldMessage(fields[0]) : badRequestText
    }
    case 'HOLD_EXPIRED':
      return 'Your hold ended before the booking was confirmed. The seats were released — please choose again.'
    case 'HOLD_ALREADY_CONFIRMED':
      return 'These seats are already booked.'
    case 'HOLD_NOT_FOUND':
      return checkoutNotFoundText
    case 'ALREADY_CANCELLED':
      return 'This booking was already cancelled.'
    case 'BOOKING_NOT_FOUND':
      // When cancelling, the API also answers this for a wrong phone number, on
      // purpose, so the words must cover both.
      return options.action === 'cancel' ? 'No booking matches that reference and phone number.' : bookingNotFoundText
    case 'THEATRE_NOT_FOUND':
      return options.action === 'create-show' ? "That theatre doesn't exist." : theatreNotFoundText
    case 'SHOW_NOT_FOUND':
      return showNotFoundText
    case 'NO_SEATS':
      return 'Select at least one seat.'
    case 'TOO_MANY_SEATS':
      return tooManySeatsText(options.maxSeats ?? defaultMaxSeats)
    case 'DUPLICATE_SEATS':
      return 'A seat was selected twice. Please reselect.'
    case 'INVALID_SEATS':
      return "Some of those seats don't exist in this hall. Please reselect."
    // The request itself was malformed or went to the wrong place: nothing the
    // user typed caused it.
    case 'BAD_REQUEST':
    case 'NOT_FOUND':
    case 'METHOD_NOT_ALLOWED':
      return badRequestText
    case 'INTERNAL_ERROR':
      return serverErrorText
  }
  // A code that this version of the app does not know yet.
  return serverErrorText
}

// The text for one field of a VALIDATION_FAILED answer, shown under that input.
// The forms use it for their own checks too, so both say the same thing.
export function fieldMessage(field: string): string {
  switch (field) {
    case 'customer_name':
      return 'Enter your name (2–80 characters).'
    case 'phone':
      return 'Enter a valid 10-digit mobile number, e.g. 98765 43210.'
    case 'movie_title':
      return 'Enter a movie name (up to 120 characters).'
    // The API refuses starts_at both when it is not a date and when it is in the
    // past. The admin form checks the first itself (invalidDateTimeText) before
    // sending, so an answer from the API means the second.
    case 'starts_at':
      return 'Start time must be in the future.'
    case 'duration_minutes':
      return 'Duration must be between 30 and 300 minutes.'
    // A missing or broken hold id cannot be fixed in the form, only by picking seats again.
    case 'hold_id':
      return checkoutNotFoundText
    default:
      return badRequestText
  }
}

// ---------- Shows and the seat map

export const noShowsOnDayText = 'No shows on this day.'

// The label of a showtime that has no free seat left.
export const soldOutText = 'Sold out'
// Why a sold-out show cannot be chosen: on its showtime chip and on its seat page.
export const soldOutReasonText = 'Every seat is booked or held right now.'

// A hold or a confirm for a show that has started, refused by the API or seen
// at checkout before trying.
export const showStartedText = 'This show has already started. Booking is closed.'

// The banner on the seat page of a show that has started.
export const showStartedBannerText = 'This show has started — booking is closed.'

// For one seat more than the limit, refused on the page or by the API.
export function tooManySeatsText(maxSeats: number): string {
  return `You can book up to ${maxSeats} seats at a time.`
}

// A refresh of the map found that seats the user had selected, but not yet held,
// were taken by someone else.
export function seatsTakenFromSelectionText(seatLabels: string[]): string {
  const seats = seatList.format(seatLabels)
  return seatLabels.length === 1
    ? `${seats} was just taken and has been removed from your selection.`
    : `${seats} were just taken and have been removed from your selection.`
}

// The seat page's banner while this tab still holds seats for the show:
// "You're holding A5, A6 — 3:12 left."
export function liveHoldText(seatLabels: string[], secondsLeft: number): string {
  return `You're holding ${seatLabels.join(', ')} — ${formatCountdown(secondsLeft)} left.`
}

// ---------- Checkout

// The dialog shown when the countdown reaches zero or the hold has expired.
export const timeUpTitle = "Time's up"
export const timeUpText = 'Your seats were released.'

// ---------- My bookings

// "Booking cancelled. Seats A5, A6 are available again."
export function bookingCancelledText(seatLabels: string[]): string {
  return seatLabels.length === 1
    ? `Booking cancelled. Seat ${seatLabels[0]} is available again.`
    : `Booking cancelled. Seats ${seatLabels.join(', ')} are available again.`
}

// "No bookings found for 98765 43210."
export function noBookingsText(phone: string): string {
  return `No bookings found for ${formatPhone(phone)}.`
}

// ---------- Admin

// For the admin form's own check that the date and time inputs make a valid moment.
export const invalidDateTimeText = 'Enter a valid date and time.'

// ---------- Helpers

// The words depend on whether the user asked for more seats than were taken,
// and then on who has the seats.
function seatsUnavailableText(seats: ConflictSeat[], requestedSeats: number | undefined): string {
  if (seats.length === 0) {
    return "Some of the seats you picked were just taken. We've updated the map — please pick others."
  }
  const labels = seatList.format(seats.map((seat) => seat.label))
  const one = seats.length === 1
  // Only some of the requested seats were taken (E2). This comes first: the
  // winner of a race always holds the seats before booking them, so a seat
  // lost in a race is "held", and the user most needs to know that the rest
  // of the selection is still there.
  if (requestedSeats !== undefined && requestedSeats > seats.length) {
    return one
      ? `${labels} was just taken. Your other seats are still selected.`
      : `${labels} were just taken. Your other seats are still selected.`
  }
  // Held, not booked: someone else is checking out and may still let them go.
  if (seats.every((seat) => seat.status === 'held')) {
    return one
      ? `Someone is checking out seat ${labels} right now. It may free up in a few minutes.`
      : `Someone is checking out seats ${labels} right now. They may free up in a few minutes.`
  }
  return one
    ? `Seat ${labels} was just taken. We've updated the map — please pick another.`
    : `Seats ${labels} were just taken. We've updated the map — please pick others.`
}

// "This overlaps with Paper Boats (6:30 PM – 9:00 PM) in this theatre."
function showOverlapText(overlaps: OverlappingShow | null): string {
  if (overlaps === null) {
    return 'This overlaps with another show in this theatre.'
  }
  const times = `${formatTime(overlaps.starts_at)} – ${formatTime(overlaps.ends_at)}`
  return `This overlaps with ${overlaps.movie_title} (${times}) in this theatre.`
}
