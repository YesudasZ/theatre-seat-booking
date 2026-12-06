import { TriangleExclamationPoint } from 'lucide-react'
import { useEffect, useRef, useState, type ReactNode } from 'react'
import { useLocation, useNavigate } from 'react-router'
import { toast } from 'sonner'
import { ApiError } from '../../api/client.ts'
import { useCreateBooking, useReleaseHold } from '../../api/queries.ts'
import type { Hold } from '../../api/types.ts'
import { fieldMessage, messageFor, showStartedText } from '../../lib/messages.ts'
import { clearSavedHoldId, savePhone } from '../../lib/storage.ts'
import { ButtonLink } from '../ButtonLink.tsx'
import { CheckoutForm, type CustomerDetails, type FieldErrors } from './CheckoutForm.tsx'
import { CheckoutNotice } from './CheckoutNotice.tsx'
import { HoldSummary } from './HoldSummary.tsx'
import { TimeUp } from './TimeUp.tsx'
import { useSecondsLeft } from './useSecondsLeft.ts'

type CheckoutViewProps = {
  // An active hold, or one that has just run out.
  hold: Hold
  // When the hold arrived from the API (the query's dataUpdatedAt); the
  // countdown measures from it.
  receivedAt: number
}

// The checkout of one hold: the summary and its countdown on the left, and on
// the right whatever comes next: the form, the time's-up notice, or why the
// booking can no longer be made.
export function CheckoutView({ hold, receivedAt }: CheckoutViewProps) {
  const location = useLocation()
  const navigate = useNavigate()
  const createBooking = useCreateBooking()
  const releaseHold = useReleaseHold()
  const secondsLeft = useSecondsLeft(hold.expires_at, hold.server_time, receivedAt)
  // The API's answer when it refused to confirm for a reason the form cannot
  // fix: the hold ended, the show started, or the hold is unknown.
  const [refusal, setRefusal] = useState<ApiError | null>(null)
  // A failure worth trying again (no connection, a server error), shown in the form.
  const [formError, setFormError] = useState<string | null>(null)
  const refusalTitleRef = useRef<HTMLHeadingElement>(null)
  // The seats "Hold them again" asks for, kept from when this view opened. Once
  // the hold has run out, the API lists only the seats nobody has taken since,
  // and a fresh copy arrives when the tab is shown again or the page reloads.
  // Asking for the kept seats lets the API name any seat that was taken,
  // instead of the new hold leaving it out without a word. The page that opened
  // this checkout passes them in router state. Without that (see
  // heldSeatIdsFrom), the hold as this view first loaded it stands in, which is
  // already short if the hold had run out by then and a seat had been taken.
  const [heldSeatIds] = useState(() => heldSeatIdsFrom(location.state) ?? hold.seats.map((seat) => seat.id))

  const showId = hold.show.id
  const showStarted = hold.show.started || refusal?.code === 'SHOW_STARTED'
  const closedText = whyClosed(hold, refusal)
  // While a request is on its way, its answer decides what comes next: the API
  // may still confirm the booking in time, and "Time's up" must not flash up
  // just before the ticket opens.
  const requestRunning = createBooking.isPending || releaseHold.isPending
  const timeUp = closedText === null && !requestRunning && (hold.status === 'expired' || secondsLeft === 0)

  // The notice has just replaced the form the user was using: focus follows it.
  useEffect(() => {
    if (refusal !== null) {
      refusalTitleRef.current?.focus()
    }
  }, [refusal])

  function confirm(details: CustomerDetails, showFieldErrors: (errors: FieldErrors) => void) {
    setFormError(null)
    createBooking.mutate(
      { hold_id: hold.id, customer_name: details.customerName, phone: details.phone },
      {
        // 201 the first time, 200 when this hold was confirmed before (a second
        // click, another tab): the same booking either way.
        onSuccess: ({ booking }) => {
          // Pre-fills the number next time, here and on My bookings.
          savePhone(details.phone)
          // The hold is now a booking, so the seat page has nothing to offer for it.
          clearSavedHoldId(showId)
          // replace: Back from the ticket skips this checkout, whose hold is used up.
          void navigate(`/bookings/${encodeURIComponent(booking.reference)}`, {
            replace: true,
            state: { justBooked: true },
          })
        },
        onError: (error) => {
          if (!(error instanceof ApiError)) {
            setFormError(messageFor(error))
            return
          }
          if (closesCheckout(error)) {
            setRefusal(error)
            return
          }
          const errors = formFieldErrors(error)
          if (errors !== null) {
            showFieldErrors(errors)
            return
          }
          setFormError(messageFor(error, { action: 'confirm' }))
        },
      },
    )
  }

  // Gives the seats back and returns to the seat map with them selected again.
  function changeSeats() {
    setFormError(null)
    const seatIds = hold.seats.map((seat) => seat.id)
    releaseHold.mutate(
      { holdId: hold.id, showId },
      {
        // The hook waits for a fresh seat map before this runs, so the seats
        // already show as free when the seat page opens.
        onSuccess: () => {
          clearSavedHoldId(showId)
          // The seat page reads preselectSeatIds and selects these seats again.
          void navigate(`/shows/${showId}`, { replace: true, state: { preselectSeatIds: seatIds } })
        },
        // For example the hold became a booking in another tab. The hook then
        // refetches the hold, and this page follows its new status.
        onError: (error) => {
          toast.error(messageFor(error, { action: 'release' }))
        },
      },
    )
  }

  let nextStep: ReactNode
  if (closedText !== null) {
    nextStep = (
      <CheckoutNotice
        icon={TriangleExclamationPoint}
        title={closedText}
        titleRef={refusalTitleRef}
        actions={
          // A show that has started cannot be booked at all: another show is
          // more use than this one's seat map.
          showStarted ? (
            <ButtonLink to={`/theatres/${hold.show.theatre.id}`} replace>
              Choose another show
            </ButtonLink>
          ) : (
            <ButtonLink to={`/shows/${showId}`} replace>
              Back to seat map
            </ButtonLink>
          )
        }
      />
    )
  } else if (timeUp) {
    nextStep = <TimeUp hold={hold} seatIds={heldSeatIds} />
  } else {
    nextStep = (
      <CheckoutForm
        onConfirm={confirm}
        onChangeSeats={changeSeats}
        confirming={createBooking.isPending}
        changingSeats={releaseHold.isPending}
        formError={formError}
      />
    )
  }

  return (
    <div className="mt-6 grid gap-6 lg:grid-cols-2 lg:items-start lg:gap-8">
      <HoldSummary hold={hold} secondsLeft={closedText === null ? secondsLeft : null} />
      {nextStep}
    </div>
  )
}

