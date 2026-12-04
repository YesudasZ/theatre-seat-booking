import { useId, type ReactNode } from 'react'
import { Link } from 'react-router'
import { useAdminShows } from '../../api/queries.ts'
import type { AdminShow } from '../../api/types.ts'
import { formatDay, formatTime } from '../../lib/time.ts'
import { Badge } from '../Badge.tsx'
import { EmptyState } from '../EmptyState.tsx'
import { ErrorState } from '../ErrorState.tsx'
import { Skeleton } from '../Skeleton.tsx'

type ShowsTableProps = {
  theatreId: number
  theatreName: string
}

const headerCellClass = 'px-4 py-3 text-left font-medium'
const cellClass = 'px-4 py-3'

// Every show of one theatre, past ones included, in start order.
export function ShowsTable({ theatreId, theatreName }: ShowsTableProps) {
  const showsQuery = useAdminShows(theatreId)
  const headingId = useId()
  const shows = showsQuery.data?.shows

  // Data is checked first: when a refresh in the background fails, the table
  // stays on screen instead of turning into an error.
  let content: ReactNode
  if (shows !== undefined) {
    content =
      shows.length === 0 ? (
        <EmptyState title="No shows yet." text="Shows you add for this theatre will be listed here." />
      ) : (
        <ShowRows shows={shows} labelledBy={headingId} />
      )
  } else if (showsQuery.isError) {
    content = (
      <ErrorState error={showsQuery.error} onRetry={() => void showsQuery.refetch()} retrying={showsQuery.isFetching} />
    )
  } else {
    content = <ShowsTableSkeleton />
  }

  return (
    <section aria-labelledby={headingId}>
      <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
        <h2 id={headingId} className="font-display text-[1.375rem]/7 font-semibold text-balance">
          Shows at {theatreName}
        </h2>
        {shows !== undefined && shows.length > 0 && (
          <p className="text-[0.8125rem]/5 text-ink-soft">{shows.length === 1 ? '1 show' : `${shows.length} shows`}</p>
        )}
      </div>
      <div className="mt-4">{content}</div>
    </section>
  )
}

function ShowRows({ shows, labelledBy }: { shows: AdminShow[]; labelledBy: string }) {
  return (
    // On a narrow screen the table scrolls sideways inside this box, never the
    // whole page. tabIndex={0} lets a keyboard user scroll it too; the box takes
    // its name from the section heading.
    <div
      role="region"
      aria-labelledby={labelledBy}
      tabIndex={0}
      className="overflow-x-auto rounded-xl border border-line bg-surface shadow-sm"
    >
      <table className="w-full min-w-[36rem]">
        <thead>
          <tr className="border-b border-line text-[0.8125rem]/5 text-ink-soft">
            <th scope="col" className={headerCellClass}>
              Date
            </th>
            <th scope="col" className={headerCellClass}>
              Time
            </th>
            <th scope="col" className={headerCellClass}>
              Movie
            </th>
            <th scope="col" className={`${headerCellClass} text-right`}>
              Available / total
            </th>
            <th scope="col" className={headerCellClass}>
              Status
            </th>
          </tr>
        </thead>
        <tbody className="divide-y divide-line">
          {shows.map((show) => (
            <tr key={show.id}>
              <td className={`${cellClass} whitespace-nowrap`}>
                <time dateTime={show.starts_at}>{formatDay(show.starts_at)}</time>
              </td>
              <td className={`${cellClass} whitespace-nowrap tabular-nums`}>
                {formatTime(show.starts_at)} – {formatTime(show.ends_at)}
              </td>
              {/* The movie names the row, so a screen reader moving along a column hears which show it is in. */}
              <th scope="row" className={`${cellClass} text-left font-medium`}>
                <Link
                  to={`/shows/${show.id}`}
                  className="rounded-sm text-accent-strong underline decoration-accent/40 underline-offset-4 hover:decoration-accent"
                >
                  {show.movie_title}
                </Link>
              </th>
              <td className={`${cellClass} text-right whitespace-nowrap tabular-nums`}>
                {show.available_seats} / {show.total_seats}
              </td>
              <td className={cellClass}>
                {show.started ? <Badge>Started</Badge> : <Badge tone="success">Upcoming</Badge>}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  )
}

// Stands in for the table while it loads: a header line and five rows.
function ShowsTableSkeleton() {
  return (
    <div className="rounded-xl border border-line bg-surface p-4 shadow-sm">
      <Skeleton className="h-5 w-full rounded-md" />
      {[0, 1, 2, 3, 4].map((index) => (
        <Skeleton key={index} className="mt-5 h-6 w-full rounded-md" />
      ))}
    </div>
  )
}
