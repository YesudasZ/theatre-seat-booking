import { CircleExclamationPoint } from 'lucide-react'
import { useId, type ComponentProps } from 'react'

type FieldProps = ComponentProps<'input'> & {
  label: string
  hint?: string
  error?: string
  // Fixed text shown inside the box before the value, such as "+91".
  prefixText?: string
}

// A labelled input. The error and the hint are tied to the input with
// aria-describedby, so a screen reader reads them when the input gets focus.
// className goes on the outer wrapper, for laying fields out in a form; every
// other prop (type, value, onChange, ref, autoComplete...) goes to the <input>.
export function Field({ label, hint, error, prefixText, id, className = '', ...inputProps }: FieldProps) {
  const generatedId = useId()
  const inputId = id ?? generatedId
  const errorId = `${inputId}-error`
  const hintId = `${inputId}-hint`
  // The error comes first, so it is read before the hint.
  const describedBy = [error ? errorId : '', hint ? hintId : ''].filter(Boolean).join(' ')

  return (
    <div className={className}>
      <label htmlFor={inputId} className="block font-medium">
        {label}
      </label>
      <div className="relative mt-1.5">
        {prefixText && (
          <span className="pointer-events-none absolute inset-y-0 left-3 flex items-center text-base text-ink-soft">
            {prefixText}
          </span>
        )}
        {/* text-base (16 px): iPhones zoom into any input with smaller text when it gets focus.
            The border is the only thing that shows where the input is, so it keeps at least 3:1
            contrast against white and paper (ink-soft at 70 %); cards use the lighter line colour. */}
        <input
          {...inputProps}
          id={inputId}
          aria-describedby={describedBy || undefined}
          aria-invalid={error ? true : undefined}
          className={`h-10 w-full rounded-lg border bg-surface text-base text-ink pointer-coarse:h-11 disabled:cursor-not-allowed disabled:bg-paper disabled:text-ink-soft ${error ? 'border-danger' : 'border-ink-soft/70'} ${prefixText ? 'pr-3 pl-12' : 'px-3'}`}
        />
      </div>
      {error && (
        <p id={errorId} className="mt-1.5 flex gap-1.5 text-[0.8125rem]/5 font-medium text-danger">
          <CircleExclamationPoint aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
          {error}
        </p>
      )}
      {hint && (
        <p id={hintId} className="mt-1.5 text-[0.8125rem]/5 text-ink-soft">
          {hint}
        </p>
      )}
    </div>
  )
}
