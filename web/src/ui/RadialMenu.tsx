import { useEffect, useRef, useState } from 'react'
import { useMyPhoto } from './myPhoto'
import { useNavigate } from 'react-router-dom'
import { useSession } from '../lib/session'

// كل أيقونة يسجلها السيرفر (Icon: بالتطبيقات) إلها رمز هنا — اختبار cmd/api يطيح إذا وحدة ناقصة (مراجعة الهجوم C35)
export const ICONS: Record<string, string> = {
  user: '👤', badge: '🪪', shield: '🛡️', key: '🔑', moon: '🌙', sun: '☀️', logout: '🚪', bell: '🔔', check: '✅', clock: '🕐', home: '🏠', flag: '🚩',
  satellite: '📡', car: '🚗', send: '📤', lightbulb: '💡', mail: '✉️', pen: '✍️', school: '🎓', laptop: '💻', book: '📖', bolt: '⚡',
}

// مراجعة الهجوم C35: نص الدائرة يكفي لعدد قليل بس — فوگه قائمة مربعات (كلشي يبين وينضغط، وما يطلع برا الشاشة)
export const RADIAL_MAX = 5
const GAP = 90 // أقل مسافة بين خيارين على القوس (عرض الخيار 84)

// القائمة الدائرية: الخيارات من السيرفر (/me/menu) — بس اللي يملكه، بترتيب ثابت.
export function RadialMenu() {
  const s = useSession()
  const nav = useNavigate()
  const [open, setOpen] = useState(false)
  const [pos, setPos] = useState({ x: 0, y: 0 })
  const btn = useRef<HTMLButtonElement>(null)
  const box = useRef<HTMLDivElement>(null)
  const items = s.menu
  const radial = items.length <= RADIAL_MAX
  const R = Math.max(120, Math.ceil((GAP * items.length) / Math.PI))

  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setOpen(false)
        btn.current?.focus()
      }
    }
    window.addEventListener('keydown', onKey)
    box.current?.querySelector<HTMLElement>('[role=menuitem]')?.focus()
    return () => window.removeEventListener('keydown', onKey)
  }, [open])

  const toggle = () => {
    const r = btn.current!.getBoundingClientRect()
    // المركز: نخليه داخل الشاشة حتى الدائرة كلها تبين
    setPos({ x: Math.min(Math.max(r.left + r.width / 2, R + 50), window.innerWidth - R - 50), y: Math.min(Math.max(r.top + r.height / 2, R + 50), window.innerHeight - R - 50) })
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
  return (
    <>
      <button ref={btn} className="avatar" onClick={toggle} aria-haspopup="menu" aria-expanded={open} title={s.me.displayName}>{face}</button>
      {open && (
        <>
          <div className="radial-overlay" onClick={() => setOpen(false)} />
          {radial ? (
            <div ref={box} className="radial" role="menu" aria-label="قائمتي" style={{ left: pos.x, top: pos.y }}>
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
          ) : (
            <div ref={box} className="radial-sheet" role="menu" aria-label="قائمتي">
              <div className="sheet-head">
                <span className="avatar" aria-hidden>{face}</span>
                <b>{s.me.displayName}</b>
                <button className="btn ghost sm" onClick={() => setOpen(false)} aria-label="إغلاق">✕</button>
              </div>
              {items.map((m) => (
                <button key={m.key} role="menuitem" className="item" onClick={() => choose(m.path)}>
                  <span className="dot">{ICONS[m.icon] ?? '•'}</span>
                  <span>{m.label}</span>
                </button>
              ))}
            </div>
          )}
        </>
      )}
    </>
  )
}
