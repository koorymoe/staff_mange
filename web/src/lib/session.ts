import { createContext, useContext } from 'react'
import type { Account, MenuItem } from './types'

export interface Session {
  me: Account
  can: (action: string) => boolean
  scopes: (action: string) => string[]
  menu: MenuItem[]
  theme: 'light' | 'dark' | 'system'
  setTheme: (t: 'light' | 'dark' | 'system') => Promise<void>
  refresh: () => void
  logout: () => Promise<void>
}

export const SessionCtx = createContext<Session | null>(null)

export function useSession(): Session {
  const s = useContext(SessionCtx)
  if (!s) throw new Error('useSession برّا SessionProvider')
  return s
}

// الوضع: «حسب الجهاز» يتبع إعداد النظام — ولحظياً: لو التلفون قلب غامق بالليل، الصفحة تقلب وياه.
const sysDark = () => window.matchMedia('(prefers-color-scheme: dark)')
let current: 'light' | 'dark' | 'system' = 'system'
let listening = false
function paint() {
  const dark = current === 'dark' || (current === 'system' && sysDark().matches)
  document.documentElement.dataset.theme = dark ? 'dark' : 'light'
  // شريط المتصفح بالموبايل بنفس لون الصفحة
  let meta = document.querySelector<HTMLMetaElement>('meta[name="theme-color"]')
  if (!meta) {
    meta = document.createElement('meta')
    meta.name = 'theme-color'
    document.head.appendChild(meta)
  }
  meta.content = dark ? '#0d1424' : '#ffffff'
}
export function applyTheme(t: 'light' | 'dark' | 'system') {
  current = t
  if (!listening) {
    listening = true
    sysDark().addEventListener('change', () => current === 'system' && paint())
  }
  paint()
}
