import { usePageTitle } from '../components/usePageTitle.ts'

export function TheatresPage() {
  usePageTitle('Choose a theatre')
  return <h1 className="font-display text-[2rem]/10 font-semibold text-balance">Choose a theatre</h1>
}
