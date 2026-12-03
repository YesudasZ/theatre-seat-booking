import type { ReactNode } from 'react'

type EmptyStateProps = {
  title: string
  text?: string
  // For example a ButtonLink to somewhere useful.
  action?: ReactNode
}

// Shown when a list loaded fine but has nothing in it.
export function EmptyState({ title, text, action }: EmptyStateProps) {
  return (
    <div className="flex flex-col items-center rounded-xl border border-dashed border-line px-6 py-12 text-center">
      <p className="font-display text-[1.375rem]/7 font-semibold text-balance">{title}</p>
      {text && <p className="mt-2 max-w-md text-ink-soft">{text}</p>}
      {action && <div className="mt-6">{action}</div>}
    </div>
  )
}
