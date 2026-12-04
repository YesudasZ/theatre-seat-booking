import { useId, type ReactNode } from 'react'
import type { Booking } from '../../api/types.ts'
import { formatPhone } from '../../lib/phone.ts'
import { formatDay, formatTime } from '../../lib/time.ts'
import { Badge } from '../Badge.tsx'
import { SeatChips } from './SeatChips.tsx'

type TicketCardProps = {
  booking: Booking
}

// The ticket: a stub with the booking reference, a perforated line, and the
// show, seats and customer on the main part. On a phone the stub sits on top.
export function TicketCard({ booking }: TicketCardProps) {
  const titleId = useId()
  const { show } = booking
  const cancelled = booking.status === 'cancelled'

  return (
    <article
      aria-labelledby={titleId}
      className="relative flex flex-col rounded-xl border border-line bg-surface shadow-sm sm:flex-row"
    >
      {/* 11 px: the card's 12 px corner minus its 1 px border, so the tint
          fills the corner exactly. */}
      <div
        className={`flex flex-col justify-center rounded-t-[11px] px-6 py-6 sm:w-60 sm:shrink-0 sm:rounded-tr-none sm:rounded-bl-[11px] ${cancelled ? 'bg-paper' : 'bg-accent-soft'}`}
      >
        <p className="text-[0.8125rem]/5 font-medium text-ink-soft">Booking reference</p>
        {/* select-all: one click selects the whole reference, ready to copy. */}
        <p
          className={`mt-1 font-mono text-[1.75rem]/9 font-semibold tracking-wider select-all ${cancelled ? 'text-ink-soft' : 'text-accent-strong'}`}
        >
          {booking.reference}
        </p>
      </div>

      <Perforation />

      <div className="min-w-0 flex-1 p-6">
        <div className="flex flex-wrap items-start justify-between gap-x-4 gap-y-2">
          <h2 id={titleId} className="min-w-0 font-display text-[1.375rem]/7 font-semibold text-balance wrap-anywhere">
            {show.movie_title}
          </h2>
          {/* Words, not only colours. */}
          <Badge tone={cancelled ? 'danger' : 'success'}>{cancelled ? 'Cancelled' : 'Confirmed'}</Badge>
        </div>
        <p className="mt-1 wrap-anywhere text-ink-soft">
          {show.theatre.name} · {show.theatre.location}
        </p>

        <dl className="mt-6 grid grid-cols-2 gap-x-6 gap-y-5">
          <Detail label="Date">
            <time dateTime={show.starts_at}>{formatDay(show.starts_at)}</time>
          </Detail>
          <Detail label="Time">
            {/* Each time stays on one line; a narrow card breaks the range at the dash. */}
            <span className="tabular-nums">
              <span className="whitespace-nowrap">{formatTime(show.starts_at)}</span> –{' '}
              <span className="whitespace-nowrap">{formatTime(show.ends_at)}</span>
            </span>
          </Detail>
          <Detail label={booking.seats.length === 1 ? 'Seat' : 'Seats'} wide>
            <SeatChips labels={booking.seats} muted={cancelled} />
          </Detail>
          <Detail label="Name">{booking.customer_name}</Detail>
          <Detail label="Mobile">
            {/* The API masks the number on this page ("••••••3210"). A screen
                reader hears "ending in 3210" instead of six bullets. */}
            <span aria-hidden="true">{formatPhone(booking.phone)}</span>
            <span className="sr-only">ending in {booking.phone.slice(-4)}</span>
          </Detail>
        </dl>
      </div>
    </article>
  )
}

type DetailProps = {
  label: string
  children: ReactNode
  // Spans both columns, for the seat chips.
  wide?: boolean
}

// One labelled line of the ticket. wrap-anywhere lets a long name without
// spaces wrap instead of pushing the card wider than a phone.
function Detail({ label, children, wide = false }: DetailProps) {
  return (
    <div className={wide ? 'col-span-2' : 'min-w-0'}>
      <dt className="text-[0.8125rem]/5 text-ink-soft">{label}</dt>
      <dd className="mt-1 font-medium wrap-anywhere">{children}</dd>
    </div>
  )
}

// The tear-off line between the stub and the rest: a dashed rule with a
// half-circle bite at each end. Each bite is a circle in the page's own colour
// centred on the card's edge, so only the half inside the card shows.
// Across the card on a phone, down it from the sm breakpoint.
function Perforation() {
  return (
    <div aria-hidden="true" className="relative border-t-2 border-dashed border-line sm:border-t-0 sm:border-l-2">
      <span className="absolute top-1/2 -left-3 size-6 -translate-y-1/2 rounded-full bg-paper sm:top-0 sm:left-1/2 sm:-translate-x-1/2" />
      <span className="absolute top-1/2 -right-3 size-6 -translate-y-1/2 rounded-full bg-paper sm:top-auto sm:right-auto sm:bottom-0 sm:left-1/2 sm:-translate-x-1/2 sm:translate-y-1/2" />
    </div>
  )
}
