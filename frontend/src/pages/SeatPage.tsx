import { useEffect, useMemo, useRef, useState } from 'react'
import { useLocation, useNavigate, useParams } from 'react-router'
import { toast } from 'sonner'
import { ApiError } from '../api/client.ts'
import { useCreateHold, useHold, useReleaseHold, useSeatMap } from '../api/queries.ts'
import type { Seat, SeatMapResponse } from '../api/types.ts'
import { Banner } from '../components/Banner.tsx'
import { ErrorState } from '../components/ErrorState.tsx'
import { LiveHoldBanner } from '../components/seatmap/LiveHoldBanner.tsx'
import { SeatMap } from '../components/seatmap/SeatMap.tsx'
import { SeatPageSkeleton } from '../components/seatmap/SeatPageSkeleton.tsx'
import { seatCountText, seatLabel } from '../components/seatmap/seatText.ts'
import { ShowHeader } from '../components/seatmap/ShowHeader.tsx'
import { ShowtimeSwitcher } from '../components/seatmap/ShowtimeSwitcher.tsx'
import { SummaryBar, SummaryPanel } from '../components/seatmap/SummaryPanel.tsx'
import { usePageTitle } from '../components/usePageTitle.ts'
import {
  isNotFound,
  messageFor,
  seatsTakenFromSelectionText,
  showNotFoundText,
  showStartedBannerText,
  tooManySeatsText,
} from '../lib/messages.ts'
import { getSavedHoldId, saveHoldId } from '../lib/storage.ts'
import { formatTime } from '../lib/time.ts'
import { NotFoundPage } from './NotFoundPage.tsx'

// /shows/:showId: pick seats on the live seat map, then hold them.
// Three layers, each with one job: SeatPage reads the address,
// SeatPageForShow loads the map, SeatSelection is the page itself.

export function SeatPage() {
  const { showId: showIdParam } = useParams()
  const showId = parseShowId(showIdParam)
  // "/shows/abc" cannot name a show: no request is needed to know that.
  if (showId === null) {
    return <NotFoundPage message={showNotFoundText} />
  }
  // The key gives each show its own copy of the page and its state, so a
  // selection never carries over from one show to another.
  return <SeatPageForShow key={showId} showId={showId} />
}

// Only a plain positive whole number is a show id.
function parseShowId(param: string | undefined): number | null {
  if (param === undefined || !/^\d+$/.test(param)) {
    return null
  }
  const showId = Number(param)
  return Number.isSafeInteger(showId) && showId > 0 ? showId : null
}

// Loads the seat map and decides what the page shows meanwhile. It sets no
// page title itself: each of the four outcomes sets its own.
function SeatPageForShow({ showId }: { showId: number }) {
  const seatMap = useSeatMap(showId)
  const retry = () => seatMap.refetch()

  // Once a map has loaded it stays on screen, even when a later refresh
  // fails: the header then says so quietly, and the refreshes keep trying.
  if (seatMap.data !== undefined) {
    return <SeatSelection showId={showId} seatMap={seatMap.data} refreshError={seatMap.error} onRetry={retry} />
  }
  if (seatMap.isPending) {
    return <SeatPageSkeleton />
  }
  // 404, or 400 for an id the API cannot read.
  if (isNotFound(seatMap.error)) {
    return <NotFoundPage message={showNotFoundText} />
  }
  return <SeatMapLoadError error={seatMap.error} onRetry={retry} />
}

type SeatMapLoadErrorProps = {
  error: unknown
  onRetry: () => void
}

// The first load failed (no connection, or an error on the server).
function SeatMapLoadError({ error, onRetry }: SeatMapLoadErrorProps) {
  usePageTitle('Choose your seats')
  return (
    <div>
      {/* The page still needs a heading for screen readers that jump between headings. */}
      <h1 className="sr-only">Choose your seats</h1>
      <ErrorState error={error} onRetry={onRetry} />
    </div>
  )
}

