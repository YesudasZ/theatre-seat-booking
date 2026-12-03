import type { CSSProperties } from 'react'
import type { Seat } from '../../api/types.ts'

// How a seat is drawn. "selected" is the user's own pick on this page; the
// other three are the seat's status from the API. The four looks differ in
// shape and pattern too, never in colour alone.
export type SeatLook = 'available' | 'selected' | 'held' | 'booked'

// A rounded square with rounder top corners: a hint of a chair. Shared by the
// map and the legend, so both show exactly the same seat.
export const seatShape = 'rounded-t-[6px] rounded-b-[3px] border-[1.5px]'

// Each look sets its own border, fill, text colour and weight, so two classes
// never compete for the same property.
export const seatLookClasses: Record<SeatLook, string> = {
  available: 'border-seat-line font-medium text-seat-text',
  selected: 'border-seat-selected bg-seat-selected font-semibold text-seat-selected-ink',
  // The number is dimmed: the seat cannot be chosen right now.
  held: 'border-dashed border-seat-held font-medium text-seat-text/50',
  // No number: the seat shows an × instead.
  booked: 'border-seat-booked bg-seat-booked text-seat-booked-mark',
}

// Thin diagonal stripes in the held colour, drawn behind a held seat's number.
// An inline style rather than a class, because the gradient is too long to
// read well as a Tailwind class.
export const heldStripes: CSSProperties = {
  backgroundImage:
    'repeating-linear-gradient(135deg, color-mix(in srgb, var(--color-seat-held) 35%, transparent) 0 2px, transparent 2px 6px)',
}

// Where a seat sits on the map's CSS grid, straight from the API's numbers.
// The + 1 is there because grid column 1 holds the row letters.
export function seatPlacement(seat: Seat): CSSProperties {
  return { gridRow: seat.grid_row, gridColumn: seat.grid_col + 1 }
}
