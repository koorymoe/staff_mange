import { useEffect, useMemo, useState } from 'react'
import { apiRequest } from '../api'

// ═══ 💵 وارد الموظفين — (ك) 11-28، طلب سيد عمار ═══
// كل موظف قباله شكد جاب وارد بالشهر: داخل الشركة · خارج الشركة · الصيانة · المجموع.
// الحجز الي طلعوله أكثر من واحد تنقسم فلوسه عليهم بالتساوي. الترتيب من الأعلى للأقل.

type Row = { employeeId: string; name: string; inHouse: number; onSite: number; maintenance: number; total: number; bookings: number }
const iqd = (v: number) => Math.round(v).toLocaleString('en-US')
const thisMonth = () => new Date().toLocaleDateString('en-CA', { timeZone: 'Asia/Baghdad' }).slice(0, 7)

export default function EmployeeRevenuePage() {
  const [month, setMonth] = useState(thisMonth())
  // النتيجة مربوطة بشهرها: تبديل الشهر يرجّع «جاري التحميل» لحد ما يوصل جوابه
  const [res, setRes] = useState<{ month: string; rows?: Row[]; err?: string } | null>(null)
  useEffect(() => {
    let alive = true
    apiRequest<{ rows: Row[] }>(`/employee-stats/revenue?month=${month}`)
      .then((d) => { if (alive) setRes({ month, rows: d.rows }) })
      .catch((e: Error) => { if (alive) setRes({ month, err: e.message }) })
    return () => { alive = false }
  }, [month])
  const cur = res?.month === month ? res : null
  const rows = cur?.rows ?? null
  const err = cur?.err ?? ''
  const sum = useMemo(() => (rows ?? []).reduce((a, r) => ({ inHouse: a.inHouse + r.inHouse, onSite: a.onSite + r.onSite, maintenance: a.maintenance + r.maintenance, total: a.total + r.total }), { inHouse: 0, onSite: 0, maintenance: 0, total: 0 }), [rows])
  // (12-04 بلاغ #70) «الأقل» من الي جابوا فلوس — الي شغله داخلي بس (مجموعه صفر) ما ينوصم «الأقل»
  const last = useMemo(() => {
    if (!rows) return -1
    let i = rows.length - 1
    while (i >= 0 && rows[i].total <= 0) i--
    return i > 0 ? i : -1
  }, [rows])

  return (
    <section className="space-y-3 rounded-2xl bg-white p-4 shadow-sm" data-testid="employee-revenue">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-lg font-extrabold text-[#0f2040]">💵 وارد الموظفين</h2>
        <input type="month" value={month} onChange={(e) => e.target.value && setMonth(e.target.value)} className="rounded-lg border border-slate-300 p-1.5 text-sm" dir="ltr" />
      </div>
      {err ? <p role="alert" className="text-rose-700">{err}</p>
        : !rows ? <p className="py-10 text-center text-slate-400">جاري التحميل…</p>
        : rows.length === 0 ? <p className="text-sm text-slate-500">لا يوجد وارد مسجّل في هذا الشهر.</p> : (
        <div className="overflow-x-auto">
          <table className="w-full min-w-[720px] text-sm">
            <thead className="bg-slate-50 text-xs text-slate-600"><tr>{['#', 'الموظف', 'داخل الشركة (تقدير)', 'خارج الشركة', 'الصيانة', 'المجموع', 'حجوزات'].map((h) => <th key={h} className="p-2 text-center">{h}</th>)}</tr></thead>
            <tbody className="divide-y">
              {rows.map((r, i) => (
                <tr key={r.employeeId} className={`text-center ${i === last ? 'bg-rose-50' : ''}`}>
                  <td className="p-2 font-bold text-slate-500">{i < 3 && r.total > 0 ? ['🥇', '🥈', '🥉'][i] : i + 1}</td>
                  <td className="p-2 text-start font-bold">{r.name}{i === last && <small className="ms-1 text-xs font-normal text-rose-700">(الأقل)</small>}</td>
                  <td dir="ltr">{iqd(r.inHouse)}</td>
                  <td dir="ltr">{iqd(r.onSite)}</td>
                  <td dir="ltr">{iqd(r.maintenance)}</td>
                  <td dir="ltr"><b className="text-emerald-700">{iqd(r.total)}</b></td>
                  <td>{r.bookings}</td>
                </tr>
              ))}
            </tbody>
            <tfoot className="bg-slate-50 font-bold"><tr className="text-center">
              <td className="p-2" colSpan={2}>المجموع</td>
              <td dir="ltr">{iqd(sum.inHouse)}</td><td dir="ltr">{iqd(sum.onSite)}</td><td dir="ltr">{iqd(sum.maintenance)}</td><td dir="ltr">{iqd(sum.total)}</td><td />
            </tr></tfoot>
          </table>
        </div>
      )}
      <p className="text-xs text-slate-400">الوارد = أموال الحجوزات المنجزة في الشهر (المستلم + العربون). والحجز الذي خرج إليه أكثر من موظف تُقسم أمواله عليهم بالتساوي. الصيانة = حجوزات نوعها صيانة. داخل الشركة = عمل لأقسام الشركة نفسها — مبلغ تقديري من فاتورة «شغل داخل الشركة»، ليس فيه مال زبون فلا يدخل في المجموع (المجموع = رقم التقييم نفسه).</p>
    </section>
  )
}
