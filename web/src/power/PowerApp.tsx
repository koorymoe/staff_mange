import { useCallback, useEffect, useMemo, useState } from 'react'
import { Navigate, NavLink, Outlet, Route, Routes, useLocation, useNavigate } from 'react-router-dom'
import { api, ApiError, post, put, SESSION_EXPIRED } from '../lib/api'
import { applyTheme, SessionCtx, useSession, type Session } from '../lib/session'
import type { Account, Capability, Profile } from '../lib/types'
import { useLoad } from '../lib/useLoad'
import { Toasts, toast } from '../ui/toast'
import { Empty, Loading } from '../ui/kit'
import Login from '../pages/Login'
import Notifications from '../pages/Notifications'
import { ChangePassword } from '../pages/Me'
import Power from './Power'
import MyPower from './MyPower'
import Accounts from './Accounts'

// نظام المولدات والكهرباء — نظام مستقل: دخوله وحساباته وقاعدته غير نظام الشركة.
// الصفحات: لوحة المشرف، مهام الفني، الحسابات والصلاحيات (للمدير)، الإشعارات، كلمة السر.

const BRAND = { icon: '⚡', title: 'المولدات والكهرباء', sub: 'نظام الإدامة والصيانة والوقود والقواطع — سجّل دخولك' }

type Boot = { me: Account; caps: Capability[]; theme: Profile['theme'] }

type Item = { to: string; icon: string; label: string; show: (s: Session) => boolean }
const ITEMS: Item[] = [
  { to: '/admin/power', icon: '📊', label: 'لوحة التحكم', show: (s) => s.can('power.view') },
  { to: '/me/power', icon: '🧰', label: 'مهامي', show: (s) => s.can('power.field') },
  { to: '/accounts', icon: '👥', label: 'الحسابات والصلاحيات', show: (s) => canAccounts(s) },
  { to: '/notifications', icon: '🔔', label: 'الإشعارات', show: (s) => s.can('notifications.my_inbox') },
  { to: '/password', icon: '🔑', label: 'كلمة السر', show: (s) => s.can('accounts.change_own_password') },
]

export const canAccounts = (s: Session) => s.me.isOwner || (s.can('accounts.create_staff') && s.can('authz.manage'))

