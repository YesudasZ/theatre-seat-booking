import type { MouseEvent } from 'react'
import { Link, type LinkProps } from 'react-router'
import { buttonBase, buttonDisabled, buttonVariants, type ButtonVariant } from './buttonStyles.ts'

type ButtonLinkProps = LinkProps & {
  variant?: ButtonVariant
  // True while a request started by a button next to this link runs, so the
  // two actions cannot cross: the link then looks disabled and goes nowhere.
  disabled?: boolean
}

// A link that looks like a Button, for actions that only go to another page
// ("Book more seats"). It stays a real <a>, so it can be opened in a new tab.
// className is for layout only (width, margins).
export function ButtonLink({ variant = 'primary', disabled = false, className = '', onClick, ...linkProps }: ButtonLinkProps) {
  // A link has no disabled attribute. aria-disabled tells screen readers, and
  // the click (or Enter) is stopped here: Link does not navigate after a
  // prevented click. The link keeps its place in the Tab order.
  function handleClick(event: MouseEvent<HTMLAnchorElement>) {
    if (disabled) {
      event.preventDefault()
      return
    }
    onClick?.(event)
  }

  const look = disabled ? buttonDisabled : buttonVariants[variant]
  return (
    <Link
      {...linkProps}
      aria-disabled={disabled || undefined}
      onClick={handleClick}
      className={`${buttonBase} ${look} ${className}`}
    />
  )
}
