// The one place that talks HTTP to the API. Every call goes to a relative URL
// under /api, so the browser only ever talks to the page's own origin (nginx in
// Docker, the Vite proxy in development) and no CORS code is needed.

// Every error code the API can send.
export type ErrorCode =
  | 'BAD_REQUEST'
  | 'THEATRE_NOT_FOUND'
  | 'SHOW_NOT_FOUND'
  | 'HOLD_NOT_FOUND'
  | 'BOOKING_NOT_FOUND'
  | 'NOT_FOUND'
  | 'METHOD_NOT_ALLOWED'
  | 'SEATS_UNAVAILABLE'
  | 'SHOW_STARTED'
  | 'ALREADY_CANCELLED'
  | 'SHOW_OVERLAP'
  | 'HOLD_ALREADY_CONFIRMED'
  | 'HOLD_EXPIRED'
  | 'VALIDATION_FAILED'
  | 'NO_SEATS'
  | 'TOO_MANY_SEATS'
  | 'DUPLICATE_SEATS'
  | 'INVALID_SEATS'
  | 'INTERNAL_ERROR'

// A seat named in a SEATS_UNAVAILABLE answer.
export type ConflictSeat = {
  id: number
  label: string
  status: 'held' | 'booked'
}

// The show named in a SHOW_OVERLAP answer.
export type OverlappingShow = {
  movie_title: string
  starts_at: string
  ends_at: string
}

// The body of every answer that is not 2xx.
type ErrorBody = {
  code: ErrorCode
  message: string
  seats?: ConflictSeat[]
  fields?: Record<string, string>
  overlaps?: OverlappingShow
}

// Thrown for every answer from the API that is not 2xx. A failed connection is
// not an ApiError: then fetch throws its own error, and so does send below
// when the answer came from nginx or the dev proxy instead of the API.
export class ApiError extends Error {
  readonly status: number
  readonly code: ErrorCode
  readonly seats: ConflictSeat[]
  readonly fields: Record<string, string>
  readonly overlaps: OverlappingShow | null

  constructor(status: number, body: ErrorBody) {
    super(body.message)
    this.name = 'ApiError'
    this.status = status
    this.code = body.code
    this.seats = body.seats ?? []
    this.fields = body.fields ?? {}
    this.overlaps = body.overlaps ?? null
  }
}

export function get<T>(path: string): Promise<T> {
  return send<T>('GET', path)
}

export function post<T>(path: string, body: unknown): Promise<T> {
  return send<T>('POST', path, body)
}

export async function del(path: string): Promise<void> {
  await send<unknown>('DELETE', path)
}

async function send<T>(method: string, path: string, body?: unknown): Promise<T> {
  const response = await fetch('/api' + path, {
    method,
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
    // Give up after 10 seconds. When the API is down, nginx can take up to a
    // minute to answer 502; until then the page would show no problem at all.
    // A timeout is a plain error, so it reads as "can't reach the server".
    signal: AbortSignal.timeout(10_000),
  })

  if (!response.ok) {
    throw await errorFrom(response)
  }
  // 204 No Content (releasing a hold) has no body to read.
  if (response.status === 204) {
    return undefined as T
  }
  // The API contract says what the body is. Nothing checks it at run time:
  // it comes from our own API.
  return (await response.json()) as T
}

async function errorFrom(response: Response): Promise<Error> {
  let body: unknown = null
  try {
    body = await response.json()
  } catch {
    // Not JSON at all, for example nginx's HTML page for 502.
  }
  if (isErrorEnvelope(body)) {
    return new ApiError(response.status, body.error)
  }
  // No error envelope means the answer did not come from the API (nginx or the
  // dev proxy answer 502 when the API is down), so it counts as "not reachable".
  return new Error(`The API did not answer (HTTP ${response.status})`)
}

function isErrorEnvelope(body: unknown): body is { error: ErrorBody } {
  if (typeof body !== 'object' || body === null || !('error' in body)) {
    return false
  }
  const error = body.error
  return typeof error === 'object' && error !== null && 'code' in error && typeof error.code === 'string'
}