type SeatSelectionProps = {
  showId: number
  seatMap: SeatMapResponse
  // Why the last refresh failed, or null when it worked.
  refreshError: Error | null
  onRetry: () => Promise<unknown>
}

function SeatSelection({ showId, seatMap, refreshError, onRetry }: SeatSelectionProps) {
  const { show, counts, limits } = seatMap
  const maxSeats = limits.max_seats_per_booking
  const location = useLocation()
  const navigate = useNavigate()
  const createHold = useCreateHold()
  const releaseHold = useReleaseHold()
  usePageTitle(`${show.movie_title} · ${formatTime(show.starts_at)}`)

  // The seats in reading order: row by row from the screen, then left to
  // right. useMemo keeps the same array until the API sends different
  // seats: TanStack Query hands back the very same seats array when a refresh
  // brings no change, so the check for taken seats below runs only when a
  // seat really changed.
  const seats = useMemo(
    () => [...seatMap.seats].sort((a, b) => a.grid_row - b.grid_row || a.grid_col - b.grid_col),
    [seatMap.seats],
  )

  // The user's picks, as seat ids. The initial value is worked out once, when
  // the page opens (see preselectedSeatIds).
  const [selectedSeatIds, setSelectedSeatIds] = useState<number[]>(() =>
    preselectedSeatIds(location.state, seats, maxSeats),
  )
  // The preselection is used once, then taken out of this page's history
  // entry. Otherwise Back from the next checkout would select the same seats
  // again: by then they are this user's own hold, the cached map from before
  // that hold still shows them free, and its next refresh would call them
  // "just taken".
  useEffect(() => {
    if (location.state !== null) {
      void navigate(location.pathname, { replace: true, state: null })
    }
  }, [location.state, location.pathname, navigate])
  // Seats the API just refused, ringed for about a second.
  const [flashingSeatIds, setFlashingSeatIds] = useState<number[]>([])
  const seatMapRef = useRef<HTMLDivElement>(null)
  // Read out by screen readers after each tap: "A5 selected. 2 seats selected."
  const [announcement, setAnnouncement] = useState('')
  // The seats array the selection was last checked against (see below).
  const [checkedSeats, setCheckedSeats] = useState(seats)
  // The labels of the seats the last check took out of the selection, for the message.
  const [takenLabels, setTakenLabels] = useState<string[] | null>(null)

  // The seats of the hold this tab saved for the show, while it runs (after the
  // browser's Back button on the checkout page, for example). The live-hold
  // banner asks for the same hold, so this is no extra request. The map labels
  // these seats "held by you" instead of "held by another customer". The hold
  // is asked for again only when this page opens or the tab is shown again, not
  // when it is released or runs out. Until then, if someone else holds those
  // seats, the map still calls them "held by you" (a known gap, DECISIONS E13).
  const [savedHoldId] = useState(() => getSavedHoldId(showId))
  const savedHold = useHold(savedHoldId).data?.hold
  const ownHeldSeatIds = savedHold?.status === 'active' ? savedHold.seats.map((seat) => seat.id) : []

  // From the first render after the hold request is sent until the checkout
  // page opens.
  // After a success the seats are this user's own hold: a refresh in that
  // short time shows them as held, and that must not count as "taken".
  const holdInFlight = createHold.isPending || createHold.isSuccess

  // Someone else can take a seat the user has selected but not yet held.
  // When a refresh brings changed seats, such seats leave the selection.
  // This runs during the render, not in an effect: React's way to adjust
  // state when a prop changes. Calling setState here makes React render the
  // page again at once with the new values, before anything reaches the
  // screen, so a taken seat never shows up as a chip. checkedSeats makes it
  // happen once per new seats array, not on every render. While a hold is in
  // flight the check waits, and runs as soon as the request has failed.
  if (seats !== checkedSeats && !holdInFlight) {
    setCheckedSeats(seats)
    const takenSeats = seats.filter((seat) => selectedSeatIds.includes(seat.id) && seat.status !== 'available')
    if (takenSeats.length > 0) {
      const takenIds = takenSeats.map((seat) => seat.id)
      setSelectedSeatIds(selectedSeatIds.filter((id) => !takenIds.includes(id)))
      setTakenLabels(takenSeats.map(seatLabel))
    }
  }

  // The message itself is a side effect, so it waits for the effect after the
  // render. Each check that removes seats makes a new labels array, so each
  // shows exactly one message.
  useEffect(() => {
    if (takenLabels !== null) {
      toast.warning(seatsTakenFromSelectionText(takenLabels))
    }
  }, [takenLabels])

  const selectedSeats = seats.filter((seat) => selectedSeatIds.includes(seat.id))

  // The rings pulse twice in about a second. Then they are removed, so a seat
  // can flash again after a later refusal.
  useEffect(() => {
    if (flashingSeatIds.length === 0) {
      return
    }
    const timer = setTimeout(() => setFlashingSeatIds([]), 1200)
    return () => clearTimeout(timer)
  }, [flashingSeatIds])

  // Adds or removes one seat. Returns true when the seat was added, so the
  // seat can play its small "selected" animation.
  function toggleSeat(seat: Seat): boolean {
    // Once the hold request is sent, the selection stays the one that was sent.
    if (holdInFlight) {
      return false
    }
    const label = seatLabel(seat)
    if (selectedSeatIds.includes(seat.id)) {
      const remaining = selectedSeatIds.filter((id) => id !== seat.id)
      setSelectedSeatIds(remaining)
      setAnnouncement(`${label} deselected. ${seatCountText(remaining.length)} selected.`)
      return false
    }
    if (selectedSeatIds.length >= maxSeats) {
      // A fixed id makes every further tap replace this message instead of stacking another.
      toast.warning(tooManySeatsText(maxSeats), { id: 'too-many-seats' })
      return false
    }
    const next = [...selectedSeatIds, seat.id]
    setSelectedSeatIds(next)
    setAnnouncement(`${label} selected. ${seatCountText(next.length)} selected.`)
    return true
  }

  function holdSelectedSeats() {
    if (selectedSeatIds.length === 0 || holdInFlight) {
      return
    }
    // The seats as sent. The messages need their number to tell "all of your
    // seats were taken" from "some were".
    const seatIds = selectedSeatIds
    createHold.mutate(
      { showId, seatIds },
      {
        onSuccess: ({ hold }) => {
          // The tab may still hold other seats for this show: the user came
          // back from checkout and picked different seats. The page keeps one
          // hold per show, so that older hold could not be reached any more
          // and would keep its seats from everyone until it ran out. It is
          // released only now that the new hold exists, so a refused request
          // never costs the user the seats they had. Not waited for: if the
          // API refuses, the old hold is a booking now or no longer exists,
          // and there is nothing left to free.
          const previousHoldId = getSavedHoldId(showId)
          if (previousHoldId !== null && previousHoldId !== hold.id) {
            releaseHold.mutate({ holdId: previousHoldId, showId })
          }
          // Saved so this page can offer the hold again after Back from checkout.
          saveHoldId(showId, hold.id)
          // The checkout keeps the seats for "Hold them again" (see CheckoutView).
          void navigate(`/checkout/${hold.id}`, { state: { heldSeatIds: hold.seats.map((seat) => seat.id) } })
        },
        // When the API refused, the hook has already asked for a fresh map;
        // it arrives a moment after this runs.
        onError: (error) => {
          let seatsLeft = seatIds
          if (error instanceof ApiError && error.code === 'SEATS_UNAVAILABLE') {
            // The refused seats leave the selection and flash; the other seats stay selected.
            const refusedIds = error.seats.map((seat) => seat.id)
            seatsLeft = seatIds.filter((id) => !refusedIds.includes(id))
            setSelectedSeatIds((current) => current.filter((id) => !refusedIds.includes(id)))
            setFlashingSeatIds(refusedIds)
          }
          if (error instanceof ApiError && (error.code === 'INVALID_SEATS' || error.code === 'DUPLICATE_SEATS')) {
            // The message asks the user to pick again, so the selection starts empty.
            seatsLeft = []
            setSelectedSeatIds([])
          }
          // With no seat left the Hold button turns disabled, and the browser
          // takes keyboard focus away from it. Focus goes to the map instead,
          // where the next seat is chosen.
          if (seatsLeft.length === 0) {
            seatMapRef.current?.focus()
          }
          toast.error(messageFor(error, { action: 'hold', requestedSeats: seatIds.length, maxSeats }))
        },
      },
    )
  }

  // A show that has started is read-only: a banner says why, no seat is a
  // button, and there is nothing to hold.
  const bookable = !show.started
  const soldOut = counts.available === 0

  return (
    <div>
      <ShowHeader
        show={show}
        soldOut={bookable && soldOut}
        refreshError={refreshError}
        onRetry={onRetry}
      />

      {/* After Release, focus goes to the seat map, where the freed seats can be picked again. */}
      {bookable ? (
        <LiveHoldBanner showId={showId} onReleased={() => seatMapRef.current?.focus()} />
      ) : (
        <div className="mt-6">
          {/* role="status": if the show starts while the page is open, screen readers hear about it. */}
          <Banner tone="info" role="status">
            {showStartedBannerText}
          </Banner>
        </div>
      )}

      {/* The film's other times that day, above the hall. It brings its own
          margin and shows nothing when there is no other time to go to. */}
      <ShowtimeSwitcher show={show} />

      {/* From 1024 px wide: the hall and a 320 px summary column side by side.
          minmax(0, 1fr) lets the hall column shrink below the grid's width, so
          a wide hall scrolls inside its panel instead of widening the page. */}
      <div className={bookable ? 'mt-6 lg:grid lg:grid-cols-[minmax(0,1fr)_320px] lg:items-start lg:gap-8' : 'mt-6'}>
        <SeatMap
          ref={seatMapRef}
          seats={seats}
          selectedSeatIds={selectedSeatIds}
          ownHeldSeatIds={ownHeldSeatIds}
          flashingSeatIds={flashingSeatIds}
          interactive={bookable}
          onToggleSeat={toggleSeat}
        />
        {bookable && (
          <SummaryPanel
            selectedSeats={selectedSeats}
            maxSeats={maxSeats}
            holdSeconds={limits.hold_seconds}
            soldOut={soldOut}
            pending={holdInFlight}
            onRemove={toggleSeat}
            onHold={holdSelectedSeats}
          />
        )}
      </div>

      {/* Below 1024 px a sold-out show has no bar: there is nothing to hold. */}
      {bookable && !soldOut && (
        <SummaryBar selectedSeats={selectedSeats} pending={holdInFlight} onHold={holdSelectedSeats} />
      )}

      {/* Always in the page, even when empty: screen readers only read out
          changes to a live region that already existed. */}
      <p aria-live="polite" className="sr-only">
        {announcement}
      </p>
    </div>
  )
}

// The checkout page comes back here with router state { preselectSeatIds:
// number[] } after "Change seats" or a refused "Hold them again", so those
// seats start out selected. Only seats that are free on the map are kept, up
// to the seat limit. The state is used once (see the effect after the
// selection). It comes from the browser's history, so its shape is checked
// rather than trusted.
function preselectedSeatIds(routerState: unknown, seats: Seat[], maxSeats: number): number[] {
  if (typeof routerState !== 'object' || routerState === null || !('preselectSeatIds' in routerState)) {
    return []
  }
  const requestedIds: unknown[] = Array.isArray(routerState.preselectSeatIds) ? routerState.preselectSeatIds : []
  return seats
    .filter((seat) => seat.status === 'available' && requestedIds.includes(seat.id))
    .slice(0, maxSeats)
    .map((seat) => seat.id)
}