// The pages that open this checkout (the seat page after a hold, "Hold them
// again", and "Continue to checkout" on the seat page's banner) pass router
// state { heldSeatIds: number[] }. The browser keeps it in this history entry,
// also across a reload. It comes from the browser's history, so its shape is
// checked rather than trusted. null when there is none (an address typed in,
// or opened in a new tab): the hold as this view first loaded it stands in.
function heldSeatIdsFrom(routerState: unknown): number[] | null {
  if (typeof routerState !== 'object' || routerState === null || !('heldSeatIds' in routerState)) {
    return null
  }
  const ids: unknown[] | null = Array.isArray(routerState.heldSeatIds) ? routerState.heldSeatIds : null
  return ids !== null && ids.every((id): id is number => typeof id === 'number') ? ids : null
}

// Why this hold can no longer be confirmed, or null while it still can.
function whyClosed(hold: Hold, refusal: ApiError | null): string | null {
  if (refusal !== null) {
    // A missing or broken hold id cannot be fixed in the form. messageFor would
    // name whichever field the API listed first, so the id gets its own words.
    return 'hold_id' in refusal.fields ? fieldMessage('hold_id') : messageFor(refusal, { action: 'confirm' })
  }
  if (hold.show.started) {
    return showStartedText
  }
  return null
}

// Refusals that no other name or number can change. HOLD_EXPIRED also covers
// a hold that was released, for example by "Release seats" in another tab.
function closesCheckout(error: ApiError): boolean {
  return (
    error.code === 'HOLD_EXPIRED' ||
    error.code === 'HOLD_NOT_FOUND' ||
    error.code === 'SHOW_STARTED' ||
    'hold_id' in error.fields
  )
}

// The API's complaints about the form's two inputs, in the form's own words;
// null when there are none. The API lists every wrong field at once.
function formFieldErrors(error: ApiError): FieldErrors | null {
  const errors: FieldErrors = {}
  if ('customer_name' in error.fields) {
    errors.customerName = fieldMessage('customer_name')
  }
  if ('phone' in error.fields) {
    errors.phone = fieldMessage('phone')
  }
  return errors.customerName === undefined && errors.phone === undefined ? null : errors
}
