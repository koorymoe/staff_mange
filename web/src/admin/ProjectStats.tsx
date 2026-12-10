import { api } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Loading, PageHead } from '../ui/kit'
import { STAGES, money } from './Projects'

type Money = { projectId: string; stage: number; owner: string; contractValue: number | null; paid: number; unverified: number; payments: number }
const ICON = ['📞', '🔍', '💰', '📄', '📦', '🛠️', '🤝', '✅']

// «إحصائيات المشاريع» القديمة (12-10): القيمة المالية لكل المشاريع، وتوزيعها على المراحل، ودور كل موظف.
// المرفوضة ما تنحسب (نفس /projects/money).
export default function ProjectStats() {
  const d = useLoad(() => api<{ list: Money[] }>('/projects/money'), [])
  if (d.error) return <><PageHead title="إحصائيات المشاريع" /><ErrorBox error={d.error} /></>
  if (!d.data) return <Loading />
  const l = d.data.list
  const sum = (f: (m: Money) => number) => l.reduce((a, m) => a + f(m), 0)
  const paid = sum((m) => m.paid), wait = sum((m) => m.unverified), contracts = sum((m) => m.contractValue ?? 0)
  const withPay = l.filter((m) => m.paid > 0).length
  const noValue = l.filter((m) => !m.contractValue).length
  const done = l.filter((m) => m.stage === 8), exec = l.filter((m) => m.stage === 6)
  const stage = STAGES.map((_s, i) => l.filter((m) => m.stage === i + 1).length)
  const max = Math.max(1, ...stage)
  const owners = Object.entries(l.reduce<Record<string, { n: number; paid: number }>>((a, m) => {
    a[m.owner] = a[m.owner] ?? { n: 0, paid: 0 }
    a[m.owner].n++
    a[m.owner].paid += m.paid
    return a
  }, {})).sort((x, y) => y[1].n - x[1].n)
  return (
    <>
      <PageHead title="إحصائيات المشاريع" sub="القيمة المالية لكل مشروع، ودور كل موظف داخل المشاريع. المرفوضة ما تنحسب." />
      {l.length === 0 ? <Empty icon="📊" title="ماكو مشاريع بعد" reason="أول ما ينفتح مشروع تطلع أرقامه هنا." /> : <>
        <div className="ps-grid">
          <div className="ps-card ok"><span>💰 المستلم من المشاريع</span><b>{money(paid + wait)}</b><small>من دفعات {l.filter((m) => m.payments > 0).length} مشروع</small></div>
          <div className="ps-card ok"><span>✅ مؤكد من المحاسب</span><b>{money(paid)}</b></div>
          <div className="ps-card warn"><span>⏳ تنتظر تأكيد المحاسب</span><b>{money(wait)}</b><small>{wait === 0 ? '✅ كلها متأكدة' : ''}</small></div>
          <div className="ps-card warn"><span>معدّل المستلم للمشروع</span><b>{money(withPay ? Math.round(paid / withPay) : 0)}</b><small>على {withPay} مشروع بيه دفعات</small></div>
          <div className="ps-card"><span>عدد المشاريع</span><b>{l.length}</b></div>
          <div className="ps-card"><span>قيمة العقود المكتوبة</span><b>{money(contracts)}</b>{noValue > 0 && <small>⚠️ {noValue} مشروع بلا قيمة عقد</small>}</div>
          <div className="ps-card blue"><span>قيد التنفيذ</span><b>{exec.length}</b><small>المستلم منها {money(exec.reduce((a, m) => a + m.paid, 0))}</small></div>
          <div className="ps-card ok"><span>مكتملة</span><b>{done.length}</b><small>المستلم منها {money(done.reduce((a, m) => a + m.paid, 0))}</small></div>
        </div>
        <div className="card pj-dist"><h3>توزيع المشاريع على المراحل</h3>
          {STAGES.map((s, i) => (
            <div key={s} className="pj-bar"><span>{ICON[i]} {s}</span><div><i className="pj-c1" style={{ width: (stage[i] / max) * 100 + '%' }} /></div><b>{stage[i]}</b></div>
          ))}
        </div>
        <h2>دور كل موظف</h2>
        <div className="table-wrap"><table className="table">
          <thead><tr><th>صاحب المشروع</th><th>المشاريع</th><th>المستلم المؤكد</th></tr></thead>
          <tbody>{owners.map(([o, v]) => <tr key={o}><td>{o}</td><td>{v.n}</td><td>{money(v.paid)}</td></tr>)}</tbody>
        </table></div>
      </>}
    </>
  )
}
