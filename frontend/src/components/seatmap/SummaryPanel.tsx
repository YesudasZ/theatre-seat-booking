import { X } from 'lucide-react'
import { useId, useRef } from 'react'
import type { Seat } from '../../api/types.ts'
import { soldOutReasonText } from '../../lib/messages.ts'
import { Button } from '../Button.tsx'
import { holdLengthText, seatCountText, seatLabel } from './seatText.ts'

// What the user has picked and the one next step, in two versions: a panel
// beside the map on wide screens (SummaryPanel) and a bar at the bottom on
// narrower ones (SummaryBar). The page renders both; CSS shows exactly one, so
// there is only ever one "Hold seats and continue" button on screen.

type SummaryPanelProps = {
  // The selected seats, in map order.
  selectedSeats: Seat[]
  maxSeats: number
  // From the API's limits, for "We'll hold your seats for 5 minutes …".
  holdSeconds: number
  // No seat is free right now: then there is nothing to tap or to hold.
  soldOut: boolean
  // True while the hold request runs, and after it worked until the next page opens.
  pending: boolean
  onRemove: (seat: Seat) => void
  onHold: () => void
}

// From 1024 px: a 320 px column that stays in view (sticky) while the hall scrolls.
export function SummaryPanel({ selectedSeats, maxSeats, holdSeconds, soldOut, pending, onRemove, onHold }: SummaryPanelProps) {
  const headingId = useId()
  const noteId = useId()
  const headingRef = useRef<HTMLHeadingElement>(null)
  const listRef = useRef<HTMLUListElement>(null)
  const count = selectedSeats.length

  // A chip disappears together with its seat, and the focus would be lost with
  // it. So focus moves to the next chip, else the one before, else the heading:
  // a keyboard user can keep removing seats without starting over.
  function removeSeat(seat: Seat, index: number) {
    const chips = listRef.current?.querySelectorAll('button')
    // item() gives null for a position that does not exist.
    const neighbour = chips?.item(index + 1) ?? chips?.item(index - 1) ?? null
    onRemove(seat)
    if (neighbour !== null) {
      neighbour.focus()
    } else {
      headingRef.current?.focus()
    }
  }

  return (
    <section
      aria-labelledby={headingId}
      className="hidden rounded-xl border border-line bg-surface p-5 shadow-sm lg:sticky lg:top-6 lg:block"
    >
      <div className="flex items-baseline justify-between gap-3">
        {/* tabIndex -1: the heading can take the focus from the last removed chip. */}
        <h2 id={headingId} ref={headingRef} tabIndex={-1} className="font-display text-[1.375rem]/7 font-semibold">
          Your seats
        </h2>
        <p className="shrink-0 text-[0.8125rem]/5 text-ink-soft tabular-nums">
          {count} of {maxSeats} selected
        </p>
      </div>

      {count === 0 ? (
        <p className="mt-4 text-ink-soft">{soldOut ? soldOutReasonText : 'Tap seats to select them'}</p>
      ) : (
        <ul ref={listRef} className="mt-4 flex flex-wrap gap-2">
          {selectedSeats.map((seat, index) => (
            <li key={seat.id}>
              <button
                type="button"
                aria-label={`Remove ${seatLabel(seat)}`}
                onClick={() => removeSeat(seat, index)}
                className="inline-flex min-h-8 cursor-pointer items-center gap-1 rounded-lg border border-accent/25 bg-accent-soft pr-2 pl-2.5 font-semibold text-accent-strong tabular-nums transition-colors hover:border-accent/60 pointer-coarse:min-h-11"
              >
                {seatLabel(seat)}
                <X aria-hidden="true" className="size-3.5" />
              </button>
            </li>
          ))}
        </ul>
      )}

      {/* A sold-out show has nothing to hold. A seat in the selection is still
          free, so a show with a selection is never sold out. */}
      {!soldOut && (
        <>
          <HoldSeatsButton seatCount={count} pending={pending} onHold={onHold} describedBy={noteId} className="mt-6 w-full" />
          <p id={noteId} className="mt-3 text-[0.8125rem]/5 text-ink-soft">
            We'll hold your seats for {holdLengthText(holdSeconds)} while you confirm.
          </p>
        </>
      )}
    </section>
  )
}

type SummaryBarProps = {
  selectedSeats: Seat[]
  pending: boolean
  onHold: () => void
}

// Below 1024 px: "A5, A6 · 2 seats" and the button, in a bar along the bottom.
// It is sticky rather than fixed: it stays at the bottom of the screen while the
// page scrolls, but it also keeps its own place at the end of the page, above
// the footer. So scrolling to the end always uncovers everything above it, and
// the page needs no extra bottom padding to make room for it.
// The negative margins undo the page's side padding (px-4, sm:px-6 in AppShell),
// so the bar runs from edge to edge.
export function SummaryBar({ selectedSeats, pending, onHold }: SummaryBarProps) {
  const count = selectedSeats.length
  return (
    <section
      aria-label="Your seats"
      className="sticky bottom-0 z-10 -mx-4 mt-6 border-t border-line bg-surface/95 px-4 pt-3 pb-[max(0.75rem,env(safe-area-inset-bottom))] shadow-[0_-4px_16px_rgb(23_22_28/0.06)] backdrop-blur-sm sm:-mx-6 sm:px-6 lg:hidden"
    >
      <div className="flex items-center gap-3">
        {count > 0 && (
          <div className="min-w-0 flex-1">
            <p className="truncate font-semibold tabular-nums">{selectedSeats.map(seatLabel).join(', ')}</p>
            <p className="text-[0.8125rem]/5 text-ink-soft">{seatCountText(count)}</p>
          </div>
        )}
        {/* With nothing selected the disabled button fills the bar and says what to do. */}
        <HoldSeatsButton
          seatCount={count}
          pending={pending}
          onHold={onHold}
          className={count > 0 ? 'shrink-0' : 'w-full'}
        />
      </div>
    </section>
  )
}

type HoldSeatsButtonProps = {
  seatCount: number
  pending: boolean
  onHold: () => void
  // Layout only (width, margins).
  className?: string
  // The id of a note that explains the button further.
  describedBy?: string
}

// The page's one next step. With no seat selected it is disabled, and its words
// say what is missing instead of what it would do.
function HoldSeatsButton({ seatCount, pending, onHold, className, describedBy }: HoldSeatsButtonProps) {
  return (
    <Button
      disabled={seatCount === 0}
      pending={pending}
      onClick={onHold}
      aria-describedby={describedBy}
      className={className}
    >
      {seatCount === 0 ? 'Select seats to continue' : 'Hold seats and continue'}
    </Button>
  )
}
