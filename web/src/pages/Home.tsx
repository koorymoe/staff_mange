import { Link } from 'react-router-dom'
import { useSession } from '../lib/session'
import { pagesFor, SECTIONS } from '../lib/pages'
import { HomeAnnouncements } from '../admin/Announcements'

// الرئيسية: سلام + اليوم، وكل اللي يگدر يوصله الموظف كمربعات صغار (٣ بالسطر بالموبايل) —
// قبل چانت كل صفحة بطاقة بعرض الشاشة، فالموظف يسحب كثير حتى يلگى شغله.
const todayAr = () => new Date().toLocaleDateString('ar-IQ-u-nu-latn', { weekday: 'long', day: 'numeric', month: 'long', timeZone: 'Asia/Baghdad' })

export default function Home() {
  const s = useSession()
  const pages = pagesFor(s.can)
  return (
    <>
      <div className="page-head">
        <div>
          <p className="hint" style={{ margin: 0 }}>{todayAr()}</p>
          <h1>هلا {s.me.displayName} 👋</h1>
          <p>اختار شنو تريد تسوي — تطلعلك بس الأشياء اللي تخص شغلك.</p>
        </div>
      </div>
      <HomeAnnouncements />
      {SECTIONS.map((sec) => {
        const list = pages.filter((p) => p.section === sec.key).sort((a, b) => a.order - b.order)
        if (!list.length) return null
        return (
          <section key={sec.key} className="tiles-section">
            <h2>{sec.label}</h2>
            <div className="tiles">
              {list.map((p) => (
                <Link key={p.path} to={p.path} className="tile">
                  <span className="tile-icon" aria-hidden>{p.icon}</span>
                  <span>{p.label}</span>
                </Link>
              ))}
            </div>
          </section>
        )
      })}
    </>
  )
}
