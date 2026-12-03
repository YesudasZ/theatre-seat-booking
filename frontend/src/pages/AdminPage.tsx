import { usePageTitle } from '../components/usePageTitle.ts'

export function AdminPage() {
  usePageTitle('Manage shows')
  return <h1 className="font-display text-[2rem]/10 font-semibold text-balance">Manage shows</h1>
}
