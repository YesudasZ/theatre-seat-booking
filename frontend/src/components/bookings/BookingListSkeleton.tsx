import { Skeleton } from '../Skeleton.tsx'

// Stands in for the list while it loads, in the shape of two booking cards.
export function BookingListSkeleton() {
  return (
    <div className="flex flex-col gap-4">
      <Skeleton className="h-7 w-32 rounded-md" />
      {[0, 1].map((index) => (
        <div key={index} className="rounded-xl border border-line bg-surface shadow-sm">
          <div className="p-5">
            <div className="flex items-start justify-between gap-3">
              <Skeleton className="h-7 w-48 max-w-[60%] rounded-md" />
              <Skeleton className="h-6 w-24 rounded-full" />
            </div>
            <Skeleton className="mt-2 h-5 w-64 max-w-full rounded-md" />
            <div className="mt-5 flex flex-wrap gap-x-6 gap-y-3">
              <Skeleton className="h-11 w-20 rounded-md" />
              <Skeleton className="h-11 w-32 rounded-md" />
              <Skeleton className="h-11 w-24 rounded-md" />
            </div>
          </div>
          <div className="flex flex-wrap items-center justify-between gap-3 border-t border-line px-5 py-3">
            <Skeleton className="h-5 w-48 rounded-md" />
            <Skeleton className="h-10 w-32 rounded-lg" />
          </div>
        </div>
      ))}
    </div>
  )
}
