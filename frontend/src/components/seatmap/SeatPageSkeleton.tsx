import { Skeleton } from '../Skeleton.tsx'
import { usePageTitle } from '../usePageTitle.ts'
import { ScreenArc } from './ScreenArc.tsx'

// Sixty placeholder seats: six rows of ten.
const placeholderSeats = Array.from({ length: 60 }, (_, position) => position)

// The seat page while the seat map loads: the same layout as the real page
// (header, dark hall, summary column), so nothing jumps when the data arrives.
export function SeatPageSkeleton() {
  usePageTitle('Choose your seats')

  return (
    <div>
      {/* The placeholders are hidden from screen readers; this line tells them what is happening. */}
      <p role="status" className="sr-only">
        Loading the seat map…
      </p>

      <Skeleton className="h-5 w-28 rounded-md" />
      <Skeleton className="mt-3 h-10 w-64 max-w-full rounded-lg" />
      <Skeleton className="mt-2 h-6 w-80 max-w-full rounded-md" />

      <div className="mt-6 lg:grid lg:grid-cols-[minmax(0,1fr)_320px] lg:items-start lg:gap-8">
        {/* text-seat-text: the skeleton blocks take a tint of the text colour, so they show as dim light blocks on the dark hall. */}
        <div className="rounded-2xl bg-hall p-4 text-seat-text sm:p-6">
          <ScreenArc />
          <div className="mx-auto mt-6 grid max-w-md grid-cols-10 gap-1.5">
            {/* The same rounded-top chair shape as a real seat. */}
            {placeholderSeats.map((position) => (
              <Skeleton key={position} className="aspect-square rounded-t-[6px] rounded-b-[3px]" />
            ))}
          </div>
          <Skeleton className="mx-auto mt-8 h-5 w-64 max-w-full rounded-md" />
        </div>

        <div className="hidden rounded-xl border border-line bg-surface p-5 shadow-sm lg:block">
          <Skeleton className="h-7 w-32 rounded-md" />
          <Skeleton className="mt-4 h-8 w-full rounded-lg" />
          <Skeleton className="mt-6 h-10 w-full rounded-lg" />
          <Skeleton className="mt-3 h-5 w-full rounded-md" />
        </div>
      </div>
    </div>
  )
}
