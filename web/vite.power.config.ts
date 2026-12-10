import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

// نظام المولدات والكهرباء — نظام مستقل بواجهته (web/power) وسيرفره (server/cmd/power على 4200).
// يشارك مكونات الواجهة (src/ui، src/lib) بس ما بيه ولا صفحة من نظام الشركة.
export default defineConfig({
  root: 'power',
  plugins: [react()],
  build: { outDir: '../dist-power', emptyOutDir: true },
  server: { port: 5400, proxy: { '/api': 'http://localhost:4200' } },
})
