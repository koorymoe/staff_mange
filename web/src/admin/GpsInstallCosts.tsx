import { useState } from 'react'
import { api } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Loading, PageHead } from '../ui/kit'
import { money } from './Finance'
import { today } from '../lib/time'

// «حساب تكاليف الشد» القديم (GpsInstallCostsPage، نقل 12-10): تفصيلي لكل الكوادر — صف لكل شهر وعمود لكل كادر، نفس شكل الإكسل.
// يتحسب من سجل الشد نفسه (مسؤول الـGPS يسجّله بكل جهاز)، فيتحدّث لحاله.
type Row = { month: string; employee: string; installs: number; total: number }
type Sum = { rows: Row[]; byEmployee: { employee: string; installs: number; total: number }[]; grandTotal: number; totalInstalls: number; monthCount: number; missing: number }

export default function GpsInstallCosts() {
  const thisYear = Number(today().slice(0, 4))
  const [year, setYear] = useState(thisYear)
  const d = useLoad(() => api<Sum>('/gps/install-costs?year=' + year), [year])
  const years = [thisYear, thisYear - 1, thisYear - 2, 0]
  return (
    <>
      <PageHead variant="banner" icon={false} title="🔧 تكاليف الشد" sub="تكاليف شد أجهزة الجي بي اس — تفصيلي لكل الكوادر، ويتحدّث لحاله مع كل شد ينسجل." />
      <div className="filters"><label className="field"><span>السنة</span><select className="input" value={year} onChange={(e) => setYear(Number(e.target.value))}>
        {years.map((y) => <option key={y} value={y}>{y || 'كل السنين'}</option>)}</select></label></div>
      {d.error ? <ErrorBox error={d.error} /> : !d.data ? <Loading /> : <Body s={d.data} />}
    </>
  )
}

function Body({ s }: { s: Sum }) {
  const months = [...new Set(s.rows.map((r) => r.month))]
  const people = s.byEmployee.map((e) => e.employee)
  const cell = (m: string, p: string) => s.rows.find((r) => r.month === m && r.employee === p)
  return (
    <div className="stack">
      {s.missing > 0 && <div className="gic-warn">⚠️ {s.missing} جهاز مسلّم بلا شد مسجّل — تنسجل من «الـGPS» ← زر «🔧 سجّل الشد».</div>}
      {s.rows.length === 0 ? <Empty icon="🔧" title="ماكو شد مسجّل بهالفترة" reason="مسؤول الـGPS يسجّل منو شدّ الجهاز وشكد كلّف من صفحة «الـGPS»، والتقرير يتجمّع هنا لحاله." /> : <>
        <div className="ps-grid">
          <div className="ps-card"><span>إجمالي التكاليف</span><b>{money(s.grandTotal)}</b></div>
          <div className="ps-card ok"><span>عدد عمليات الشد</span><b>{s.totalInstalls}</b></div>
          <div className="ps-card blue"><span>عدد الأشهر</span><b>{s.monthCount}</b></div>
        </div>
        <div className="card stack">
          <h3>الإجمالي لكل كادر</h3>
          {s.byEmployee.map((e) => <div key={e.employee} className="gic-emp"><span>{e.employee} <small className="hint">{e.installs} شد</small></span><b>{money(e.total)}</b></div>)}
        </div>
        <div className="card stack">
          <h3>التفصيل الشهري</h3>
          <div className="table-wrap"><table className="table">
            <thead><tr><th>الشهر</th>{people.map((p) => <th key={p}>{p}</th>)}<th>المجموع</th></tr></thead>
            <tbody>{months.map((m) => (
              <tr key={m}><td><b>{m}</b></td>
                {people.map((p) => { const c = cell(m, p); return <td key={p}>{c ? <>{money(c.total)}<div className="hint">{c.installs} شد</div></> : '—'}</td> })}
                <td><b>{money(s.rows.filter((r) => r.month === m).reduce((a, r) => a + r.total, 0))}</b></td></tr>
            ))}</tbody>
          </table></div>
        </div>
      </>}
    </div>
  )
}
