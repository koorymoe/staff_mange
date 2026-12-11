import { useEffect, useState } from 'react'
import { api, type MatrixBusiness as Biz } from '../api'
import { dinarRound as iqd } from '../utils/format'
import PctWhy from '../ui/PctWhy'

// ═══ أرقام الشركة بعين ماتركس ═══

export default function MatrixBusiness() {
  const [b, setB] = useState<Biz | null>(null)
  const [err, setErr] = useState<string | null>(null)
  useEffect(() => {
    let alive = true
    api.getMatrixBusiness().then((r) => { if (alive) setB(r) }).catch((e) => { if (alive) setErr(e instanceof Error ? e.message : 'تعذر') })
    return () => { alive = false }
  }, [])
  if (err) return <p className="rounded-lg bg-red-50 p-3 text-red-600">{err}</p>
  if (!b) return <p className="text-slate-400">ماتركس يحسب الأرقام…</p>
  const max = Math.max(1, ...b.months.map((m) => m.revenue))
  // (دازاي 11-22) «افصلي فلوس الحجوزات عن المشاريع»: المقارنة على الحجوزات بس — دفعات المشاريع
  // تنسجّل بالجملة (مثل إدخال المشاريع القديمة بتشرين الأول) فتخرّب أي مقارنة.
  const proj = b.mtd.projectRevenue ?? 0, lastProj = b.mtd.lastProjectRevenue ?? 0
  const book = b.mtd.revenue - proj, lastBook = b.mtd.lastRevenue - lastProj
  const delta = lastBook > 0 ? Math.round(((book - lastBook) / lastBook) * 100) : null
  const c = b.customers
  const totalCust = c.actual + c.inquiry + c.openOnly
  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-4 text-sm">
      <h3 className="mb-3 font-extrabold text-[#0f2040]">💰 أرقام الشركة بعين ماتركس</h3>
      <div className="grid gap-3 md:grid-cols-3">
        <div className="rounded-xl bg-slate-50 p-3">
          <p className="text-xs text-slate-500">هذا الشهر حتى اليوم</p>
          <p className="text-xl font-extrabold tabular-nums">{iqd(b.mtd.revenue)}</p>
          <div className="mt-1 grid grid-cols-2 gap-2">
            <div className="rounded-lg bg-white p-2 ring-1 ring-slate-200">
              <p className="text-[11px] text-slate-500">🧾 الحجوزات ({b.mtd.bookings} حجز)</p>
              <p className="font-extrabold tabular-nums text-[#0f2040]">{iqd(book)}</p>
            </div>
            <div className="rounded-lg bg-white p-2 ring-1 ring-amber-200">
              <p className="text-[11px] text-slate-500">🏗️ دفعات المشاريع</p>
              <p className="font-extrabold tabular-nums text-amber-700">{iqd(proj)}</p>
            </div>
          </div>
          <p className="mt-1 text-xs text-slate-500">حجوزات الشهر الماضي بنفس الفترة {iqd(lastBook)}
            {delta !== null && <b className={delta >= 0 ? ' text-emerald-700' : ' text-red-700'}> ({delta >= 0 ? '+' : ''}<PctWhy title="الفرق عن الشهر الماضي (الحجوزات)" value={delta} suffix="٪"
              formula={<>({iqd(book)} هذا الشهر − {iqd(lastBook)} الشهر الماضي) ÷ {iqd(lastBook)} × ١٠٠ = <b>{delta >= 0 ? '+' : ''}{delta}٪</b></>}
              meaning={<>مقدار زيادة إيراد الحجوزات المنجزة هذا الشهر حتى اليوم أو نقصانه، مقارنةً بالأيام نفسها من الشهر الماضي. ولا تدخل دفعات المشاريع في المقارنة لأنها تُسجَّل دفعة واحدة. والموجب يعني أفضل.</>}
              source={<>الحجوزات المنجزة من جدول الحجوزات حسب تاريخ إنجازها بتوقيت بغداد، ومبلغ كل حجز الصافي — هذا الشهر {b.mtd.bookings} حجز.</>} />)</b>}</p>
        </div>
        <div className="rounded-xl bg-violet-50 p-3">
          <p className="text-xs text-violet-700">🔮 توقع نهاية الشهر</p>
          <p className="text-xl font-extrabold tabular-nums text-violet-900">{iqd(b.forecast.expected)}</p>
          {b.forecast.low != null && b.forecast.high != null && (
            <p className="text-xs font-bold text-violet-800 tabular-nums">المدى المتوقع: {iqd(b.forecast.low)} – {iqd(b.forecast.high)}</p>
          )}
          <p className="text-[11px] text-violet-800">{b.forecast.expectedJobs} حجز · {b.forecast.basis}</p>
          {b.forecast.accuracy && <p className="mt-1 rounded-lg bg-white/60 px-2 py-1 text-[11px] text-violet-900">🎯 {b.forecast.accuracy}</p>}
        </div>
        <div className="rounded-xl bg-slate-50 p-3">
          <p className="text-xs text-slate-500">الزبائن</p>
          <p className="text-sm"><b className="text-emerald-700">{c.actual}</b> فعلي (نفّذ) · <b className="text-amber-700">{c.inquiry}</b> استفسار فقط · <b>{c.openOnly}</b> حجزه مفتوح</p>
          {totalCust > 0 && <p className="text-xs text-slate-500">نسبة الفعلي <PctWhy title="نسبة الزبائن الفعليين" parts={{ numLabel: 'زبون نفّذ حجز واحد على الأقل', num: c.actual, denLabel: 'زبون (فعلي + استفسار فقط + حجزه مفتوح)', den: totalCust }} suffix="٪"
            meaning={<>من بين كل الزبائن الذين لهم حجز في النظام، كم منهم نفّذ عملاً فعلاً. والبقية: {c.inquiry} استفسروا فقط (أُرشف حجزهم دون تنفيذ) و{c.openOnly} ما زال حجزهم مفتوحاً. وترتفع عندما تتحول الاستفسارات إلى حجوزات منجزة.</>}
            source={<>جدول الزبائن مع حجوزاتهم: منجزة، أو مؤرشفة، أو مفتوحة.</>} /> · <b className="text-red-700">{c.repeat}</b> مستفسر متكرر</p>}
        </div>
      </div>
      <div className="mt-4">
        <p className="mb-1 text-xs font-bold text-slate-500">الإيراد آخر ٦ أشهر — <span className="text-[#2c4fa8]">■ الحجوزات</span> · <span className="text-amber-600">■ دفعات المشاريع</span></p>
        <div className="space-y-1">
          {b.months.map((m) => (
            <div key={m.month} className="flex items-center gap-2 text-xs">
              <span className="w-16 tabular-nums text-slate-500">{m.month}</span>
              <div className="flex h-4 flex-1 overflow-hidden rounded bg-slate-100">
                <div className="h-4 bg-[#2c4fa8]" style={{ width: `${((m.revenue - (m.projectRevenue ?? 0)) / max) * 100}%` }} />
                <div className="h-4 bg-amber-500" style={{ width: `${((m.projectRevenue ?? 0) / max) * 100}%` }} />
              </div>
              <span className="w-64 text-left tabular-nums">🧾 {iqd(m.revenue - (m.projectRevenue ?? 0))} ({m.bookings} حجز{m.invoiced < m.bookings ? `، ${m.bookings - m.invoiced} بلا فاتورة` : ''}) · 🏗️ {iqd(m.projectRevenue ?? 0)}</span>
            </div>
          ))}
          {b.months.length === 0 && <p className="text-xs text-slate-400">لا توجد حجوزات منجزة في آخر ٦ أشهر.</p>}
        </div>
      </div>
      {b.inquirers.length > 0 && (
        <div className="mt-4">
          <p className="mb-1 text-xs font-bold text-slate-500">مستفسرين متكررين (سجّلنالهم حجزين أو أكثر وما نفّذوا)</p>
          <div className="flex flex-wrap gap-1">
            {b.inquirers.map((q) => <span key={q.id} className="rounded-full bg-amber-50 px-2 py-0.5 text-xs text-amber-900">{q.name} · {q.archived} مرات · آخرها {q.lastAt}</span>)}
          </div>
        </div>
      )}
    </section>
  )
}
