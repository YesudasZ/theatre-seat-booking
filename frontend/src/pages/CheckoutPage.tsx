import { usePageTitle } from '../components/usePageTitle.ts'

export function CheckoutPage() {
  usePageTitle('Confirm your booking')
  return <h1 className="font-display text-[2rem]/10 font-semibold text-balance">Confirm your booking</h1>
}
