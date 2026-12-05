import { ArrowLeft } from 'lucide-react'
import { useState } from 'react'
import { Link } from 'react-router'
import type { Show } from '../../api/types.ts'
import { messageFor, soldOutText } from '../../lib/messages.ts'
import { dayKey, formatDay, formatTime } from '../../lib/time.ts'
import { Badge } from '../Badge.tsx'

type ShowHeaderProps = {
  show: Show
  // No seat is free (and the show has not started).
  soldOut: boolean
  // Why the last refresh of the seat map failed, or null when it worked.
  refreshError: Error | null
  // Refreshes the seat map now; resolves when that refresh has ended.
  onRetry: () => Promise<unknown>
}

// The top of the seat page: a way back, the film, where and when, and whether
// the map is live.
export function ShowHeader({ show, soldOut, refreshError, onRetry }: ShowHeaderProps) {
  return (
    <div>
      {/* Back to this theatre's shows, on the day of this show. */}
      <Link
        to={`/theatres/${show.theatre.id}?date=${dayKey(show.starts_at)}`}
        className="inline-flex items-center gap-1.5 rounded-md py-1 text-[0.8125rem]/5 font-medium text-ink-soft hover:text-ink pointer-coarse:py-2.5"
      >
        <ArrowLeft aria-hidden="true" className="size-4" />
        All showtimes
      </Link>

      <div className="mt-2 flex flex-wrap items-end justify-between gap-x-6 gap-y-3">
        <div className="min-w-0">
          {/* wrap-anywhere: a long word in a title (admins type them) wraps
              instead of making the page wider than a phone. */}
          <h1 className="font-display text-[2rem]/10 font-semibold text-balance wrap-anywhere">{show.movie_title}</h1>
          <p className="mt-1 text-ink-soft">
            {show.theatre.name} · {formatDay(show.starts_at)} ·{' '}
            <span className="whitespace-nowrap tabular-nums">
              {formatTime(show.starts_at)} – {formatTime(show.ends_at)}
            </span>
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-3">
          {soldOut && <Badge>{soldOutText}</Badge>}
          <LiveIndicator refreshError={refreshError} onRetry={onRetry} />
        </div>
      </div>
    </div>
  )
}

type LiveIndicatorProps = {
  refreshError: Error | null
  onRetry: () => Promise<unknown>
}

// The map refreshes itself every few seconds. A green dot says it is live; when
// a refresh fails, the dot turns amber and the words say why. This is not an
// alert: the map stays on screen, and the refreshes keep trying by themselves.
function LiveIndicator({ refreshError, onRetry }: LiveIndicatorProps) {
  // True from a click on Retry until that refresh ends. The map also refreshes
  // itself every few seconds, so the query's own "fetching" would light up
  // without any click.
  const [retrying, setRetrying] = useState(false)

  function retry() {
    if (retrying) {
      return
    }
    setRetrying(true)
    void onRetry().finally(() => setRetrying(false))
  }

  if (refreshError !== null) {
    return (
      <p className="flex flex-wrap items-center gap-x-2 text-[0.8125rem]/5 text-warn">
        <span aria-hidden="true" className="size-2 shrink-0 rounded-full bg-warn" />
        {messageFor(refreshError)}
        <button
          type="button"
          aria-disabled={retrying || undefined}
          onClick={retry}
          className="cursor-pointer rounded-md font-semibold underline underline-offset-2 hover:text-ink pointer-coarse:py-2.5"
        >
          {retrying ? 'Retrying…' : 'Retry'}
        </button>
      </p>
    )
  }

  return (
    <p className="flex items-center gap-2 text-[0.8125rem]/5 text-ink-soft">
      {/* A dot with a soft ring that keeps growing and fading; the ring stays still under reduced motion. */}
      <span aria-hidden="true" className="relative flex size-2">
        <span className="absolute inset-0 rounded-full bg-accent opacity-60 motion-safe:animate-ping" />
        <span className="relative size-2 rounded-full bg-accent" />
      </span>
      <span>
        <span className="font-semibold text-accent-strong">Live</span> · updated just now
      </span>
    </p>
  )
}
