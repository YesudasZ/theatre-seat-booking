import { TicketX } from 'lucide-react'
import { ButtonLink } from '../components/ButtonLink.tsx'
import { usePageTitle } from '../components/usePageTitle.ts'
import { pageNotFoundText } from '../lib/messages.ts'

type NotFoundPageProps = {
  // Pages for an unknown theatre, show or booking pass their own sentence,
  // for example "We couldn't find that show."
  message?: string
}

export function NotFoundPage({ message = pageNotFoundText }: NotFoundPageProps) {
  usePageTitle('Page not found')
  return (
    <div className="flex flex-col items-center py-16 text-center">
      <TicketX aria-hidden="true" strokeWidth={1.5} className="size-12 text-ink-soft" />
      <h1 className="mt-4 font-display text-[2rem]/10 font-semibold text-balance">{message}</h1>
      <ButtonLink to="/" variant="secondary" className="mt-8">
        Back to theatres
      </ButtonLink>
    </div>
  )
}
