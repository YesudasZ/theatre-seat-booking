import { Armchair, ArrowLeft, MapPin } from 'lucide-react'
import type { ReactNode } from 'react'
import { Link, useParams, useSearchParams } from 'react-router'
import { useTheatre, useTheatreShows } from '../api/queries.ts'
import type { TheatreShow } from '../api/types.ts'
import { DateStrip } from '../components/browse/DateStrip.tsx'
import { MovieShowtimes } from '../components/browse/MovieShowtimes.tsx'
import { ShowsPageSkeleton } from '../components/browse/ShowsPageSkeleton.tsx'
import { ShowtimeLegend } from '../components/browse/ShowtimeChip.tsx'
import { EmptyState } from '../components/EmptyState.tsx'
import { ErrorState } from '../components/ErrorState.tsx'
import { usePageTitle } from '../components/usePageTitle.ts'
import { isNotFound, noShowsOnDayText, theatreNotFoundText } from '../lib/messages.ts'
import { dayKey, nextDays } from '../lib/time.ts'
import { NotFoundPage } from './NotFoundPage.tsx'

// The API sends a theatre's shows for exactly this many days, today first.
const daysShown = 7

export function ShowsPage() {
  const params = useParams()
  const theatreId = theatreIdFrom(params.theatreId)
  // An address like /theatres/abc can never name a theatre, so the API is not asked.
  if (theatreId === null) {
    return <NotFoundPage message={theatreNotFoundText} />
  }
  return <TheatreShows theatreId={theatreId} />
}

// The page itself. A component of its own, because hooks cannot be skipped:
// this way the requests only start once the id is known to be a number.
function TheatreShows({ theatreId }: { theatreId: number }) {
  const theatreQuery = useTheatre(theatreId)
  const showsQuery = useTheatreShows(theatreId)
  const [searchParams, setSearchParams] = useSearchParams()
  const theatre = theatreQuery.data?.theatre
  const showsData = showsQuery.data
  usePageTitle(theatre?.name ?? 'Choose a show')

  if (isNotFound(theatreQuery.error) || isNotFound(showsQuery.error)) {
    return <NotFoundPage message={theatreNotFoundText} />
  }

  function selectDay(day: string) {
    // replace: changing the day adds no history entry, so Back still leaves
    // the page. preventScrollReset: without it the router scrolls to the top
    // on every change of address, this one included.
    setSearchParams({ date: day }, { replace: true, preventScrollReset: true })
  }

  function retry() {
    void theatreQuery.refetch()
    void showsQuery.refetch()
  }

  let content: ReactNode
  if (theatre === undefined || showsData === undefined) {
    // The page needs both answers. Until it has them: the error if a request
    // failed, otherwise the placeholders.
    const error = theatreQuery.error ?? showsQuery.error
    content = error === null ? <ShowsPageSkeleton /> : <ErrorState error={error} onRetry={retry} />
  } else {
    const days = nextDays(showsData.server_time, daysShown)
    const requestedDay = searchParams.get('date')
    // No date in the address, or one that is not in the strip (an old link, a typo): today.
    const selectedDay = requestedDay !== null && days.includes(requestedDay) ? requestedDay : days[0]
    const movies = groupByMovie(showsData.shows.filter((show) => dayKey(show.starts_at) === selectedDay))

    content = (
      <>
        <header>
          <h1 className="font-display text-[2rem]/10 font-semibold text-balance wrap-break-word">{theatre.name}</h1>
          <p className="mt-2 flex flex-wrap gap-x-5 gap-y-1 text-ink-soft">
            <span className="flex items-start gap-1.5">
              <MapPin aria-hidden="true" className="mt-1 size-4 shrink-0" />
              {theatre.location}
            </span>
            <span className="flex items-start gap-1.5">
              <Armchair aria-hidden="true" className="mt-1 size-4 shrink-0" />
              {theatre.total_seats} seats
            </span>
          </p>
        </header>

        <div className="mt-8">
          <DateStrip days={days} selectedDay={selectedDay} onSelectDay={selectDay} />
        </div>

        {movies.length === 0 ? (
          <div className="mt-6">
            <EmptyState title={noShowsOnDayText} />
          </div>
        ) : (
          <>
            <div className="mt-6">
              <ShowtimeLegend />
            </div>
            <ul className="mt-3 divide-y divide-line rounded-xl border border-line bg-surface shadow-sm">
              {movies.map((movie) => (
                <li key={movie.movieTitle}>
                  <MovieShowtimes movieTitle={movie.movieTitle} shows={movie.shows} />
                </li>
              ))}
            </ul>
          </>
        )}
      </>
    )
  }

  return (
    <>
      <Link
        to="/"
        className="inline-flex items-center gap-1.5 rounded-md py-2 font-medium text-ink-soft transition-colors hover:text-ink pointer-coarse:py-2.5"
      >
        <ArrowLeft aria-hidden="true" className="size-4" />
        All theatres
      </Link>
      <div className="mt-2">{content}</div>
    </>
  )
}

type MovieShows = {
  movieTitle: string
  shows: TheatreShow[]
}

// Puts the day's shows together by film. The API sends shows in start order and
// this keeps that order: films come in the order of their first show, and each
// film's showtimes stay in time order.
function groupByMovie(shows: TheatreShow[]): MovieShows[] {
  const movies: MovieShows[] = []
  for (const show of shows) {
    const movie = movies.find((entry) => entry.movieTitle === show.movie_title)
    if (movie === undefined) {
      movies.push({ movieTitle: show.movie_title, shows: [show] })
    } else {
      movie.shows.push(show)
    }
  }
  return movies
}

// The theatre id from the address as a number, or null when that part of the
// address is not made of digits only.
function theatreIdFrom(value: string | undefined): number | null {
  if (value === undefined || !/^\d+$/.test(value)) {
    return null
  }
  return Number(value)
}
