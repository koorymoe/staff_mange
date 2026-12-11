import { Fragment, useEffect, useState } from 'react'
import { apiRequest } from '../api'
import { thisPeriod, periodRangeLabel } from '../utils/format'
import { ShiftLists, EmployeeMoneyList } from './MoneyRankingDetails'

// ═══ 💰 الفلوس والأهداف — ترتيب الموظفين للمدراء (ل) 11-24 دازاي ═══
// «الإحصائيات: كل موظف شكد دخّل وشكد باقيله وشكد طلع عنده أخطاء وغيره صحح، وترتيب منو الأفضل ومنو الأردأ».
// بلا رواتب — الرواتب والراتب المتوقع للمالك بس بـ«تكاليف الشركة».

type Row = { rank: number; employeeId: string; name: string; shift: 'MORNING' | 'EVENING' | null; target: number; daily: number; brought: number; remaining: number; forecast: number; pct: number; dailyNeeded: number; errors: number; fixes: number }
type ShiftD = { shift: string; daily: number; target: number; dueNow: number; brought: number; bookings: number; pct: number; admins: { employeeId: string; name: string; bookings: number; brought: number; other?: boolean }[]; techTarget: number; techBrought: number; techs: number
  // (دازاي 12-06) «طلّع» = حجوزات زبائن + فواتير شغل داخلي، والشغل الداخلي (تقدير، برّه «طلّع»)
  customerTotal?: number; internalInvoices?: number; internalWorks?: number; internalTotal?: number }
const iqd = (v: number) => Math.round(v).toLocaleString('en-US')
// (دازاي 11-29) فترة الشركة 26←25 — قبل چانت تفتح على الشهر الميلادي
const thisMonth = thisPeriod

