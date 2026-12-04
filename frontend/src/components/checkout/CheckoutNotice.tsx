import type { LucideIcon } from 'lucide-react'
import type { ReactNode, Ref } from 'react'

type CheckoutNoticeProps = {
  icon: LucideIcon
  title: string
  // A line under the title.
  text?: string
  // Extra content under the text, for example a message after a failed retry.
  children?: ReactNode
  // Buttons or links: where the user can go from here.
  actions: ReactNode
  // The title can take focus, for when the notice replaces the form the user
  // was in and focus would otherwise be lost.
  titleRef?: Ref<HTMLHeadingElement>
}

// Takes the form's place once the hold can no longer be confirmed: what
// happened, and where to go next.
export function CheckoutNotice({ icon: Icon, title, text, children, actions, titleRef }: CheckoutNoticeProps) {
  return (
    <div className="rounded-xl border border-line bg-surface p-5 shadow-sm sm:p-6">
      <span className="flex size-10 items-center justify-center rounded-full bg-warn-soft text-warn">
        <Icon aria-hidden="true" className="size-5" />
      </span>
      {/* tabIndex={-1}: not a stop for the Tab key, but focus can be put here. */}
      <h2 ref={titleRef} tabIndex={-1} className="mt-4 rounded-md font-display text-[1.375rem]/7 font-semibold text-balance">
        {title}
      </h2>
      {text !== undefined && <p className="mt-2 text-ink-soft">{text}</p>}
      {children}
      <div className="mt-6 flex flex-col gap-3 sm:flex-row">{actions}</div>
    </div>
  )
}
