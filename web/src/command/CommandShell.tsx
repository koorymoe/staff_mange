import { useRef, useState } from 'react'
import { Link, NavLink, Outlet, useLocation } from 'react-router-dom'
import { useSession } from '../lib/session'
import { useTableLabels } from '../ui/tableLabels'
import { CMD_GROUPS, cmdPagesFor } from './pages'
import './command.css'

// ═══ النظام الأحمر — «مركز المشاريع» (PLAN ز٢: مركز القيادة = إدارة المشاريع والمقاولات) ═══
// نظام منفصل بالشكل والقائمة، بس **نفس الدخول ونفس الـAPI ونفس حسابات الموظفين**:
// منو مسوّي العرض، منو صاحب المشروع، منو المصمم — كلها أسماء من النظام الرئيسي، ماكو نسخة ثانية.
// نفس هيكل الإطار (shell/sidebar/topbar) بمتغيرات ألوان ثانية (command.css) — المستخدم يعرف وين هو.
export default function CommandShell() {
  const s = useSession()
  const main = useRef<HTMLElement>(null)
  useTableLabels(main)
  const loc = useLocation()
  const [open, setOpen] = useState(false)
  const pages = cmdPagesFor(s.can)
  return (
    <div className="cmd">
      <div className="shell">
        <a className="skip-link" href="#main" onClick={(e) => { e.preventDefault(); main.current?.focus() }}>تخطى للمحتوى</a>
        <nav className={'sidebar' + (open ? ' open' : '')} aria-label="قائمة مركز المشاريع">
          <div className="sb-glow" aria-hidden />
          <div className="brand">
            <span className="logo" aria-hidden>◆<i className="dot" /></span>
            <span className="brand-text"><b>مركز المشاريع</b><small>المقاولات · العقارات · المشاريع</small></span>
          </div>
          <div className="sb-divider" aria-hidden />
          <div className="sb-nav">
            <p className="section">مركز المشاريع</p>
            <NavLink to="/command" end onClick={() => setOpen(false)}><span className="nav-label">نظرة عامة</span><span className="nav-ic" aria-hidden>◆</span></NavLink>
            {CMD_GROUPS.map((g) => {
              const list = pages.filter((p) => p.group === g.key)
              if (!list.length) return null
              return (
                <div key={g.key} className="nav-group">
                  <p className="section">{g.icon} {g.label}</p>
                  <div className="nav-kids">
                    {list.map((p) => (
                      <NavLink key={p.path} to={p.path} onClick={() => setOpen(false)} title={p.label}>
                        <span className="nav-label">{p.label}</span>
                        <span className="nav-ic" aria-hidden>{p.icon}</span>
                      </NavLink>
                    ))}
                  </div>
                </div>
              )
            })}
          </div>
          <div className="sb-foot">
            <div className="sb-divider" aria-hidden />
            <Link className="sb-logout" to="/">
              <span className="nav-label">نظام الشركة</span>
              <span aria-hidden>🏢</span>
            </Link>
            <button className="sb-logout" onClick={() => s.logout()}>
              <span className="nav-label">تسجيل الخروج</span>
              <span aria-hidden>⎋</span>
            </button>
          </div>
        </nav>
        <div className={'scrim' + (open ? ' open' : '')} onClick={() => setOpen(false)} aria-hidden />
        <div className="main">
          <header className="topbar">
            <div className="tb-start">
              <button className="tb-icon" onClick={() => setOpen((o) => !o)} aria-label="القائمة" aria-expanded={open}>☰</button>
              <span className="tb-sep" aria-hidden />
              <Link to="/command" className="tb-title"><i>◆</i> مركز المشاريع</Link>
            </div>
            <div className="tb-end">
              <Link to="/" className="cmd-switch" title="رجوع لنظام إدارة الشركة">🏢 <span>نظام الشركة</span></Link>
              <div className="tb-user">
                <span className="tb-user-text"><b>{s.me.displayName}</b><small>{s.me.isOwner ? '👑 مالك النظام' : 'موظف'}</small></span>
                <span className="tb-avatar" aria-hidden>{s.me.displayName.trim().charAt(0)}</span>
              </div>
            </div>
          </header>
          <main className="content" id="main" tabIndex={-1} ref={main} key={loc.pathname}>
            <Outlet />
          </main>
        </div>
      </div>
    </div>
  )
}