export default function MoneyRankingPage() {
  const [month, setMonth] = useState(thisMonth())
  const [d, setD] = useState<{ rows: Row[]; downtimeDays: number; shifts?: ShiftD[] } | null>(null)
  const [err, setErr] = useState('')
  // (دازاي 12-06) القائمة المفتوحة تحت كل شفت، وفلتر المنسّق، والموظف المفتوحة فلوسه
  const [open, setOpen] = useState<Record<string, 'bookings' | 'internal' | undefined>>({})
  const [adminOf, setAdminOf] = useState<Record<string, { id: string; name: string } | null>>({})
  const [emp, setEmp] = useState<string | null>(null)
  useEffect(() => { apiRequest<{ rows: Row[]; downtimeDays: number; shifts?: ShiftD[] }>(`/employee-stats/money-ranking?month=${month}`).then(setD).catch((e: Error) => setErr(e.message)) }, [month])
  if (err) return <p role="alert" className="text-rose-700">{err}</p>
  if (!d) return <p className="py-10 text-center text-slate-400">جاري التحميل…</p>
  return (
    <section className="space-y-3 rounded-2xl bg-white p-4 shadow-sm" data-testid="money-ranking">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-lg font-extrabold text-[#0f2040]">💰 الفلوس والأهداف{d.downtimeDays > 0 && <small className="ms-2 text-xs font-normal text-amber-700">({d.downtimeDays} يوم توقف محسوب)</small>}</h2>
        <label className="flex items-center gap-2 text-sm text-slate-600">
          {/* (دازاي 11-29) «الأرقام قلّت» — كانت الفترة الجديدة توها بادية؛ هسه تواريخها مكتوبة */}
          <span className="rounded-lg bg-amber-50 px-2 py-1 text-xs font-bold text-amber-800">الفترة: {periodRangeLabel(month)}</span>
          <input type="month" value={month} onChange={(e) => e.target.value && setMonth(e.target.value)} className="rounded-lg border border-slate-300 p-1.5 text-sm" dir="ltr" />
        </label>
      </div>
      {d.rows.length > 0 && (() => {
        // (دازاي 11-29) «اريد اشوف شكد المفروض ندخل بالشهر وأعرف الفرق»
        const target = d.rows.reduce((a, r) => a + r.target, 0)
        const brought = d.rows.reduce((a, r) => a + r.brought, 0)
        const forecast = d.rows.reduce((a, r) => a + r.forecast, 0)
        const diff = brought - target
        const box = 'rounded-xl bg-slate-50 p-3'
        return (
          <div className="grid gap-2 sm:grid-cols-4" data-testid="money-summary">
            <div className={box}><small className="text-slate-500">المفروض يدخّلون بالشهر (الكل)</small><p className="text-lg font-extrabold text-[#0f2040]" dir="ltr">{iqd(target)}</p></div>
            <div className={box}><small className="text-slate-500">ما أدخلوه حتى الآن</small><p className="text-lg font-extrabold" dir="ltr">{iqd(brought)} <small className="text-xs text-slate-500">({target > 0 ? Math.round(brought / target * 100) : 0}٪)</small></p></div>
            <div className={box}><small className="text-slate-500">الفرق (الباقي)</small><p className={`text-lg font-extrabold ${diff >= 0 ? 'text-emerald-700' : 'text-rose-700'}`} dir="ltr">{diff >= 0 ? '+' : '−'}{iqd(Math.abs(diff))}</p></div>
            <div className={box}><small className="text-slate-500">التوقع لآخر الشهر</small><p className={`text-lg font-extrabold ${forecast >= target ? 'text-emerald-700' : 'text-rose-700'}`} dir="ltr">{iqd(forecast)}</p></div>
          </div>
        )
      })()}
      {/* (دازاي 11-29) «كل إداري ويا شفته… هل طلّعوا الفلوس المطلوبة» */}
      {(d.shifts?.length ?? 0) > 0 && (
        <div className="space-y-2" data-testid="money-shifts">
          <h3 className="font-extrabold text-[#0f2040]">📞 الشفتات وإدارييها</h3>
          <p className="text-xs text-slate-500">يُحتسب مال الحجز لشفت المنسّق الذي ثبّته. وفي تقييم إداري الحجوزات بند «المال مقابل الهدف» = نسبة شفته هنا، ولمدير العمليات ونائبه = الشفتان معاً.</p>
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
            {d.shifts!.map((x) => {
              const ok = x.pct >= 100
              return (
                <div key={x.shift} className={`min-w-0 rounded-xl border border-slate-200 p-3 ${open[x.shift] ? 'md:col-span-2' : ''}`}>
                  <div className="flex items-center justify-between"><b className="text-[#0f2040]">{x.shift === 'MORNING' ? '☀️ الشفت الصباحي' : '🌙 الشفت المسائي'}</b>
                    <span className={`rounded-full px-2 text-xs font-bold ${ok ? 'bg-emerald-100 text-emerald-800' : x.pct >= 80 ? 'bg-amber-100 text-amber-800' : 'bg-rose-100 text-rose-800'}`}>{x.pct}٪ من المطلوب حتى الآن</span></div>
                  <div className="mt-2 grid grid-cols-3 gap-2 text-center text-sm">
                    <div><small className="block text-slate-500">المفروض بالشهر</small><b dir="ltr">{iqd(x.target)}</b><small className="block text-[10px] text-slate-400">{iqd(x.daily)} باليوم</small></div>
                    <div><small className="block text-slate-500">المطلوب حتى الآن</small><b dir="ltr">{iqd(x.dueNow)}</b></div>
                    <div><small className="block text-slate-500">طلّع</small><b dir="ltr" className={ok ? 'text-emerald-700' : 'text-rose-700'}>{iqd(x.brought)}</b><small className="block text-[10px] text-slate-400">{x.bookings} حجز</small></div>
                  </div>
                  <p className="mt-2 text-xs text-slate-600">الفرق: <b dir="ltr" className={x.brought >= x.dueNow ? 'text-emerald-700' : 'text-rose-700'}>{x.brought >= x.dueNow ? '+' : '−'}{iqd(Math.abs(x.brought - x.dueNow))}</b>
                    {x.techs > 0 && <> · فنيين الشفت ({x.techs}) دخّلوا <b dir="ltr">{iqd(x.techBrought)}</b> من <span dir="ltr">{iqd(x.techTarget)}</span></>}</p>
                  {/* (دازاي 12-06) «طلّع» بالشفاف — الحساب نفسه ما تغيّر؛ هل الشغل الداخلي ينحسب للهدف؟ قرار المالك */}
                  {x.customerTotal !== undefined && (
                    <p className="mt-1 text-xs text-slate-600" data-testid={`shift-${x.shift}-split`}>طلّع <b dir="ltr">{iqd(x.brought)}</b> = حجوزات زبائن <b dir="ltr">{iqd(x.customerTotal)}</b> + شغل داخلي <b dir="ltr">{iqd(x.internalInvoices ?? 0)}</b></p>
                  )}
                  <div className="mt-2 flex flex-wrap gap-2">
                    {([['bookings', `🧾 الحجوزات (${x.bookings})`], ['internal', `🏢 أعمال داخل الشركة (${x.internalWorks ?? 0})`]] as const).map(([v, label]) => (
                      <button key={v} type="button" aria-expanded={open[x.shift] === v}
                        onClick={() => setOpen((o) => ({ ...o, [x.shift]: o[x.shift] === v ? undefined : v }))}
                        className={`rounded-lg border px-2.5 py-1 text-xs font-bold ${open[x.shift] === v ? 'border-[#0f2040] bg-[#0f2040] text-white' : 'border-slate-300 bg-white text-[#0f2040] hover:bg-slate-50'}`}>{label}</button>
                    ))}
                  </div>
                  {x.admins.length > 0 && (
                    <table className="mt-2 w-full text-xs"><thead className="text-slate-500"><tr><th className="text-start">الإداري <small className="font-normal">(اضغط لعرض حجوزاته)</small></th><th>حجوزات ثبّتها</th><th>فواتيرها</th></tr></thead>
                      <tbody>{x.admins.map((a) => {
                        const on = adminOf[x.shift]?.id === a.employeeId
                        return (
                          <tr key={a.employeeId} className={`border-t text-center ${on ? 'bg-indigo-50' : ''}`}>
                            <td className="py-1 text-start font-bold">
                              <button type="button" className="text-start font-bold text-indigo-800 underline decoration-dotted underline-offset-2"
                                onClick={() => {
                                  setAdminOf((m) => ({ ...m, [x.shift]: on ? null : { id: a.employeeId, name: a.name } }))
                                  if (!on && !open[x.shift]) setOpen((o) => ({ ...o, [x.shift]: 'bookings' }))
                                }}>{a.name}</button>
                              {a.other && <small className="ms-1 font-normal text-slate-500" title="ثبّت حجزاً وهو ليس إداري حجوزات — فواتيره داخلة في «حصيلة» شفته">(ليس إداري حجوزات)</small>}
                            </td>
                            <td>{a.bookings}</td><td dir="ltr">{iqd(a.brought)}</td>
                          </tr>
                        )
                      })}</tbody></table>
                  )}
                  {open[x.shift] && (
                    <ShiftLists month={month} shift={x.shift} view={open[x.shift]!} admin={adminOf[x.shift] ?? null}
                      onClearAdmin={() => setAdminOf((m) => ({ ...m, [x.shift]: null }))} />
                  )}
                </div>
              )
            })}
          </div>
        </div>
      )}
      {d.rows.length === 0 ? <p className="text-sm text-slate-500">لا توجد أهداف بعد — يحدد المالك الموظفين ورواتبهم في «تكاليف الشركة والأهداف».</p> : (
        <div className="overflow-x-auto">
          <table className="w-full min-w-[820px] text-sm">
            <thead className="bg-slate-50 text-xs text-slate-600"><tr>{['#', 'الموظف', 'المطلوب إدخاله في الشهر', 'ما أدخله حتى الآن', 'الفرق (المتبقي عليه)', 'المطلوب يومياً', 'التوقع لآخر الشهر', 'أخطاء فنية', 'أصلح لغيره'].map((h) => <th key={h} className="p-2 text-center">{h}</th>)}</tr></thead>
            <tbody className="divide-y">
              {d.rows.map((r) => (
                <Fragment key={r.rank}>
                <tr className="text-center">
                  <td className="p-2 font-bold text-slate-500">{r.rank <= 3 ? ['🥇', '🥈', '🥉'][r.rank - 1] : r.rank}</td>
                  {/* (دازاي 12-06) «ولكل موظف» — الاسم يفتح فلوسه سطر سطر */}
                  <td className="p-2 text-start font-bold">
                    <button type="button" aria-expanded={emp === r.employeeId} onClick={() => setEmp((e) => e === r.employeeId ? null : r.employeeId)}
                      className="text-start font-bold text-indigo-800 underline decoration-dotted underline-offset-2">{r.name}</button>
                    {r.shift && <small className="ms-1 text-xs font-normal text-slate-500">({r.shift === 'MORNING' ? 'صباحي' : 'مسائي'})</small>}</td>
                  <td dir="ltr">{iqd(r.target)}</td>
                  <td dir="ltr">
                    <b className={r.pct >= 100 ? 'text-emerald-700' : r.pct >= 60 ? 'text-amber-700' : 'text-rose-700'}>{iqd(r.brought)}</b> <small className="text-slate-500">({r.pct}٪)</small>
                    <div className="mx-auto mt-1 h-1.5 w-24 overflow-hidden rounded-full bg-slate-100"><div className={`h-full ${r.pct >= 100 ? 'bg-emerald-500' : r.pct >= 60 ? 'bg-amber-500' : 'bg-rose-500'}`} style={{ width: `${Math.min(100, Math.max(0, r.pct))}%` }} /></div>
                  </td>
                  <td dir="ltr" className={r.brought >= r.target ? 'font-bold text-emerald-700' : 'text-rose-700'}>{r.brought >= r.target ? '+' + iqd(r.brought - r.target) : '−' + iqd(r.target - r.brought)}</td>
                  <td dir="ltr">{iqd(r.dailyNeeded || r.daily)}</td>
                  <td dir="ltr" className={r.forecast >= r.target ? 'text-emerald-700' : 'text-rose-700'}>{iqd(r.forecast)}</td>
                  <td>{r.errors > 0 ? <b className="text-rose-700">{r.errors}</b> : '—'}</td>
                  <td>{r.fixes > 0 ? <b className="text-emerald-700">{r.fixes}</b> : '—'}</td>
                </tr>
                {emp === r.employeeId && <tr><td colSpan={9} className="p-2"><EmployeeMoneyList month={month} employeeId={r.employeeId} /></td></tr>}
                </Fragment>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <p className="text-xs text-slate-400">«المطلوب إدخاله في الشهر» = راتبه + حصته من رواتب الإداريين والمصاريف (+ ربح الشركة إن حُدّد)، ويُحسب تلقائياً من «الرواتب والتكاليف والأهداف». و«ما أدخله» = حصته من فواتير حجوزاته حسب نسب «توزيع المال» (لا الفاتورة كاملة)، مع تصحيحات الأخطاء الفنية. والترتيب حسب نسبة الوصول. اضغط اسم الموظف لترى ماله سطراً سطراً.</p>
    </section>
  )
}
