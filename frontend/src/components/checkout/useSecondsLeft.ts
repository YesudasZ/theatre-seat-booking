import { useEffect, useState } from 'react'
import { secondsLeft } from '../../lib/time.ts'

// The checkout countdown: whole seconds until expiresAt, updated once a second.
// The time left is measured from the server's clock in the API's answer
// (serverTime). The browser's clock only measures how long ago that answer
// arrived (receivedAt, the query's dataUpdatedAt), so a browser clock that is
// set wrong does not change the countdown.
export function useSecondsLeft(expiresAt: string, serverTime: string, receivedAt: number): number {
  // Date.now() at the timer's last tick. The clock is never read while
  // rendering, so it starts at the moment the answer arrived.
  const [now, setNow] = useState(receivedAt)

  // One timer for the whole countdown. The clean-up stops it when the checkout
  // view goes away: another page, or a new hold after "Hold them again".
  useEffect(() => {
    function tick() {
      setNow(Date.now())
    }
    // Read the clock at once too: the answer may come from the cache, fetched
    // a while before this page opened (for example by the seat page).
    tick()
    const timer = setInterval(tick, 1000)
    return () => clearInterval(timer)
  }, [])

  // A refetch can bring a newer answer between two ticks; the moment it
  // arrived is then the latest reading of the clock.
  return secondsLeft(expiresAt, serverTime, receivedAt, Math.max(now, receivedAt))
}
