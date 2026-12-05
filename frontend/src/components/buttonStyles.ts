// Shared by Button and ButtonLink, so a link that looks like a button has the
// same size, shape and colours as a real one.

export type ButtonVariant = 'primary' | 'secondary' | 'danger'

// No border colour here: each look below sets its own, so two classes never
// compete for the same property.
export const buttonBase =
  'inline-flex min-h-10 items-center justify-center gap-2 rounded-lg border px-4 py-2 text-center text-[0.9375rem] font-semibold transition-colors pointer-coarse:min-h-11'

// The hover colour only applies to a button that can be used: not to a
// disabled one, and not to a pending one (aria-disabled, see Button).
export const buttonVariants: Record<ButtonVariant, string> = {
  primary: 'border-transparent bg-accent text-white not-disabled:not-aria-disabled:hover:bg-accent-strong',
  secondary: 'border-line bg-surface text-ink not-disabled:not-aria-disabled:hover:bg-paper',
  danger: 'border-line bg-surface text-danger not-disabled:not-aria-disabled:hover:bg-danger-soft',
}

export const buttonDisabled = 'cursor-not-allowed border-transparent bg-line text-ink-soft'
