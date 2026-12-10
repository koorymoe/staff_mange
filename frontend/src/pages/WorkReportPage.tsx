import { paperworkOnManager } from '../utils/paperworkOnManager'
import { amBookingLeader, canListInternalBookings } from '../utils/bookingPaperwork'
import { useSearchParams } from 'react-router-dom'
import { useEffect, useState } from 'react'
import { api, type Booking, type WorkReport } from '../api'
import { useSession } from '../session'
import EntityIdentity from '../components/EntityIdentity'
import BookingCodeChip from '../components/BookingCodeChip'
import { ExecutionSheetForm } from '../components/ExecutionSheet'
import SignaturePad from '../components/SignaturePad'
import { emptySheet, sheetMissing, PROJECT_STATUS, type ExecutionSheetData } from '../utils/executionSheet'

import { notify } from '../ui/notify'
import { fmtDate } from '../utils/date'
export default function WorkReportPage() {
  const { employee: currentUser, permissions } = useSession()
  // «فواتير وتقارير الجي بي اس/الداش كام»: صاحب الصلاحية يسوي تقرير
  // حجوزات نوع خدمته حتى لو ما طلع بيها.
  const serviceKinds = [
    ...(permissions.includes('invoice_gps') ? ['GPS' as const] : []),
    ...(permissions.includes('invoice_dashcam') ? ['DASHCAM' as const] : []),
  ]
  const serviceKindsKey = serviceKinds.join(',')
  const [bookings, setBookings] = useState<Booking[]>([])
  const [completedToday, setCompletedToday] = useState<Booking[]>([])
  const [reportedBookingIds, setReportedBookingIds] = useState<Set<string>>(new Set())
  // تقاريري — نحتفظ بيها كاملة حتى نحسب أرقام اليوم والأسبوع
  const [myReports, setMyReports] = useState<WorkReport[]>([])
  const [tab, setTab] = useState<'pending' | 'running' | 'done'>('pending')
  // ⚠️ الوقت ينثبت مرة وحدة بفتح الشاشة: قراءة الساعة أثناء الرندر
  // تخلي النتيجة تتغيّر بلا سبب والأرقام تنط قدام الموظف. وفوق هنا
  // مو تحت — الخطّافات لازم تنستدعى قبل أي return مبكر.
  const [{ todayKey, weekAgo }] = useState(() => ({
    todayKey: new Date().toDateString(),
    weekAgo: Date.now() - 7 * 24 * 60 * 60 * 1000,
  }))
  const [search, setSearch] = useState('')
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [focusParams] = useSearchParams()
  const focusId = focusParams.get('bookingId') || ''
  const [expandedId, setExpandedId] = useState<string | null>(focusId || null)
  const [submitting, setSubmitting] = useState(false)

  const load = () => {
    if (!currentUser) return
    Promise.all([
      api.getBookings({ status: 'IN_PROGRESS' }),
      // بدون قيد تاريخ اليوم — حتى الحجز المنجز من كم يوم ونسى الموظف يسوي
      // تقريره يضل يطلع هنا لين يسويه، مو يختفي بس لأن اليوم تغيّر.
      // (12-02 «النظام بطيء») حجوزاته هو بس — قبل المدير چان يسحب كل منجز الشركة (٣٢٥٣ حجز، ١٧ م.ب)
      // وبعدين يفلترها «isMine». والداخلي الجاي من الطابور (?bookingId=) ينجاب من قائمة الداخلي.
      api.getBookings({ assignedTo: 'me' }).then(async (list) => {
        const done = list.filter((b) => b.status === 'COMPLETED' || b.status === 'PARTIAL')
        // (12-04 بلاغ #69) قائمة الداخلي لصاحب صلاحيتها بس — ٤٠٣ من مسار محروس مخالفة تقرّب قفل الحساب
        if (focusId && !done.some((b) => b.id === focusId) && canListInternalBookings(currentUser?.role, permissions)) {
          const f = (await api.getInternalBookings('COMPLETED').catch(() => [] as Booking[])).find((b) => b.id === focusId)
          if (f) done.push(f)
        }
        return done
      }),
      api.getWorkReports(currentUser.id),
      Promise.all(serviceKinds.map((k) => api.getServicePaperwork(k).catch(() => [] as Booking[]))),
    ])
      .then(([inProgress, completed, myReports, serviceLists]) => {
        // (12-04 بلاغ #69) وليدر الحجز بالتعريف الموحّد (ليدر مهمته) — نفس سؤال «مهامي»
        const isMine = (b: Booking) =>
          b.assignments.some((a) => a.employee.id === currentUser.id) ||
          b.projectSupervisor?.id === currentUser.id ||
          amBookingLeader(b, currentUser.id)
        setBookings(inProgress.filter(isMine))
        // قرار (ع) 10-07: الإداري يسوي تقرير العمل الداخلي — يجي من طابوره بـ?bookingId=.
        // (دازاي 11-21) حجز جي بي اس/داش كام: الورق على مسؤول الخدمة — ما يطلع للفني/الليدر
        // (چان يطلعله «رفع التقرير» وهو ما يگدر يسويه). يوصل لمسؤول الخدمة من قائمة خدمته.
        const mine = completed.filter((b) => !paperworkOnManager(b) && (isMine(b) || (b.id === focusId && b.bookingType === 'INTERNAL')))
        const seen = new Set(mine.map((b) => b.id))
        const service = serviceLists.flat().filter((b) => !b.hasReport && !seen.has(b.id) && seen.add(b.id))
        setCompletedToday([...mine, ...service])
        setMyReports(myReports)
        setReportedBookingIds(new Set(myReports.map((r) => r.bookingId)))
      })
      .catch((e) => setError(e.message))
      .finally(() => setLoading(false))
  }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  useEffect(load, [currentUser, serviceKindsKey])


  // (ع 10-16) التقرير بنموذج المشرف الأصلي — والأعمدة القديمة تتعبّى منه
  const [sheets, setSheets] = useState<Record<string, ExecutionSheetData>>({})
  const getSheet = (b: Booking) => sheets[b.id] ?? emptySheet(b)
  // (ع) 11-07: توقيع الزبون عند التسليم — اختياري، وينحفظ بعد ما ينجح التقرير
  const [sigs, setSigs] = useState<Record<string, { name: string; png: string | null }>>({})
  const handleSheetSubmit = async (b: Booking) => {
    const sh = getSheet(b)
    const miss = sheetMissing(sh)
    if (miss) { notify(miss); return }
    const stopped = sh.data.projectStatus === PROJECT_STATUS[2]
    const has = (k: keyof ExecutionSheetData['checks']) => sh.checks[k]
    setSubmitting(true)
    try {
      await api.createWorkReport({
        bookingId: b.id,
        workStatus: stopped ? 'STOPPED' : 'COMPLETED',
        events: sh.data.obstacles || sh.data.projectStatus,
        extraRequests: sh.data.extras || undefined,
        cleanedSite: has('cleaned'),
        gaveInfo: has('explained'),
        tookPhotos: has('photosDevices') || has('photosWiring') || has('photosController'),
        stopReason: stopped ? sh.data.obstacles : undefined,
        // (11-15) ملاحظات الليدر تنحفظ ويا الورقة، وتنضاف للملاحظات حتى تبين بكل مكان يقرا التقرير
        notes: [sh.suggestion && `اقتراح الزبون: ${sh.suggestion}`, sh.leaderNotes?.trim() && `ملاحظات الليدر: ${sh.leaderNotes.trim()}`].filter(Boolean).join(' · ') || undefined,
        sheet: sh,
      })
      const sig = sigs[b.id]
      let sigErr = ''
      if (sig?.png) {
        try { await api.saveCustomerSignature(b.id, sig.name.trim() || b.customer?.name || 'الزبون', sig.png) }
        catch (e) { sigErr = e instanceof Error ? e.message : 'تعذر' }
      }
      setSigs((p) => { const n = { ...p }; delete n[b.id]; return n })
      setExpandedId(null)
      setSheets((p) => { const n = { ...p }; delete n[b.id]; return n })
      setReportedBookingIds((prev) => new Set(prev).add(b.id))
      load()
      notify(sigErr ? `تم إرسال التقرير ✓ لكن التوقيع لم يُحفظ: ${sigErr}` : 'تم إرسال التقرير بنجاح ✓', 'success')
    } catch (e) {
      notify(e instanceof Error ? e.message : 'تعذر إرسال التقرير')
    } finally {
      setSubmitting(false)
    }
  }

  const handleToggle = (id: string) => {
    setExpandedId(expandedId === id ? null : id)
  }


  if (loading) return <p className="mt-6 text-slate-400">جاري التحميل…</p>
  if (error)
    return (
      <p className="mt-6 rounded-lg bg-red-50 p-4 text-red-600">
        تعذر الاتصال بالخادم: {error}
      </p>
    )

  const needsReportToday = completedToday.filter((b) => !reportedBookingIds.has(b.id))

  const renderCard = (booking: Booking) => {
    const expanded = expandedId === booking.id

    return (
      <div
        key={booking.id}
        className="rounded-2xl border border-white bg-white shadow-[0_4px_20px_rgba(15,32,64,0.06)] overflow-hidden"
      >
              {/* Booking header */}
              {/* ⚠️ متجاوب بقصد: الفني يفتح هاي الشاشة **من الموبايل وهو
                  بالميدان**، مو من كمبيوتر بالمكتب. الصف الأفقي ينضغط
                  ويصير غير مقروء على شاشة ٦ إنچ — فينكسر لأعمدة، والزر
                  يصير بعرض الشاشة كاملة حتى ينضغط بالإبهام. */}
              <div className="flex flex-col gap-3 p-4 sm:flex-row sm:items-center sm:justify-between sm:p-5">
                <div className="flex items-center gap-3 sm:gap-4">
                  <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl bg-brand-50 text-base font-bold text-brand-700 sm:h-12 sm:w-12 sm:text-lg">
                    {booking.sequenceNumber || '#'}
                  </div>
                  <div className="min-w-0">
                    <p className="font-mono text-sm font-black text-brand-900 sm:text-base"><BookingCodeChip code={booking.code} /></p>
                    <p className="truncate text-xs text-slate-500 sm:text-sm">{booking.customer?.name}</p>
                    {booking.customer?.phone && (
                      <a href={`tel:${booking.customer.phone}`} className="text-[11px] font-bold text-brand-700 underline sm:hidden">
                        📞 {booking.customer.phone}
                      </a>
                    )}
                  </div>
                </div>
                <div className="hidden md:block">
                  {/* الفني يكتب تقرير عن حجز — لازم يشوف لمنو ومنو الليدر
                      المسؤول قبل ما يوقّع على «تم الإنجاز». */}
                  <EntityIdentity booking={booking} />
                </div>
                <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:gap-4">
                  <div className="flex flex-wrap gap-x-4 gap-y-1 text-[11px] text-slate-500 sm:block sm:text-left sm:text-xs">
                    <span className="sm:block sm:text-sm">🔧 {booking.service?.name || '—'}</span>
                    <span className="sm:block sm:text-xs sm:text-slate-400">
                      📅 {booking.scheduledAt ? new Date(booking.scheduledAt).toLocaleDateString('ar-IQ') : '—'}
                    </span>
                  </div>
                  <button
                    onClick={() => handleToggle(booking.id)}
                    className={`w-full shrink-0 rounded-xl px-5 py-3 text-sm font-bold text-white shadow transition-all sm:w-auto sm:py-2.5 ${
                      expanded
                        ? 'bg-slate-400 hover:bg-slate-500'
                        : 'bg-gradient-to-l from-brand-500 to-brand-800 hover:shadow-lg hover:shadow-brand-900/30'
                    }`}
                  >
                    {expanded ? 'إغلاق' : '📤 رفع التقرير'}
                  </button>
                </div>
              </div>

              {/* Report form */}
              {expanded && (
                <div className="border-t border-slate-100 p-5">
                  {/* (ع 10-16) نموذج «تقرير تنفيذ المشروع» الأصلي — نفس الي يشوفه المراقب */}
                  <ExecutionSheetForm value={getSheet(booking)} onChange={(v) => setSheets((p) => ({ ...p, [booking.id]: v }))} />
                  {/* (ع) 11-07: ✍️ توقيع الزبون — «استلمت الشغل ومنظومتي تشتغل» */}
                  <div className="mt-5 space-y-2 rounded-2xl border border-slate-200 p-4">
                    <p className="text-sm font-extrabold text-brand-900">✍️ توقيع الزبون عند التسليم <span className="font-normal text-slate-400">(اختياري)</span></p>
                    <p className="text-xs text-slate-500">اطلب من الزبون التوقيع: «استلمت العمل ومنظومتي تعمل». يحميك ذلك إن وقع أي خلاف لاحقاً.</p>
                    <input
                      value={sigs[booking.id]?.name ?? ''}
                      onChange={(e) => setSigs((p) => ({ ...p, [booking.id]: { name: e.target.value, png: p[booking.id]?.png ?? null } }))}
                      placeholder={`اسم الموقّع${booking.customer?.name ? ` (مثلاً ${booking.customer.name})` : ''}`}
                      className="w-full rounded-lg border border-slate-200 p-2 text-sm"
                    />
                    <SignaturePad onChange={(png) => setSigs((p) => ({ ...p, [booking.id]: { name: p[booking.id]?.name ?? '', png } }))} />
                  </div>
                  <div className="mt-5">
                    <button
                      onClick={() => handleSheetSubmit(booking)}
                      disabled={submitting}
                      className="w-full rounded-xl bg-gradient-to-l from-brand-500 to-brand-800 px-6 py-3.5 font-bold text-white shadow-md shadow-brand-900/20 transition-all hover:shadow-lg hover:shadow-brand-900/30 disabled:opacity-50"
                    >
                      {submitting ? 'جاري الإرسال...' : '📤 ارسال البيانات'}
                    </button>
                  </div>
                </div>
              )}
      </div>
    )
  }

  // ═══ الأرقام + الفلاتر ═══
  //
  // ⚠️ الأرقام كلها حقيقية من بيانات الموظف. التصميم كان بيه «قيد
  // المراجعة» — وهاي حالة **ما موجودة بالنظام**: التقرير ينرفع
  // وخلص، ماكو دورة مراجعة ولا حالة تتغيّر. فحطينا محلها رقم يفيد
  // فعلاً (تقارير الأسبوع). عرض رقم لحالة ما تنوجد يخلي الموظف
  // ينتظر مراجعة ما راح تجي.
  const reportedToday = myReports.filter(r => new Date(r.createdAt).toDateString() === todayKey).length
  const reportedThisWeek = myReports.filter(r => new Date(r.createdAt).getTime() >= weekAgo).length

  const matches = (b: Booking) => {
    const q = search.trim()
    if (!q) return true
    return `${b.code} ${b.customer?.name ?? ''}`.includes(q)
  }
  const pendingList = needsReportToday.filter(matches)
  // (بلاغ #51 — 11-19) «مرفوعة» من تقاريره نفسها (كلها، الأحدث أول) — قبل چانت من الحجوزات
  // المنجزة المسندة إله بس، فالقديمة وتقارير حجوزات الخدمة ما چانت تبين.
  const doneList = [...myReports]
    .sort((a, b) => b.createdAt.localeCompare(a.createdAt))
    .filter((r) => { const q = search.trim(); return !q || `${r.booking?.code ?? ''} ${r.booking?.customerName ?? ''}`.includes(q) })
  const runningList = bookings.filter(matches)

  return (
    <div dir="rtl" className="space-y-4 sm:space-y-5">
      {/* ═══ العنوان ═══ */}
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="flex items-center gap-3">
          <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-sky-50 text-lg sm:h-11 sm:w-11 sm:text-xl">📄</span>
          <div className="min-w-0">
            <h2 className="text-xl font-black text-[#0f2040] sm:text-2xl">📝 تقرير خدمة</h2>
            <p className="text-[11px] text-slate-500 sm:text-xs">ارفع تقرير الحجوزات المنجزة وتابع ما ينتظر الرفع</p>
          </div>
        </div>
        <p className="rounded-xl border border-sky-200 bg-sky-50 px-3 py-2 text-[10px] leading-relaxed text-sky-800 sm:text-[11px]">
          ℹ️ <b>معلومة:</b> يترفع تقرير منفصل لكل حجز بعد الإنجاز
        </p>
      </div>

      {/* ═══ الأرقام — ٢×٢ بالموبايل و٤ بالشاشة الكبيرة ═══ */}
      <div className="grid grid-cols-2 gap-2.5 lg:grid-cols-4 sm:gap-3">
        <ReportStat icon="⏳" label="بانتظار الرفع" value={needsReportToday.length} tone="amber" unit="حجز" />
        <ReportStat icon="📤" label="تم الرفع اليوم" value={reportedToday} tone="sky" unit="تقرير" />
        <ReportStat icon="📅" label="تقارير الأسبوع" value={reportedThisWeek} tone="violet" unit="تقرير" />
        <ReportStat icon="✅" label="إجمالي تقاريري" value={myReports.length} tone="emerald" unit="تقرير" />
      </div>

      {/* ═══ الفلاتر ═══ */}
      <div className="flex flex-wrap items-center gap-2">
        <div className="flex flex-wrap gap-1.5">
          {([
            { k: 'pending', label: `بانتظار الرفع (${pendingList.length})` },
            { k: 'running', label: `جارية (${runningList.length})` },
            { k: 'done', label: `مرفوعة (${doneList.length})` },
          ] as const).map(t => (
            <button
              key={t.k}
              onClick={() => setTab(t.k)}
              className={`rounded-lg px-3 py-2 text-[11px] font-bold transition sm:text-xs ${
                tab === t.k ? 'bg-[#2c5aad] text-white shadow-md' : 'border border-slate-300 bg-white text-slate-600 hover:bg-slate-50'
              }`}
            >
              {t.label}
            </button>
          ))}
        </div>
        <input
          value={search}
          onChange={(e) => setSearch(e.target.value)}
          placeholder="🔍 ابحث برقم الحجز أو اسم العميل"
          className="min-w-[180px] flex-1 rounded-lg border border-slate-300 px-3 py-2 text-xs outline-none focus:border-sky-500"
        />
      </div>

      {/* ═══ القوائم ═══ */}
      {tab === 'pending' && (
        pendingList.length === 0
          ? <EmptyBox text="ما عندك حجوزات منجزة تحتاج تقرير — ممتاز!" icon="🎉" />
          : <div className="space-y-3">{pendingList.map(renderCard)}</div>
      )}

      {tab === 'running' && (
        runningList.length === 0
          ? <EmptyBox text="لا توجد حجوزات جارية مسندة إليك حالياً" icon="🚧" />
          : <div className="space-y-3">{runningList.map(renderCard)}</div>
      )}

      {tab === 'done' && (
        doneList.length === 0
          ? <EmptyBox text="لا توجد تقارير مرفوعة بعد" icon="📄" />
          : <div className="space-y-2">
              {doneList.map((r) => (
                <div key={r.id} className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-emerald-200 bg-emerald-50 px-4 py-3">
                  <div className="min-w-0">
                    <p className="font-mono text-sm font-black text-emerald-900">{r.booking?.code ? <BookingCodeChip code={r.booking.code} /> : '—'}</p>
                    <p className="truncate text-xs text-emerald-700">{r.booking?.customerName} · {fmtDate(r.createdAt)}</p>
                  </div>
                  <span className="rounded-full bg-emerald-100 px-3 py-1 text-[11px] font-bold text-emerald-700">{r.workStatus === 'STOPPED' ? '⏸ تقرير توقف' : '✅ انرفع التقرير'}</span>
                </div>
              ))}
            </div>
      )}
    </div>
  )
}

