import { useEffect } from 'react'
import { Link, useLocation } from 'react-router-dom'
import { api } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { useSession } from '../lib/session'
import { adminGroups, pagesFor, SECTIONS } from '../lib/pages'
import { HomeAnnouncements } from '../admin/Announcements'
import { Badge } from '../ui/kit'

// الرئيسية: سلام + اليوم، وكل اللي يگدر يوصله الموظف كمربعات صغار (٣ بالسطر بالموبايل) —
// قبل چانت كل صفحة بطاقة بعرض الشاشة، فالموظف يسحب كثير حتى يلگى شغله.
const todayAr = () => new Date().toLocaleDateString('ar-IQ-u-nu-latn', { weekday: 'long', day: 'numeric', month: 'long', timeZone: 'Asia/Baghdad' })

type Card = { key: string; label: string; icon: string; path: string; count: number; urgent: boolean }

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
  const pages = pagesFor(s.can, s.me.isOwner)
  // «→ رجوع» من صفحة انفتحت برابط مباشر يوصل هنا على قسمها (/#g-money) — ننزل إله
  const { hash } = useLocation()
  useEffect(() => {
    if (hash) document.getElementById(decodeURIComponent(hash.slice(1)))?.scrollIntoView({ block: 'start' })
  }, [hash])
  return (
    <>
      <div className="page-head">
        <div>
          <p className="hint mt-0 mb-0">{todayAr()}</p>
          <h1>هلا {s.me.displayName} 👋</h1>
          <p>اختار شنو تريد تسوي — تطلعلك بس الأشياء اللي تخص شغلك.</p>
        </div>
      </div>
      <HomeAnnouncements />
      <Today />
      {SECTIONS.map((sec) => {
        const list = pages.filter((p) => p.section === sec.key).sort((a, b) => a.order - b.order)
        if (!list.length) return null
        return (
          <section key={sec.key} id={'s-' + sec.key} className="tiles-section">
            <h2>{sec.label}</h2>
            {(sec.key === 'admin' ? adminGroups(list) : [{ key: sec.key, label: '', pages: list }]).map((g) => (
              <div key={g.key} id={g.label ? 'g-' + g.key : undefined} className="tiles-group-wrap">
                {g.label && <h3 className="tiles-group">{g.label}</h3>}
                <div className="tiles">
                  {g.pages.map((p) => (
                    <Link key={p.path} to={p.path} className="tile">
                      <span className="tile-icon" aria-hidden>{p.icon}</span>
                      <span>{p.label}</span>
                    </Link>
                  ))}
                </div>
              </div>
            ))}
          </section>
        )
      })}
    </>
  )
}
