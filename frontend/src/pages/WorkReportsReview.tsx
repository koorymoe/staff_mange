import { useEffect, useState } from 'react'
import { api, type WorkReport } from '../api'
import { formatCustomerCode } from '../utils/identity'
import EntityIdentity from '../components/EntityIdentity'
import { ExecutionSheetView } from '../components/ExecutionSheet'
import WorkWindowLine from '../components/WorkWindowLine'
import { asSheet } from '../utils/executionSheet'
import { useSession } from '../session'
import BookingCodeChip from '../components/BookingCodeChip'
import CustomerSignatureView from '../components/CustomerSignatureView'
import { loadFailed } from '../netErrors'
import { swallow } from '../utils/swallow'

import { notify } from '../ui/notify'
export default function WorkReportsReview() {
  const [reports, setReports] = useState<WorkReport[]>([])
  const [loading, setLoading] = useState(true)
  const [filter, setFilter] = useState<'ALL' | 'COMPLETED' | 'STOPPED'>('ALL')
  // (ع) 10-16: «تم التدقيق» حتى ما تبقى التقارير معلّكة — الافتراضي الي تنتظر
  const [review, setReview] = useState<'PENDING' | 'DONE' | 'ALL'>('PENDING')
  const { employee, permissions } = useSession()
  const canReview = employee?.role === 'ADMIN' || employee?.role === 'MONITOR'
    || (employee?.role !== 'QUALITY_ENGINEER' && (permissions.includes('monitoring') || permissions.includes('auditing')))
    || permissions.includes('mon_reports')
  const [notes, setNotes] = useState<Record<string, string>>({})
  const markReviewed = async (id: string) => {
    try {
      await api.reviewWorkReport(id, notes[id]?.trim() || undefined)
      setReports((rs) => rs.map((x) => (x.id === id ? { ...x, reviewedAt: new Date().toISOString(), reviewNote: notes[id]?.trim() || null, reviewedByName: employee?.name ?? null } : x)))
      setCounts((c) => (c ? { pending: Math.max(0, c.pending - 1), done: c.done + 1 } : c))
    } catch (e) { notify(e instanceof Error ? e.message : 'تعذر') }
  }

  // (دازاي 10-28) «دققت ٢ اختفن، حدثت رجعن ٢٠٠»: العرض لحد ٢٠٠، فكل تبويب يجيب نوعه
  // من الخادم، والعداد هو العدد الحقيقي مو عدد المعروض.
  const [counts, setCounts] = useState<{ pending: number; done: number } | null>(null)
  // 🔎 البحث بكود الحجز (دازاي 10-31): «تقرير B964 ماموجود — شلون أعرف دز تقرير لو لا؟»
  const [code, setCode] = useState('')
  const [found, setFound] = useState<Awaited<ReturnType<typeof api.getWorkReportsByBooking>> | null>(null)
  const [searching, setSearching] = useState(false)
  const [searchErr, setSearchErr] = useState('')
  const search = async () => {
    if (!code.trim()) return
    setSearching(true); setSearchErr('')
    try { setFound(await api.getWorkReportsByBooking(code.trim())) }
    catch (e) { setSearchErr(e instanceof Error ? e.message : 'تعذر البحث') }
    finally { setSearching(false) }
  }
  const clearSearch = () => { setFound(null); setCode(''); setSearchErr('') }
  const [reload, setReload] = useState(0)
  useEffect(() => {
    let alive = true
    api.getWorkReports(undefined, review)
      .then((rs) => { if (alive) setReports(rs) })
      .catch(loadFailed)
      .finally(() => { if (alive) setLoading(false) })
    if (canReview) api.getWorkReportCounts().then((c) => { if (alive) setCounts(c) }).catch(swallow)
    return () => { alive = false }
  }, [review, reload, canReview])

  const pendingCount = counts?.pending ?? reports.filter((r) => !r.reviewedAt).length
  const shownPending = reports.filter((r) => !r.reviewedAt).length
  const filtered = found ? found.reports : (filter === 'ALL' ? reports : reports.filter((r) => r.workStatus === filter))
    .filter((r) => review === 'ALL' || (review === 'PENDING' ? !r.reviewedAt : !!r.reviewedAt))

  return (
    <div dir="rtl" className="space-y-6">
      <div>
        <h2 className="text-2xl font-bold text-brand-900">تقارير العمل — مراجعة</h2>
        <p className="mt-1 text-slate-500">كل التقارير التي يرسلها الفنيون عن الحجوزات التي عملوا عليها</p>
      </div>
      {/* (بلاغ #24 — أمير 11-08: «اكو وقت لنزول التقييم؟ ليش يحسب تأخير؟») */}
      <p className="rounded-xl border border-amber-200 bg-amber-50 p-3 text-sm leading-7 text-amber-900">
        ⏰ <b>موعد التقييم:</b> يُقيَّم كل كادر <b>في يوم إنجاز حجزه نفسه</b> (حتى ١٢ ليلاً بتوقيت بغداد). وما يفوت يظهر غداً «واجباً فائتاً»:
        تُقفل الشاشات حتى تكتب السبب وتعوّض، ويُسجَّل تأخير. والتقييم نفسه بأي ترتيب — المهم أن يكتمل في اليوم.
      </p>

      <div className="flex flex-wrap gap-2">
        {([
          { key: 'PENDING', label: `⏳ تنتظر التدقيق (${pendingCount})` },
          { key: 'DONE', label: `✅ متدقّقة${counts ? ` (${counts.done})` : ''}` },
          { key: 'ALL', label: 'كل التقارير' },
        ] as const).map((t) => (
          <button key={t.key} onClick={() => { if (t.key !== review) { setLoading(true); setReview(t.key) } }}
            className={`rounded-lg px-4 py-2 text-sm font-bold ${review === t.key ? 'bg-[#0f2040] text-white' : 'border border-slate-200 bg-white text-slate-600'}`}>
            {t.label}
          </button>
        ))}
      </div>
      <div className="flex gap-2">
        {([
          { key: 'ALL', label: 'الكل' },
          { key: 'COMPLETED', label: 'مكتملة' },
          { key: 'STOPPED', label: 'متوقفة' },
        ] as const).map((t) => (
          <button
            key={t.key}
            onClick={() => setFilter(t.key)}
            className={`rounded-lg px-4 py-2 text-sm font-bold transition-colors ${filter === t.key ? 'bg-[#0f2040] text-white' : 'bg-white text-slate-600 border border-slate-200 hover:bg-slate-50'}`}
          >
            {t.label}
          </button>
        ))}
      </div>

      <form onSubmit={(e) => { e.preventDefault(); void search() }} className="flex flex-wrap items-center gap-2 rounded-xl border border-slate-200 bg-white p-3">
        <label className="text-sm font-bold text-slate-700">🔎 بحث بكود الحجز</label>
        <input value={code} onChange={(e) => setCode(e.target.value)} dir="ltr" placeholder="B964"
          className="w-36 rounded-lg border border-slate-300 px-3 py-1.5 text-sm uppercase" />
        <button type="submit" disabled={searching || !code.trim()} className="rounded-lg bg-[#0f2040] px-4 py-1.5 text-sm font-bold text-white disabled:opacity-50">{searching ? '…' : 'ابحث'}</button>
        {found && <button type="button" onClick={clearSearch} className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm">رجوع لكل التقارير</button>}
        {searchErr && <span className="text-sm text-red-700">{searchErr}</span>}
      </form>
      {found && (
        !found.booking ? (
          <p className="rounded-xl bg-slate-100 px-4 py-3 text-sm font-bold text-slate-700">لا يوجد حجز بهذا الرمز.</p>
        ) : found.reports.length === 0 ? (
          <p className="rounded-xl bg-red-50 px-4 py-3 text-sm font-bold text-red-800">
            ❌ الحجز {found.booking.code} لم يُرسَل له تقرير عمل حتى الآن
            {found.booking.leaderName ? ` — المسؤول عن ورقه: ${found.booking.leaderName}` : ''}
            {found.booking.completedAt ? ` · انجز ${new Date(found.booking.completedAt).toLocaleString('ar-IQ')}` : ' · الحجز بعده ما مكتمل'}
          </p>
        ) : (
          <p className="rounded-xl bg-emerald-50 px-4 py-3 text-sm font-bold text-emerald-800">
            ✅ الحجز {found.booking.code} إله {found.reports.length} تقرير عمل — آخر واحد انرسل {new Date(found.reports[0].createdAt).toLocaleString('ar-IQ')}
            {found.reports[0].reviewedAt ? ' (متدقّق)' : ' (ينتظر التدقيق)'}. التفاصيل تحت.
          </p>
        )
      )}
      {loading && !found && <p className="text-slate-400">جاري التحميل…</p>}
      {review === 'PENDING' && counts && counts.pending > shownPending && (
        <div className="flex flex-wrap items-center gap-3 rounded-xl bg-amber-50 px-4 py-2 text-sm text-amber-900">
          <span>يعرض {shownPending} من {counts.pending} — الأقدم أولاً. وعند تدقيقها تظهر التالية.</span>
          {shownPending === 0 && (
            <button type="button" onClick={() => { setLoading(true); setReload((n) => n + 1) }}
              className="rounded-lg bg-amber-600 px-3 py-1 font-bold text-white">اعرض التالية</button>
          )}
        </div>
      )}

      {/* (ع) 10-16: «اريد فاصلة توضحلي بين تقرير وتقرير» — كل تقرير بإطار ملوّن
          وشريط فوكه برقمه، وفراغ واضح بين التقارير */}
      <div className="space-y-8">
        {filtered.map((r, idx) => (
          <div key={r.id} className="overflow-hidden rounded-2xl border-2 border-[#2c5aad] bg-white shadow-md">
            <div className="flex items-center justify-between bg-[#0f2040] px-5 py-2 text-sm font-extrabold text-white">
              <span>📄 تقرير {idx + 1} من {filtered.length}</span>
              <span className="font-mono">{r.booking?.code}</span>
            </div>
            <div className="p-5">
              {r.bookingId && <div className="mb-3"><WorkWindowLine bookingId={r.bookingId} /></div>}
              {r.bookingId && <div className="mb-3"><CustomerSignatureView bookingId={r.bookingId} /></div>}
              {r.reviewedAt ? (
                <p className="mb-3 rounded-lg bg-emerald-50 px-3 py-1.5 text-xs font-bold text-emerald-800">
                  ✅ تم التدقيق{r.reviewedByName ? ` — ${r.reviewedByName}` : ''} · {new Date(r.reviewedAt).toLocaleString('ar-IQ', { timeZone: 'Asia/Baghdad' })}{r.reviewNote ? ` · ${r.reviewNote}` : ''}
                </p>
              ) : canReview && (
                <div className="mb-3 flex flex-wrap gap-2 rounded-lg border border-dashed border-emerald-300 bg-emerald-50/50 p-2">
                  <input value={notes[r.id] ?? ''} onChange={(e) => setNotes({ ...notes, [r.id]: e.target.value })} placeholder="ملاحظة التدقيق (اختياري)"
                    className="min-w-0 flex-1 rounded-lg border border-slate-300 bg-white px-2 py-1 text-sm" />
                  <button type="button" onClick={() => markReviewed(r.id)} className="rounded-lg bg-emerald-600 px-4 py-1 text-sm font-bold text-white">✅ تم التدقيق</button>
                </div>
              )}
            <div className="flex items-center justify-between">
              <div>
                <span className="font-mono font-bold text-brand-700"><BookingCodeChip code={r.booking?.code} /></span>
                <span className="mr-2 text-sm text-slate-500">{r.booking?.customerName}</span>
                {/* رقم هاتف الزبون — حتى مهندس الجودة يتصل مباشرة من التقرير */}
                {r.booking?.customerPhone && (
                  <a href={`tel:${r.booking.customerPhone}`} dir="ltr"
                    className="mr-2 inline-block rounded-lg bg-emerald-50 px-2.5 py-1 text-sm font-medium text-emerald-700 hover:bg-emerald-100">
                    📞 {r.booking.customerPhone}
                  </a>
                )}
              </div>
              <span className={`rounded-full px-2 py-1 text-xs font-bold ${r.workStatus === 'COMPLETED' ? 'bg-emerald-100 text-emerald-700' : 'bg-amber-100 text-amber-700'}`}>
                {r.workStatus === 'COMPLETED' ? 'تم الإنجاز' : 'توقف العمل'}
              </span>
            </div>
            {/* هوية كاملة: التقرير كان يقول كود الحجز والزبون بس */}
            <EntityIdentity
              fields={{
                bookingCode: r.booking?.code,
                customerCode: formatCustomerCode(r.booking),
                customerName: r.booking?.customerName,
                customerPhone: r.booking?.customerPhone || undefined,
                address: r.booking?.address || undefined,
                leaderName: r.booking?.leaderName || undefined,
              }}
              variant="full"
              className="mt-2"
            />
            <p className="mt-1 text-xs text-slate-400">
              الفني: {r.employee?.name || '-'} · {new Date(r.createdAt).toLocaleString('ar-IQ')}
            </p>

            {/* (ع 10-16) التقرير بنموذج المشرف الأصلي — نفس ترتيب ومدخلات الليدر */}
            {asSheet(r.sheet) ? (
              <div className="mt-3"><ExecutionSheetView sheet={asSheet(r.sheet)!} /></div>
            ) : r.workStatus === 'COMPLETED' ? (
              <div className="mt-3 space-y-2 text-sm">
                <p><span className="text-slate-500">الأحداث: </span>{r.events || '-'}</p>
                {r.extraRequests && <p><span className="text-slate-500">طلبات الزبون: </span>{r.extraRequests}</p>}
                <div className="flex gap-4 text-xs">
                  <span className={r.cleanedSite ? 'text-emerald-600' : 'text-red-500'}>{r.cleanedSite ? '✓' : '✗'} تنظيف المكان</span>
                  <span className={r.gaveInfo ? 'text-emerald-600' : 'text-red-500'}>{r.gaveInfo ? '✓' : '✗'} إعطاء المعلومات</span>
                  <span className={r.tookPhotos ? 'text-emerald-600' : 'text-red-500'}>{r.tookPhotos ? '✓' : '✗'} تصوير العمل</span>
                </div>
                {r.notes && <p><span className="text-slate-500">ملاحظات: </span>{r.notes}</p>}
              </div>
            ) : (
              <div className="mt-3 space-y-2 text-sm">
                <p><span className="text-slate-500">سبب التوقف: </span>{r.stopReason || '-'}</p>
                {r.notes && <p><span className="text-slate-500">ملاحظات: </span>{r.notes}</p>}
              </div>
            )}
            </div>
          </div>
        ))}
        {!loading && filtered.length === 0 && (
          <div className="rounded-xl border border-white bg-white p-10 text-center text-slate-400 shadow-[0_4px_20px_rgba(15,32,64,0.06)]">
            لا توجد تقارير
          </div>
        )}
      </div>
    </div>
  )
}
