import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react(), tailwindcss()],

  // Used by "npm run dev" only. In the Docker image, nginx.conf does the same job.
  server: {
    // Pass /api on to the API in Docker, so the browser sees one origin and no CORS code is needed.
    // 8080 is the API's default port on this machine: change it here too if BACKEND_PORT is changed.
    proxy: {
      '/api': 'http://localhost:8080',
    },
  },
})
