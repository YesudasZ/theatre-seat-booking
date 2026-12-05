import type { TheatreLayout } from '../../api/types.ts'

// Every hall is drawn at the same scale: a big hall makes a big picture and a
// small studio a small one, as on a floor plan.
const cellPixels = 6

// The empty space above the first row of seats, in seat cells. The screen sits in it.
const screenRows = 2

// A small dot picture of a hall for its theatre card: the screen at the top and
// one dot per seat, placed by the seat's grid_row and grid_col as on the seat
// map. A column or row without seats stays empty, so aisles, gaps and short
// rows show, and halls that differ look different.
// All of it is decoration (aria-hidden): the card already says the number of
// seats in words.
export function LayoutThumbnail({ layout }: { layout: TheatreLayout }) {
  const height = layout.rows + screenRows
  return (
    // One unit of the viewBox is one seat cell, so the picture has the hall's
    // true shape. A hall too big for the box the card gives it shrinks to fit
    // (max-w-full, max-h-full), and the viewBox keeps its shape as it shrinks.
    <svg
      aria-hidden="true"
      viewBox={`0 0 ${layout.cols} ${height}`}
      width={layout.cols * cellPixels}
      height={height * cellPixels}
      className="max-h-full max-w-full"
    >
      {/* The screen: a shallow curve from the first column to the last, bowing
          away from the seats like the one over the seat map. About 2 px thick. */}
      <path
        d={`M 0.5 1 Q ${layout.cols / 2} 0 ${layout.cols - 0.5} 1`}
        fill="none"
        strokeWidth={0.35}
        strokeLinecap="round"
        className="stroke-accent"
      />
      {/* Every dot takes its colour from this group. */}
      <g className="fill-ink-soft/50">
        {layout.cells.map(([gridRow, gridCol]) => (
          // The - 0.5 puts a dot in the middle of its cell, and a dot is 0.7 of a
          // cell wide, so neighbours stay apart. Two seats never share a cell
          // (the database makes sure), so the cell is a unique key.
          <circle key={`${gridRow}-${gridCol}`} cx={gridCol - 0.5} cy={screenRows + gridRow - 0.5} r={0.35} />
        ))}
      </g>
    </svg>
  )
}
