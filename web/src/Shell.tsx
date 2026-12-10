import { useEffect, useRef, useState } from 'react'
import { Link, NavLink, Outlet, useLocation, useNavigate } from 'react-router-dom'
import { useSession } from './lib/session'
import { api } from './lib/api'
import { useLoad } from './lib/useLoad'
import { adminGroups, pagesFor, SECTIONS, type PageDef } from './lib/pages'
import { RadialMenu } from './ui/RadialMenu'
import { BackButton } from './ui/back'
import { useTableLabels } from './ui/tableLabels'
import { MatrixEye } from './ui/matrixEye'
import { cmdPagesFor } from './command/pages'

// ═══ الإطار — بترتيب النظام القديم (Layout.tsx بالقديم، دازاي 12-09: «نفس الواجهات القديمة: الألوان والطريقة والترتيب») ═══
// القائمة: الشعار ← بطاقة الموظف ← «التنقل الرئيسي» ← مجاميع تنطوي (المختارة تنفتح لحالها) ← تسجيل الخروج تحت.
// الشريط العلوي: ☰ | «نظام شركة الأماني» … فكرة · بحث · عين ماتركس · الوضع · الجرس · الموظف.

// وجهة «شغلي» بالشريط التحتاني: أول صفحة شغل يملكها الموظف (الفني حجوزاته، المهندس مشاريعه…)
const WORK = ['/me/bookings', '/me/projects', '/me/attendance', '/me']
const COLLAPSE_KEY = 'alamani:nav-collapsed'
const GROUPS_KEY = 'alamani:nav-open'

type NavGroup = { key: string; label: string; icon: string; pages: PageDef[] }

// المجموعة: «أنا» وأقسام لوحة الإدارة — الأيقونة من أول حرف بالعنوان (📥 الوارد…)
function splitIcon(label: string): [string, string] {
  const m = label.match(/^(\p{Extended_Pictographic}️?)\s*(.*)$/u)
  return m ? [m[1], m[2]] : ['📁', label]
}

function navGroups(pages: PageDef[]): NavGroup[] {
  const out: NavGroup[] = []
  for (const sec of SECTIONS) {
    const list = pages.filter((p) => p.section === sec.key).sort((a, b) => a.order - b.order)
    if (!list.length) continue
    if (sec.key === 'admin') for (const g of adminGroups(list)) { const [icon, label] = splitIcon(g.label); out.push({ key: g.key, label, icon, pages: g.pages }) }
    else out.push({ key: sec.key, label: sec.label, icon: '👤', pages: list })
  }
  return out
}

function usePosTitle() {
  const s = useSession()
  const can = !s.me.isOwner && s.can('org.my_positions')
  const d = useLoad(() => (can ? api<{ positionName: string }[]>('/me/positions') : Promise.resolve([])), [can])
  if (s.me.isOwner) return 'مالك النظام'
  return d.data?.[0]?.positionName ?? 'موظف'
}

