import { QueryClient } from '@tanstack/react-query'
import { ApiError } from './client.ts'

// Created once per page load and shared by every page, so its cache of API
// answers survives every re-render.
export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      // The API runs on this machine, so the browser's "offline" flag (no
      // internet) must never pause a request. The default, 'online', would hold
      // every request back until the browser reports that it is online again.
      networkMode: 'always',
      // A failed connection is tried twice more. An answer from the API is not
      // retried: a 404 or a 409 does not change by asking again, and three
      // silent retries would only delay the message.
      retry: (failureCount, error) => !(error instanceof ApiError) && failureCount < 2,
    },
    mutations: {
      // Same reason as for queries: the API is local.
      networkMode: 'always',
    },
  },
})
