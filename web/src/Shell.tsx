import { useState } from 'react'
import { NavLink, Outlet, useLocation } from 'react-router-dom'
import { useSession } from './lib/session'
import { pagesFor, SECTIONS } from './lib/pages'
import { RadialMenu } from './ui/RadialMenu'

export default function Shell() {
  const s = useSession()
  const [open, setOpen] = useState(false)
  const loc = useLocation()
  const pages = pagesFor(s.can)
  const [closedAt, setClosedAt] = useState(loc.pathname)
  // تغيير الصفحة يسد القائمة بالموبايل
  if (open && closedAt !== loc.pathname) {
    setOpen(false)
    setClosedAt(loc.pathname)
  }
  return (
    <div className="shell">
      <nav className={'sidebar' + (open ? ' open' : '')} aria-label="القائمة">
        <div className="brand">🏢 نظام الأماني</div>
        <NavLink to="/" end>🏠 الرئيسية</NavLink>
        {SECTIONS.map((sec) => {
          const list = pages.filter((p) => p.section === sec.key).sort((a, b) => a.order - b.order)
          if (list.length === 0) return null
          return (
            <div key={sec.key}>
              <div className="section">{sec.label}</div>
              {list.map((p) => <NavLink key={p.path} to={p.path} end>{p.icon} {p.label}</NavLink>)}
            </div>
          )
        })}
      </nav>
      <div className="main">
        <header className="topbar">
          <div className="row">
            <button className="btn ghost menu-toggle" onClick={() => { setOpen((o) => !o); setClosedAt(loc.pathname) }} aria-label="القائمة">☰</button>
            <div>
              <strong>{s.me.displayName}</strong>
              {s.me.isOwner && <span className="badge primary" style={{ marginInlineStart: 8 }}>👑 المالك</span>}
            </div>
          </div>
          <RadialMenu />
        </header>
        <main className="content"><Outlet /></main>
      </div>
    </div>
  )
}
