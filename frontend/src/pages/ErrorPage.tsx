import { RotateCw, TriangleExclamationPoint } from 'lucide-react'
import { Button } from '../components/Button.tsx'
import { ButtonLink } from '../components/ButtonLink.tsx'
import { usePageTitle } from '../components/usePageTitle.ts'
import { serverErrorText } from '../lib/messages.ts'

// Shown by the router when a page crashes while it renders (a bug, not an API
// error: those are handled on the page itself). Without it, React Router shows
// its own error screen, which is meant for developers.
export function ErrorPage() {
  usePageTitle('Something went wrong')

  return (
    <div role="alert" className="flex flex-col items-center py-16 text-center">
      <span className="flex size-12 items-center justify-center rounded-full bg-danger-soft text-danger">
        <TriangleExclamationPoint aria-hidden="true" className="size-6" />
      </span>
      <h1 className="mt-6 font-display text-[2rem]/10 font-semibold text-balance">{serverErrorText}</h1>
      <div className="mt-8 flex flex-wrap justify-center gap-3">
        {/* A full reload starts the page again from a clean state. */}
        <Button onClick={() => window.location.reload()}>
          <RotateCw aria-hidden="true" className="size-4" />
          Reload the page
        </Button>
        <ButtonLink to="/" variant="secondary">
          Back to theatres
        </ButtonLink>
      </div>
    </div>
  )
}
