import { useRef, useState, type SubmitEvent } from 'react'
import { flushSync } from 'react-dom'
import { fieldMessage } from '../../lib/messages.ts'
import { formatPhone, normalisePhone } from '../../lib/phone.ts'
import { getSavedPhone, savePhone } from '../../lib/storage.ts'
import { Button } from '../Button.tsx'
import { Field } from '../Field.tsx'

type PhoneLookupFormProps = {
  // The number in the address (?phone=) exactly as written there, or null when there is none.
  phoneInAddress: string | null
  // True while the bookings for a new number are loading.
  searching: boolean
  // Called with the 10-digit number once the input holds a valid mobile number.
  onSearch: (phone: string) => void
}

// The mobile number field and "Find bookings". It checks the number with the same
// rule as the API, so an invalid one is refused here without a request.
export function PhoneLookupForm({ phoneInAddress, searching, onSearch }: PhoneLookupFormProps) {
  // Filled once, when the page opens: the number in the address, or else the last
  // number used on this device.
  const [value, setValue] = useState(() => formatPhone(phoneInAddress ?? getSavedPhone() ?? ''))
  const [error, setError] = useState(() => errorForAddress(phoneInAddress))
  const inputRef = useRef<HTMLInputElement>(null)

  function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    event.preventDefault()
    const phone = normalisePhone(value)
    if (phone === null) {
      // flushSync puts the message on the page before focus moves, so a screen
      // reader reads the field together with its error.
      flushSync(() => setError(fieldMessage('phone')))
      inputRef.current?.focus()
      return
    }
    setError(null)
    // "+91 98765-43210" becomes "98765 43210", the way the app writes numbers.
    setValue(formatPhone(phone))
    savePhone(phone)
    onSearch(phone)
  }

  return (
    <form onSubmit={handleSubmit} className="flex flex-col gap-3 sm:flex-row sm:items-start">
      <Field
        ref={inputRef}
        label="Mobile number"
        hint="10 digits"
        error={error ?? undefined}
        prefixText="+91"
        type="tel"
        inputMode="numeric"
        // "tel-national": the number without +91, which the prefix already shows.
        autoComplete="tel-national"
        aria-required
        // Phone keyboards label their Enter key "Search".
        enterKeyHint="search"
        value={value}
        onChange={(event) => {
          setValue(event.target.value)
          setError(null)
        }}
        className="sm:w-80"
      />
      {/* sm:mt-7.5 lines the button up with the input box: the label above the box
          is 24 px tall, with 6 px of space under it. */}
      <Button type="submit" pending={searching} className="sm:mt-7.5">
        Find bookings
      </Button>
    </form>
  )
}

// A number in the address that is not valid gets the message that typing it
// would give, since the address asked for a lookup with it.
function errorForAddress(phoneInAddress: string | null): string | null {
  if (phoneInAddress === null || phoneInAddress.trim() === '') {
    return null
  }
  return normalisePhone(phoneInAddress) === null ? fieldMessage('phone') : null
}
