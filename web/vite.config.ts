import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// التطوير: الـAPI على 4100 ونفس الأصل (proxy) — فالكوكي يشتغل بلا CORS.
export default defineConfig({
  plugins: [react()],
  server: { port: 5300, proxy: { '/api': 'http://localhost:4100' } },
})
