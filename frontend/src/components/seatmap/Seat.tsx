import { X } from 'lucide-react'
import type { MouseEvent } from 'react'
// Called SeatData here, because Seat is the name of this component.
import type { Seat as SeatData } from '../../api/types.ts'
import { playSelectPop } from './motion.ts'
import { heldStripes, seatLookClasses, seatPlacement, seatShape, type SeatLook } from './seatStyles.ts'

type SeatProps = {
  seat: SeatData
  selected: boolean
  // True for a seat of this tab's own live hold. It looks held, like anyone's,
  // but its label and tooltip say it is the user's.
  heldByYou: boolean
  // False once the show has started: then no seat can be chosen.
  interactive: boolean
  // True for the one seat the Tab key reaches (see SeatMap).
  tabbable: boolean
  // Adds or removes the seat. Returns true only when the seat was added.
  onToggle: (seat: SeatData) => boolean
  onFocus: (seatId: number) => void
}

// The tooltip of a seat that cannot be chosen.
const titles: Partial<Record<SeatLook, string>> = {
  held: 'Held by another customer — may free up in a few minutes',
  booked: 'Booked',
}
const heldByYouTitle = 'Held by you — continue to checkout or release the seats'

// One seat of the map. A seat that can be chosen is a real <button>, so mouse,
// touch and keyboard all work. Any other seat is a <span> that screen readers
// read as a picture with a name (role="img"), and Tab skips it.
export function Seat({ seat, selected, heldByYou, interactive, tabbable, onToggle, onFocus }: SeatProps) {
  // The API's status wins over the user's pick: a selected seat that a refresh
  // shows as taken must look taken at once. The page then drops it from the
  // selection.
  let look: SeatLook = seat.status
  if (seat.status === 'available' && selected) {
    look = 'selected'
  }

  // "Row A, seat 5, available". The last word is the look's own name, except
  // for the user's own held seats: "Row A, seat 5, held by you".
  const ownHold = look === 'held' && heldByYou
  const label = `Row ${seat.row}, seat ${seat.number}, ${ownHold ? 'held by you' : look}`
  const classes = `flex size-full items-center justify-center text-xs leading-none tabular-nums transition-colors select-none ${seatShape} ${seatLookClasses[look]}`

  function handleClick(event: MouseEvent<HTMLButtonElement>) {
    // The pop only plays when the seat was really added: not when it was
    // removed, and not when the seat limit refused it.
    if (onToggle(seat)) {
      playSelectPop(event.currentTarget)
    }
  }

  if (interactive && seat.status === 'available') {
    // A free seat brightens its outline and lifts its fill under the mouse or
    // the keyboard focus. The focus outline is white: the page's usual accent
    // outline is hard to see on the dark hall. Below 1024 px the "Your seats"
    // bar sticks to the bottom of the screen; the bottom scroll margin makes the
    // browser scroll a seat that gets keyboard focus up above the bar.
    const highlight = selected
      ? ''
      : 'hover:border-seat-text hover:bg-hall-raised focus-visible:border-seat-text focus-visible:bg-hall-raised'
    return (
      <button
        type="button"
        aria-pressed={selected}
        aria-label={label}
        tabIndex={tabbable ? 0 : -1}
        // SeatMap finds the seat an arrow key moves to by this id.
        data-seat-id={seat.id}
        onClick={handleClick}
        onFocus={() => onFocus(seat.id)}
        style={seatPlacement(seat)}
        className={`${classes} cursor-pointer focus-visible:outline-white max-lg:scroll-mb-24 ${highlight}`}
      >
        {seat.number}
      </button>
    )
  }

  return (
    <span
      role="img"
      aria-label={label}
      title={ownHold ? heldByYouTitle : titles[look]}
      style={look === 'held' ? { ...seatPlacement(seat), ...heldStripes } : seatPlacement(seat)}
      className={classes}
    >
      {look === 'booked' ? <X aria-hidden="true" strokeWidth={2.5} className="size-[55%]" /> : seat.number}
    </span>
  )
}
