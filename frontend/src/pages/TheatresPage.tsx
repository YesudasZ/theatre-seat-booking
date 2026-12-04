import { useTheatres } from '../api/queries.ts'
import { TheatreCard, TheatreCardSkeleton } from '../components/browse/TheatreCard.tsx'
import { EmptyState } from '../components/EmptyState.tsx'
import { ErrorState } from '../components/ErrorState.tsx'
import { usePageTitle } from '../components/usePageTitle.ts'

// One card per row on a phone, two on a tablet, three on a laptop. The skeleton
// uses the same grid, so the cards appear where their placeholders stood.
const gridClass = 'grid gap-4 sm:grid-cols-2 lg:grid-cols-3 lg:gap-6'

export function TheatresPage() {
  usePageTitle('Choose a theatre')
  return (
    <>
      <h1 className="font-display text-[2rem]/10 font-semibold text-balance">Choose a theatre</h1>
      <div className="mt-8">
        <TheatreList />
      </div>
    </>
  )
}

// The cards, or what stands in their place: placeholders while they load, the
// error with a Retry button, or a note that there are none.
function TheatreList() {
  const theatresQuery = useTheatres()
  const data = theatresQuery.data

  if (data === undefined) {
    if (theatresQuery.isError) {
      return <ErrorState error={theatresQuery.error} onRetry={() => void theatresQuery.refetch()} />
    }
    return (
      <div className={gridClass}>
        {Array.from({ length: 3 }, (_, index) => (
          <TheatreCardSkeleton key={index} />
        ))}
      </div>
    )
  }

  if (data.theatres.length === 0) {
    return <EmptyState title="No theatres yet." />
  }

  return (
    <ul className={gridClass}>
      {data.theatres.map((theatre) => (
        <li key={theatre.id}>
          <TheatreCard theatre={theatre} serverTime={data.server_time} />
        </li>
      ))}
    </ul>
  )
}
