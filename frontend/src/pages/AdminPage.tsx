import { useId, useState, type ReactNode } from 'react'
import { useTheatres } from '../api/queries.ts'
import { CreateShowForm } from '../components/admin/CreateShowForm.tsx'
import { ShowsTable } from '../components/admin/ShowsTable.tsx'
import { Banner } from '../components/Banner.tsx'
import { EmptyState } from '../components/EmptyState.tsx'
import { ErrorState } from '../components/ErrorState.tsx'
import { Skeleton } from '../components/Skeleton.tsx'
import { usePageTitle } from '../components/usePageTitle.ts'
import { dayKey } from '../lib/time.ts'

// The form beside the table on a wide screen. minmax(0, 1fr) lets the table's
// column be narrower than the table, so the table scrolls inside its own box.
const columnsClass = 'grid grid-cols-1 gap-8 lg:grid-cols-[24rem_minmax(0,1fr)] lg:items-start'

export function AdminPage() {
  usePageTitle('Manage shows')
  const theatresQuery = useTheatres()
  // The theatre the admin picked. null until they pick one: the first theatre is shown until then.
  const [pickedTheatreId, setPickedTheatreId] = useState<number | null>(null)
  const formHeadingId = useId()

  // Data is checked first: when a refresh in the background fails, the form keeps
  // what the admin typed instead of turning into an error.
  let content: ReactNode
  if (theatresQuery.data) {
    const { theatres, server_time } = theatresQuery.data
    // The first theatre stands in until the admin picks one (or if the picked one is gone).
    const theatre = theatres.find((candidate) => candidate.id === pickedTheatreId) ?? theatres.at(0)
    if (theatre === undefined) {
      content = <EmptyState title="No theatres yet." />
    } else {
      content = (
        <div className={columnsClass}>
          <section
            aria-labelledby={formHeadingId}
            className="rounded-xl border border-line bg-surface p-5 shadow-sm sm:p-6"
          >
            <h2 id={formHeadingId} className="font-display text-[1.375rem]/7 font-semibold">
              Add a show
            </h2>
            <div className="mt-5">
              <CreateShowForm
                theatres={theatres}
                theatreId={theatre.id}
                onTheatreChange={setPickedTheatreId}
                today={dayKey(server_time)}
              />
            </div>
          </section>
          <ShowsTable theatreId={theatre.id} theatreName={theatre.name} />
        </div>
      )
    }
  } else if (theatresQuery.isError) {
    content = (
      <ErrorState
        error={theatresQuery.error}
        onRetry={() => void theatresQuery.refetch()}
        retrying={theatresQuery.isFetching}
      />
    )
  } else {
    content = (
      <div className={columnsClass}>
        <Skeleton className="h-[32rem] rounded-xl" />
        <Skeleton className="h-80 rounded-xl" />
      </div>
    )
  }

  return (
    <div>
      <h1 className="font-display text-[2rem]/10 font-semibold text-balance">Manage shows</h1>
      <div className="mt-6">
        <Banner tone="info">Open page — no sign-in, as the assignment allows.</Banner>
      </div>
      <div className="mt-8">{content}</div>
    </div>
  )
}
