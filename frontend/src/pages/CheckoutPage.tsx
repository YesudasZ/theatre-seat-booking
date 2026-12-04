import { Navigate, useParams } from 'react-router'
import { useHold } from '../api/queries.ts'
import { CheckoutGone } from '../components/checkout/CheckoutGone.tsx'
import { CheckoutSkeleton } from '../components/checkout/CheckoutSkeleton.tsx'
import { CheckoutView } from '../components/checkout/CheckoutView.tsx'
import { ErrorState } from '../components/ErrorState.tsx'
import { usePageTitle } from '../components/usePageTitle.ts'
import { isNotFound } from '../lib/messages.ts'

// /checkout/:holdId turns a hold into a booking. The hold is loaded by its id,
// so a refresh or a link opened later shows where the hold stands now.
export function CheckoutPage() {
  const { holdId } = useParams()
  // The route only matches with a hold id; "?? null" is there for TypeScript.
  const holdQuery = useHold(holdId ?? null)
  const hold = holdQuery.data?.hold
  // Nothing left to check out: the API does not know the hold, or it was
  // released ("Change seats", or "Release seats" in another tab).
  const released = hold?.status === 'released'
  const gone = isNotFound(holdQuery.error) || released
  let title = 'Confirm your booking'
  if (released) {
    title = 'Hold released'
  } else if (gone) {
    title = 'Checkout not found'
  }
  usePageTitle(title)

  if (gone) {
    return <CheckoutGone showId={hold?.show.id ?? null} />
  }

  // Already a booking, confirmed in this tab or another: the ticket is the
  // place to be. replace: Back then skips this used-up checkout.
  if (hold?.status === 'confirmed' && hold.booking_reference !== null) {
    return <Navigate to={`/bookings/${encodeURIComponent(hold.booking_reference)}`} replace />
  }

  const heading = <h1 className="font-display text-[2rem]/10 font-semibold text-balance">Confirm your booking</h1>

  // Not loaded yet. A refetch that fails after the hold has loaded keeps the
  // checkout on screen, so the error state is only for a first load that failed.
  if (hold === undefined) {
    return (
      <div>
        {heading}
        {holdQuery.isError ? (
          <div className="mt-6">
            <ErrorState
              error={holdQuery.error}
              onRetry={() => void holdQuery.refetch()}
              retrying={holdQuery.isFetching}
            />
          </div>
        ) : (
          <CheckoutSkeleton />
        )}
      </div>
    )
  }

  return (
    <div>
      {heading}
      {/* key: a new hold (after "Hold them again") gets a fresh view, with its
          own countdown, form and dialog. */}
      <CheckoutView key={hold.id} hold={hold} receivedAt={holdQuery.dataUpdatedAt} />
    </div>
  )
}
