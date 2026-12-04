import { Skeleton } from '../Skeleton.tsx'

// Stands in for a theatre's page while it loads: the name, the details line,
// the seven days, the legend and two films, each as tall as the real thing, so
// the page does not jump when the data arrives.
export function ShowsPageSkeleton() {
  return (
    <div>
      <Skeleton className="h-10 w-72 max-w-full rounded-lg" />
      <Skeleton className="mt-2 h-6 w-64 max-w-full rounded-md" />
      <div className="-mx-4 mt-8 flex gap-2 overflow-hidden px-4 sm:mx-0 sm:px-0">
        {Array.from({ length: 7 }, (_, index) => (
          <Skeleton key={index} className="h-[5.375rem] w-[4.75rem] shrink-0 rounded-lg" />
        ))}
      </div>
      <Skeleton className="mt-6 h-5 w-72 max-w-full rounded-md" />
      <div className="mt-3 divide-y divide-line rounded-xl border border-line bg-surface shadow-sm">
        {Array.from({ length: 2 }, (_, index) => (
          <div key={index} className="flex flex-col gap-3 px-4 py-5 sm:flex-row sm:gap-6 sm:px-6">
            <div className="sm:w-56 sm:shrink-0 sm:pt-1">
              <Skeleton className="h-7 w-40 rounded-md" />
            </div>
            <div className="flex gap-2.5">
              <Skeleton className="h-[3.875rem] w-[7.5rem] rounded-lg" />
              <Skeleton className="h-[3.875rem] w-[7.5rem] rounded-lg" />
            </div>
          </div>
        ))}
      </div>
    </div>
  )
}
