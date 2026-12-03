// The JSON the API sends and accepts. Field names are kept exactly as the API writes
// them (snake_case), so a type reads like the JSON it describes. Every timestamp is
// an RFC 3339 string in UTC, for example "2026-12-05T13:00:00Z"; lib/time.ts turns
// it into India time for display.

// ---------- Theatres

// A theatre as it appears inside a show and at the top of a theatre's show list.
export type TheatreSummary = {
  id: number
  name: string
  location: string
}

// Enough of the hall's shape to draw a small dot picture of it.
export type TheatreLayout = {
  rows: number
  cols: number
  // One [grid_row, grid_col] pair per seat.
  cells: [number, number][]
}

export type Theatre = {
  id: number
  name: string
  location: string
  total_seats: number
  layout: TheatreLayout
  // Shows that have not started yet.
  upcoming_shows: number
  // Shows that start later today, in the app's time zone.
  shows_today: number
  // null when the theatre has no show coming up.
  next_show_at: string | null
}

// GET /api/theatres
export type TheatresResponse = {
  theatres: Theatre[]
  // The server's clock, so the card can say "Today" by the server's calendar.
  server_time: string
}

// GET /api/theatres/{theatreID}
export type TheatreResponse = {
  theatre: Theatre
}

// ---------- Shows

// The show object shared by the seat map, holds and bookings.
export type Show = {
  id: number
  movie_title: string
  starts_at: string
  ends_at: string
  // True once starts_at has passed: booking and cancelling are closed.
  started: boolean
  theatre: TheatreSummary
}

// One show in a theatre's list, with how many seats are still free.
export type TheatreShow = {
  id: number
  movie_title: string
  starts_at: string
  ends_at: string
  started: boolean
  total_seats: number
  available_seats: number
}

// GET /api/theatres/{theatreID}/shows: every show from the start of today, in the
// app's time zone (`timezone`), for 7 days, in start order.
export type TheatreShowsResponse = {
  theatre: TheatreSummary
  timezone: string
  server_time: string
  shows: TheatreShow[]
}

// ---------- Seat map

// An expired hold already reads as "available".
export type SeatStatus = 'available' | 'held' | 'booked'

export type Seat = {
  id: number
  // The row letter, for example "A".
  row: string
  number: number
  // Where the seat sits on the CSS grid; gaps between numbers are aisles.
  grid_row: number
  grid_col: number
  status: SeatStatus
}

export type SeatCounts = {
  total: number
  available: number
  held: number
  booked: number
}

// The server's settings, so the page never has its own copy of them.
export type BookingLimits = {
  max_seats_per_booking: number
  hold_seconds: number
}

// GET /api/shows/{showID}
export type SeatMapResponse = {
  show: Show
  seats: Seat[]
  counts: SeatCounts
  limits: BookingLimits
  server_time: string
}

// ---------- Holds

// "expired" is never stored: the API reports it for an active hold whose expires_at has passed.
export type HoldStatus = 'active' | 'expired' | 'released' | 'confirmed'

export type HoldSeat = {
  id: number
  // Row letter and number, for example "A5".
  label: string
}

export type Hold = {
  id: string
  status: HoldStatus
  show: Show
  seats: HoldSeat[]
  expires_at: string
  // The server's clock when it answered; the countdown is measured from it.
  server_time: string
  // Set when status is "confirmed".
  booking_reference: string | null
}

// POST /api/shows/{showID}/holds and GET /api/holds/{holdID}
export type HoldResponse = {
  hold: Hold
}

// ---------- Bookings

export type BookingStatus = 'confirmed' | 'cancelled'

export type Booking = {
  reference: string
  status: BookingStatus
  customer_name: string
  // Ten digits, or masked like "••••••3210" when the booking is fetched by its reference.
  phone: string
  // Seat labels, for example ["A5", "A6"].
  seats: string[]
  show: Show
  created_at: string
  cancelled_at: string | null
  // True while the booking is confirmed and its show has not started.
  can_cancel: boolean
}

// POST /api/bookings, GET /api/bookings/{reference} and POST /api/bookings/{reference}/cancel
export type BookingResponse = {
  booking: Booking
}

// GET /api/bookings?phone=…: newest first, at most 50.
export type BookingsByPhoneResponse = {
  phone: string
  bookings: Booking[]
}

// ---------- Admin

// One row of the admin shows table; past shows included.
export type AdminShow = {
  id: number
  theatre_id: number
  theatre_name: string
  movie_title: string
  starts_at: string
  ends_at: string
  started: boolean
  total_seats: number
  available_seats: number
}

// GET /api/admin/shows
export type AdminShowsResponse = {
  shows: AdminShow[]
}

// POST /api/admin/shows
export type ShowResponse = {
  show: Show
}

// ---------- Request bodies

// POST /api/shows/{showID}/holds
export type CreateHoldRequest = {
  seat_ids: number[]
}

// POST /api/bookings
export type CreateBookingRequest = {
  hold_id: string
  customer_name: string
  phone: string
}

// POST /api/bookings/{reference}/cancel
export type CancelBookingRequest = {
  phone: string
}

// POST /api/admin/shows
export type CreateShowRequest = {
  theatre_id: number
  movie_title: string
  // With the India offset, for example "2026-12-05T18:30:00+05:30" (see toApiDateTime).
  starts_at: string
  duration_minutes: number
}
