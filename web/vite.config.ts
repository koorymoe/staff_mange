import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// بلا @types/node: نحتاج متغير البيئة بس
declare const process: { env: Record<string, string | undefined> }

// التطوير: الـAPI على 4100 ونفس الأصل (proxy) — فالكوكي يشتغل بلا CORS.
export default defineConfig({
  plugins: [react()],
  // (12-10) تحت الواجهة القديمة: VITE_BASE=/v2/ — صفحات إضافات v2 للمالك من داخل الواجهة القديمة (docs/OLD-UI-ON-V2.md)
  base: process.env.VITE_BASE || '/',
  server: { port: 5300, proxy: { '/api': 'http://localhost:4100' } },
})
