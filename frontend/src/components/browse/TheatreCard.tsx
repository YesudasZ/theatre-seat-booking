import { Armchair, ArrowRight, Clapperboard, MapPin } from 'lucide-react'
import { Link } from 'react-router'
import type { Theatre } from '../../api/types.ts'
import { formatDay, formatTime, isToday } from '../../lib/time.ts'
import { Skeleton } from '../Skeleton.tsx'
import { LayoutThumbnail } from './LayoutThumbnail.tsx'

// The card's frame. The skeleton uses it too, so it has the card's shape.
const cardFrame = 'flex h-full flex-col rounded-xl border border-line bg-surface p-5 shadow-sm'

// The band at the top of the card that holds the picture of the hall. Its
// height is fixed whatever the hall's shape, so the names line up across a row
// of cards. The skeleton uses it too.
const hallBand = 'mb-4 h-24 rounded-lg'

type TheatreCardProps = {
  theatre: Theatre
  // The server's clock from the same answer. "Today" follows the server's
  // calendar, not the browser's, which may be set wrong.
  serverTime: string
}

// One theatre on the home page. The whole card is one link, so a click
// anywhere on it works, and it can be opened in a new tab.
export function TheatreCard({ theatre, serverTime }: TheatreCardProps) {
  return (
    <Link
      to={`/theatres/${theatre.id}`}
      className={`group ${cardFrame} transition hover:border-accent/50 hover:shadow-md`}
    >
      {/* Above the name rather than beside it, so a long name keeps the card's full width. */}
      <div className={`${hallBand} flex items-center justify-center bg-paper p-3`}>
        <LayoutThumbnail layout={theatre.layout} />
      </div>
      <h2 className="font-display text-[1.375rem]/7 font-semibold text-balance wrap-break-word">{theatre.name}</h2>
      <p className="mt-1 flex items-start gap-1.5 text-ink-soft">
        <MapPin aria-hidden="true" className="mt-1 size-4 shrink-0" />
        {theatre.location}
      </p>
      <p className="mt-4 mb-5 flex flex-wrap gap-x-4 gap-y-1 text-[0.8125rem]/5 text-ink-soft">
        <span className="flex items-center gap-1.5">
          <Armchair aria-hidden="true" className="size-4 shrink-0" />
          {theatre.total_seats} seats
        </span>
        {/* Left out at 0: the "Next show" line below already says when the next one is. */}
        {theatre.shows_today > 0 && (
          <span className="flex items-center gap-1.5">
            <Clapperboard aria-hidden="true" className="size-4 shrink-0" />
            {theatre.shows_today === 1 ? '1 show today' : `${theatre.shows_today} shows today`}
          </span>
        )}
      </p>
      {/* mt-auto pushes this line to the bottom, so it lines up across a row of cards. */}
      <div className="mt-auto flex items-center justify-between gap-3 border-t border-line pt-4">
        <NextShow nextShowAt={theatre.next_show_at} serverTime={serverTime} />
        <ArrowRight
          aria-hidden="true"
          className="size-5 shrink-0 text-accent transition-transform motion-safe:group-hover:translate-x-1"
        />
      </div>
    </Link>
  )
}

// Stands in for a card while the theatres load.
export function TheatreCardSkeleton() {
  return (
    <div className={cardFrame}>
      <Skeleton className={hallBand} />
      <Skeleton className="h-7 w-3/5 rounded-md" />
      <Skeleton className="mt-1 h-6 w-2/5 rounded-md" />
      <Skeleton className="mt-4 mb-5 h-5 w-1/2 rounded-md" />
      <div className="mt-auto border-t border-line pt-4">
        <Skeleton className="h-6 w-3/5 rounded-md" />
      </div>
    </div>
  )
}

// "Next show: Today, 6:30 PM", or "Next show: Fri 5 Dec, 10:00 AM" when it is on a later day.
function NextShow({ nextShowAt, serverTime }: { nextShowAt: string | null; serverTime: string }) {
  if (nextShowAt === null) {
    return <p className="text-ink-soft">No upcoming shows</p>
  }
  const day = isToday(nextShowAt, serverTime) ? 'Today' : formatDay(nextShowAt)
  return (
    <p>
      <span className="text-ink-soft">Next show:</span>{' '}
      <time dateTime={nextShowAt} className="font-semibold tabular-nums">
        {day}, {formatTime(nextShowAt)}
      </time>
    </p>
  )
}
