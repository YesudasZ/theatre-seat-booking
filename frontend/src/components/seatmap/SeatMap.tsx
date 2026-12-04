import { Fragment, useState, type KeyboardEvent, type Ref } from 'react'
// Called SeatData here, because Seat is the seat component.
import type { Seat as SeatData } from '../../api/types.ts'
import { ConflictRing } from './ConflictRing.tsx'
import { Legend } from './Legend.tsx'
import { ScreenArc } from './ScreenArc.tsx'
import { Seat } from './Seat.tsx'
import { arrowKeys, seatInDirection } from './seatKeys.ts'

type SeatMapProps = {
  // Every seat of the hall, row by row from the screen and left to right in
  // each row: the order in which screen readers read them.
  seats: SeatData[]
  selectedSeatIds: number[]
  // The seats of this tab's own live hold, if it has one.
  ownHeldSeatIds: number[]
  // Seats the API just refused: each gets a pulsing ring for a moment.
  flashingSeatIds: number[]
  // False once the show has started: then no seat can be chosen.
  interactive: boolean
  // Adds or removes a seat. Returns true only when the seat was added.
  onToggleSeat: (seat: SeatData) => boolean
  // The seat group, for the page to put focus on (see SeatPage).
  ref?: Ref<HTMLDivElement>
}

