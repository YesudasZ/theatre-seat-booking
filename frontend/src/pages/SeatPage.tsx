import { usePageTitle } from '../components/usePageTitle.ts'

export function SeatPage() {
  usePageTitle('Choose your seats')
  return <h1 className="font-display text-[2rem]/10 font-semibold text-balance">Choose your seats</h1>
}
