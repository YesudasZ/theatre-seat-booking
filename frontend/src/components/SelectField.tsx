import { CircleExclamationPoint } from 'lucide-react'
import { useId, type ComponentProps } from 'react'

type SelectFieldProps = ComponentProps<'select'> & {
  label: string
  hint?: string
  error?: string
}

// A labelled native <select>, built like Field so the two line up in a form.
// The <option> elements are its children. className goes on the outer wrapper;
// every other prop (value, onChange, ref, required...) goes to the <select>.
export function SelectField({ label, hint, error, id, className = '', children, ...selectProps }: SelectFieldProps) {
  const generatedId = useId()
  const selectId = id ?? generatedId
  const errorId = `${selectId}-error`
  const hintId = `${selectId}-hint`
  // The error comes first, so it is read before the hint.
  const describedBy = [error ? errorId : '', hint ? hintId : ''].filter(Boolean).join(' ')

  return (
    <div className={className}>
      <label htmlFor={selectId} className="block font-medium">
        {label}
      </label>
      {/* text-base (16 px): iPhones zoom into any control with smaller text when it gets focus.
          The border keeps at least 3:1 contrast against white and paper, as in Field. */}
      <select
        {...selectProps}
        id={selectId}
        aria-describedby={describedBy || undefined}
        aria-invalid={error ? true : undefined}
        className={`mt-1.5 h-10 w-full rounded-lg border bg-surface px-3 text-base text-ink pointer-coarse:h-11 disabled:cursor-not-allowed disabled:bg-paper disabled:text-ink-soft ${error ? 'border-danger' : 'border-ink-soft/70'}`}
      >
        {children}
      </select>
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
