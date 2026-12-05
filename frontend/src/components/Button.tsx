import { LoaderCircle } from 'lucide-react'
import type { ComponentProps, MouseEvent } from 'react'
import { buttonBase, buttonDisabled, buttonVariants, type ButtonVariant } from './buttonStyles.ts'

type ButtonProps = ComponentProps<'button'> & {
  variant?: ButtonVariant
  // True while the request this button started is running: shows a spinner and
  // blocks later clicks. It arrives with the parent's next render, a few
  // milliseconds after the click.
  pending?: boolean
}

// className is for layout only (width, margins); colours come from variant.
export function Button({
  variant = 'primary',
  pending = false,
  disabled = false,
  // The HTML default is "submit", which would send any form the button sits
  // in. A form's own button asks for type="submit" explicitly.
  type = 'button',
  className = '',
  onClick,
  children,
  ...buttonProps
}: ButtonProps) {
  // A pending button keeps its colour: the click worked and the answer is on
  // its way. A disabled one turns grey: it cannot be used yet.
  let look = `${buttonVariants[variant]} cursor-pointer`
  if (pending) {
    look = `${buttonVariants[variant]} cursor-progress`
  } else if (disabled) {
    look = buttonDisabled
  }

  // A pending button is not made disabled: the browser takes keyboard focus
  // away from a disabled button, and a keyboard user would lose their place on
  // the page. So later clicks are stopped here instead, once pending has
  // arrived. That includes Enter in a form's input, which the browser turns
  // into a click on the submit button.
  function handleClick(event: MouseEvent<HTMLButtonElement>) {
    if (pending) {
      event.preventDefault()
      return
    }
    onClick?.(event)
  }

  return (
    <button
      {...buttonProps}
      type={type}
      disabled={disabled}
      // Tells screen readers the button cannot be used while its request runs.
      aria-disabled={pending || undefined}
      onClick={handleClick}
      className={`${buttonBase} ${look} ${className}`}
    >
      {/* The spinner keeps turning under reduced motion: it is the main sign that work is in progress. */}
      {pending && <LoaderCircle aria-hidden="true" className="size-4 shrink-0 animate-spin" />}
      {children}
    </button>
  )
}
