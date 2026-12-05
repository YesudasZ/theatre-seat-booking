import type { Seat } from '../../api/types.ts'

export const arrowKeys = ['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown']

// The free seat an arrow key moves to from `from`, or null when there is none
// that way. Seats are compared by their place in the hall's grid, so aisles and
// taken seats are simply jumped over.
// Left and right stay in the row. Up and down go to the nearest row that has a
// free seat, and there to the seat nearest in column (the left one on a tie).
export function seatInDirection(freeSeats: Seat[], from: Seat, key: string): Seat | null {
  let candidates: Seat[] = []
  if (key === 'ArrowLeft') {
    candidates = freeSeats.filter((seat) => seat.grid_row === from.grid_row && seat.grid_col < from.grid_col)
  } else if (key === 'ArrowRight') {
    candidates = freeSeats.filter((seat) => seat.grid_row === from.grid_row && seat.grid_col > from.grid_col)
  } else if (key === 'ArrowUp') {
    candidates = nearestRow(freeSeats.filter((seat) => seat.grid_row < from.grid_row), from)
  } else if (key === 'ArrowDown') {
    candidates = nearestRow(freeSeats.filter((seat) => seat.grid_row > from.grid_row), from)
  }

  let best: Seat | null = null
  for (const seat of candidates) {
    if (best === null || closerByColumn(seat, best, from)) {
      best = seat
    }
  }
  return best
}

// The seats of the row nearest to `from`, out of `seats`.
function nearestRow(seats: Seat[], from: Seat): Seat[] {
  let row: number | null = null
  for (const seat of seats) {
    if (row === null || Math.abs(seat.grid_row - from.grid_row) < Math.abs(row - from.grid_row)) {
      row = seat.grid_row
    }
  }
  return seats.filter((seat) => seat.grid_row === row)
}

// True when `seat` is nearer to `from` by column than `best`, or as near and further left.
function closerByColumn(seat: Seat, best: Seat, from: Seat): boolean {
  const distance = Math.abs(seat.grid_col - from.grid_col)
  const bestDistance = Math.abs(best.grid_col - from.grid_col)
  return distance < bestDistance || (distance === bestDistance && seat.grid_col < best.grid_col)
}
