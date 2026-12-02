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

// الوضع: «حسب الجهاز» يتبع إعداد النظام
export function applyTheme(t: 'light' | 'dark' | 'system') {
  const dark = t === 'dark' || (t === 'system' && window.matchMedia('(prefers-color-scheme: dark)').matches)
  document.documentElement.dataset.theme = dark ? 'dark' : 'light'
}
