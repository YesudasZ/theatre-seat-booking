import { useId } from 'react'
import type { Booking } from '../../api/types.ts'
import { BookingCard } from './BookingCard.tsx'

type BookingListProps = {
  bookings: Booking[]
  onCancel: (booking: Booking) => void
}

// The bookings in two groups: shows still to come, soonest first, then shows that
// have started, latest first. (The API lists them by when they were booked.)
export function BookingList({ bookings, onCancel }: BookingListProps) {
  // filter makes new arrays, so sort does not reorder the cached API answer.
  const upcoming = bookings
    .filter((booking) => !booking.show.started)
    .sort((first, second) => showStart(first) - showStart(second))
  const past = bookings
    .filter((booking) => booking.show.started)
    .sort((first, second) => showStart(second) - showStart(first))

  return (
    <div className="flex flex-col gap-10">
      {upcoming.length > 0 && <BookingGroup title="Upcoming" bookings={upcoming} onCancel={onCancel} />}
      {past.length > 0 && <BookingGroup title="Past" bookings={past} onCancel={onCancel} />}
    </div>
  )
}

type BookingGroupProps = {
  title: string
  bookings: Booking[]
  onCancel: (booking: Booking) => void
}

function BookingGroup({ title, bookings, onCancel }: BookingGroupProps) {
  const headingId = useId()
  return (
    <section aria-labelledby={headingId}>
      <h2 id={headingId} className="font-display text-[1.375rem]/7 font-semibold">
        {title}
      </h2>
      <ul className="mt-4 flex flex-col gap-4">
        {bookings.map((booking) => (
          <li key={booking.reference}>
            <BookingCard booking={booking} onCancel={onCancel} />
          </li>
        ))}
      </ul>
    </section>
  )
}

function showStart(booking: Booking): number {
  return Date.parse(booking.show.starts_at)
}
