import { LoaderCircle } from 'lucide-react'
import type { ComponentProps } from 'react'
import { buttonBase, buttonDisabled, buttonVariants, type ButtonVariant } from './buttonStyles.ts'

type ButtonProps = ComponentProps<'button'> & {
  variant?: ButtonVariant
  // True while the request this button started is running: shows a spinner and
  // blocks a second click.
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

  return (
    <button
      {...buttonProps}
      type={type}
      disabled={disabled || pending}
      className={`${buttonBase} ${look} ${className}`}
    >
      {/* The spinner keeps turning under reduced motion: it is the main sign that work is in progress. */}
      {pending && <LoaderCircle aria-hidden="true" className="size-4 shrink-0 animate-spin" />}
      {children}
    </button>
  )
}