export default function Shell() {
  const main = useRef<HTMLElement>(null)
  useTableLabels(main)
  const s = useSession()
  const [open, setOpen] = useState(false)
  const [collapsed, setCollapsed] = useState(() => localStorage.getItem(COLLAPSE_KEY) === '1')
  const loc = useLocation()
  const pages = pagesFor(s.can, s.me.isOwner)
  const title = usePosTitle()
  const [closedAt, setClosedAt] = useState(loc.pathname)
  // تغيير الصفحة يسد القائمة بالموبايل
  if (open && closedAt !== loc.pathname) {
    setOpen(false)
    setClosedAt(loc.pathname)
  }
  const has = (p: string) => pages.some((x) => x.path === p)
  const work = WORK.map((p) => pages.find((x) => x.path === p)).find(Boolean)
  // ☰: بالموبايل يفتح القائمة، وبالحاسبة يطويها لأيقونات (مثل القديم)
  const toggle = () => {
    if (window.matchMedia('(max-width: 860px)').matches) { setOpen((o) => !o); setClosedAt(loc.pathname); return }
    setCollapsed((c) => { localStorage.setItem(COLLAPSE_KEY, c ? '0' : '1'); return !c })
  }
  // مراجعة الهجوم L51: Escape يسد القائمة بالموبايل
  useEffect(() => {
    if (!open) return
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false)
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [open])

  const groups = navGroups(pages)

  return (
    <div className={'shell' + (collapsed ? ' collapsed' : '')}>
      <a className="skip-link" href="#main" onClick={(e) => { e.preventDefault(); main.current?.focus() }}>تخطى للمحتوى</a>
      <nav className={'sidebar' + (open ? ' open' : '')} aria-label="القائمة">
        <div className="sb-glow" aria-hidden />
        <div className="brand">
          <span className="logo" aria-hidden>🏢<i className="dot" /></span>
          <span className="brand-text"><b>الأماني</b><small>Management System</small></span>
        </div>
        <UserCard title={title} />
        <div className="sb-divider" aria-hidden />
        <div className="sb-nav">
          <p className="section">التنقل الرئيسي</p>
          <NavItem to="/" icon="🏠" label="الرئيسية" />
          {groups.map((g) => <Group key={g.key} g={g} path={loc.pathname} />)}
        </div>
        <div className="sb-foot">
          <div className="sb-divider" aria-hidden />
          <button className="sb-logout" onClick={() => s.logout()}>
            <span className="nav-label">تسجيل الخروج</span>
            <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden><path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9" /></svg>
          </button>
        </div>
      </nav>
      <div className={'scrim' + (open ? ' open' : '')} onClick={() => setOpen(false)} aria-hidden />
      <div className="main">
        <header className="topbar">
          <div className="tb-start">
            <button className="tb-icon" onClick={toggle} aria-label="القائمة" aria-expanded={open || !collapsed}>
              <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden><line x1="3" y1="6" x2="21" y2="6" /><line x1="3" y1="12" x2="15" y2="12" /><line x1="3" y1="18" x2="21" y2="18" /></svg>
            </button>
            <span className="tb-sep" aria-hidden />
            <Link to="/" className="tb-title">نظام شركة الأماني</Link>
          </div>
          <div className="tb-end">
            {cmdPagesFor(s.can).length > 0 && <Link to="/command" className="to-cmd" title="النظام الأحمر: المشاريع والمقاولات والتصاميم">◆ <span>مركز المشاريع</span></Link>}
            {has('/me/ideas') && <Link to="/me/ideas" className="tb-chip idea" title="عندي فكرة">💡<span>فكرة</span></Link>}
            <PageSearch pages={pages} />
            <MatrixEye />
            {s.can('profile.update_own') && <ThemeSeg />}
            {has('/me/notifications') && <Bell path={loc.pathname} />}
            <div className="tb-user">
              <Link to="/me" className="tb-user-text" title="ملفي الشخصي">
                <b>{s.me.displayName}</b>
                <small>{s.me.isOwner ? '👑 ' : ''}{title}</small>
              </Link>
              <span className="tb-avatar"><RadialMenu /><i className="online" aria-hidden /></span>
            </div>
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
        <button onClick={() => { setOpen((o) => !o); setClosedAt(loc.pathname) }} aria-expanded={open}>☰<span>القائمة</span></button>
      </nav>
    </div>
  )
}

// بطاقة الموظف بالقائمة (User card بالقديم): الاسم والمنصب، الصورة ويا نقطة خضرة، «متصل الآن» وشارة المنصب
function UserCard({ title }: { title: string }) {
  const s = useSession()
  return (
    <Link to="/me" className="sb-user" title="ملفي الشخصي">
      <span className="sb-user-row">
        <span className="sb-user-name"><b>{s.me.displayName}</b><small>{s.me.isOwner ? '👑 ' : ''}{title}</small></span>
        <span className="sb-user-av" aria-hidden>{s.me.displayName.trim().charAt(0)}<i /></span>
      </span>
      <span className="sb-user-row sm">
        <span className="sb-online"><i />متصل الآن</span>
        <span className={'sb-role' + (s.me.isOwner ? ' owner' : '')}>{s.me.isOwner ? '👑 ' : ''}{title}</span>
      </span>
    </Link>
  )
}

// مجموعة تنطوي (مثل القديم): المجموعة اللي بيها الصفحة الحالية تنفتح لحالها، والباقي حسب آخر اختيار
function Group({ g, path }: { g: NavGroup; path: string }) {
  const active = g.pages.some((p) => p.path === path || path.startsWith(p.path + '/'))
  const [open, setOpen] = useState(() => active || (JSON.parse(localStorage.getItem(GROUPS_KEY) || '[]') as string[]).includes(g.key))
  const [wasActive, setWasActive] = useState(active)
  if (active !== wasActive) { setWasActive(active); if (active) setOpen(true) }
  const flip = () => {
    const next = !open
    setOpen(next)
    const cur = new Set(JSON.parse(localStorage.getItem(GROUPS_KEY) || '[]') as string[])
    if (next) cur.add(g.key); else cur.delete(g.key)
    localStorage.setItem(GROUPS_KEY, JSON.stringify([...cur]))
  }
  return (
    <div className="nav-group">
      <button className={'nav-head' + (active ? ' active' : '')} onClick={flip} aria-expanded={open} title={g.label}>
        <svg className={'chev' + (open ? ' up' : '')} width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden><polyline points="6 9 12 15 18 9" /></svg>
        <span className="nav-label">{g.label}</span>
        <span className="nav-n">{g.pages.length}</span>
        <span className="nav-ic" aria-hidden>{g.icon}</span>
      </button>
      {open && <div className="nav-kids">{g.pages.map((p) => <NavItem key={p.path} to={p.path} icon={p.icon} label={p.label} />)}</div>}
    </div>
  )
}