export default function PowerApp() {
  const [boot, setBoot] = useState<Boot | null | 'loading'>('loading')
  const [n, setN] = useState(0)
  const nav = useNavigate()

  useEffect(() => {
    let alive = true
    ;(async () => {
      try {
        const me = await api<Account>('/me')
        const caps = await api<Capability[]>('/me/capabilities')
        const theme = caps.some((c) => c.action === 'profile.view_own') ? (await api<Profile>('/me/profile')).theme : 'system'
        applyTheme(theme)
        if (alive) setBoot({ me, caps, theme })
      } catch (e) {
        if (alive) setBoot(null)
        if (!(e instanceof ApiError && e.status === 401)) toast('تعذر الاتصال بالسيرفر', true)
      }
    })()
    return () => { alive = false }
  }, [n])

  const signedIn = !!boot && boot !== 'loading'
  useEffect(() => {
    if (!signedIn) return
    let gone = false
    const onExpired = () => {
      if (gone) return
      gone = true
      setBoot(null)
      toast('خلصت الجلسة — سجّل دخول من جديد', true)
    }
    window.addEventListener(SESSION_EXPIRED, onExpired)
    return () => window.removeEventListener(SESSION_EXPIRED, onExpired)
  }, [signedIn])

  const refresh = useCallback(() => setN((x) => x + 1), [])
  const session = useMemo<Session | null>(() => {
    if (!boot || boot === 'loading') return null
    const map = new Map(boot.caps.map((c) => [c.action, c.scopes]))
    return {
      me: boot.me,
      can: (a) => map.has(a),
      scopes: (a) => map.get(a) ?? [],
      menu: [],
      theme: boot.theme,
      setTheme: async (t) => {
        applyTheme(t)
        setBoot((b) => (b && b !== 'loading' ? { ...b, theme: t } : b))
        await put('/me/profile', { theme: t }).catch(() => toast('ما انحفظ الوضع', true))
      },
      refresh,
      logout: async () => {
        try {
          await post('/auth/logout')
        } catch (e) {
          if (!(e instanceof ApiError && e.status === 401)) {
            toast('ما گدرنا نطلعك — تأكد من النت وحاول مرة ثانية', true)
            return
          }
        }
        nav('/')
        setBoot(null)
      },
    }
  }, [boot, refresh, nav])

  if (boot === 'loading') return <Loading />
  if (!session) {
    applyTheme('system')
    return (<><Login brand={BRAND} onDone={() => { nav('/'); refresh() }} /><Toasts /></>)
  }
  const s = session
  const home = s.can('power.view') ? '/admin/power' : s.can('power.field') ? '/me/power' : canAccounts(s) ? '/accounts' : null
  return (
    <SessionCtx.Provider value={session}>
      <Routes>
        <Route element={<PowerShell />}>
          <Route index element={home ? <Navigate to={home} replace /> : <NoAccess />} />
          {s.can('power.view') && <Route path="/admin/power" element={<Power />} />}
          {s.can('power.field') && <Route path="/me/power" element={<MyPower />} />}
          {canAccounts(s) && <Route path="/accounts" element={<Accounts />} />}
          {s.can('notifications.my_inbox') && <Route path="/notifications" element={<Notifications />} />}
          {s.can('notifications.my_inbox') && <Route path="/me/notifications" element={<Navigate to="/notifications" replace />} />}
          <Route path="/password" element={<ChangePassword />} />
          <Route path="*" element={<Navigate to="/" replace />} />
        </Route>
      </Routes>
      <Toasts />
    </SessionCtx.Provider>
  )
}

function NoAccess() {
  return <Empty icon="🔒" title="حسابك ما عنده صلاحية بنظام المولدات بعد" reason="اطلب من مدير النظام يعطيك دور (مشرف، توريد، أو فني ميداني) من «الحسابات والصلاحيات»." />
}

function PowerShell() {
  const s = useSession()
  const loc = useLocation()
  const items = ITEMS.filter((i) => i.show(s))
  const unread = useLoad(() => (s.can('notifications.my_inbox') ? api<{ unread: number }>('/me/notifications?unread=1') : Promise.resolve({ unread: 0 })), [loc.pathname])
  const n = unread.data?.unread ?? 0
  const dark = (s.theme === 'system' ? document.documentElement.dataset.theme : s.theme) === 'dark'
  return (
    <div className="pws">
      <header className="pws-top">
        <div className="pws-brand">
          <span className="pws-logo" aria-hidden>⚡</span>
          <span><b>المولدات والكهرباء</b><small>نظام مستقل</small></span>
        </div>
        <nav className="pws-nav" aria-label="القائمة">
          {items.map((i) => (
            <NavLink key={i.to} to={i.to}>
              <span aria-hidden>{i.icon}</span> {i.label}
              {i.to === '/notifications' && n > 0 && <span className="pws-count">{n > 99 ? '99+' : n}</span>}
            </NavLink>
          ))}
        </nav>
        <div className="pws-me">
          <span className="pws-who"><b>{s.me.displayName}</b><small>{s.me.isOwner ? '👑 مدير النظام' : s.me.username}</small></span>
          {s.can('profile.update_own') && (
            <button className="btn ghost sm" onClick={() => s.setTheme(dark ? 'light' : 'dark')} aria-label={dark ? 'الوضع الفاتح' : 'الوضع الغامق'} title={dark ? 'الوضع الفاتح' : 'الوضع الغامق'}>{dark ? '☀️' : '🌙'}</button>
          )}
          <button className="btn ghost sm" onClick={() => s.logout()}>🚪 خروج</button>
        </div>
      </header>
      <main className="pws-main content" id="main">
        <Outlet />
      </main>
    </div>
  )
}
