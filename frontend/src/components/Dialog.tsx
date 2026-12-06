import { useEffect, useId, useRef, type ReactNode, type SyntheticEvent } from 'react'

type DialogProps = {
  open: boolean
  // Called when the user presses Esc. The parent decides what closing means
  // (usually setting open to false).
  onClose: () => void
  title: string
  children: ReactNode
  // The buttons, safe choice first: [Keep booking] [Cancel booking].
  actions: ReactNode
}

// A modal built on the browser's own <dialog>. showModal() makes the rest of
// the page inert, so Tab never reaches it, with no extra code. (In Chrome, Tab
// after the last control goes once to the browser's own controls, then back
// to the first.)
export function Dialog({ open, onClose, title, children, actions }: DialogProps) {
  const dialogRef = useRef<HTMLDialogElement>(null)
  const openerRef = useRef<HTMLElement | null>(null)
  const titleId = useId()
  const bodyId = useId()

  // The open prop is the only thing that opens or closes the dialog. The
  // dialog.open checks make a repeated run (React StrictMode runs effects
  // twice in development) do nothing.
  useEffect(() => {
    const dialog = dialogRef.current
    if (dialog === null) {
      return
    }
    if (open && !dialog.open) {
      // Remember who had focus, to give it back when the dialog closes.
      openerRef.current = document.activeElement instanceof HTMLElement ? document.activeElement : null
      dialog.showModal()
    }
    if (!open && dialog.open) {
      dialog.close()
      openerRef.current?.focus()
    }
  }, [open])

  // Esc fires "cancel". Stop the browser from closing the dialog by itself and
  // ask the parent instead, so the open prop stays in charge.
  function handleCancel(event: SyntheticEvent<HTMLDialogElement>) {
    event.preventDefault()
    onClose()
  }

  // m-auto: Tailwind's base styles set every margin to 0, which would pin the
  // dialog to the top-left corner. No display class on <dialog> itself: it
  // would override the browser's display:none and show a closed dialog.
  return (
    <dialog
      ref={dialogRef}
      aria-labelledby={titleId}
      aria-describedby={bodyId}
      onCancel={handleCancel}
      className="m-auto w-[calc(100%-2rem)] max-w-md rounded-xl bg-surface p-6 text-ink shadow-lg backdrop:bg-ink/40"
    >
      <h2 id={titleId} className="font-display text-[1.375rem]/7 font-semibold text-balance">
        {title}
      </h2>
      <div id={bodyId} className="mt-2 text-ink-soft">
        {children}
      </div>
      <div className="mt-6 flex flex-col gap-3 sm:flex-row sm:justify-end">{actions}</div>
    </dialog>
  )
}
