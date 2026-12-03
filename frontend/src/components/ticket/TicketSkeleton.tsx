import { Skeleton } from '../Skeleton.tsx'

// The ticket's shape while the booking loads: stub, tear-off line, details.
export function TicketSkeleton() {
  return (
    <div className="flex flex-col rounded-xl border border-line bg-surface sm:flex-row">
      <p className="sr-only">Loading your ticket…</p>

      <div className="border-b-2 border-dashed border-line px-6 py-6 sm:w-60 sm:shrink-0 sm:border-r-2 sm:border-b-0">
        <Skeleton className="h-5 w-32 rounded-md" />
        <Skeleton className="mt-2 h-9 w-40 rounded-md" />
      </div>

      <div className="flex-1 p-6">
        <Skeleton className="h-7 w-2/3 rounded-md" />
        <Skeleton className="mt-2 h-5 w-1/2 rounded-md" />
        <div className="mt-6 grid grid-cols-2 gap-x-6 gap-y-5">
          <Skeleton className="h-11 rounded-md" />
          <Skeleton className="h-11 rounded-md" />
          <Skeleton className="col-span-2 h-12 rounded-md" />
          <Skeleton className="h-11 rounded-md" />
          <Skeleton className="h-11 rounded-md" />
        </div>
      </div>
    </div>
  )
}
