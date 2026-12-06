import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ApiError, del, get, post } from './client.ts'
import type {
  AdminShowsResponse,
  BookingResponse,
  BookingsByPhoneResponse,
  CancelBookingRequest,
  CreateBookingRequest,
  CreateHoldRequest,
  CreateShowRequest,
  HoldResponse,
  SeatMapResponse,
  ShowResponse,
  TheatreResponse,
  TheatreShowsResponse,
  TheatresResponse,
} from './types.ts'

// One hook per API endpoint. Pages use TanStack Query's own result objects (data,
// error, isPending, refetch, mutate, …) and never call the API themselves.

// Every cache key in one place. A key also matches every longer key that starts
// with it: invalidating allAdminShows covers the admin list of every theatre, and
// invalidating theatres covers each single theatre too. Not exported: only the
// hooks below read or change the cache.
const queryKeys = {
  theatres: ['theatres'],
  theatre: (theatreId: number) => ['theatres', theatreId],
  allTheatreShows: ['theatre-shows'],
  theatreShows: (theatreId: number) => ['theatre-shows', theatreId],
  seatMap: (showId: number) => ['seat-map', showId],
  hold: (holdId: string | null) => ['hold', holdId],
  booking: (reference: string) => ['booking', reference],
  allBookingsByPhone: ['bookings-by-phone'],
  bookingsByPhone: (phone: string | null) => ['bookings-by-phone', phone],
  allAdminShows: ['admin-shows'],
  adminShows: (theatreId: number | null) => ['admin-shows', theatreId],
}

// ---------- Queries

export function useTheatres() {
  return useQuery({
    queryKey: queryKeys.theatres,
    queryFn: () => get<TheatresResponse>('/theatres'),
  })
}

export function useTheatre(theatreId: number) {
  return useQuery({
    queryKey: queryKeys.theatre(theatreId),
    queryFn: () => get<TheatreResponse>(`/theatres/${theatreId}`),
  })
}

export function useTheatreShows(theatreId: number) {
  return useQuery({
    queryKey: queryKeys.theatreShows(theatreId),
    queryFn: () => get<TheatreShowsResponse>(`/theatres/${theatreId}/shows`),
  })
}

export function useSeatMap(showId: number) {
  return useQuery({
    queryKey: queryKeys.seatMap(showId),
    queryFn: () => get<SeatMapResponse>(`/shows/${showId}`),
    // Seats that other people hold or book appear within 4 seconds. The timer keeps
    // running after a failed refresh, so the map recovers by itself. Before the
    // first map has loaded there is no timer: a refetch of a query with no data
    // puts it back to "pending", so polling would swap the error and its Retry
    // button for the skeleton every 4 seconds.
    refetchInterval: (query) => (query.state.data === undefined ? false : 4000),
    // No polling while the tab is hidden (the default, written out so it is seen).
    // When the tab is shown again, TanStack Query refetches the map at once.
    refetchIntervalInBackground: false,
    // Polling is the retry: a failed refresh is shown at once, and the next poll
    // four seconds later tries again. The default retries would hide an outage
    // behind "updated just now" for about fifteen seconds.
    retry: false,
  })
}

// holdId is null when there is no hold to load, for example on a seat page where
// this tab saved none; the query then waits.
export function useHold(holdId: string | null) {
  return useQuery({
    queryKey: queryKeys.hold(holdId),
    // The id comes from the address bar or storage: encoded so it stays one path segment.
    queryFn: () => get<HoldResponse>(`/holds/${encodeURIComponent(holdId ?? '')}`),
    // While holdId is null the query is disabled, so TanStack Query never runs it on
    // its own; the `?? ''` above is only there for TypeScript.
    enabled: holdId !== null,
  })
}

export function useBooking(reference: string) {
  return useQuery({
    queryKey: queryKeys.booking(reference),
    // The reference comes from the address bar: encoded so it stays one path segment.
    queryFn: () => get<BookingResponse>(`/bookings/${encodeURIComponent(reference)}`),
  })
}

// phone is null until the page has a number to look up; the query waits until then.
export function useBookingsByPhone(phone: string | null) {
  return useQuery({
    queryKey: queryKeys.bookingsByPhone(phone),
    // Encoded, or the "+" of "+91" would arrive at the API as a space.
    queryFn: () => get<BookingsByPhoneResponse>(`/bookings?phone=${encodeURIComponent(phone ?? '')}`),
    // While phone is null the query is disabled, so TanStack Query never runs it on
    // its own; the `?? ''` above is only there for TypeScript.
    enabled: phone !== null,
  })
}

// theatreId null lists the shows of every theatre.
export function useAdminShows(theatreId: number | null) {
  return useQuery({
    queryKey: queryKeys.adminShows(theatreId),
    queryFn: () => get<AdminShowsResponse>(theatreId === null ? '/admin/shows' : `/admin/shows?theatre_id=${theatreId}`),
  })
}

// ---------- Mutations
//
// After a change, a mutation marks cached answers as out of date
// (invalidateQueries); each hook below says which. TanStack Query refetches at
// once those a page is showing, and the others the next time a page needs them.
// An invalidation returned from onSuccess or onError is waited for: the mutation
// stays pending until those answers are fresh, so the page's own callbacks (passed
// to mutate) already see them. One started with `void` is not waited for.

