import { Hourglass } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router'
import { toast } from 'sonner'
import { ApiError } from '../../api/client.ts'
import { useCreateHold } from '../../api/queries.ts'
import type { Hold } from '../../api/types.ts'
import { messageFor, timeUpText, timeUpTitle } from '../../lib/messages.ts'
import { saveHoldId } from '../../lib/storage.ts'
import { Button } from '../Button.tsx'
import { ButtonLink } from '../ButtonLink.tsx'
import { Dialog } from '../Dialog.tsx'
import { CheckoutNotice } from './CheckoutNotice.tsx'

type TimeUpProps = {
  // The hold that ran out.
  hold: Hold
  // The seats to ask for again, as CheckoutView kept them (see there). The
  // hold itself, once run out, lists only the seats nobody has taken since.
  seatIds: number[]
}

// Takes the form's place when the hold's time is up. A dialog opens at once
// with the choices below; if Esc closes it, the same choices stay on the page.
export function TimeUp({ hold, seatIds }: TimeUpProps) {
  const navigate = useNavigate()
  const createHold = useCreateHold()
  // This component only appears once time has run out, so the dialog starts open.
  const [dialogOpen, setDialogOpen] = useState(true)
  const titleRef = useRef<HTMLHeadingElement>(null)
  const showId = hold.show.id

  // After Esc, focus goes to the notice on the page. React runs a child's
  // effects before its parent's, so the Dialog has already closed itself here
  // and the page can take focus again.
  useEffect(() => {
    if (!dialogOpen) {
      titleRef.current?.focus()
    }
  }, [dialogOpen])

  // A new hold for the same seats. Anyone may have taken them since.
  function holdAgain() {
    createHold.mutate(
      { showId, seatIds },
      {
        onSuccess: ({ hold: newHold }) => {
          // Saved so the seat page can offer this hold again after Back.
          saveHoldId(showId, newHold.id)
          // replace: Back skips this checkout, whose hold has run out. The new
          // checkout keeps the seats for its own "Hold them again" (see CheckoutView).
          void navigate(`/checkout/${newHold.id}`, {
            replace: true,
            state: { heldSeatIds: newHold.seats.map((seat) => seat.id) },
          })
        },
        onError: (error) => {
          // Seats taken, or the show has started: the seat page shows how things stand now.
          if (isRefusedHold(error)) {
            toast.error(messageFor(error, { action: 'hold', requestedSeats: seatIds.length }))
            void navigate(`/shows/${showId}`, {
              replace: true,
              state: { preselectSeatIds: seatsStillFree(error, seatIds) },
            })
          }
        },
      },
    )
  }

  // A refused hold moves on to the seat page (above). Any other failure, such
  // as no connection, is shown here, and the button can be pressed again.
  const holdAgainError =
    createHold.error !== null && !isRefusedHold(createHold.error)
      ? messageFor(createHold.error, { action: 'hold' })
      : null
  const errorLine = holdAgainError !== null && (
    <p role="alert" className="mt-3 font-medium text-danger">
      {holdAgainError}
    </p>
  )

  // Empty only when this checkout opened without the seats in router state (see
  // CheckoutView) after someone else had taken every seat of the expired hold:
  // there is nothing to hold again, and only the seat map is offered.
  const canHoldAgain = seatIds.length > 0

  // Shown twice, in the dialog and in the notice. Only one of them can be
  // used at a time: while the dialog is open, the page behind it is inert.
  // While "Hold them again" runs, the link waits too: the new hold would
  // otherwise open its checkout after the seat map had already opened.
  const actions = (
    <>
      <ButtonLink to={`/shows/${showId}`} replace variant="secondary" disabled={createHold.isPending}>
        Back to seat map
      </ButtonLink>
      {canHoldAgain && (
        <Button pending={createHold.isPending} onClick={holdAgain}>
          Hold them again
        </Button>
      )}
    </>
  )

  return (
    <>
      <CheckoutNotice icon={Hourglass} title={timeUpTitle} text={timeUpText} titleRef={titleRef} actions={actions}>
        {errorLine}
      </CheckoutNotice>
      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} title={timeUpTitle} actions={actions}>
        <p>{timeUpText}</p>
        {errorLine}
      </Dialog>
    </>
  )
}

// 409: the API refused the seats themselves (taken, or the show has started),
// so pressing the button again would not help.
function isRefusedHold(error: unknown): error is ApiError {
  return error instanceof ApiError && error.status === 409
}

// The seats worth selecting again on the seat page: those the API did not
// name as taken. None when the show has started: nothing can be booked.
function seatsStillFree(error: ApiError, seatIds: number[]): number[] {
  if (error.code === 'SHOW_STARTED') {
    return []
  }
  const takenIds = error.seats.map((seat) => seat.id)
  return seatIds.filter((id) => !takenIds.includes(id))
}
