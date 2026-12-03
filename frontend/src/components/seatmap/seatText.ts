import type { Seat } from '../../api/types.ts'

// Small pieces of seat page copy that are built from numbers. Error texts are
// not here: they all come from lib/messages.ts.

// "A5": the row letter and the seat number, the way a ticket writes it.
export function seatLabel(seat: Seat): string {
  return `${seat.row}${seat.number}`
}

// "1 seat", "2 seats".
export function seatCountText(count: number): string {
  return count === 1 ? '1 seat' : `${count} seats`
}

// How long a hold lasts, in words, from the API's limits.hold_seconds:
// "5 minutes", "30 seconds" (a short demo setting), "1 minute and 30 seconds".
export function holdLengthText(totalSeconds: number): string {
  const minutes = Math.floor(totalSeconds / 60)
  const seconds = totalSeconds % 60
  const parts: string[] = []
  if (minutes > 0) {
    parts.push(minutes === 1 ? '1 minute' : `${minutes} minutes`)
  }
  if (seconds > 0 || minutes === 0) {
    parts.push(seconds === 1 ? '1 second' : `${seconds} seconds`)
  }
  return parts.join(' and ')
}
