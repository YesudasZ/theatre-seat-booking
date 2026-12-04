import { useId } from 'react'

// The cinema screen at the top of the hall: a curved line with a soft light
// falling from it towards the seats, and the word SCREEN.
// All of it is decoration (aria-hidden): the seat grid's own label already says
// "The screen is at the top."
export function ScreenArc() {
  // The light's gradient needs an id that is unique on the page.
  const lightId = useId()

  return (
    <div aria-hidden="true" className="mx-auto w-full max-w-lg">
      {/* Colours come from currentColor, the hall's light seat-text colour. */}
      <svg viewBox="0 0 400 44" className="block h-auto w-full" fill="none">
        <defs>
          <linearGradient id={lightId} x1="0" y1="0" x2="0" y2="1">
            <stop offset="0" stopColor="currentColor" stopOpacity="0.2" />
            <stop offset="1" stopColor="currentColor" stopOpacity="0" />
          </linearGradient>
        </defs>
        {/* The light: it starts at the screen's curve and narrows as it fades. */}
        <path d="M 16 20 Q 200 -4 384 20 L 344 44 L 56 44 Z" fill={`url(#${lightId})`} />
        {/* The screen: its middle bows away from the seats, like a curved screen seen from the hall. */}
        <path d="M 16 20 Q 200 -4 384 20" stroke="currentColor" strokeWidth="3" strokeLinecap="round" />
      </svg>
      {/* The extra left padding balances the letter spacing after the last letter, so the word sits centred. */}
      <p className="-mt-4 pl-[0.3em] text-center text-[0.6875rem]/4 font-semibold tracking-[0.3em] text-seat-text/70 uppercase">
        Screen
      </p>
    </div>
  )
}
