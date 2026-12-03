import { useEffect, useRef } from 'react'
import type { Seat } from '../../api/types.ts'
import { playConflictPulse } from './motion.ts'
import { seatPlacement } from './seatStyles.ts'

type ConflictRingProps = {
  // The seat the API just refused.
  seat: Seat
}

// A red ring that pulses twice around a seat someone else took first.
// It is its own grid item in the seat's cell, drawn over the seat, not part of
// the seat: the seat is about to change from a button into a "taken" picture,
// and the ring must keep pulsing while that happens.
export function ConflictRing({ seat }: ConflictRingProps) {
  const ringRef = useRef<HTMLSpanElement>(null)

  // Runs once, when the ring appears; the page removes the ring a moment after
  // the two pulses. The clean-up cancels the animation of a ring that is gone.
  // (In development React runs every effect twice on purpose: the clean-up in
  // between cancels the first animation, and the second run starts a new one.)
  useEffect(() => {
    if (ringRef.current === null) {
      return
    }
    const animation = playConflictPulse(ringRef.current)
    return () => animation?.cancel()
  }, [])

  // -m-[3px] makes the ring 3 px bigger than the cell on every side, so it
  // circles the seat instead of covering its edge. pointer-events-none lets
  // clicks pass through to the seat below.
  return (
    <span
      ref={ringRef}
      aria-hidden="true"
      style={seatPlacement(seat)}
      className="pointer-events-none -m-[3px] rounded-t-[9px] rounded-b-[6px] shadow-[0_0_12px_var(--color-danger)] ring-2 ring-danger"
    />
  )
}
