import { usePageTitle } from '../components/usePageTitle.ts'

export function MyBookingsPage() {
  usePageTitle('My bookings')
  return <h1 className="font-display text-[2rem]/10 font-semibold text-balance">My bookings</h1>
}
