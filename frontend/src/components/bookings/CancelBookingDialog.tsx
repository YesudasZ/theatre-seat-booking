import { useEffect, useState } from 'react'
import { toast } from 'sonner'
import { useCancelBooking } from '../../api/queries.ts'
import type { Booking } from '../../api/types.ts'
import { bookingCancelledText, messageFor } from '../../lib/messages.ts'
import { Button } from '../Button.tsx'
import { Dialog } from '../Dialog.tsx'
import { bookingCardId } from './bookingCardId.ts'

type CancelBookingDialogProps = {
  open: boolean
  booking: Booking
  // The number the list was looked up with. The API cancels only when it matches
  // the booking, so knowing a reference alone is not enough to cancel.
  phone: string
  onClose: () => void
}

// "Cancel booking BK-7Q4X2M?" with [Keep booking] [Cancel booking].
export function CancelBookingDialog({ open, booking, phone, onClose }: CancelBookingDialogProps) {
  const cancelBooking = useCancelBooking()
  // The card to focus once the dialog has closed after an answer. A new object for
  // every answer, so a second answer about the same card runs the effect again.
  const [cardToFocus, setCardToFocus] = useState<{ reference: string } | null>(null)

  // After an answer, <Dialog> gives focus back to the card's "Cancel booking"
  // button. When the booking is now cancelled, or its show has started, that
  // button disappears as soon as the refreshed list is drawn, and the focus with
  // it. So focus moves on to the card itself. React runs the effects of the
  // components inside this one first, so the dialog is already closed here; while
  // it was open, nothing outside it could take focus.
  useEffect(() => {
    if (cardToFocus !== null) {
      document.getElementById(bookingCardId(cardToFocus.reference))?.focus()
    }
  }, [cardToFocus])

  function closeAfterAnswer() {
    onClose()
    setCardToFocus({ reference: booking.reference })
  }

  function handleConfirm() {
    cancelBooking.mutate(
      { reference: booking.reference, phone },
      {
        onSuccess: (data) => {
          closeAfterAnswer()
          toast.success(bookingCancelledText(data.booking.seats))
        },
        // Already cancelled, the show has started, no such booking for this number,
        // or no connection. After an answer from the API the list is refreshed
        // first, so the card shows the booking as it really is.
        onError: (error) => {
          closeAfterAnswer()
          toast.error(messageFor(error, { action: 'cancel' }))
        },
      },
    )
  }

  // While the request runs, the dialog stays open, so the answer never arrives
  // without the question it answers.
  function handleKeep() {
    if (!cancelBooking.isPending) {
      onClose()
    }
  }

  const seatWord = booking.seats.length === 1 ? 'Seat' : 'Seats'

  return (
    <Dialog
      open={open}
      onClose={handleKeep}
      title={`Cancel booking ${booking.reference}?`}
      actions={
        <>
          <Button variant="secondary" disabled={cancelBooking.isPending} onClick={handleKeep}>
            Keep booking
          </Button>
          <Button variant="danger" pending={cancelBooking.isPending} onClick={handleConfirm}>
            Cancel booking
          </Button>
        </>
      }
    >
      <p>{`${seatWord} ${booking.seats.join(', ')} will be released. This can't be undone.`}</p>
    </Dialog>
  )
}
