import { useQuery } from '@tanstack/react-query'

// The JSON body of GET /api/health. The API sends the same shape with a 200
// (everything works) and with a 503 (the API runs, PostgreSQL does not answer).
type Health = {
  status: 'ok' | 'unavailable'
  database: 'ok' | 'unreachable'
}

async function fetchHealth(): Promise<Health> {
  const response = await fetch('/api/health')

  // A 503 is still an answer from the API, with a body worth reading, so it is
  // returned as data. The health check answers with 200 or 503 and nothing
  // else; any other status (nginx sends 502 when the API is down) means the
  // API was not reached, so it is thrown as an error.
  if (response.status !== 200 && response.status !== 503) {
    throw new Error(`GET /api/health answered ${response.status}`)
  }

  // "as Health" only tells the compiler what to expect. Nothing checks the body
  // at run time: it is trusted because it comes from our own API.
  return (await response.json()) as Health
}

function HealthStatus() {
  const { data: health, isPending, isError } = useQuery({
    queryKey: ['health'],
    queryFn: fetchHealth,
    // By default a failed request is tried three more times, after pauses of
    // 1, 2 and 4 seconds, before the error is reported. The page would say
    // "Checking" all that time, so report the first failure at once.
    retry: false,
  })

  // The words say which state this is; the colours only repeat it.
  let message: string
  let colours: string
  if (isPending) {
    message = 'Checking the API…'
    colours = 'border-stone-200 bg-stone-50 text-stone-600'
  } else if (isError) {
    // Asked before reading the data: TanStack Query checks again when the tab
    // is shown again, and after a failed re-check the last good answer is
    // still in `health`. It must not be shown as the current state.
    message = 'The API is not reachable'
    colours = 'border-red-200 bg-red-50 text-red-800'
  } else if (health.database !== 'ok') {
    message = 'The API is running but cannot reach the database'
    colours = 'border-red-200 bg-red-50 text-red-800'
  } else {
    message = 'API ok · database ok'
    colours = 'border-emerald-200 bg-emerald-50 text-emerald-800'
  }

  return (
    <p
      role="status"
      className={`inline-flex items-baseline gap-2 rounded-lg border px-4 py-2 text-left text-sm ${colours}`}
    >
      <span aria-hidden="true" className="size-2 shrink-0 rounded-full bg-current" />
      {message}
    </p>
  )
}

export default HealthStatus