export function useCreateHold() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ showId, seatIds }: { showId: number; seatIds: number[] }) =>
      post<HoldResponse>(`/shows/${showId}/holds`, { seat_ids: seatIds } satisfies CreateHoldRequest),
    onSuccess: ({ hold }) => {
      // Held seats no longer count as available in the show lists.
      void queryClient.invalidateQueries({ queryKey: queryKeys.theatreShows(hold.show.theatre.id) })
      void queryClient.invalidateQueries({ queryKey: queryKeys.allAdminShows })
      // Not the seat map: the seat page moves on to checkout straight away, and a
      // refetch now would show the user's own seats as held by someone else on the
      // page they are leaving. The seat page refetches the map whenever it opens.
    },
    onError: (error, { showId }) => {
      // The API refused (seats taken, show started): the map on screen is out of
      // date. Not waited for, so the page can drop the refused seats from the
      // selection before the new map arrives.
      if (error instanceof ApiError) {
        void queryClient.invalidateQueries({ queryKey: queryKeys.seatMap(showId) })
      }
    },
  })
}

export function useReleaseHold() {
  const queryClient = useQueryClient()
  return useMutation({
    // showId is not sent: onSuccess needs it to refresh that show's seat map.
    mutationFn: ({ holdId }: { holdId: string; showId: number }) => del(`/holds/${encodeURIComponent(holdId)}`),
    onSuccess: (_data, { showId }) => {
      // The hold's own cached answer is not marked out of date. So a seat page
      // that read this hold earlier keeps calling its seats "held by you" until
      // it loads the hold again (a known gap, DECISIONS E13).
      // The seats are available again.
      void queryClient.invalidateQueries({ queryKey: queryKeys.allTheatreShows })
      void queryClient.invalidateQueries({ queryKey: queryKeys.allAdminShows })
      // Refetched even when no page shows it ('all'), and waited for: "Change seats"
      // goes back to the seat map with the same seats selected, and the cached map
      // may still show them as held by this very hold.
      return queryClient.invalidateQueries({ queryKey: queryKeys.seatMap(showId), refetchType: 'all' })
    },
    onError: (error, { holdId }) => {
      // The API refused, so the hold changed elsewhere (for example it was confirmed
      // in another tab): a fresh copy shows where it really stands. Not waited for,
      // so the page's own onError runs first.
      if (error instanceof ApiError) {
        void queryClient.invalidateQueries({ queryKey: queryKeys.hold(holdId) })
      }
    },
  })
}

export function useCreateBooking() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: CreateBookingRequest) => post<BookingResponse>('/bookings', body),
    onSuccess: ({ booking }) => {
      // Held seats are now booked, and the phone has a new booking. The show lists
      // do not change: they count held and booked seats alike as not available.
      void queryClient.invalidateQueries({ queryKey: queryKeys.seatMap(booking.show.id) })
      void queryClient.invalidateQueries({ queryKey: queryKeys.allBookingsByPhone })
      // Not the hold: the checkout page showing it is about to move on to the
      // ticket, and a refetch now would turn it to "confirmed" there first. It is
      // refetched the next time a page opens it.
    },
  })
}

export function useCancelBooking() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ reference, phone }: { reference: string; phone: string }) =>
      post<BookingResponse>(`/bookings/${encodeURIComponent(reference)}/cancel`, { phone } satisfies CancelBookingRequest),
    onSuccess: ({ booking }) => {
      // The seats are available again, and the ticket shows the new status.
      void queryClient.invalidateQueries({ queryKey: queryKeys.seatMap(booking.show.id) })
      void queryClient.invalidateQueries({ queryKey: queryKeys.theatreShows(booking.show.theatre.id) })
      void queryClient.invalidateQueries({ queryKey: queryKeys.allAdminShows })
      void queryClient.invalidateQueries({ queryKey: queryKeys.booking(booking.reference) })
      // Waited for, so the card already says "cancelled" when the page says so.
      return queryClient.invalidateQueries({ queryKey: queryKeys.allBookingsByPhone })
    },
    onError: (error) => {
      // "Already cancelled" or "show started": the list on screen is out of date.
      // Waited for, so the card is right by the time the page shows the message.
      if (error instanceof ApiError) {
        return queryClient.invalidateQueries({ queryKey: queryKeys.allBookingsByPhone })
      }
    },
  })
}

export function useCreateShow() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (body: CreateShowRequest) => post<ShowResponse>('/admin/shows', body),
    onSuccess: () => {
      // The new show joins its theatre's list, and the theatre's upcoming_shows and
      // next_show_at can change, in the theatre list and on the theatre's own page.
      void queryClient.invalidateQueries({ queryKey: queryKeys.theatres })
      void queryClient.invalidateQueries({ queryKey: queryKeys.allTheatreShows })
      // Waited for, so the table already lists the new show when the page says it was added.
      return queryClient.invalidateQueries({ queryKey: queryKeys.allAdminShows })
    },
  })
}