// The dark hall: the screen at the top, the seats, and the legend under them.
// Every seat is placed by the API's grid_row and grid_col, so a hall of any
// shape draws itself. A column or row that no seat uses stays empty: that gap
// is an aisle.
export function SeatMap({
  seats,
  selectedSeatIds,
  ownHeldSeatIds,
  flashingSeatIds,
  interactive,
  onToggleSeat,
  ref,
}: SeatMapProps) {
  // The hall is as wide and as deep as its furthest seat.
  const columnCount = seats.reduce((widest, seat) => Math.max(widest, seat.grid_col), 1)
  const rowCount = seats.reduce((deepest, seat) => Math.max(deepest, seat.grid_row), 1)

  // The size of one seat cell, worked out by the browser with no JavaScript
  // measuring. 100cqw is the width of the scroll box around the grid (a size
  // container, see @container below). From it go 72 px for the two row-letter
  // columns (30 px each) and the 6 px gaps beside them, and the 6 px gaps
  // between the seat columns; what is left is shared by the seat columns.
  // The cell never gets smaller than 26 px or bigger than 40 px. When even
  // 26 px is too wide (a big hall on a phone), the scroll box scrolls sideways.
  const cellSize = `clamp(26px, calc((100cqw - 72px - ${columnCount - 1} * 6px) / ${columnCount}), 40px)`

  // The row letter of each grid row that has seats. A grid row without seats
  // is a cross-aisle and gets no letter.
  const rowLetters = new Map<number, string>()
  for (const seat of seats) {
    rowLetters.set(seat.grid_row, seat.row)
  }

  const selected = new Set(selectedSeatIds)
  const ownHeld = new Set(ownHeldSeatIds)

  // Keyboard: the hall is one stop for the Tab key, and the arrow keys move
  // between its free seats (a "roving tabindex"). Otherwise every free seat
  // would be a Tab stop, and the Hold button up to a hundred presses away.
  // The seat that Tab reaches is the one the user was last on while it is
  // still free, else the first selected seat, else the first free seat.
  const [lastFocusedSeatId, setLastFocusedSeatId] = useState<number | null>(null)
  const freeSeats = interactive ? seats.filter((seat) => seat.status === 'available') : []
  const tabSeat =
    freeSeats.find((seat) => seat.id === lastFocusedSeatId) ??
    freeSeats.find((seat) => selected.has(seat.id)) ??
    freeSeats[0]

  function handleKeyDown(event: KeyboardEvent<HTMLDivElement>) {
    // A started show has no seat to move to: the arrow keys keep their usual
    // job and scroll a hall that is wider than the screen.
    if (!interactive || !arrowKeys.includes(event.key)) {
      return
    }
    // The arrow keys would scroll the page as well.
    event.preventDefault()
    // From a seat, move in the arrow's direction. From the group itself (the
    // page puts focus there after a refusal), go to the seat Tab would reach.
    const target = event.target
    const from =
      target instanceof HTMLElement ? freeSeats.find((seat) => String(seat.id) === target.dataset.seatId) : undefined
    const next = from === undefined ? tabSeat : seatInDirection(freeSeats, from, event.key)
    if (next !== undefined && next !== null) {
      event.currentTarget.querySelector<HTMLButtonElement>(`[data-seat-id="${next.id}"]`)?.focus()
    }
  }

  const flashingSeats = seats.filter((seat) => flashingSeatIds.includes(seat.id))

  return (
    <div className="rounded-2xl bg-hall p-4 text-seat-text sm:p-6">
      {/* The vertical padding leaves room for the focus outline and the ring of
          the first and last rows: a box that scrolls sideways also cuts off
          whatever sticks out at its top and bottom. */}
      <div className="@container overflow-x-auto overscroll-x-contain py-2">
        {/* The screen scrolls with the seats, so it stays centred over the hall
            even when the hall is wider than a phone. This box is as wide as the
            grid, or as the scrolling box when the grid is narrower. */}
        <div className="mx-auto w-max min-w-full">
          {/* w-0 min-w-full: the screen takes the width the grid gives it, and
              never makes the box wider by itself. */}
          <div className="w-0 min-w-full">
            <ScreenArc />
          </div>
          {/* w-max with mx-auto centres a grid that fits. A grid that is wider
              than the box starts at its left edge, so all of it can be scrolled to. */}
          <div
            ref={ref}
            role="group"
            // Not a stop for the Tab key while the seats are (one of them is),
            // but the page can put focus here. Once the show has started no seat
            // is a button, so the hall itself takes the Tab stop: the keyboard
            // can then scroll a hall that is wider than the screen.
            tabIndex={interactive ? -1 : 0}
            aria-label={
              interactive
                ? 'Seat map. The screen is at the top. Arrow keys move between free seats.'
                : 'Seat map. The screen is at the top.'
            }
            onKeyDown={handleKeyDown}
            className="mx-auto mt-4 grid w-max gap-x-[6px] gap-y-2"
            style={{
              gridTemplateColumns: `30px repeat(${columnCount}, ${cellSize}) 30px`,
              gridTemplateRows: `repeat(${rowCount}, ${cellSize})`,
            }}
          >
            {[...rowLetters].map(([gridRow, letter]) => (
              <Fragment key={gridRow}>
                <RowLetter gridRow={gridRow} gridColumn={1} letter={letter} />
                <RowLetter gridRow={gridRow} gridColumn={columnCount + 2} letter={letter} />
              </Fragment>
            ))}

            {seats.map((seat) => (
              <Seat
                key={seat.id}
                seat={seat}
                selected={interactive && selected.has(seat.id)}
                heldByYou={ownHeld.has(seat.id)}
                interactive={interactive}
                tabbable={seat.id === tabSeat?.id}
                onToggle={onToggleSeat}
                onFocus={setLastFocusedSeatId}
              />
            ))}

            {/* After the seats, so each ring is drawn on top of its seat. */}
            {flashingSeats.map((seat) => (
              <ConflictRing key={seat.id} seat={seat} />
            ))}
          </div>
        </div>
      </div>

      <Legend />
    </div>
  )
}

type RowLetterProps = {
  gridRow: number
  gridColumn: number
  letter: string
}

// The row letter, on both sides of the hall. Hidden from screen readers: every
// seat's own name already starts with its row.
function RowLetter({ gridRow, gridColumn, letter }: RowLetterProps) {
  return (
    <span
      aria-hidden="true"
      style={{ gridRow, gridColumn }}
      className="flex items-center justify-center text-xs font-semibold text-seat-line"
    >
      {letter}
    </span>
  )
}
