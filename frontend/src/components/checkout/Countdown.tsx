import { Timer } from 'lucide-react'
import { useState } from 'react'
import { formatCountdown } from '../../lib/time.ts'

// The countdown turns amber, then red, as the hold runs out.
const warnAtSeconds = 60
const urgentAtSeconds = 15

// Screen readers hear about the countdown once, when one minute is left:
// reading it out every second would drown out everything else. The sentence
// names the time, so change both together.
const announceAtSeconds = 60
const announcement = 'One minute left to confirm your booking.'

type CountdownProps = {
  secondsLeft: number
}

// "Seats held for 4:32" at the top of the checkout summary.
export function Countdown({ secondsLeft }: CountdownProps) {
  // Whether the checkout opened with more than a minute left. Only then does
  // "One minute left" become true while the page is open. A checkout opened
  // later, say with 20 seconds left, must not claim a minute; its timer and
  // colour still show the time, and the time's-up dialog speaks for itself.
  const [openedWithMoreThanAMinute] = useState(() => secondsLeft > announceAtSeconds)

  let tone = 'bg-paper text-ink'
  if (secondsLeft <= urgentAtSeconds) {
    tone = 'bg-danger-soft text-danger'
  } else if (secondsLeft <= warnAtSeconds) {
    tone = 'bg-warn-soft text-warn'
  }

  return (
    <div>
      <p className={`flex items-center justify-between gap-4 rounded-lg px-4 py-3 transition-colors ${tone}`}>
        <span className="flex items-center gap-2 font-medium">
          <Timer aria-hidden="true" className="size-5 shrink-0" />
          Seats held for
        </span>
        {/* aria-live="off": a screen reader reads the time when the user gets
            to it, instead of announcing every tick. */}
        <span role="timer" aria-live="off" className="font-mono text-[1.75rem]/8 font-semibold tabular-nums">
          {formatCountdown(secondsLeft)}
        </span>
      </p>
      {/* Always in the page, even when empty: screen readers only read out
          changes to a live region that already existed. */}
      <p aria-live="polite" className="sr-only">
        {openedWithMoreThanAMinute && secondsLeft <= announceAtSeconds ? announcement : ''}
      </p>
    </div>
  )
}
