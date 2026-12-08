import { useEffect, useRef, useState } from 'react'
import { NavLink, Outlet, useLocation } from 'react-router-dom'
import { useSession } from './lib/session'
import { api } from './lib/api'
import { useLoad } from './lib/useLoad'
import { adminGroups, pagesFor, SECTIONS } from './lib/pages'
import { RadialMenu } from './ui/RadialMenu'
import { BackButton } from './ui/back'
import { useTableLabels } from './ui/tableLabels'

// وجهة «شغلي» بالشريط التحتاني: أول صفحة شغل يملكها الموظف (الفني حجوزاته، المهندس مشاريعه…)
const WORK = ['/me/bookings', '/me/projects', '/me/attendance', '/me']

export default function Shell() {
  const main = useRef<HTMLElement>(null)
  useTableLabels(main)
  const s = useSession()
  const [open, setOpen] = useState(false)
  const loc = useLocation()
  const pages = pagesFor(s.can, s.me.isOwner)
  const [closedAt, setClosedAt] = useState(loc.pathname)
  // تغيير الصفحة يسد القائمة بالموبايل
  if (open && closedAt !== loc.pathname) {
    setOpen(false)
    setClosedAt(loc.pathname)
  }
  const has = (p: string) => pages.some((x) => x.path === p)
  const work = WORK.map((p) => pages.find((x) => x.path === p)).find(Boolean)
  const toggle = () => { setOpen((o) => !o); setClosedAt(loc.pathname) }
  // مراجعة الهجوم L51: Escape يسد القائمة بالموبايل
  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false)
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [open])
  return (
    <div className="shell">
      <a className="skip-link" href="#main" onClick={(e) => { e.preventDefault(); main.current?.focus() }}>تخطى للمحتوى</a>
      <nav className={'sidebar' + (open ? ' open' : '')} aria-label="القائمة">
        <div className="brand"><span className="logo" aria-hidden>🏢</span><span><b>الأماني</b><small>نظام إدارة الشركة</small></span></div>
        <NavItem to="/" icon="🏠" label="الرئيسية" />
        {SECTIONS.map((sec) => {
          const list = pages.filter((p) => p.section === sec.key).sort((a, b) => a.order - b.order)
          if (list.length === 0) return null
          return (
            <div key={sec.key}>
              <div className="section">{sec.label}</div>
              {sec.key === 'admin' ? adminGroups(list).map((g) => (
                <div key={g.key} className="nav-group">
                  <div className="section sub">{g.label}</div>
                  {g.pages.map((p) => <NavItem key={p.path} to={p.path} icon={p.icon} label={p.label} />)}
                </div>
              )) : list.map((p) => <NavItem key={p.path} to={p.path} icon={p.icon} label={p.label} />)}
            </div>
          )
        })}
      </nav>
      <div className={'scrim' + (open ? ' open' : '')} onClick={() => setOpen(false)} aria-hidden />
      <div className="main">
        <header className="topbar">
          <div className="row">
            <button className="btn ghost menu-toggle" onClick={toggle} aria-label="القائمة" aria-expanded={open}>☰</button>
            <div className="who">
              <strong>{s.me.displayName}</strong>
              <small>{s.me.isOwner ? '👑 المالك' : 'أهلاً بيك'}</small>
            </div>
          </div>
          <div className="row" style={{ gap: 8, flexWrap: 'nowrap' }}>
            {has('/me/notifications') && <Bell path={loc.pathname} />}
            {s.can('profile.update_own') && <ThemeButton />}
            <RadialMenu />
          </div>
        </header>
        <main className="content" id="main" tabIndex={-1} ref={main}>
          {/* «→ رجوع» واحد بكل صفحة عدا الرئيسية (مثل GlobalBack بالقديم) — الصفحات ما تحط رجوع بإيدها */}
          {loc.pathname !== '/' && <BackButton />}
          <Outlet />
        </main>
      </div>
      {/* موبايل: أهم ٤ وجهات تحت الإبهام — والباقي بـ«القائمة» */}
      <nav className="bottomnav" aria-label="التنقل السريع">
        <NavLink to="/" end>🏠<span>الرئيسية</span></NavLink>
        {work ? <NavLink to={work.path} end>{work.icon}<span>{work.label}</span></NavLink> : <span />}
        {has('/me/notifications') ? <NavLink to="/me/notifications" end>🔔<span>الإشعارات</span></NavLink> : <span />}
        <button onClick={toggle} aria-expanded={open}>☰<span>القائمة</span></button>
      </nav>
    </div>
  )
}

// بند القائمة بشكل القديم: الاسم، وأيقونته بمربع على الجهة الثانية؛ المختار تدرّج أزرق وخط سماوي على الحافة.
function NavItem({ to, icon, label }: { to: string; icon: string; label: string }) {
  return (
    <NavLink to={to} end>
      <span className="nav-label">{label}</span>
      <span className="nav-ic" aria-hidden>{icon}</span>
    </NavLink>
  )
}

// جرس الإشعارات بالشريط العلوي (مثل NotificationsMenu بالجامعة): عدد غير المقروء، يتحدّث ويا كل تنقّل، ويفتح «إشعاراتي».
function Bell({ path }: { path: string }) {
  const d = useLoad(() => api<{ unread: number }>('/me/notifications?unread=1'), [path])
  const n = d.data?.unread ?? 0
  const label = n ? n + ' إشعار مو مقروء' : 'الإشعارات'
  return (
    <NavLink to="/me/notifications" end className="btn ghost theme-btn bell" aria-label={label} title={label}>
      🔔{n > 0 && <span className="count">{n > 99 ? '99+' : n}</span>}
    </NavLink>
  )
}

// زر الوضع: شمس/قمر — ضغطة وحدة تقلب. («حسب الجهاز» من ملفي)
function ThemeButton() {
  const s = useSession()
  const dark = (s.theme === 'system' ? document.documentElement.dataset.theme : s.theme) === 'dark'
  return (
    <button className="btn ghost theme-btn" onClick={() => s.setTheme(dark ? 'light' : 'dark')} aria-label={dark ? 'الوضع الفاتح' : 'الوضع الغامق'} title={dark ? 'الوضع الفاتح' : 'الوضع الغامق'}>
      {dark ? '☀️' : '🌙'}
    </button>
  )
}
