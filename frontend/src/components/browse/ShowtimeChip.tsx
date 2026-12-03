import { Link } from 'react-router'
import type { TheatreShow } from '../../api/types.ts'
import { showStartedBannerText, soldOutText } from '../../lib/messages.ts'
import { formatTime } from '../../lib/time.ts'

// The three looks a showtime can have. The legend below uses the same classes,
// so the key and the chips always match. Every chip also says its state in
// words, so colour is never the only sign.
const availableLook = 'border-accent/40 bg-surface'
const fillingFastLook = 'border-warn/40 bg-warn-soft'
const closedLook = 'border-dashed border-ink-soft/40 bg-paper'

const chipShape = 'flex min-w-[7.5rem] flex-col items-center rounded-lg border px-3 py-2 text-center'

// Shown when the pointer rests on a sold-out chip, to say why it cannot be chosen.
const soldOutReason = 'Every seat is booked or held right now.'

// One showtime: the start time, and below it how many seats are left, or why
// it cannot be booked.
export function ShowtimeChip({ show }: { show: TheatreShow }) {
  const time = (
    <time dateTime={show.starts_at} className="font-semibold tabular-nums">
      {formatTime(show.starts_at)}
    </time>
  )

  // "Started" wins over "Sold out": once a show has begun, booking is closed
  // even with seats left. Neither is a link, because there is nothing to book.
  if (show.started || show.available_seats === 0) {
    return (
      <div
        title={show.started ? showStartedBannerText : soldOutReason}
        className={`${chipShape} ${closedLook} cursor-not-allowed text-ink-soft`}
      >
        {time}
        <span className="text-[0.8125rem]/5">{show.started ? 'Started' : soldOutText}</span>
      </div>
    )
  }

  // A fifth of the seats or fewer are left (available ≤ total ÷ 5), written as
  // a multiplication so the check stays in whole numbers.
  const fillingFast = show.available_seats * 5 <= show.total_seats
  return (
    <Link
      to={`/shows/${show.id}`}
      className={`${chipShape} transition-colors ${
        fillingFast ? `${fillingFastLook} hover:border-warn` : `${availableLook} hover:border-accent hover:bg-accent-soft`
      }`}
    >
      {time}
      <span className={`text-[0.8125rem]/5 font-medium ${fillingFast ? 'text-warn' : 'text-accent-strong'}`}>
        {fillingFast ? `Filling fast · ${show.available_seats} left` : `${show.available_seats} left`}
      </span>
    </Link>
  )
}

// The key to the three chip looks, with a small sample of each.
export function ShowtimeLegend() {
  return (
    <ul aria-label="Legend" className="flex flex-wrap gap-x-5 gap-y-1 text-[0.8125rem]/5 text-ink-soft">
      <LegendItem look={availableLook} label="Available" />
      <LegendItem look={fillingFastLook} label="Filling fast" />
      <LegendItem look={closedLook} label={soldOutText} />
    </ul>
  )
}

function LegendItem({ look, label }: { look: string; label: string }) {
  return (
    <li className="flex items-center gap-1.5">
      <span aria-hidden="true" className={`size-3.5 rounded-sm border ${look}`} />
      {label}
    </li>
  )
}
