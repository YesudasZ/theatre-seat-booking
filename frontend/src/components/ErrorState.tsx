import { TriangleExclamationPoint } from 'lucide-react'
import { messageFor } from '../lib/messages.ts'
import { Button } from './Button.tsx'

type ErrorStateProps = {
  error: unknown
  onRetry: () => void
}

// Shown when data could not be loaded. The words come from the message map,
// never from the server's own text.
// Retry needs no spinner of its own: a query that has no data yet goes back to
// "pending" when it fetches again, so the page shows its skeleton instead.
export function ErrorState({ error, onRetry }: ErrorStateProps) {
  return (
    <div
      role="alert"
      className="flex flex-col items-center rounded-xl border border-line bg-surface px-6 py-10 text-center text-ink"
    >
      <span className="flex size-10 items-center justify-center rounded-full bg-danger-soft text-danger">
        <TriangleExclamationPoint aria-hidden="true" className="size-5" />
      </span>
      <p className="mt-4 max-w-md text-balance">{messageFor(error)}</p>
      <Button variant="secondary" onClick={onRetry} className="mt-6">
        Retry
      </Button>
    </div>
  )
}
