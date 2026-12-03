import { usePageTitle } from '../components/usePageTitle.ts'

export function ShowsPage() {
  usePageTitle('Choose a show')
  return <h1 className="font-display text-[2rem]/10 font-semibold text-balance">Choose a show</h1>
}
