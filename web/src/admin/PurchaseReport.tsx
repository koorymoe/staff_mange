import { useState } from 'react'
import { api } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Loading, PageHead } from '../ui/kit'
import { money } from '../pages/MyPurchasing'
import { thisMonth } from './PurchaseMonitor'

type Group = { name: string; spend: number; lines: number; alerts?: number; rating?: number | null }
type Report = {
  month: string; spend: number; prevSpend: number; changePct: number | null; couldSave: number; requests: number; done: number; openNow: number
  alerts: number; unjustified: number; byCategory: Group[]; bySupplier: Group[]; byBuyer: Group[]
}

// «تقرير المشتريات» (قواعد المخزن ٣.٥): المصروف ومقارنة الشهر السابق و«چان ممكن نوفّر»، حسب الصنف والمورد والمشتري + إكسل.
export default function PurchaseReport() {
  const [month, setMonth] = useState(thisMonth())
  const d = useLoad(() => api<Report>('/purchasing/report?month=' + month), [month])
  const r = d.data
  return (
    <>
      <PageHead title="تقرير المشتريات" sub="المصروف = المواد اللي «تمّت» بالشهر بسعرها الفعلي.">
        <a className="btn" href={'/api/v1/purchasing/report.xlsx?month=' + month} download>⬇️ إكسل</a>
      </PageHead>
      <input className="input" type="month" style={{ maxWidth: 180, marginBottom: 8 }} value={month} onChange={(e) => setMonth(e.target.value)} aria-label="الشهر" />
      <ErrorBox error={d.error} />
      {!r ? <Loading /> : (
        <div className="stack">
          <div className="grid2">
            <Stat label="المصروف" value={money(r.spend)} sub={'الشهر السابق ' + money(r.prevSpend) + (r.changePct != null ? ' · ' + (r.changePct > 0 ? '+' : '') + r.changePct + '٪' : '')} />
            <Stat label="چان ممكن نوفّر" value={money(r.couldSave)} sub="أغلى من الستاندرد + اختيار الأغلى" />
            <Stat label="الطلبات" value={String(r.requests)} sub={'تمّت ' + r.done + ' · مفتوحة هسه ' + r.openNow} />
            <Stat label="تنبيهات الرقابة" value={String(r.alerts)} sub={'بلا تبرير ' + r.unjustified} />
          </div>
          <Table title="حسب الصنف" rows={r.byCategory} />
          <Table title="حسب المورد" rows={r.bySupplier} alerts rating />
          <Table title="حسب المشتري" rows={r.byBuyer} alerts />
        </div>
      )}
    </>
  )
}

function Stat({ label, value, sub }: { label: string; value: string; sub: string }) {
  return <div className="card"><div className="hint">{label}</div><div style={{ fontSize: 24, fontWeight: 700 }}>{value}</div><div className="hint">{sub}</div></div>
}

function Table({ title, rows, alerts, rating }: { title: string; rows: Group[]; alerts?: boolean; rating?: boolean }) {
  return (
    <>
      <h2>{title}</h2>
      {rows.length === 0 ? <div className="card empty">ماكو مشتريات بهالشهر</div> : (
        <table className="table">
          <thead><tr><th>الاسم</th><th>المصروف</th><th>المواد</th>{alerts && <th>تنبيهات</th>}{rating && <th>التقييم</th>}</tr></thead>
          <tbody>{rows.map((g) => (
            <tr key={g.name}><td>{g.name}</td><td>{money(g.spend)}</td><td>{g.lines}</td>{alerts && <td>{g.alerts ?? 0}</td>}{rating && <td>{g.rating != null ? '★ ' + g.rating : '—'}</td>}</tr>
          ))}</tbody>
        </table>
      )}
    </>
  )
}
