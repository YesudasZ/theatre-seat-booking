import { CircleCheck, CircleExclamationPoint, Info, TriangleExclamationPoint } from 'lucide-react'
import type { ReactNode } from 'react'

type BannerTone = 'info' | 'success' | 'warn' | 'danger'

type BannerProps = {
  tone: BannerTone
  // The words of the banner. They carry the meaning; colour and icon only repeat it.
  children: ReactNode
  // Optional buttons or links, for example [Continue to checkout] [Release seats].
  actions?: ReactNode
  // "status" for news a screen reader should read out politely ("You're booked."),
  // "alert" for a problem that needs attention now (a show that overlaps).
  // Leave it out for text that is simply part of the page.
  role?: 'status' | 'alert'
}

// accent-strong rather than accent on the green tint: accent on accent-soft is
// just under the 4.5:1 contrast that small text needs.
const toneClasses: Record<BannerTone, string> = {
  info: 'border-line bg-surface text-ink',
  success: 'border-accent/25 bg-accent-soft text-accent-strong',
  warn: 'border-warn/25 bg-warn-soft text-warn',
  danger: 'border-danger/25 bg-danger-soft text-danger',
}

const toneIcons: Record<BannerTone, typeof Info> = {
  info: Info,
  success: CircleCheck,
  warn: TriangleExclamationPoint,
  danger: CircleExclamationPoint,
}

// One line of news across the top of a section: a live hold, a show that has
// started, an overlapping show, a booking that went through.
export function Banner({ tone, children, actions, role }: BannerProps) {
  const Icon = toneIcons[tone]
  return (
    <div
      role={role}
      className={`flex flex-col gap-3 rounded-xl border px-4 py-3 sm:flex-row sm:items-center sm:justify-between ${toneClasses[tone]}`}
    >
      <div className="flex gap-2.5">
        <Icon aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
        <div className="font-medium">{children}</div>
      </div>
      {actions && <div className="flex flex-wrap gap-2 sm:shrink-0">{actions}</div>}
    </div>
  )
}
