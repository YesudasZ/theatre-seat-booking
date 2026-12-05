import { Link } from 'react-router'
import type { TheatreShow } from '../../api/types.ts'
import { showStartedBannerText, soldOutReasonText, soldOutText } from '../../lib/messages.ts'
import { formatTime } from '../../lib/time.ts'

// The three looks a showtime can have. The legend below uses the same classes,
// so the key and the chips always match. Every chip also says its state in
// words, so colour is never the only sign.
const availableLook = 'border-accent/40 bg-surface'
const fillingFastLook = 'border-warn/40 bg-warn-soft'
// The seat page's showtime row uses the closed look too, for a sold-out show.
export const closedLook = 'border-dashed border-ink-soft/40 bg-paper'

const chipShape = 'flex min-w-[7.5rem] flex-col items-center rounded-lg border px-3 py-2 text-center'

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
        title={show.started ? showStartedBannerText : soldOutReasonText}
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
      // relative: the availability bar is placed against the chip's bottom edge.
      className={`relative ${chipShape} transition-colors ${
        fillingFast ? `${fillingFastLook} hover:border-warn` : `${availableLook} hover:border-accent hover:bg-accent-soft`
      }`}
    >
      {time}
      <span className={`text-[0.8125rem]/5 font-medium ${fillingFast ? 'text-warn' : 'text-accent-strong'}`}>
        {fillingFast ? `Filling fast · ${show.available_seats} left` : `${show.available_seats} left`}
      </span>
      {/* total_seats is above 0 here: this show has at least one free seat. */}
      <AvailabilityBar share={show.available_seats / show.total_seats} fillingFast={fillingFast} />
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

type AvailabilityBarProps = {
  // The share of the seats still free, from 0 (none) to 1 (all).
  share: number
  // The chip's own rule: the bar takes the warn tone, like the chip.
  fillingFast: boolean
}

// A thin bar near the bottom of a bookable chip. The pale track stands for all
// the seats and the solid part for the free ones, so the bar shortens as the
// show fills up. Decoration only (aria-hidden): the chip already says the
// number in words. It keeps 8 px from the chip's sides (inset-x-2), clear of the
// rounded corners, so even one free seat in a big hall still shows a sliver.
function AvailabilityBar({ share, fillingFast }: AvailabilityBarProps) {
  return (
    <span
      aria-hidden="true"
      className={`absolute inset-x-2 bottom-1 h-[3px] overflow-hidden rounded-full ${fillingFast ? 'bg-warn/20' : 'bg-accent/15'}`}
    >
      <span className={`block h-full ${fillingFast ? 'bg-warn' : 'bg-accent'}`} style={{ width: `${share * 100}%` }} />
    </span>
  )
}
