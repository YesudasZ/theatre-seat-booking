import { useId, useRef, useState, type SubmitEvent } from 'react'
import { flushSync } from 'react-dom'
import { fieldMessage } from '../../lib/messages.ts'
import { formatPhone, normalisePhone } from '../../lib/phone.ts'
import { getSavedPhone } from '../../lib/storage.ts'
import { Banner } from '../Banner.tsx'
import { Button } from '../Button.tsx'
import { Field } from '../Field.tsx'

// The details the API needs to turn the hold into a booking, already checked.
export type CustomerDetails = {
  // Trimmed.
  customerName: string
  // The 10 digits, as normalisePhone gives them.
  phone: string
}

// The message under each input that needs fixing.
export type FieldErrors = {
  customerName?: string
  phone?: string
}

type CheckoutFormProps = {
  // Called once the details pass the same checks as the API. If the API still
  // refuses a field, the page hands its messages back through showFieldErrors.
  onConfirm: (details: CustomerDetails, showFieldErrors: (errors: FieldErrors) => void) => void
  onChangeSeats: () => void
  // True from the first render after the click until the answer: its button
  // shows a spinner and both buttons wait.
  confirming: boolean
  changingSeats: boolean
  // A problem that is not about one field (no connection, a server error),
  // shown above the buttons.
  formError: string | null
}

// The API's limits for a name, in characters, after trimming.
const nameMinLength = 2
const nameMaxLength = 80

// The right-hand card of the checkout: name, mobile number, and the two ways on.
export function CheckoutForm({ onConfirm, onChangeSeats, confirming, changingSeats, formError }: CheckoutFormProps) {
  const titleId = useId()
  const [nameInput, setNameInput] = useState('')
  // Pre-filled with the last number used in this browser, for a booking or on My bookings.
  const [phoneInput, setPhoneInput] = useState(() => formatPhone(getSavedPhone() ?? ''))
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>({})
  const nameRef = useRef<HTMLInputElement>(null)
  const phoneRef = useRef<HTMLInputElement>(null)

  // Shows the messages and puts the cursor in the first field to fix.
  function showFieldErrors(errors: FieldErrors) {
    // flushSync puts the messages on the page before focus moves, so a screen
    // reader reads the field together with its message.
    flushSync(() => setFieldErrors(errors))
    if (errors.customerName !== undefined) {
      nameRef.current?.focus()
    } else if (errors.phone !== undefined) {
      phoneRef.current?.focus()
    }
  }

  function handleSubmit(event: SubmitEvent<HTMLFormElement>) {
    // The page sends the details itself; without this the browser would reload it.
    event.preventDefault()
    // Enter in a field submits too, even while a request is running.
    if (confirming || changingSeats) {
      return
    }
    const customerName = nameInput.trim()
    const phone = normalisePhone(phoneInput)
    const nameIsValid = isValidName(customerName)
    if (!nameIsValid || phone === null) {
      showFieldErrors({
        customerName: nameIsValid ? undefined : fieldMessage('customer_name'),
        phone: phone === null ? fieldMessage('phone') : undefined,
      })
      return
    }
    setFieldErrors({})
    onConfirm({ customerName, phone }, showFieldErrors)
  }

  // A message goes away as soon as its field is edited; the next submit checks again.
  function changeName(value: string) {
    setNameInput(value)
    setFieldErrors((errors) => ({ ...errors, customerName: undefined }))
  }

  function changePhone(value: string) {
    setPhoneInput(value)
    setFieldErrors((errors) => ({ ...errors, phone: undefined }))
  }

  return (
    <div className="rounded-xl border border-line bg-surface p-5 shadow-sm sm:p-6">
      <h2 id={titleId} className="font-display text-[1.375rem]/7 font-semibold">
        Your details
      </h2>
      <p className="mt-1 text-ink-soft">Use the same mobile number later to find or cancel this booking.</p>

      <form aria-labelledby={titleId} onSubmit={handleSubmit} className="mt-5 flex flex-col gap-5">
        <Field
          ref={nameRef}
          label="Your name"
          value={nameInput}
          onChange={(event) => changeName(event.target.value)}
          error={fieldErrors.customerName}
          // Not "required": the browser's own bubble would come before the
          // form's messages. aria-required still tells screen readers.
          aria-required
          autoComplete="name"
          autoCapitalize="words"
          spellCheck={false}
        />
        <Field
          ref={phoneRef}
          label="Mobile number"
          prefixText="+91"
          hint="10 digits"
          type="tel"
          inputMode="numeric"
          // "tel-national": the number without +91, which the prefix already shows.
          autoComplete="tel-national"
          aria-required
          value={phoneInput}
          onChange={(event) => changePhone(event.target.value)}
          error={fieldErrors.phone}
        />

        {formError !== null && (
          <Banner tone="danger" role="alert">
            {formError}
          </Banner>
        )}

        <div className="flex flex-col gap-3 sm:flex-row">
          <Button type="submit" pending={confirming} disabled={changingSeats}>
            Confirm booking
          </Button>
          <Button variant="secondary" pending={changingSeats} disabled={confirming} onClick={onChangeSeats}>
            Change seats
          </Button>
        </div>
      </form>
    </div>
  )
}

// The same rule as the API, so the form says the same thing before sending.
function isValidName(name: string): boolean {
  // Array.from counts characters like the API does: an emoji counts once,
  // where .length would count two.
  const length = Array.from(name).length
  // The API refuses control characters (a pasted tab, for example) as well.
  return length >= nameMinLength && length <= nameMaxLength && !/\p{Cc}/u.test(name)
}
