import { Link, type LinkProps } from 'react-router'
import { buttonBase, buttonVariants, type ButtonVariant } from './buttonStyles.ts'

type ButtonLinkProps = LinkProps & {
  variant?: ButtonVariant
}

// A link that looks like a Button, for actions that only go to another page
// ("Book more seats"). It stays a real <a>, so it can be opened in a new tab.
// className is for layout only (width, margins).
export function ButtonLink({ variant = 'primary', className = '', ...linkProps }: ButtonLinkProps) {
  return <Link {...linkProps} className={`${buttonBase} ${buttonVariants[variant]} ${className}`} />
}
