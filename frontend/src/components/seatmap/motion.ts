// The seat map's two small animations. They run through the browser's own
// animation API (element.animate) instead of CSS keyframes, so each one lives
// next to the code that starts it. Both are skipped when the user has asked the
// system for less motion.

export function prefersReducedMotion(): boolean {
  return window.matchMedia('(prefers-reduced-motion: reduce)').matches
}

// A seat that was just selected grows a little and settles back:
// scale 1 → 1.08 → 1 in 150 ms.
export function playSelectPop(element: HTMLElement): void {
  if (prefersReducedMotion()) {
    return
  }
  element.animate([{ transform: 'scale(1)' }, { transform: 'scale(1.08)' }, { transform: 'scale(1)' }], {
    duration: 150,
    easing: 'ease-out',
  })
}

// The ring around a seat that was just taken: it lights up and fades out twice,
// then stays faded ("forwards" keeps the last frame). Returns null under reduced
// motion: the ring is then simply shown, without pulsing.
export function playConflictPulse(element: HTMLElement): Animation | null {
  if (prefersReducedMotion()) {
    return null
  }
  return element.animate([{ opacity: 0 }, { opacity: 1 }, { opacity: 0 }], {
    duration: 500,
    iterations: 2,
    easing: 'ease-in-out',
    fill: 'forwards',
  })
}
