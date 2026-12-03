// Every date and time is shown and entered in India time, whatever time zone the
// browser is in. Each formatter is created once, here, and reused: building an
// Intl.DateTimeFormat is far slower than calling it.

const timeZone = 'Asia/Kolkata'

// India does not use daylight saving time, so its offset from UTC is always +05:30.
const indiaOffset = '+05:30'

const millisecondsPerDay = 24 * 60 * 60 * 1000

// en-US writes times as "6:30 PM".
const timeFormat = new Intl.DateTimeFormat('en-US', { timeZone, hour: 'numeric', minute: '2-digit' })

// en-GB writes days as "Thu 3 Dec".
const dayFormat = new Intl.DateTimeFormat('en-GB', { timeZone, weekday: 'short', day: 'numeric', month: 'short' })

// Year, month and day as numbers. dayKeyOf joins them itself, so the result does
// not depend on a locale's date order or separators.
const dayKeyFormat = new Intl.DateTimeFormat('en-GB', { timeZone, year: 'numeric', month: '2-digit', day: '2-digit' })

// "6:30 PM"
export function formatTime(iso: string): string {
  return timeFormat.format(new Date(iso))
}

// "Thu 3 Dec"
export function formatDay(iso: string): string {
  return dayFormat.format(new Date(iso))
}

// "2026-12-03": the calendar day in India. Used to group shows by day and as the
// value of the ?date= parameter and of a date input.
export function dayKey(iso: string): string {
  return dayKeyOf(new Date(iso))
}

// Whether iso is on the same day in India as serverTimeIso (the API's "now").
export function isToday(iso: string, serverTimeIso: string): boolean {
  return dayKey(iso) === dayKey(serverTimeIso)
}

// The day keys of today in India (by the server's clock) and the days after it,
// count days in all.
export function nextDays(serverTimeIso: string, count: number): string[] {
  const start = Date.parse(serverTimeIso)
  const days: string[] = []
  for (let index = 0; index < count; index++) {
    // With no daylight saving time, 24 hours later is always the next day in India.
    days.push(dayKeyOf(new Date(start + index * millisecondsPerDay)))
  }
  return days
}

// What a button in the date strip shows for a day key:
// dayParts("2026-12-03") → { weekday: "Thu", dayOfMonth: "3", month: "Dec" }.
export function dayParts(day: string): { weekday: string; dayOfMonth: string; month: string } {
  const parts = dayFormat.formatToParts(new Date(`${day}T00:00:00${indiaOffset}`))
  return {
    weekday: partValue(parts, 'weekday'),
    dayOfMonth: partValue(parts, 'day'),
    month: partValue(parts, 'month'),
  }
}

// "2026-12-05T18:30:00+05:30" from a date input ("2026-12-05") and a time input
// ("18:30"). The admin types India time; the offset tells the API so.
export function toApiDateTime(day: string, time: string): string {
  // A time input can also give seconds ("18:30:00"); only hours and minutes are used.
  return `${day}T${time.slice(0, 5)}:00${indiaOffset}`
}

// Whole seconds left until expiresAtIso, rounded up, never below 0.
// The browser's clock may be set wrong, so it is never compared with the server's
// times. It only measures how long ago the answer arrived: serverTimeIso is the
// server's clock in that answer, receivedAt is Date.now() when it arrived (a query's
// dataUpdatedAt), and now is Date.now() at this moment.
export function secondsLeft(expiresAtIso: string, serverTimeIso: string, receivedAt: number, now: number): number {
  const serverNow = Date.parse(serverTimeIso) + (now - receivedAt)
  return Math.max(0, Math.ceil((Date.parse(expiresAtIso) - serverNow) / 1000))
}

// "4:32" from 272 seconds.
export function formatCountdown(seconds: number): string {
  const whole = Math.max(0, Math.ceil(seconds))
  const minutes = Math.floor(whole / 60)
  const rest = whole % 60
  return `${minutes}:${String(rest).padStart(2, '0')}`
}

function dayKeyOf(date: Date): string {
  const parts = dayKeyFormat.formatToParts(date)
  return `${partValue(parts, 'year')}-${partValue(parts, 'month')}-${partValue(parts, 'day')}`
}

function partValue(parts: Intl.DateTimeFormatPart[], type: Intl.DateTimeFormatPartTypes): string {
  return parts.find((part) => part.type === type)?.value ?? ''
}
