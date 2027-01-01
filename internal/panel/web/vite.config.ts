import { fileURLToPath, URL } from 'node:url'
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'

const backend=process.env.PANEL_BACKEND || 'http://127.0.0.1:7863'

export default defineConfig({
  base: '/panel/',
  plugins: [react(), tailwindcss()],
  resolve: { alias: { '@': fileURLToPath(new URL('./src', import.meta.url)) } },
  server: { proxy: { '/panel/api': backend, '/v1/generation/models': backend } },
})
