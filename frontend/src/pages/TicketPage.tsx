import type { ReactNode } from 'react'
import { useLocation, useParams } from 'react-router'
import { useBooking } from '../api/queries.ts'
import { Banner } from '../components/Banner.tsx'
import { ButtonLink } from '../components/ButtonLink.tsx'
import { ErrorState } from '../components/ErrorState.tsx'
import { TicketCard } from '../components/ticket/TicketCard.tsx'
import { TicketSkeleton } from '../components/ticket/TicketSkeleton.tsx'
import { usePageTitle } from '../components/usePageTitle.ts'
import { bookingNotFoundText, isNotFound } from '../lib/messages.ts'
import { NotFoundPage } from './NotFoundPage.tsx'

// /bookings/:reference shows a booking as a ticket. Anyone with the reference
// can open it, so the API masks the phone number here.
export function TicketPage() {
  // The route only matches with a reference; the default is there for TypeScript.
  const { reference = '' } = useParams()
  const location = useLocation()
  const bookingQuery = useBooking(reference)
  usePageTitle(`Ticket ${reference}`)

  if (isNotFound(bookingQuery.error)) {
    return <NotFoundPage message={bookingNotFoundText} />
  }

  const booking = bookingQuery.data?.booking
  // Only the checkout page sends this state along, right after confirming.
  const justBooked = isJustBooked(location.state) && booking?.status === 'confirmed'

  let content: ReactNode
  if (booking !== undefined) {
    content = <TicketCard booking={booking} />
  } else if (bookingQuery.isError) {
    content = <ErrorState error={bookingQuery.error} onRetry={() => void bookingQuery.refetch()} />
  } else {
    content = <TicketSkeleton />
  }

  return (
    <div className="mx-auto max-w-3xl">
      <h1 className="font-display text-[2rem]/10 font-semibold text-balance">Your ticket</h1>
      {/* role="status" sits on a wrapper that is there from the first render,
          while the booking loads: screen readers only read out changes to a
          live region that already existed. */}
      <div role="status">
        {justBooked && (
          <div className="mt-6">
            <Banner tone="success">You're booked.</Banner>
          </div>
        )}
      </div>

      {/* The reveal only greets a booking that was just made, not a ticket
          opened again later from "My bookings". */}
      <div className={`mt-6 ${justBooked ? 'motion-safe:animate-ticket-reveal' : ''}`}>{content}</div>

      {booking !== undefined && (
        <div className="mt-8 flex flex-col gap-3 sm:flex-row">
          <ButtonLink to="/my-bookings">View my bookings</ButtonLink>
          <ButtonLink to="/" variant="secondary">
            Book more seats
          </ButtonLink>
        </div>
      )}
    </div>
  )
}

// Router state comes from the browser's history, so its shape is checked
// rather than trusted.
function isJustBooked(routerState: unknown): boolean {
  return (
    typeof routerState === 'object' &&
    routerState !== null &&
    'justBooked' in routerState &&
    routerState.justBooked === true
  )
}
