import { CalendarDays, MapPin } from 'lucide-react'
import { useId } from 'react'
import type { Hold } from '../../api/types.ts'
import { formatDay, formatTime } from '../../lib/time.ts'
import { SeatChips } from '../ticket/SeatChips.tsx'
import { Countdown } from './Countdown.tsx'

type HoldSummaryProps = {
  hold: Hold
  // null hides the countdown: the hold can no longer be confirmed anyway.
  secondsLeft: number | null
}

// The left-hand card of the checkout: what is being booked, and how much
// longer the seats are held.
export function HoldSummary({ hold, secondsLeft }: HoldSummaryProps) {
  const titleId = useId()
  const { show } = hold
  const seatCount = hold.seats.length

  return (
    <section aria-labelledby={titleId} className="rounded-xl border border-line bg-surface p-5 shadow-sm sm:p-6">
      {secondsLeft !== null && (
        <div className="mb-5">
          <Countdown secondsLeft={secondsLeft} />
        </div>
      )}

      {/* wrap-anywhere: a long word in a title or a name (admins type them)
          wraps instead of making the page wider than a phone. */}
      <h2 id={titleId} className="font-display text-[1.375rem]/7 font-semibold text-balance wrap-anywhere">
        {show.movie_title}
      </h2>
      <ul className="mt-3 flex flex-col gap-1.5 text-ink-soft">
        <li className="flex gap-2">
          <MapPin aria-hidden="true" className="mt-1 size-4 shrink-0" />
          <span className="min-w-0 wrap-anywhere">
            {show.theatre.name} · {show.theatre.location}
          </span>
        </li>
        <li className="flex gap-2">
          <CalendarDays aria-hidden="true" className="mt-1 size-4 shrink-0" />
          <span className="tabular-nums">
            <time dateTime={show.starts_at}>{formatDay(show.starts_at)}</time> · {formatTime(show.starts_at)} –{' '}
            {formatTime(show.ends_at)}
          </span>
        </li>
      </ul>

      {/* An expired hold lists only the seats it still has: none at all once
          someone else has taken them, and then there is nothing to count. */}
      {seatCount > 0 && (
        <>
          <p className="mt-5 text-[0.8125rem]/5 font-medium text-ink-soft">
            {seatCount === 1 ? '1 seat' : `${seatCount} seats`}
          </p>
          <div className="mt-2">
            <SeatChips labels={hold.seats.map((seat) => seat.label)} />
          </div>
        </>
      )}
    </section>
  )
}
