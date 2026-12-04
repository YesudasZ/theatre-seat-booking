import { createBrowserRouter } from 'react-router'
import { RouterProvider } from 'react-router/dom'
import { AppShell } from './components/AppShell.tsx'
import { AdminPage } from './pages/AdminPage.tsx'
import { CheckoutPage } from './pages/CheckoutPage.tsx'
import { ErrorPage } from './pages/ErrorPage.tsx'
import { MyBookingsPage } from './pages/MyBookingsPage.tsx'
import { NotFoundPage } from './pages/NotFoundPage.tsx'
import { SeatPage } from './pages/SeatPage.tsx'
import { ShowsPage } from './pages/ShowsPage.tsx'
import { TheatresPage } from './pages/TheatresPage.tsx'
import { TicketPage } from './pages/TicketPage.tsx'

// The route table. Every page renders inside AppShell's <Outlet />, so the
// header and footer stay in place while the page changes.
// createBrowserRouter rather than <BrowserRouter>, because <ScrollRestoration>
// (used in AppShell) does not work with <BrowserRouter>. With it, a new page
// opens at the top, and Back returns to where you were on the previous one.
// It is created once, outside any component, as the router docs ask: it holds
// the navigation state and must not be rebuilt on a re-render.
const router = createBrowserRouter([
  {
    path: '/',
    Component: AppShell,
    children: [
      {
        // A route without a path adds nothing to the address; it is here only
        // for its ErrorBoundary. A page that crashes while it renders then
        // shows ErrorPage inside the shell, with the header still there.
        ErrorBoundary: ErrorPage,
        children: [
          { index: true, Component: TheatresPage },
          { path: 'theatres/:theatreId', Component: ShowsPage },
          { path: 'shows/:showId', Component: SeatPage },
          { path: 'checkout/:holdId', Component: CheckoutPage },
          { path: 'bookings/:reference', Component: TicketPage },
          { path: 'my-bookings', Component: MyBookingsPage },
          { path: 'admin', Component: AdminPage },
          { path: '*', Component: NotFoundPage },
        ],
      },
    ],
  },
])

export function App() {
  return <RouterProvider router={router} />
}
