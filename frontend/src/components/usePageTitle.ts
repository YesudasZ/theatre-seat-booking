import { useEffect } from 'react'

// One title per page ("Choose a theatre — Matinee"), so browser tabs and the
// history list tell the pages apart.
export function usePageTitle(title: string) {
  useEffect(() => {
    document.title = `${title} — Matinee`
  }, [title])
}
