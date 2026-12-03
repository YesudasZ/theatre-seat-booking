import { Link, NavLink, Outlet, ScrollRestoration } from 'react-router'

// NavLink sets aria-current="page" on its own when its link points at the
// page being shown. These classes make that visible as well: an underline
// plus a darker colour, so it does not rely on colour alone.
function navLinkClass({ isActive }: { isActive: boolean }) {
  const base = 'rounded-lg px-2 py-2 font-medium pointer-coarse:py-2.5 sm:px-3'
  if (isActive) {
    return `${base} text-ink underline decoration-accent decoration-2 underline-offset-8`
  }
  return `${base} text-ink-soft hover:text-ink`
}

// The frame around every page: header, the page itself, footer.
// The side padding sits outside the 1120 px box, so content is 1120 px wide on
// a laptop and still has 16 px of air on a 375 px phone.
export function AppShell() {
  return (
    <div className="flex min-h-dvh flex-col">
      <header className="border-b border-line px-4 sm:px-6">
        <div className="mx-auto flex h-16 max-w-[1120px] items-center justify-between gap-3">
          <Link to="/" className="rounded-lg font-display text-2xl font-semibold tracking-tight italic">
            Matinee
          </Link>
          <nav aria-label="Main" className="flex items-center gap-1">
            <NavLink to="/" className={navLinkClass}>
              Theatres
            </NavLink>
            <NavLink to="/my-bookings" className={navLinkClass}>
              My bookings
            </NavLink>
          </nav>
        </div>
      </header>

      <main className="flex-1 px-4 py-8 sm:px-6 sm:py-10">
        <div className="mx-auto max-w-[1120px]">
          <Outlet />
        </div>
      </main>

      <footer className="border-t border-line px-4 sm:px-6">
        <div className="mx-auto flex max-w-[1120px] flex-wrap items-center justify-between gap-x-4 py-4 text-[0.8125rem]/5 text-ink-soft">
          <p>Demo project — no real tickets</p>
          <Link
            to="/admin"
            className="rounded-md py-2 font-medium hover:text-ink hover:underline pointer-coarse:py-3"
          >
            Admin
          </Link>
        </div>
      </footer>

      <ScrollRestoration />
    </div>
  )
}
