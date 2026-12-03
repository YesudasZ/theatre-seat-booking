import type { ReactNode } from 'react'

type BadgeTone = 'neutral' | 'success' | 'warn' | 'danger'

type BadgeProps = {
  tone?: BadgeTone
  // Always words ("Confirmed", "Cancelled"): the colour only repeats what they say.
  children: ReactNode
}

// accent-strong rather than accent on the green tint: accent on accent-soft is
// just under the 4.5:1 contrast that small text needs.
const toneClasses: Record<BadgeTone, string> = {
  neutral: 'border-line bg-paper text-ink-soft',
  success: 'border-accent/25 bg-accent-soft text-accent-strong',
  warn: 'border-warn/25 bg-warn-soft text-warn',
  danger: 'border-danger/25 bg-danger-soft text-danger',
}

export function Badge({ tone = 'neutral', children }: BadgeProps) {
  return (
    <span
      className={`inline-flex items-center whitespace-nowrap rounded-full border px-2.5 py-px text-[0.8125rem]/5 font-medium ${toneClasses[tone]}`}
    >
      {children}
    </span>
  )
}
