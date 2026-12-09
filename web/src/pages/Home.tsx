import { Link, useLocation, useNavigate } from 'react-router-dom'
import { api } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { useSession } from '../lib/session'
import { adminGroups, pagesFor, SECTIONS, type PageDef } from '../lib/pages'
import { HomeAnnouncements } from '../admin/Announcements'
import { Badge } from '../ui/kit'
import { DeskBoard, deskTabs } from './Desk'

// ═══ الرئيسية — بترتيب «مكتب المدير» بالقديم (AdminHome.tsx، دازاي 12-09) ═══
// «هلا يا …» وتحتها أقراص الأقسام (المختار كحلي). «الكل» = بطاقة كبيرة لكل قسم بأيقونة متدرّجة و«افتح ←»؛
// والقسم المختار = بطاقات شاشاته. القسم بالرابط (/#g-money) — نفسه اللي يرجع إله «→ رجوع».
const todayAr = () => new Date().toLocaleDateString('ar-IQ-u-nu-latn', { weekday: 'long', day: 'numeric', month: 'long', timeZone: 'Asia/Baghdad' })

type Card = { key: string; label: string; icon: string; path: string; count: number; urgent: boolean }
type Board = { id: string; icon: string; label: string; grad: string; pages: PageDef[] }

// تدرّجات بطاقات القديم (from-sky-500 to-indigo-600 …) بالترتيب
const GRADS = [
  'linear-gradient(to bottom right, #0ea5e9, #4f46e5)', 'linear-gradient(to bottom right, #f59e0b, #ea580c)', 'linear-gradient(to bottom right, #8b5cf6, #c026d3)',
  'linear-gradient(to bottom right, #d946ef, #db2777)', 'linear-gradient(to bottom right, #10b981, #0d9488)', 'linear-gradient(to bottom right, #f43f5e, #dc2626)',
  'linear-gradient(to bottom right, #06b6d4, #2563eb)', 'linear-gradient(to bottom right, #84cc16, #16a34a)', 'linear-gradient(to bottom right, #6366f1, #7c3aed)',
  'linear-gradient(to bottom right, #64748b, #334155)',
]

function splitIcon(label: string): [string, string] {
  const m = label.match(/^(\p{Extended_Pictographic}️?)\s*(.*)$/u)
  return m ? [m[1], m[2]] : ['📁', label]
}

// «شغلي اليوم» (PLAN ٣.٥): اللي ينتظرك هسه بكل شغلة إلك صلاحيتها — كل بطاقة توديك لمكانها.
function Today() {
  const s = useSession()
  const can = s.can('profile.today')
  const d = useLoad(() => (can ? api<{ list: Card[] }>('/me/today') : Promise.resolve({ list: [] as Card[] })), [can])
  const list = (d.data?.list ?? []).filter((c) => c.key !== 'announcements') // الإعلانات تطلع لحالها فوق
  if (list.length === 0) return null
  return (
    <section className="tiles-section">
      <h2>شغلي اليوم</h2>
      <div className="items">{list.map((c) => (
        <Link key={c.key} to={c.path} className={'card reqcard is-' + (c.urgent ? 'danger' : 'warn')} style={{ textDecoration: 'none' }}>
          <div className="spread"><b>{c.label}</b>{c.urgent && <Badge tone="danger">⏰ بيه متأخر</Badge>}</div>
        </Link>
      ))}</div>
    </section>
  )
}

