import { useId } from 'react'
import type { Booking } from '../../api/types.ts'
import { formatDay, formatTime } from '../../lib/time.ts'
import { Badge } from '../Badge.tsx'
import { Button } from '../Button.tsx'
import { ButtonLink } from '../ButtonLink.tsx'
import { bookingCardId } from './bookingCardId.ts'

type BookingCardProps = {
  booking: Booking
  // Opens the cancel dialog for this booking.
  onCancel: (booking: Booking) => void
}

const labelClass = 'text-[0.8125rem]/5 text-ink-soft'

// One booking in the My bookings list: the show, the seats and the reference.
export function BookingCard({ booking, onCancel }: BookingCardProps) {
  const titleId = useId()
  const { show } = booking
  // The seats of a cancelled booking are struck through: they are no longer this booking's.
  const seatClass =
    booking.status === 'cancelled'
      ? 'border-line bg-paper text-ink-soft line-through'
      : 'border-accent/25 bg-accent-soft text-accent-strong'

  return (
    // tabIndex={-1}: not a stop for the Tab key, but focus can be put here. After a
    // cancel, the card's "Cancel booking" button is gone, so focus comes to the card.
    <article
      id={bookingCardId(booking.reference)}
      tabIndex={-1}
      aria-labelledby={titleId}
      className="rounded-xl border border-line bg-surface shadow-sm"
    >
      <div className="p-5">
        <div className="flex items-start justify-between gap-3">
          {/* min-w-0 lets the title shrink beside the badge; wrap-anywhere
              breaks a long word instead of widening the card. */}
          <h3 id={titleId} className="min-w-0 font-display text-xl/7 font-semibold text-balance wrap-anywhere">
            {show.movie_title}
          </h3>
          {/* pt-0.5 centres the badge on the first line of the title. */}
          <div className="pt-0.5">
            <StatusBadge booking={booking} />
          </div>
        </div>
        <p className="mt-1 text-ink-soft">
          {show.theatre.name} · {show.theatre.location}
        </p>

        <dl className="mt-4 grid grid-cols-2 gap-x-6 gap-y-3 sm:grid-cols-[auto_auto_1fr]">
          <div>
            <dt className={labelClass}>Date</dt>
            <dd className="mt-0.5 font-medium">
              <time dateTime={show.starts_at}>{formatDay(show.starts_at)}</time>
            </dd>
          </div>
          <div>
            <dt className={labelClass}>Time</dt>
            {/* Each time stays on one line ("7:45 PM" has an ordinary space);
                a narrow card breaks the range at the dash instead. */}
            <dd className="mt-0.5 font-medium tabular-nums">
              <span className="whitespace-nowrap">{formatTime(show.starts_at)}</span> –{' '}
              <span className="whitespace-nowrap">{formatTime(show.ends_at)}</span>
            </dd>
          </div>
          <div className="col-span-2 sm:col-span-1">
            <dt className={labelClass}>{booking.seats.length === 1 ? 'Seat' : 'Seats'}</dt>
            <dd className="mt-1">
              {/* A list, so a screen reader reads each seat on its own instead of "A5A6". */}
              <ul className="flex flex-wrap gap-1.5">
                {booking.seats.map((seat) => (
                  <li
                    key={seat}
                    className={`rounded-md border px-2 text-[0.8125rem]/6 font-semibold tabular-nums ${seatClass}`}
                  >
                    {seat}
                  </li>
                ))}
              </ul>
            </dd>
          </div>
        </dl>
      </div>

      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-3 border-t border-line px-5 py-3">
        <p className={labelClass}>
          Booking reference{' '}
          <span className="font-mono text-[0.9375rem] font-semibold tracking-wide text-ink">{booking.reference}</span>
        </p>
        {/* The hidden reference tells the buttons of different cards apart for a screen reader. */}
        <div className="flex flex-wrap gap-2">
          <ButtonLink to={`/bookings/${booking.reference}`} variant="secondary">
            View ticket
            <span className="sr-only"> {booking.reference}</span>
          </ButtonLink>
          {booking.can_cancel && (
            <Button variant="danger" onClick={() => onCancel(booking)}>
              Cancel booking
              <span className="sr-only"> {booking.reference}</span>
            </Button>
          )}
        </div>
      </div>
    </article>
  )
}

// Words, not only colours: "Confirmed", "Cancelled" or "Show over".
function StatusBadge({ booking }: { booking: Booking }) {
  if (booking.status === 'cancelled') {
    return <Badge tone="danger">Cancelled</Badge>
  }
  // Still confirmed, but the show has started: nothing can change the booking now.
  if (booking.show.started) {
    return <Badge>Show over</Badge>
  }
  return <Badge tone="success">Confirmed</Badge>
}
