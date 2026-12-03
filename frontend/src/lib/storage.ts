// Small conveniences kept in the browser. The browser may refuse storage (blocked
// site data, some private modes) and then throws, even on read; so every access
// is wrapped: a read gives null, a write does nothing, and the app still works.

const phoneKey = 'matinee.phone'

function holdKey(showId: number): string {
  return `matinee.hold.${showId}`
}

// The hold this tab made for a show, so the seat page can offer to continue it.
// Session storage belongs to one tab and is gone when the tab closes.
export function getSavedHoldId(showId: number): string | null {
  try {
    return sessionStorage.getItem(holdKey(showId))
  } catch {
    return null
  }
}

export function saveHoldId(showId: number, holdId: string): void {
  try {
    sessionStorage.setItem(holdKey(showId), holdId)
  } catch {
    // Storage is blocked: the seat page just cannot offer to continue the hold.
  }
}

export function clearSavedHoldId(showId: number): void {
  try {
    sessionStorage.removeItem(holdKey(showId))
  } catch {
    // Storage is blocked, so nothing was saved either.
  }
}

// The last phone number used, to pre-fill "My bookings". Local storage keeps it
// after the browser is closed.
export function getSavedPhone(): string | null {
  try {
    return localStorage.getItem(phoneKey)
  } catch {
    return null
  }
}

export function savePhone(phone: string): void {
  try {
    localStorage.setItem(phoneKey, phone)
  } catch {
    // Storage is blocked: the phone field just starts empty next time.
  }
}