export default function Home() {
  const s = useSession()
  const nav = useNavigate()
  const pages = pagesFor(s.can, s.me.isOwner)
  const boards: Board[] = []
  for (const sec of SECTIONS) {
    const list = pages.filter((p) => p.section === sec.key).sort((a, b) => a.order - b.order)
    if (!list.length) continue
    if (sec.key === 'admin') for (const g of adminGroups(list)) { const [icon, label] = splitIcon(g.label); boards.push({ id: 'g-' + g.key, icon, label, grad: '', pages: g.pages }) }
    else boards.push({ id: 's-' + sec.key, icon: '👤', label: sec.label, grad: '', pages: list })
  }
  boards.forEach((b, i) => { b.grad = GRADS[i % GRADS.length] })
  const { hash } = useLocation()
  const h = decodeURIComponent(hash.slice(1))
  // (دازاي 12-09) «مكتب المدير» بأقراصه قبل الأقسام — بالصلاحيات. بلا اختيار ينفتح على مكتب المدير مثل القديم.
  const desk = deskTabs(s.can, s.me.isOwner)
  const deskOn = desk.length ? (desk.find((t) => t.id === h && !t.to)?.id ?? (h ? null : 'd-desk')) : null
  const cur = boards.find((b) => b.id === h)
  // قسم واحد بس (أغلب الموظفين: «أنا») = نعرض شاشاته مباشرة بلا أقراص
  const single = boards.length === 1 ? boards[0] : null
  const show = cur ?? single
  const pick = (id: string | null) => nav(id ? '/#' + id : '/', { replace: true })
  return (
    <>
      <div className="home-head">
        <div>
          <p className="hint mt-0 mb-0">{todayAr()}</p>
          <h1>{'هلا يا ' + s.me.displayName}</h1>
          <p className="muted mt-1 mb-0">{s.me.isOwner ? 'كل شي بالشركة بمكان واحد — شوف وتحرك.' : 'اختار شنو تريد تسوي — تطلعلك بس الأشياء اللي تخص شغلك.'}</p>
        </div>
        {(!single || desk.length > 0) && (
          <div className="home-tabs" role="tablist" aria-label="الأقسام">
            {desk.map((t) => t.to
              ? <Link key={t.id} to={t.to} className="home-tab-link">{t.icon} {t.label}</Link>
              : <button key={t.id} role="tab" aria-selected={deskOn === t.id} className={deskOn === t.id ? 'on' : ''} onClick={() => pick(t.id)}>{t.icon} {t.label}</button>)}
            <button role="tab" aria-selected={!cur && !deskOn} className={!cur && !deskOn ? 'on' : ''} onClick={() => pick(desk.length ? 'all' : null)}>🗂️ {desk.length ? 'كل الشاشات' : 'الكل'}</button>
            {!deskOn && boards.map((b) => ( // أقراص الأقسام تطلع داخل «كل الشاشات» بس — مكتب المدير مثل القديم بلاها
              <button key={b.id} role="tab" aria-selected={cur?.id === b.id} className={cur?.id === b.id ? 'on' : ''} onClick={() => pick(b.id)}>{b.icon} {b.label}</button>
            ))}
          </div>
        )}
      </div>
      <HomeAnnouncements />
      {deskOn ? <DeskBoard id={deskOn} tabs={desk} pick={pick} /> : (<>
      <Today />
      {show ? (
        <section className="tiles-section">
          {!single && <h2>{show.icon} {show.label}</h2>}
          <div className="home-grid sm">
            {show.pages.map((p) => (
              <Link key={p.path} to={p.path} className="home-card sm">
                <span className="hc-icon" style={{ background: show.grad }} aria-hidden>{p.icon}</span>
                <h3>{p.label}</h3>
                <span className="hc-open">افتح ←</span>
              </Link>
            ))}
          </div>
        </section>
      ) : (
        <div className="home-grid">
          {boards.map((b) => (
            <button key={b.id} type="button" className="home-card" onClick={() => pick(b.id)}>
              <span className="hc-icon" style={{ background: b.grad }} aria-hidden>{b.icon}</span>
              <h3>{b.label}</h3>
              <p>{b.pages.length} شاشة: {b.pages.slice(0, 4).map((p) => p.label).join('، ')}{b.pages.length > 4 ? '…' : ''}</p>
              <span className="hc-open">افتح ←</span>
            </button>
          ))}
        </div>
      )}
      </>)}
    </>
  )
}
