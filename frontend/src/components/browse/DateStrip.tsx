import { useEffect, useRef } from 'react'
import { dayParts } from '../../lib/time.ts'

type DateStripProps = {
  // Day keys such as "2026-12-04", today first.
  days: string[]
  selectedDay: string
  onSelectDay: (day: string) => void
}

// The row of days above the showtimes. Each day is a button. The chosen one
// says so in three ways: aria-pressed for screen readers, and a tint and an
// underline for the eye.
export function DateStrip({ days, selectedDay, onSelectDay }: DateStripProps) {
  const stripRef = useRef<HTMLDivElement>(null)

  // A day chosen through the address (?date=…) can be off to the right on a
  // phone. Bring it into the middle of the row. Only the row scrolls, never the
  // page, and a day that is already in view stays where it is.
  useEffect(() => {
    const strip = stripRef.current
    const chosen = strip?.querySelector('[aria-pressed="true"]')
    if (!strip || !chosen) {
      return
    }
    const stripBox = strip.getBoundingClientRect()
    const chosenBox = chosen.getBoundingClientRect()
    if (chosenBox.left < stripBox.left || chosenBox.right > stripBox.right) {
      strip.scrollLeft += chosenBox.left - stripBox.left - (stripBox.width - chosenBox.width) / 2
    }
  }, [selectedDay])

  return (
    // Seven days do not fit on a phone, so the row scrolls sideways by itself
    // instead of the whole page, and runs to the screen edges (-mx-4) to show
    // that there is more. The 4 px of padding leave room for the focus ring,
    // which the scrolling box would otherwise cut off.
    <div
      ref={stripRef}
      role="group"
      aria-label="Choose a day"
      className="-mx-4 -my-1 flex gap-2 overflow-x-auto px-4 py-1 sm:-mx-1 sm:px-1"
    >
      {days.map((day, index) => {
        const { weekday, dayOfMonth, month } = dayParts(day)
        const name = dayName(index)
        const selected = day === selectedDay
        return (
          <button
            key={day}
            type="button"
            aria-pressed={selected}
            // Read out as "Today, Thu 4 Dec" rather than the three lines in a row.
            aria-label={name === null ? `${weekday} ${dayOfMonth} ${month}` : `${name}, ${weekday} ${dayOfMonth} ${month}`}
            onClick={() => onSelectDay(day)}
            className={`relative flex w-[4.75rem] shrink-0 cursor-pointer flex-col items-center rounded-lg border px-1 py-2 transition-colors ${
              selected
                ? 'border-accent/30 bg-accent-soft text-accent-strong'
                : 'border-line bg-surface text-ink hover:border-accent/50'
            }`}
          >
            <span className={`text-[0.8125rem]/5 font-medium ${selected ? '' : 'text-ink-soft'}`}>{weekday}</span>
            <span className="font-display text-[1.375rem]/7 font-semibold tabular-nums">{dayOfMonth}</span>
            <span className={`text-[0.8125rem]/5 ${selected ? '' : 'text-ink-soft'}`}>{name ?? month}</span>
            {/* The underline marks the chosen day by its shape, not only by colour. */}
            {selected && <span aria-hidden="true" className="absolute inset-x-3 -bottom-px h-0.5 rounded-full bg-accent" />}
          </button>
        )
      })}
    </div>
  )
}

// The first two days also have a name. The others show their month in its place.
function dayName(index: number): string | null {
  if (index === 0) {
    return 'Today'
  }
  if (index === 1) {
    return 'Tomorrow'
  }
  return null
}
