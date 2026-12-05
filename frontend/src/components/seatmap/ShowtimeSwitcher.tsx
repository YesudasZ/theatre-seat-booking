import { useEffect, useRef } from 'react'
import { Link } from 'react-router'
import { useTheatreShows } from '../../api/queries.ts'
import type { Show, TheatreShow } from '../../api/types.ts'
import { soldOutReasonText, soldOutText } from '../../lib/messages.ts'
import { centreInRow } from '../../lib/scroll.ts'
import { dayKey, formatDay, formatTime } from '../../lib/time.ts'
import { closedLook } from '../browse/ShowtimeChip.tsx'

// Every chip in the row: 40 px tall (44 px on a touch screen). The minimum
// width fits the widest time, "10:00 AM", so a chip with a shorter time is not
// narrower. Intl puts an ordinary space before "PM", so whitespace-nowrap keeps
// "7:45 PM" on one line.
const chipShape =
  'flex min-h-10 min-w-[6.75rem] items-center justify-center gap-2 rounded-lg border px-4 whitespace-nowrap pointer-coarse:min-h-11'

// The times this film plays in this theatre on the same day, as a row of chips
// above the hall: a way to switch show without going back to the list. The row
// is an extra, so it shows nothing while the list loads, when it failed, or
// when there is no other time to go to. The seat map has its own loading and
// error states. The list is the shows page's: today and the next six days, so a
// show further ahead (one an admin added) gets no row.
export function ShowtimeSwitcher({ show }: { show: Show }) {
  // The theatre's shows page asks for the same list, so after coming from there
  // it is already cached and the row appears together with the map.
  const theatreShows = useTheatreShows(show.theatre.id)
  const shows = theatreShows.data?.shows
  // The data is checked, not the error: when a refresh in the background fails,
  // the row keeps the last list instead of disappearing.
  if (shows === undefined) {
    return null
  }

  // The API sends shows in start order, and filter keeps that order.
  const day = dayKey(show.starts_at)
  const showtimes = shows.filter(
    (showtime) =>
      showtime.movie_title === show.movie_title &&
      dayKey(showtime.starts_at) === day &&
      // A show that has started is closed for booking: nothing to switch to.
      // The current one stays even then, to mark where the user is.
      (showtime.id === show.id || !showtime.started),
  )

  // Nothing to switch to. The second check is for a list cached before this
  // show was added: the row waits for the fresh copy the query fetches on mount.
  if (showtimes.length < 2 || !showtimes.some((showtime) => showtime.id === show.id)) {
    return null
  }

  return (
    // The margin is here, not on the page, so the row leaves no gap when it
    // shows nothing. The name says what the links are even out of context, as
    // in a screen reader's list of landmarks.
    <nav aria-label={`Showtimes for ${show.movie_title} on ${formatDay(show.starts_at)}`} className="mt-6">
      <ShowtimeRow showtimes={showtimes} currentShowId={show.id} />
    </nav>
  )
}

type ShowtimeRowProps = {
  showtimes: TheatreShow[]
  currentShowId: number
}

// The row of chips. A phone fits only three, so the current one can start out
// of view: when the row first appears, it is brought into the middle. Each show
// gets its own seat page, so this happens again after every switch.
function ShowtimeRow({ showtimes, currentShowId }: ShowtimeRowProps) {
  const rowRef = useRef<HTMLUListElement>(null)

  useEffect(() => {
    const row = rowRef.current
    const current = row?.querySelector('[aria-current="page"]')
    if (row && current) {
      centreInRow(row, current)
    }
  }, [])

  return (
    // Like the date strip: on a phone the row scrolls sideways by itself
    // instead of the whole page, and runs to the screen edges (-mx-4). The 4 px
    // of padding leave room for the focus ring, which the scrolling box would
    // otherwise cut off; -my-1 gives that room back to the page.
    <ul ref={rowRef} className="-mx-4 -my-1 flex gap-2 overflow-x-auto px-4 py-1 sm:-mx-1 sm:px-1">
      {showtimes.map((showtime) => (
        <li key={showtime.id}>
          <ShowtimeOption showtime={showtime} current={showtime.id === currentShowId} />
        </li>
      ))}
    </ul>
  )
}

type ShowtimeOptionProps = {
  showtime: TheatreShow
  // True for the show whose seat page this is.
  current: boolean
}

// One chip: the show on screen, another show to switch to, or a sold-out one.
function ShowtimeOption({ showtime, current }: ShowtimeOptionProps) {
  const time = (
    <time dateTime={showtime.starts_at} className="font-semibold tabular-nums">
      {formatTime(showtime.starts_at)}
    </time>
  )

  // Marked like the chosen day of the date strip, in three ways: aria-current
  // for screen readers, a tint and an underline for the eye. Checked first, so
  // it never says "Sold out": the page header does that, from the seat map,
  // which is fresher than this list.
  if (current) {
    return (
      <span aria-current="page" className={`${chipShape} relative border-accent/30 bg-accent-soft text-accent-strong`}>
        {time}
        <span aria-hidden="true" className="absolute inset-x-3 -bottom-px h-0.5 rounded-full bg-accent" />
      </span>
    )
  }

  // The closed look of a chip on the shows page. Not a link, as there is no
  // seat to pick, and it says so in words: the dashed border is not the only sign.
  if (showtime.available_seats === 0) {
    return (
      <span
        title={soldOutReasonText}
        className={`${chipShape} ${closedLook} cursor-not-allowed text-ink-soft`}
      >
        {time}
        <span className="text-[0.8125rem]/5">{soldOutText}</span>
      </span>
    )
  }

  // A plain link is enough: the seat page gives each show its own copy of its
  // state, so the selection starts empty on the new show.
  return (
    <Link
      to={`/shows/${showtime.id}`}
      className={`${chipShape} border-line bg-surface text-ink transition-colors hover:border-accent/50`}
    >
      {time}
    </Link>
  )
}
