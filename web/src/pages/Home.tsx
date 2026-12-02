import { Link } from 'react-router-dom'
import { useSession } from '../lib/session'
import { pagesFor, SECTIONS } from '../lib/pages'
import { PageHead } from '../ui/kit'

export default function Home() {
  const s = useSession()
  const pages = pagesFor(s.can)
  return (
    <>
      <PageHead title={'هلا ' + s.me.displayName} sub="هذي الأشياء اللي تگدر توصلها حسب منصبك وصلاحياتك." />
      {SECTIONS.map((sec) => {
        const list = pages.filter((p) => p.section === sec.key).sort((a, b) => a.order - b.order)
        if (!list.length) return null
        return (
          <section key={sec.key} style={{ marginBottom: 20 }}>
            <h2 style={{ marginBottom: 10 }}>{sec.label}</h2>
            <div className="grid2">
              {list.map((p) => (
                <Link key={p.path} to={p.path} className="card" style={{ color: 'inherit' }}>
                  <div style={{ fontSize: '1.6rem' }}>{p.icon}</div>
                  <strong>{p.label}</strong>
                </Link>
              ))}
            </div>
          </section>
        )
      })}
    </>
  )
}
