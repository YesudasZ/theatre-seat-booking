import type { TheatreShow } from '../../api/types.ts'
import { ShowtimeChip } from './ShowtimeChip.tsx'

type MovieShowtimesProps = {
  movieTitle: string
  // This film's shows on the chosen day, in time order.
  shows: TheatreShow[]
}

// One film and its showtimes: the title beside the chips on wider screens,
// above them on a phone.
export function MovieShowtimes({ movieTitle, shows }: MovieShowtimesProps) {
  return (
    <div className="flex flex-col gap-3 px-4 py-5 sm:flex-row sm:gap-6 sm:px-6">
      {/* sm:pt-1 lines the title up with the times inside the chips beside it. */}
      <h2 className="font-display text-[1.375rem]/7 font-semibold text-balance wrap-break-word sm:w-56 sm:shrink-0 sm:pt-1">
        {movieTitle}
      </h2>
      <ul className="flex min-w-0 flex-1 flex-wrap gap-2.5">
        {shows.map((show) => (
          <li key={show.id}>
            <ShowtimeChip show={show} />
          </li>
        ))}
      </ul>
    </div>
  )
}
