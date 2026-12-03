type SkeletonProps = {
  // Size and shape, for example "h-5 w-40 rounded-md". Required: without a
  // size the block is invisible.
  className: string
}

// A pulsing placeholder block shown while data loads.
// bg-current/10 is the surrounding text colour at 10 %: a soft grey on the
// light pages, and a dim light block on a dark panel that sets a light text
// colour (the hall).
export function Skeleton({ className }: SkeletonProps) {
  return (
    <div aria-hidden="true" className={`animate-pulse bg-current/10 motion-reduce:animate-none ${className}`} />
  )
}
