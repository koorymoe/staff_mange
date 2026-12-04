import { api } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Loading, PageHead, fmtDate } from '../ui/kit'

type Day = { date: string; items: string[] }

// «شنو الجديد» — سطر لكل شي جديد يحس بيه الموظف (server/internal/apps/system/whatsnew.md).
export default function WhatsNew() {
  const d = useLoad(() => api<{ list: Day[] }>('/whats-new'), [])
  return (
    <>
      <PageHead title="✨ شنو الجديد" sub="كل تحديث بالنظام — الأحدث فوق." />
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.map((day) => (
        <section key={day.date} className="card" style={{ margin: '0 0 12px' }}>
          <h3 style={{ marginTop: 0 }}>{fmtDate(day.date + 'T12:00:00')}</h3>
          <ul className="list-rows">{day.items.map((it, i) => <li key={i} style={{ display: 'block' }}><Md text={it} /></li>)}</ul>
        </section>
      ))}
    </>
  )
}

// **غامق** بس — بلا HTML من الملف
function Md({ text }: { text: string }) {
  return <>{text.split(/(\*\*[^*]+\*\*)/).map((p, i) => (p.startsWith('**') && p.endsWith('**') ? <b key={i}>{p.slice(2, -2)}</b> : <span key={i}>{p}</span>))}</>
}
