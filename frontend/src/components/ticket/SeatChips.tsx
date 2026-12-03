type SeatChipsProps = {
  // Seat labels, for example ["A5", "A6"].
  labels: string[]
  // For a cancelled booking: the seats are struck through, because they are
  // no longer the customer's. The "Cancelled" badge says so in words.
  muted?: boolean
}

// Seats as small chips, on the ticket and in the checkout summary. A list, so
// a screen reader reads each seat on its own instead of "A5A6".
export function SeatChips({ labels, muted = false }: SeatChipsProps) {
  const chipClass = muted
    ? 'border-line bg-paper text-ink-soft line-through'
    : 'border-accent/25 bg-accent-soft text-accent-strong'

  return (
    <ul className="flex flex-wrap gap-2">
      {labels.map((label) => (
        <li key={label} className={`rounded-md border px-2.5 py-0.5 font-semibold tabular-nums ${chipClass}`}>
          {label}
        </li>
      ))}
    </ul>
  )
}
