import type { UseQueryResult } from '@tanstack/react-query'
import { useState } from 'react'
import { useSearchParams } from 'react-router'
import { useBookingsByPhone } from '../api/queries.ts'
import type { Booking, BookingsByPhoneResponse } from '../api/types.ts'
import { BookingList } from '../components/bookings/BookingList.tsx'
import { BookingListSkeleton } from '../components/bookings/BookingListSkeleton.tsx'
import { CancelBookingDialog } from '../components/bookings/CancelBookingDialog.tsx'
import { PhoneLookupForm } from '../components/bookings/PhoneLookupForm.tsx'
import { ButtonLink } from '../components/ButtonLink.tsx'
import { EmptyState } from '../components/EmptyState.tsx'
import { ErrorState } from '../components/ErrorState.tsx'
import { usePageTitle } from '../components/usePageTitle.ts'
import { noBookingsText } from '../lib/messages.ts'
import { normalisePhone } from '../lib/phone.ts'

export function MyBookingsPage() {
  usePageTitle('My bookings')
  const [searchParams, setSearchParams] = useSearchParams()
  // The lookup lives in the address (?phone=), so reloading the page keeps the list.
  const phoneInAddress = searchParams.get('phone')
  // Looked up only when it is a valid number, in the 10-digit form the API uses.
  const phone = phoneInAddress === null ? null : normalisePhone(phoneInAddress)
  const bookingsQuery = useBookingsByPhone(phone)

  // The booking the cancel dialog asks about. It stays set after the dialog
  // closes, so the dialog keeps its words while it disappears.
  const [bookingToCancel, setBookingToCancel] = useState<Booking | null>(null)
  const [cancelDialogOpen, setCancelDialogOpen] = useState(false)

  // True while "Find bookings" looks up the number on screen once more. The
  // list stays on screen during that reload, so the query is not "loading",
  // and the button needs its own sign that the click did something.
  const [searchingAgain, setSearchingAgain] = useState(false)

  function handleSearch(newPhone: string) {
    if (newPhone === phone) {
      // The same number as the list on screen: the address does not change, so
      // nothing would load again by itself.
      setSearchingAgain(true)
      void bookingsQuery.refetch().finally(() => setSearchingAgain(false))
      return
    }
    // replace: looking up another number is not a new step for the Back button.
    // preventScrollReset: the router scrolls to the top on every navigation,
    // even one that only changes ?phone=, unless told not to.
    setSearchParams({ phone: newPhone }, { replace: true, preventScrollReset: true })
  }

  function openCancelDialog(booking: Booking) {
    setBookingToCancel(booking)
    setCancelDialogOpen(true)
  }

  return (
    <div className="max-w-3xl">
      <h1 className="font-display text-[2rem]/10 font-semibold text-balance">My bookings</h1>
      <p className="mt-2 text-ink-soft">Find your bookings by the mobile number you booked with.</p>

      <div className="mt-6">
        <PhoneLookupForm
          phoneInAddress={phoneInAddress}
          searching={bookingsQuery.isLoading || searchingAgain}
          onSearch={handleSearch}
        />
      </div>

      {/* The cards appear without a sound, so a screen reader is told here what the lookup found. */}
      <p role="status" className="sr-only">
        {lookupAnnouncement(phone, bookingsQuery.data?.bookings)}
      </p>

      {phone !== null && (
        <div className="mt-10">
          <BookingResults phone={phone} query={bookingsQuery} onCancel={openCancelDialog} />
        </div>
      )}

      {bookingToCancel !== null && phone !== null && (
        <CancelBookingDialog
          open={cancelDialogOpen}
          booking={bookingToCancel}
          phone={phone}
          onClose={() => setCancelDialogOpen(false)}
        />
      )}
    </div>
  )
}

type BookingResultsProps = {
  phone: string
  query: UseQueryResult<BookingsByPhoneResponse>
  onCancel: (booking: Booking) => void
}

// The list, or what stands in for it. Data is checked first: when a refresh in
// the background fails, the list stays on screen instead of turning into an error.
function BookingResults({ phone, query, onCancel }: BookingResultsProps) {
  if (query.data) {
    if (query.data.bookings.length === 0) {
      return (
        <EmptyState
          title={noBookingsText(phone)}
          text="Check the number, or book seats for a show."
          action={
            <ButtonLink to="/" variant="secondary">
              Browse theatres
            </ButtonLink>
          }
        />
      )
    }
    return <BookingList bookings={query.data.bookings} onCancel={onCancel} />
  }
  if (query.isError) {
    return <ErrorState error={query.error} onRetry={() => void query.refetch()} />
  }
  return <BookingListSkeleton />
}

// What a screen reader hears when a lookup has finished; empty until then.
function lookupAnnouncement(phone: string | null, bookings: Booking[] | undefined): string {
  if (phone === null || bookings === undefined) {
    return ''
  }
  if (bookings.length === 0) {
    return noBookingsText(phone)
  }
  return bookings.length === 1 ? '1 booking found.' : `${bookings.length} bookings found.`
}