/* ───── بطاقة رقم ───── */

function ReportStat({ icon, label, value, tone, unit }: {
  icon: string; label: string; value: number; unit: string
  tone: 'amber' | 'sky' | 'violet' | 'emerald'
}) {
  const tones: Record<string, { t: string; b: string }> = {
    amber:   { t: 'text-amber-700',   b: 'bg-amber-50' },
    sky:     { t: 'text-sky-700',     b: 'bg-sky-50' },
    violet:  { t: 'text-violet-700',  b: 'bg-violet-50' },
    emerald: { t: 'text-emerald-700', b: 'bg-emerald-50' },
  }
  // الصفر ما ينلوّن: «٠ بانتظار الرفع» خبر زين مو تحذير
  const c = value > 0 ? tones[tone] : { t: 'text-slate-500', b: 'bg-slate-100' }
  return (
    <div className="rounded-2xl border border-slate-200 bg-white p-3 shadow-sm sm:p-4">
      <div className="flex items-start justify-between gap-1.5">
        <p className="text-[10px] font-medium leading-tight text-slate-500 sm:text-[11px]">{label}</p>
        <span className={`flex h-7 w-7 shrink-0 items-center justify-center rounded-lg text-xs sm:h-8 sm:w-8 sm:text-sm ${c.b}`}>{icon}</span>
      </div>
      <p className={`mt-1 text-xl font-black sm:text-2xl ${c.t}`}>{value}</p>
      <p className="text-[9px] text-slate-400 sm:text-[10px]">{unit}</p>
    </div>
  )
}

function EmptyBox({ text, icon }: { text: string; icon: string }) {
  return (
    <div className="rounded-2xl border border-slate-200 bg-white p-8 text-center">
      <p className="text-3xl">{icon}</p>
      <p className="mt-2 text-sm font-bold text-slate-500">{text}</p>
    </div>
  )
}
