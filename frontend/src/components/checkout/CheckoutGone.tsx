import { TicketX } from 'lucide-react'
import { checkoutNotFoundText, holdReleasedText } from '../../lib/messages.ts'
import { ButtonLink } from '../ButtonLink.tsx'

type CheckoutGoneProps = {
  // Known when the hold loaded but was released; the seat map is then one
  // click away. null when the API does not know the hold at all.
  showId: number | null
}

// The whole checkout page when there is nothing left to check out: an unknown
// hold id, or a hold that was released.
export function CheckoutGone({ showId }: CheckoutGoneProps) {
  return (
    <div className="flex flex-col items-center py-16 text-center">
      <TicketX aria-hidden="true" strokeWidth={1.5} className="size-12 text-ink-soft" />
      <h1 className="mt-4 max-w-2xl font-display text-[2rem]/10 font-semibold text-balance">
        {showId !== null ? holdReleasedText : checkoutNotFoundText}
      </h1>
      {showId !== null ? (
        // replace: Back from the seat map skips this dead checkout.
        <ButtonLink to={`/shows/${showId}`} replace className="mt-8">
          Back to seat map
        </ButtonLink>
      ) : (
        <ButtonLink to="/" variant="secondary" className="mt-8">
          Back to theatres
        </ButtonLink>
      )}
    </div>
  )
}
