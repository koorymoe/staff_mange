import { useEffect, useRef, useState } from 'react'
import { useMyPhoto } from './myPhoto'
import { useNavigate } from 'react-router-dom'
import { useSession } from '../lib/session'

const ICONS: Record<string, string> = { user: '👤', badge: '🪪', shield: '🛡️', key: '🔑', moon: '🌙', logout: '🚪', bell: '🔔', check: '✅', clock: '🕐', home: '🏠', flag: '🚩', satellite: '📡', car: '🚗' }

// القائمة الدائرية: الخيارات من السيرفر (/me/menu) — بس اللي يملكه، بترتيب ثابت.
export function RadialMenu() {
  const s = useSession()
  const nav = useNavigate()
  const [open, setOpen] = useState(false)
  const [pos, setPos] = useState({ x: 0, y: 0 })
  const btn = useRef<HTMLButtonElement>(null)

  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false)
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [open])

  const toggle = () => {
    const r = btn.current!.getBoundingClientRect()
    // المركز: نخليه داخل الشاشة حتى الدائرة كلها تبين
    const R = 120
    setPos({ x: Math.min(Math.max(r.left + r.width / 2, R + 50), window.innerWidth - R - 50), y: Math.max(r.top + r.height / 2, R + 50) })
    setOpen((o) => !o)
  }

  const choose = async (path: string) => {
    setOpen(false)
    if (path === '#logout') return s.logout()
    if (path === '#theme') return s.setTheme(document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark')
    nav(path)
  }

  const initial = s.me.displayName.trim().charAt(0)
  const photo = useMyPhoto(s.can('profile.photo'))
  const face = photo ? <img src={photo} alt="" style={{ width: '100%', height: '100%', borderRadius: '50%', objectFit: 'cover' }} /> : initial
  const items = s.menu
  const R = 120
  return (
    <>
      <button ref={btn} className="avatar" onClick={toggle} aria-haspopup="menu" aria-expanded={open} title={s.me.displayName}>{face}</button>
      {open && (
        <>
          <div className="radial-overlay" onClick={() => setOpen(false)} />
          <div className="radial" role="menu" style={{ left: pos.x, top: pos.y }}>
            <button className="center" style={{ right: 0, top: 0 }} onClick={() => setOpen(false)} aria-label="إغلاق">{face}</button>
            {items.map((m, i) => {
              // نوزع الخيارات على نص دائرة من فوگ لتحت (من اليمين، لأن الواجهة RTL)
              const a = Math.PI / 2 + (Math.PI * (i + 0.5)) / items.length
              return (
                <button key={m.key} role="menuitem" className="item" style={{ right: Math.cos(a) * R, top: Math.sin(a) * R, animationDelay: i * 30 + 'ms' }}
                  onClick={() => choose(m.path)}>
                  <span className="dot">{ICONS[m.icon] ?? '•'}</span>
                  <span>{m.label}</span>
                </button>
              )
            })}
          </div>
        </>
      )}
    </>
  )
}
