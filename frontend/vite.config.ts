import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react(), tailwindcss()],

  server: {
    // Pass /api on to the API in Docker, so the browser sees one origin and no CORS code is needed.
    proxy: {
      '/api': 'http://localhost:8080',
    },
  },
})
