import { X } from 'lucide-react'
import { heldStripes, seatLookClasses, seatShape, type SeatLook } from './seatStyles.ts'

// In the order a visitor meets them: free seats, then their own, then the taken ones.
const items: { look: SeatLook; text: string }[] = [
  { look: 'available', text: 'Available' },
  { look: 'selected', text: 'Your seats' },
  { look: 'held', text: 'Held' },
  { look: 'booked', text: 'Booked' },
]

// The key under the seats. Each entry shows a small seat drawn with the same
// classes as the map, so the two can never drift apart.
export function Legend() {
  return (
    <ul className="mt-5 flex flex-wrap justify-center gap-x-6 gap-y-3 border-t border-seat-booked pt-5 text-[0.8125rem]/5">
      {items.map((item) => (
        <li key={item.look} className="flex items-center gap-2">
          <SeatSwatch look={item.look} />
          {item.text}
        </li>
      ))}
    </ul>
  )
}

// A small seat with no number: only its look matters here.
function SeatSwatch({ look }: { look: SeatLook }) {
  return (
    <span
      aria-hidden="true"
      style={look === 'held' ? heldStripes : undefined}
      className={`flex size-5 shrink-0 items-center justify-center ${seatShape} ${seatLookClasses[look]}`}
    >
      {look === 'booked' && <X strokeWidth={2.5} className="size-3" />}
    </span>
  )
}
