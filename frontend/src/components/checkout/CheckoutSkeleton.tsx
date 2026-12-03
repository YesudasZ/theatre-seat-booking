import { Skeleton } from '../Skeleton.tsx'

// The checkout's two cards while the hold loads, in the same places, so
// nothing jumps when the real content arrives.
export function CheckoutSkeleton() {
  return (
    <div className="mt-6 grid gap-6 lg:grid-cols-2 lg:items-start lg:gap-8">
      <p className="sr-only">Loading your seats…</p>

      <div className="rounded-xl border border-line bg-surface p-5 sm:p-6">
        <Skeleton className="h-14 w-full rounded-lg" />
        <Skeleton className="mt-5 h-7 w-2/3 rounded-md" />
        <Skeleton className="mt-3 h-5 w-3/4 rounded-md" />
        <Skeleton className="mt-2 h-5 w-1/2 rounded-md" />
        <Skeleton className="mt-5 h-5 w-16 rounded-md" />
        <div className="mt-2 flex gap-2">
          <Skeleton className="h-7 w-12 rounded-md" />
          <Skeleton className="h-7 w-12 rounded-md" />
        </div>
      </div>

      <div className="rounded-xl border border-line bg-surface p-5 sm:p-6">
        <Skeleton className="h-7 w-36 rounded-md" />
        <Skeleton className="mt-2 h-5 w-4/5 rounded-md" />
        <Skeleton className="mt-6 h-5 w-24 rounded-md" />
        <Skeleton className="mt-1.5 h-10 w-full rounded-lg" />
        <Skeleton className="mt-5 h-5 w-32 rounded-md" />
        <Skeleton className="mt-1.5 h-10 w-full rounded-lg" />
        <div className="mt-6 flex flex-col gap-3 sm:flex-row">
          <Skeleton className="h-10 w-full rounded-lg sm:w-40" />
          <Skeleton className="h-10 w-full rounded-lg sm:w-32" />
        </div>
      </div>
    </div>
  )
}
