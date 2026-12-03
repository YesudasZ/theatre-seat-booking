import { usePageTitle } from '../components/usePageTitle.ts'

export function TicketPage() {
  usePageTitle('Your ticket')
  return <h1 className="font-display text-[2rem]/10 font-semibold text-balance">Your ticket</h1>
}
