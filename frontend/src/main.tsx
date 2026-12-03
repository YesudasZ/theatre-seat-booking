import { QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { Toaster } from 'sonner'
import { App } from './App.tsx'
import { queryClient } from './api/queryClient.ts'
import '@fontsource-variable/inter'
import '@fontsource-variable/fraunces'
// The wordmark is italic. Without the real italic file the browser would only
// slant the upright letters.
import '@fontsource-variable/fraunces/wght-italic.css'
import './index.css'

// The "!" is safe: index.html always contains <div id="root">.
createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <App />
      {/* font-sans: toasts use the app's font instead of the system one. */}
      <Toaster position="top-center" toastOptions={{ className: 'font-sans' }} />
    </QueryClientProvider>
  </StrictMode>,
)
