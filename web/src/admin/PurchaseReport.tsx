import { useState } from 'react'
import { api } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Loading, PageHead, Stat } from '../ui/kit'
import { money } from '../pages/MyPurchasing'
import { thisMonth } from './PurchaseMonitor'
import { MonthNav } from '../ui/attendance'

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
        <MonthNav month={month} onChange={setMonth} />
        <a className="btn" href={'/api/v1/purchasing/report.xlsx?month=' + month} download>⬇️ إكسل</a>
      </PageHead>
      <ErrorBox error={d.error} />
      {!r ? <Loading /> : (
        <div className="stack">
          <div className="stats">
            <Stat tone="blue" icon="💰" label="المصروف" value={money(r.spend)} hint={'الشهر السابق ' + money(r.prevSpend) + (r.changePct != null ? ' · ' + (r.changePct > 0 ? '+' : '') + r.changePct + '٪' : '')} />
            <Stat tone="amber" icon="💡" label="چان ممكن نوفّر" value={money(r.couldSave)} hint="أغلى من الستاندرد + اختيار الأغلى" />
            <Stat tone="slate" icon="🧾" label="الطلبات" value={String(r.requests)} hint={'تمّت ' + r.done + ' · مفتوحة هسه ' + r.openNow} />
            <Stat tone="red" icon="🔔" label="تنبيهات الرقابة" value={String(r.alerts)} hint={'بلا تبرير ' + r.unjustified} />
          </div>
          <Table title="حسب الصنف" rows={r.byCategory} />
          <Table title="حسب المورد" rows={r.bySupplier} alerts rating />
          <Table title="حسب المشتري" rows={r.byBuyer} alerts />
        </div>
      )}
    </>
  )
}

function Table({ title, rows, alerts, rating }: { title: string; rows: Group[]; alerts?: boolean; rating?: boolean }) {
  return (
    <>
      <h2>{title}</h2>
      {rows.length === 0 ? <Empty icon="🛒" title="ماكو مشتريات بهالشهر" reason="المصروف ينحسب من المواد اللي «تمّت» — غيّر الشهر من فوگ." /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>الاسم</th><th>المصروف</th><th>المواد</th>{alerts && <th>تنبيهات</th>}{rating && <th>التقييم</th>}</tr></thead>
          <tbody>{rows.map((g) => (
            <tr key={g.name}><td>{g.name}</td><td>{money(g.spend)}</td><td>{g.lines}</td>{alerts && <td>{g.alerts ?? 0}</td>}{rating && <td>{g.rating != null ? '★ ' + g.rating : '—'}</td>}</tr>
          ))}</tbody>
        </table></div>
      )}
    </>
  )
}