// بند القائمة بشكل القديم: الاسم، وأيقونته بمربع على الجهة الثانية؛ المختار تدرّج أزرق وخط سماوي على الحافة.
function NavItem({ to, icon, label }: { to: string; icon: string; label: string }) {
  return (
    <NavLink to={to} end title={label}>
      <span className="nav-label">{label}</span>
      <span className="nav-ic" aria-hidden>{icon}</span>
    </NavLink>
  )
}

// 🔍 البحث بالشاشات (GlobalSearch بالقديم): Ctrl+K، يدوّر بأسماء الصفحات اللي تملكها بس
function PageSearch({ pages }: { pages: PageDef[] }) {
  const [open, setOpen] = useState(false)
  const [q, setQ] = useState('')
  const [i, setI] = useState(0)
  const nav = useNavigate()
  const input = useRef<HTMLInputElement>(null)
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); setOpen(true) }
      else if (e.key === 'Escape') setOpen(false)
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [])
  useEffect(() => { if (open) input.current?.focus() }, [open])
  const norm = (t: string) => t.replace(/[أإآ]/g, 'ا').replace(/ة/g, 'ه').replace(/ى/g, 'ي').toLowerCase()
  const hits = q.trim() ? pages.filter((p) => norm(p.label).includes(norm(q.trim()))).slice(0, 12) : pages.slice(0, 8)
  const go = (p: PageDef) => { setOpen(false); setQ(''); nav(p.path) }
  return (
    <>
      <button className="tb-icon" onClick={() => setOpen(true)} aria-label="البحث بالشاشات (Ctrl+K)" title="البحث بالشاشات (Ctrl+K)">
        <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" aria-hidden><circle cx="11" cy="11" r="7" /><line x1="21" y1="21" x2="16.65" y2="16.65" /></svg>
      </button>
      {open && (
        <div className="search-overlay" onMouseDown={(e) => e.target === e.currentTarget && setOpen(false)}>
          <div className="search-box" role="dialog" aria-label="البحث بالشاشات">
            <input ref={input} value={q} placeholder="دوّر على شاشة… (حجوزات، رواتب، إجازات)" onChange={(e) => { setQ(e.target.value); setI(0) }}
              onKeyDown={(e) => {
                if (e.key === 'ArrowDown') { e.preventDefault(); setI((x) => Math.min(x + 1, hits.length - 1)) }
                if (e.key === 'ArrowUp') { e.preventDefault(); setI((x) => Math.max(x - 1, 0)) }
                if (e.key === 'Enter' && hits[i]) go(hits[i])
              }} />
            <ul>
              {hits.map((p, k) => (
                <li key={p.path}><button className={k === i ? 'on' : ''} onMouseEnter={() => setI(k)} onClick={() => go(p)}><span className="nav-ic">{p.icon}</span>{p.label}</button></li>
              ))}
              {hits.length === 0 && <li className="hint">ماكو شاشة بهالاسم ضمن صلاحياتك.</li>}
            </ul>
          </div>
        </div>
      )}
    </>
  )
}

// جرس الإشعارات بالشريط العلوي: عدد غير المقروء، يتحدّث ويا كل تنقّل، ويفتح «إشعاراتي».
function Bell({ path }: { path: string }) {
  const d = useLoad(() => api<{ unread: number }>('/me/notifications?unread=1'), [path])
  const n = d.data?.unread ?? 0
  const label = n ? n + ' إشعار مو مقروء' : 'الإشعارات'
  return (
    <NavLink to="/me/notifications" end className="tb-icon bell" aria-label={label} title={label}>
      <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" aria-hidden><path d="M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9M13.73 21a2 2 0 0 1-3.46 0" /></svg>
      {n > 0 && <span className="count">{n > 9 ? '9+' : n}</span>}
    </NavLink>
  )
}

// الوضع (ThemeToggle بالقديم): نهاري / ليلي / حسب الجهاز — بنفس شكل الأزرار المقسومة
function ThemeSeg() {
  const s = useSession()
  const opts: { v: 'light' | 'dark' | 'system'; label: string; title: string }[] = [
    { v: 'light', label: '☀️', title: 'الوضع النهاري' },
    { v: 'dark', label: '🌙', title: 'الوضع الليلي — أريح للعين بالليل' },
    { v: 'system', label: '🖥️', title: 'حسب الجهاز' },
  ]
  return (
    <div className="theme-seg" role="radiogroup" aria-label="الوضع">
      {opts.map((o) => (
        <button key={o.v} role="radio" aria-checked={s.theme === o.v} className={s.theme === o.v ? 'on' : ''} onClick={() => s.setTheme(o.v)} title={o.title} aria-label={o.title}>{o.label}</button>
      ))}
    </div>
  )
}
