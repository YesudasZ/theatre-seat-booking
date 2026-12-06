import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import { useHold, useReleaseHold } from '../../api/queries.ts'
import { isNotFound, liveHoldText, messageFor } from '../../lib/messages.ts'
import { clearSavedHoldId, getSavedHoldId } from '../../lib/storage.ts'
import { secondsLeft } from '../../lib/time.ts'
import { Banner } from '../Banner.tsx'
import { Button } from '../Button.tsx'
import { ButtonLink } from '../ButtonLink.tsx'

type LiveHoldBannerProps = {
  showId: number
  // Called once the seats are released and the banner is about to go. The
  // banner takes the focused "Release seats" button with it, so the page
  // moves focus somewhere useful.
  onReleased: () => void
}

// "You're holding A5, A6 — 3:12 left." [Continue to checkout] [Release seats]
// Shown when this tab held seats for this show and the hold is still running,
// for example after the browser's Back button on the checkout page. It is its
// own component so that its once-a-second countdown re-renders only the
// banner, not the whole seat map.
export function LiveHoldBanner({ showId, onReleased }: LiveHoldBannerProps) {
  // Read once, when the page opens: the hold this tab saved for the show.
  const [holdId, setHoldId] = useState(() => getSavedHoldId(showId))
  const savedHold = useHold(holdId)
  const releaseHold = useReleaseHold()
  // Date.now() at the last tick of the countdown timer below. It starts at 0
  // because the clock must not be read while rendering. The countdown uses the
  // later of this and the moment the hold arrived, so a fresh answer shows the
  // right time from the very first render.
  const [now, setNow] = useState(0)

  const hold = savedHold.data?.hold
  // Over for good: the API no longer knows the hold, or it has expired, been
  // released or become a booking.
  const holdIsOver = isNotFound(savedHold.error) || (hold !== undefined && hold.status !== 'active')

  // A hold that is over is forgotten, so later visits do not look it up again.
  useEffect(() => {
    if (holdIsOver) {
      clearSavedHoldId(showId)
    }
  }, [holdIsOver, showId])

  // isFetchedAfterMount: the copy the checkout page left in the cache can be
  // minutes old, and its "active" may no longer be true. So the banner waits
  // until this page's own request for the hold has finished.
  let secondsToGo = 0
  if (hold !== undefined && !holdIsOver && savedHold.isFetchedAfterMount) {
    // The remaining time is measured from the server's clock in the answer,
    // never from the browser's clock alone (see secondsLeft).
    secondsToGo = secondsLeft(
      hold.expires_at,
      hold.server_time,
      savedHold.dataUpdatedAt,
      Math.max(now, savedHold.dataUpdatedAt),
    )
  }
  const visible = secondsToGo > 0

  // One tick a second while the banner shows. At 0:00 the banner hides, and
  // the clean-up stops the timer.
  useEffect(() => {
    if (!visible) {
      return
    }
    const timer = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(timer)
  }, [visible])

  function release() {
    if (holdId === null) {
      return
    }
    releaseHold.mutate(
      { holdId, showId },
      {
        // The hook waits for a fresh seat map before this runs, so the seats
        // already show as free when the banner goes away.
        onSuccess: () => {
          clearSavedHoldId(showId)
          setHoldId(null)
          onReleased()
        },
        // For example the hold became a booking in another tab. The hook
        // refetches the hold, and the banner hides once the new status arrives.
        onError: (error) => {
          toast.error(messageFor(error, { action: 'release' }))
        },
      },
    )
  }

  // The second check is only for TypeScript: visible is never true without a hold.
  if (!visible || hold === undefined) {
    return null
  }

  return (
    <div className="mt-6">
      <Banner
        tone="warn"
        actions={
          <>
            {/* Not while "Release seats" runs: the checkout would open on a hold that is going away.
                The checkout keeps the seats for "Hold them again" (see CheckoutView). */}
            <ButtonLink
              to={`/checkout/${hold.id}`}
              state={{ heldSeatIds: hold.seats.map((seat) => seat.id) }}
              disabled={releaseHold.isPending}
            >
              Continue to checkout
            </ButtonLink>
            <Button variant="secondary" pending={releaseHold.isPending} onClick={release}>
              Release seats
            </Button>
          </>
        }
      >
        {/* tabular-nums: the countdown's digits keep their width, so the line does not jitter every second. */}
        <span className="tabular-nums">
          {liveHoldText(
            hold.seats.map((seat) => seat.label),
            secondsToGo,
          )}
        </span>
      </Banner>
    </div>
  )
}
