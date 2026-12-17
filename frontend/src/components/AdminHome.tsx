import MatrixChat from './MatrixChat'
import { thisPeriod } from '../utils/format'
import { useEffect, useMemo, useState, type ReactNode, Suspense } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import {
  api,
  type AiSignal,
  type EmployeeDailyAttendanceSummary,
  type FinanceSummary,
  type InternalWorksReport,
  type NewEmployeeCurve,
  type StockForecast,
  type TechnicianKpi,
  type TodayPulse,
} from '../api'
import TodayBoard from './TodayBoard'
import ActionsTable from './ActionsTable'
import MatrixOrders from './MatrixOrders'
import ReplacementSuggestionsPanel from './ReplacementSuggestionsPanel'
import { pollVisible } from '../utils/poll'
import { drillTo } from '../utils/drill'
import StatCard from '../ui/StatCard'
import { roleLabel } from '../roleLabels'
import { num as fmt, dinarK as money } from '../utils/format'
import { askInput } from '../ui/dialogs'
import { lazyRetry } from '../utils/staleReload'

import { notify } from '../ui/notify'
// (11-04 — ٧ك) مركز قيادة ماتركس يتحمّل لمن تفتح لوحته بس
const MatrixCommandCenter = lazyRetry(() => import('./MatrixCommandCenter'))
const AiSuggestionsPage = lazyRetry(() => import('../pages/AiSuggestionsPage'))

// ═══ رئيسية مدير النظام: لوحتين ═══
//
// (ع): «مدير النظام ميريد خانة اسمها الرئيسية — يريد الواجهة تنقسم
// لوحتين». «المتابعة» يشوف بيها كل شي يحتاج مراقبة، و«الإجراءات» كل
// شي ينتظر قراره هو.
//
// 🌳 والذكاء «عروق الشجرة»: أحكام ماتركس تنعرض جوّا لوحة المتابعة نفسها
// يمّ أرقام الموظفين، مو بشاشة معزولة لازم يتذكر يفتحها.
//
// ⚠️ كل قسم يجيب بياناته لحاله ويفشل لحاله: لو مسار وحد تعطّل، باقي
// اللوحة تبقى تشتغل، والقسم يگول «ما وصل» بدل رقم صفر يكذب.

type Board = 'follow' | 'actions' | 'matrix'
// (دازاي 12-11) داخل ماتركس: القيادة، والدردشة، واقتراحات الذكاء.
type MatrixView = 'command' | 'chat' | 'ideas'

// قرار (ع) 10-09: المبالغ تقريبية لأقرب ألف — بلا كسور مثل ٨٣٢
const monthKey = thisPeriod // (11-27) فترة الشركة ٢٦ ← ٢٥

const SEVERITY: Record<string, { label: string; rank: number; cls: string }> = {
  CRITICAL: { label: 'حرج', rank: 4, cls: 'bg-red-100 text-red-700' },
  WARN: { label: 'تنبيه', rank: 3, cls: 'bg-amber-100 text-amber-800' },
  WATCH: { label: 'مراقبة', rank: 2, cls: 'bg-sky-100 text-sky-700' },
  INFO: { label: 'معلومة', rank: 1, cls: 'bg-slate-100 text-slate-600' },
}

function useLoad<T>(fn: () => Promise<T>): T | null | undefined {
  // undefined = جاري التحميل، null = فشل
  const [v, setV] = useState<T | null | undefined>(undefined)
  useEffect(() => {
    let alive = true
    fn().then((r) => { if (alive) setV(r) }).catch(() => { if (alive) setV(null) })
    return () => { alive = false }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])
  return v
}

function Section({ title, to, linkLabel = 'التفاصيل ←', children }: { title: string; to?: string; linkLabel?: string; children: ReactNode }) {
  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-4 shadow-sm">
      <div className="mb-3 flex items-center justify-between gap-2">
        <h3 className="text-base font-extrabold text-[#0f2040]">{title}</h3>
        {to && <Link to={to} className="text-xs font-bold text-brand-600 hover:underline">{linkLabel}</Link>}
      </div>
      {children}
    </section>
  )
}

// (ع): «من اضغط ع شي يوديني عليه حتى أشوف بصورة صحيحة» — كل مربع رقم يفتح
// الشاشة الي تفصّله (to).
// (دازاي 11-15) البطاقة صارت مشتركة بـui/StatCard — نفس الشكل والسلوك.
const Stat = StatCard

function Missing() {
  return <p className="text-xs text-slate-400">لم تصل البيانات — افتح التفاصيل.</p>
}

function Loading() {
  return <div className="h-16 animate-pulse rounded-xl bg-slate-100" />
}

// ═══ ماتركس — منحنى تعلّم الموظف الجديد ═══
// خط أسبوعي صغير لنقاط كل أسبوع (منجز − ٢×توقف − ٣×شكوى). الحالة
// محسوبة بالخادم بقاعدة ثابتة: ٣ أسابيع مكتملة متتالية بلا تحسّن = يحتاج متابعة.
function Sparkline({ values }: { values: number[] }) {
  if (values.length < 2) return <span className="text-[11px] text-slate-400">—</span>
  const w = 84, h = 22
  const min = Math.min(...values), max = Math.max(...values)
  const span = max - min || 1
  const pts = values.map((v, i) => `${(i / (values.length - 1)) * w},${h - 2 - ((v - min) / span) * (h - 4)}`).join(' ')
  return (
    <svg width={w} height={h} viewBox={`0 0 ${w} ${h}`} className="shrink-0" aria-hidden>
      <polyline points={pts} fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinejoin="round" strokeLinecap="round" />
    </svg>
  )
}

const CURVE_TONE: Record<NewEmployeeCurve['status'], string> = {
  OK: 'bg-emerald-50 text-emerald-700',
  NEEDS_FOLLOWUP: 'bg-red-50 text-red-700',
  INSUFFICIENT: 'bg-slate-100 text-slate-500',
}
const CURVE_LABEL: Record<NewEmployeeCurve['status'], string> = {
  OK: 'يسير طبيعياً',
  NEEDS_FOLLOWUP: 'يحتاج متابعة',
  INSUFFICIENT: 'لا توجد بيانات كافية بعد',
}

function NewEmployeeCurves() {
  const curves = useLoad<NewEmployeeCurve[]>(() => api.getNewEmployeeCurves())
  return (
    <Section title="🌱 ماتركس — منحنى الموظفين الجدد (أول ٩٠ يوم)">
      {curves === undefined ? <Loading /> : curves === null ? <Missing /> : curves.length === 0 ? (
        <p className="text-sm text-slate-500">لا يوجد فنيون أو قادة فرق جدد في آخر ٩٠ يوماً.</p>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full min-w-[760px] text-sm">
            <thead>
              <tr className="border-b border-slate-100 text-[12px] text-slate-500">
                <th className="py-2 text-right font-bold">#</th>
                <th className="py-2 text-right font-bold">الموظف</th>
                <th className="py-2 text-right font-bold">فترة المتابعة</th>
                <th className="py-2 text-center font-bold">الحالة</th>
                <th className="py-2 text-center font-bold">مؤشر الأداء (كل أسبوع)</th>
                <th className="py-2 text-center font-bold"><i className="me-1 inline-block h-2 w-2 rounded-full bg-emerald-500" />منجز</th>
                <th className="py-2 text-center font-bold"><i className="me-1 inline-block h-2 w-2 rounded-full bg-amber-500" />توقف</th>
                <th className="py-2 text-center font-bold"><i className="me-1 inline-block h-2 w-2 rounded-full bg-red-500" />شكاوى</th>
              </tr>
            </thead>
            <tbody>
              {curves.map((c, i) => {
                const last = [...c.weeks].reverse().find((w) => w.complete)
                return (
                  <tr key={c.employeeId} className="border-b border-slate-50 hover:bg-slate-50/60">
                    <td className="py-2.5 text-xs font-bold text-slate-400">{String(i + 1).padStart(2, '0')}</td>
                    <td className="py-2.5">
                      <Link to={`/matrix/employee/${c.employeeId}`} className="flex items-center gap-2 font-extrabold text-[#0f2040] hover:underline">
                        <span className="grid h-8 w-8 shrink-0 place-items-center rounded-full bg-sky-50 text-xs">👤</span>
                        {c.name}{c.isLeader ? ' — قائد فريق' : ''}
                      </Link>
                    </td>
                    <td className="py-2.5 text-xs">
                      <p className="font-bold text-slate-700">منذ {fmt(c.daysIn)} يوم</p>
                      <p className="text-[11px] text-slate-400">الأسبوع {fmt(Math.min(13, Math.ceil(c.daysIn / 7) || 1))} من ١٣</p>
                    </td>
                    <td className="py-2.5 text-center">
                      <span className={`rounded-full px-2.5 py-1 text-[11px] font-bold ${CURVE_TONE[c.status]}`} title={c.statusNote}>{CURVE_LABEL[c.status]}</span>
                    </td>
                    <td className="py-2.5 text-center">
                      <span className={`inline-block ${c.status === 'NEEDS_FOLLOWUP' ? 'text-red-500' : 'text-emerald-600'}`} title="نقاط كل أسبوع"><Sparkline values={c.weeks.map((w) => w.score)} /></span>
                    </td>
                    <td className="py-2.5 text-center text-base font-extrabold text-emerald-700 tabular-nums">{fmt(last?.completed ?? 0)}</td>
                    <td className={`py-2.5 text-center text-base font-extrabold tabular-nums ${(last?.stops ?? 0) > 0 ? 'text-amber-600' : 'text-slate-400'}`}>{fmt(last?.stops ?? 0)}</td>
                    <td className={`py-2.5 text-center text-base font-extrabold tabular-nums ${(last?.complaints ?? 0) > 0 ? 'text-red-600' : 'text-slate-400'}`}>{fmt(last?.complaints ?? 0)}</td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
      <p className="mt-2 text-[11px] text-slate-400">نقاط الأسبوع = منجز − ٢×توقف − ٣×شكوى. «يحتاج متابعة» = ٣ أسابيع مكتملة بلا تحسّن — للمتابعة والتدريب، لا للعقوبة.</p>
    </Section>
  )
}

// ═══ «منو فاتح النظام هسه» — طلب (ع) 10-04 ═══
// أخضر = استخدم النظام بآخر ٥ دقايق، رمادي = بآخر ساعة. يتحدّث كل دقيقة.
function OnlineNow() {
  const [rows, setRows] = useState<Awaited<ReturnType<typeof api.getOnlineEmployees>> | null | undefined>(undefined)
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    let alive = true
    const load = () => api.getOnlineEmployees().then((r) => { if (alive) { setRows(r); setNow(Date.now()) } }).catch(() => { if (alive) setRows(null) })
    load()
    const stop = pollVisible(load, 60_000)
    return () => { alive = false; stop() }
  }, [])
  const mins = (s: string) => Math.max(0, Math.round((now - new Date(s).getTime()) / 60000))
  const live = (rows ?? []).filter((r) => mins(r.lastSeenAt) <= 5)
  const recent = (rows ?? []).filter((r) => mins(r.lastSeenAt) > 5)
  return (
    <Section title={`🟢 المتصلون الآن (${live.length})`}>
      {rows === undefined ? <Loading /> : rows === null ? <Missing /> : rows.length === 0 ? (
        <p className="text-sm text-slate-500">لا أحد يستخدم النظام الآن.</p>
      ) : (
        <div className="space-y-2">
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-6">
            {live.map((r) => (
              <div key={r.id} className="flex items-center gap-2.5 rounded-2xl border border-emerald-100 bg-emerald-50/50 px-3 py-2.5">
                <span className="grid h-9 w-9 shrink-0 place-items-center rounded-full bg-sky-50 text-sm">👤</span>
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm font-extrabold text-[#0f2040]">{r.name}</p>
                  <p className="truncate text-[11px] text-slate-500">{roleLabel(r.role)} · {mins(r.lastSeenAt) <= 1 ? 'الآن' : `قبل ${mins(r.lastSeenAt)} د`}</p>
                </div>
                <i className="h-2.5 w-2.5 shrink-0 rounded-full bg-emerald-500" />
              </div>
            ))}
          </div>
          {recent.length > 0 && (
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="text-[11px] text-slate-400">ظهروا في آخر ساعة:</span>
              {recent.map((r) => (
                <span key={r.id} className="inline-flex items-center gap-1 rounded-full bg-slate-100 px-2.5 py-0.5 text-[11px] text-slate-600">
                  <i className="h-1.5 w-1.5 rounded-full bg-slate-400" />{r.name} · قبل {mins(r.lastSeenAt)} د
                </span>
              ))}
            </div>
          )}
        </div>
      )}
      <p className="mt-2 text-[11px] text-slate-400">«متصل» = استخدم النظام في آخر ٥ دقائق (أي ضغطة أو فتح شاشة).</p>
    </Section>
  )
}

// ═══ ماتركس — المخزون قبل ما يخلص ═══
function StockForecastSection() {
  const [reload, setReload] = useState(0)
  const [f, setF] = useState<StockForecast | null | undefined>(undefined)
  useEffect(() => {
    let alive = true
    api.getStockForecast().then((r) => { if (alive) setF(r) }).catch(() => { if (alive) setF(null) })
    return () => { alive = false }
  }, [reload])
  // جرد: الرصيد الموجود هسه — ماتركس يطرح المصروف بعده لحاله.
  const count = async (id: string, name: string, current?: number) => {
    const v = (await askInput(`جرد «${name}»: كم الموجود الآن في المخزن؟`, current != null ? String(Math.max(0, Math.round(current))) : ''))
    if (v === null || v.trim() === '' || Number.isNaN(Number(v))) return
    try { await api.setMaterialStock(id, Number(v)); setReload((x) => x + 1) } catch (e) { notify(e instanceof Error ? e.message : 'تعذّر الحفظ') }
  }
  return (
    <Section title="📦 ماتركس — المواد قبل نفادها" to="/procurement" linkLabel="طلبات المواد ←">
      {f === undefined ? <Loading /> : f === null ? <Missing /> : (
        <>
          <p className={`mb-2 rounded-xl px-3 py-2 text-xs ${f.stockTracked ? 'bg-slate-50 text-slate-600' : 'bg-amber-50 text-amber-800'}`}>{f.note}</p>
          {f.items.length > 0 && (
            <ul className="space-y-1 text-sm">
              {f.items.slice(0, 10).map((m) => (
                <li key={m.key} className="flex items-center justify-between gap-2 text-slate-600">
                  <span className="truncate">{m.name}</span>
                  <span className="flex shrink-0 items-center gap-2 tabular-nums text-slate-500">
                    {m.daysLeft != null ? (
                      <b className={m.daysLeft <= 7 ? 'text-red-600' : m.daysLeft <= 14 ? 'text-amber-600' : 'text-emerald-700'}>
                        باقي {fmt(Math.max(0, m.remaining ?? 0))} · يكفي ~{m.daysLeft} يوم
                      </b>
                    ) : <>{m.avgDaily.toLocaleString('en-US')}/يوم · يحتاج ~{fmt(m.need14Days)} لـ{f.horizonDays} يوم</>}
                    {!m.key.startsWith('name:') && (
                      <button onClick={() => count(m.key, m.name, m.remaining)} className="rounded border border-slate-200 px-1.5 text-[10px] text-slate-500 hover:bg-slate-50" title="سجّل الرصيد الموجود الآن">جرد</button>
                    )}
                  </span>
                </li>
              ))}
            </ul>
          )}
          <p className="mt-2 text-[11px] text-slate-400">من فواتير قادة الفرق في آخر {f.windowDays} يوماً، المواد التي صُرفت {f.minUsages} مرات فأكثر.</p>
        </>
      )}
    </Section>
  )
}

// ═══ لوحة المتابعة ═══
// monitor: نسخة المراقب — بلا حسابات الشركة (بس التدقيق) وبلا نداءات المدير الحصرية.
export function FollowBoard({ monitor = false }: { monitor?: boolean } = {}) {
  const summary = useLoad(() => api.getDashboardSummary())
  const pulse = useLoad<TodayPulse>(() => api.getTodayPulse())
  const finance = useLoad<FinanceSummary>(() => api.getFinanceSummary())
  const internal = useLoad<InternalWorksReport>(() => monitor ? Promise.reject(new Error('skip')) : api.getInternalWorks(monthKey()))
  const attendance = useLoad<EmployeeDailyAttendanceSummary[]>(() => api.getTodaySummary())
  const signals = useLoad<AiSignal[]>(() => monitor ? Promise.reject(new Error('skip')) : api.getAiSignals())
  const kpi = useLoad<TechnicianKpi[]>(() => api.getKpiLeaderboard(monthKey()))
  // الوقت ينثبت بفتح الشاشة — قراءة الساعة أثناء الرسم تخلي النتيجة تتغيّر بلا سبب.
  const [since] = useState(() => Date.now() - 7 * 24 * 3600 * 1000)

  // ماتركس لكل موظف: آخر ٧ أيام، أعلى خطورة وآخر حكم.
  const matrix = useMemo(() => {
    if (!signals) return []
    const by = new Map<string, { name: string; count: number; top: string; headline: string; at: number }>()
    for (const s of signals) {
      const v = s.verdict
      if (!v) continue
      const at = new Date(s.occurredAt || s.createdAt).getTime()
      if (at < since) continue
      const id = v.blameEmployeeId || s.employeeId
      const name = v.blameEmployeeName || s.employeeName
      if (!id || !name) continue
      const cur = by.get(id) || { name, count: 0, top: 'INFO', headline: v.headline, at: 0 }
      cur.count++
      if ((SEVERITY[v.severity]?.rank || 0) > (SEVERITY[cur.top]?.rank || 0)) cur.top = v.severity
      if (at > cur.at) { cur.at = at; cur.headline = v.headline }
      by.set(id, cur)
    }
    return [...by.entries()]
      .map(([id, r]) => ({ id, ...r }))
      .sort((a, b) => (SEVERITY[b.top]?.rank || 0) - (SEVERITY[a.top]?.rank || 0) || b.count - a.count)
  }, [signals, since])

  const [attFilter, setAttFilter] = useState<'all' | 'active' | 'left' | 'absent'>('all')
  const [absentees, setAbsentees] = useState<{ id: string; name: string }[] | null>(null)
  useEffect(() => {
    if (attFilter !== 'absent' || absentees !== null || !attendance) return
    const here = new Set(attendance.map((x) => x.employeeId))
    api.getEmployees()
      .then((all) => setAbsentees(all.filter((e) => e.status === 'ACTIVE' && !here.has(e.id)).map((e) => ({ id: e.id, name: e.name }))))
      .catch(() => setAbsentees([]))
  }, [attFilter, absentees, attendance])
  const present = attendance?.length ?? 0
  const activeNow = attendance?.filter((a) => a.currentlyActive).length ?? 0

  return (
    <div className="space-y-4">
      {/* تصميم (ع) 10-13: المؤشرات الرئيسية أول شي */}
      <Section title="📊 المؤشرات الرئيسية اليوم" to="/missions" linkLabel="تتبع المهام كاملاً ←">
        {pulse === undefined ? <Loading /> : pulse === null ? <Missing /> : (
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
            {/* 🔴 (ع) 10-16 «الرقم = القائمة»: كل بطاقة تفتح نفس الي عدّته بالضبط */}
            <Stat big icon="📅" tone="blue" label="حجوزات اليوم" to={drillTo('today_scheduled')} value={fmt(pulse.todayBookings)} hint={`موعدها اليوم · أمس كانت ${fmt(pulse.yesterdayBookings)}`} />
            <Stat big icon="📄" tone="blue" label="المهام المفتوحة" to={drillTo('open_missions')} value={fmt(pulse.openMissions)} hint="حجوزات عليها مهمة لم تنتهِ بعد — كل الفترات" />
            <Stat big icon="⚠️" tone={pulse.newComplaints ? 'red' : 'slate'} label="الشكاوى الجديدة" to="/complaints?status=NEW" value={fmt(pulse.newComplaints)} hint="شكاوى لم يعمل عليها أحد بعد" />
            <Stat big icon="⏳" tone={pulse.overdueMissions ? 'amber' : 'slate'} label="المتأخرات" to={drillTo('overdue')} value={fmt(pulse.overdueMissions)} hint="انقضى يوم الموعد ولم يخرج الكادر · حجز جديد مضى عليه يومان بلا تثبيت" />
            <Stat icon="🧾" tone={pulse.paperMissing ? 'amber' : 'slate'} label="ورق ناقص" to={drillTo('paper_missing')} value={fmt(pulse.paperMissing ?? 0)} hint="انتهى وتنقصه فاتورة أو تقرير منذ أكثر من ٢٤ ساعة · تنفيذ طال" />
            <Stat big icon="👷" tone="green" label="الكوادر بالميدان" to={monitor ? drillTo('in_field') : '/missions?tab=field'} value={fmt(pulse.crewInField)} hint="عدد الموظفين في الميدان الآن — والقائمة بالحجوزات التي خرجوا إليها" />
          </div>
        )}
      </Section>

      <div className="grid gap-4 lg:grid-cols-2">
        <Section title={monitor ? '🪙 حسابات التدقيق' : '💰 الحسابات'} to={monitor ? undefined : '/finance'}>
          {finance === undefined ? <Loading /> : finance === null ? <Missing /> : (
            <>
            {(() => {
              const booked = finance.bookingsCollected ?? finance.totalCollected
              const projects = finance.projectsCollected ?? 0
              const audited = finance.verifiedAmount + finance.unverifiedAmount
              return (
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
                  {/* قرار (ع) 10-09: فلوس الحجوزات مفصولة عن فلوس المشاريع. النِّسب كلها من نفس الأرقام */}
                  {!monitor && <>
                  <Stat icon="💳" label="المقبوض من الحجوزات" to="/finance" value={money(booked)} hint={`نصيبها من كل المقبوض ${money(finance.totalCollected)}`} tone="green" pct={finance.totalCollected ? (booked / finance.totalCollected) * 100 : null}
                    why={{ title: 'نصيب الحجوزات من المقبوض', parts: { numLabel: 'دينار مقبوض من الحجوزات', num: Math.round(booked), denLabel: 'دينار كل المقبوض (حجوزات + مشاريع)', den: Math.round(finance.totalCollected) },
                      meaning: <>نسبة ما دخل من الأموال عن طريق الحجوزات، والباقي من دفعات المشاريع. تزيد كلما قُبض مبلغ حجز أكثر.</>,
                      source: <>مبالغ الحجوزات المقبوضة من جدول الحجوزات، ودفعات المشاريع غير الملغية من جدول دفعات المشاريع — كل الأيام.</> }} />
                  <Stat icon="🏗️" label="المقبوض من المشاريع" to="/project-payments" value={money(projects)} hint={`نصيبها من كل المقبوض ${money(finance.totalCollected)}`} tone="green" pct={finance.totalCollected ? (projects / finance.totalCollected) * 100 : null}
                    why={{ title: 'نصيب المشاريع من المقبوض', parts: { numLabel: 'دينار دفعات مشاريع', num: Math.round(projects), denLabel: 'دينار كل المقبوض (حجوزات + مشاريع)', den: Math.round(finance.totalCollected) },
                      meaning: <>نسبة ما دخل من الأموال عن طريق دفعات المشاريع. تزيد كلما سُجّلت دفعة مشروع.</>,
                      source: <>دفعات المشاريع غير الملغية من جدول دفعات المشاريع، مقسومة على كل المقبوض (حجوزات + مشاريع) — كل الأيام.</> }} />
                  </>}
                  <Stat icon="🪙" tone="blue" label="مدقّق" to={drillTo('verified')} value={money(finance.verifiedAmount)} hint={`${fmt(finance.verifiedCount)} حجز المحاسب دقّق مبلغه · من أصل ${money(audited)} — كل الأيام`} pct={audited ? (finance.verifiedAmount / audited) * 100 : null}
                    why={{ title: 'نسبة المدقّق', parts: { numLabel: 'دينار المحاسب دقّقه', num: Math.round(finance.verifiedAmount), denLabel: 'دينار مقبوض من الحجوزات (مدقّق + بانتظار التدقيق)', den: Math.round(audited) },
                      meaning: <>نسبة ما تأكد منه المحاسب من أموال الحجوزات المقبوضة. كلما اقتربت من 100% كان أفضل، وتنخفض عندما تتراكم حجوزات منجزة بلا تدقيق ({fmt(finance.unverifiedCount)} حجز الآن).</>,
                      source: <>الحجوزات المقبوضة من جدول الحجوزات: المؤشَّر عليها «مدقّق» ({fmt(finance.verifiedCount)} حجز) مقابل غير المدققة بعد — كل الأيام.</> }} />
                  <Stat icon="⏰" label="بانتظار التدقيق" to={drillTo('unverified')} value={money(finance.unverifiedAmount)} hint={`${fmt(finance.unverifiedCount)} حجز منجز لم يُدقَّق بعد — كل الأيام`} tone={finance.unverifiedCount ? 'amber' : 'slate'} />
                </div>
              )
            })()}
            <div className="mt-3 grid grid-cols-3 gap-2">
              {!monitor && <Stat icon="🧾" label="المصاريف" to="/expenses" value={money(finance.totalExpenseValue)} hint={`${fmt(finance.pendingExpenses)} بانتظار الموافقة`} tone="red" />}
              <Stat icon="✅" tone="violet" label="أنجزت اليوم" to={drillTo('completed_today')} value={fmt(finance.todayCompleted)} hint={`أُشّرت منجزة اليوم · وسُجّل اليوم ${fmt(finance.todayCreated)} جديد`} />
              <Stat icon="⚙️" label="قيد التنفيذ" to={drillTo('in_progress')} value={fmt(finance.inProgressCount)} hint={`مثبّتة ${fmt(finance.confirmedCount)} · معلّقة ${fmt(finance.pendingCount)}`} />
            </div>
            </>
          )}
        </Section>

        {!monitor && <Section title="🏭 أعمال داخل الشركة (هذا الشهر)" to="/stats-management">
          {internal === undefined ? <Loading /> : internal === null ? <Missing /> : (
            <>
              <div className="grid grid-cols-3 gap-2">
                <Stat icon="🏢" tone="blue" label="داخل الشركة" to={drillTo('inhouse_month')} value={fmt(internal.inHouseCount)} hint="حجز أُنجز داخل الشركة هذا الشهر" />
                <Stat icon="📍" tone="blue" label="في الموقع" to={drillTo('onsite_month')} value={fmt(internal.onSiteCount)} hint="حجز أُنجز عند الزبون هذا الشهر" />
                <Stat icon="💵" label="المبلغ" to="/stats-management" value={money(internal.inHouseAmount)} tone="green" hint="مبلغ العمل الداخلي هذا الشهر — التفصيل في الإحصائيات" />
              </div>
              {internal.services.length > 0 && (
                <div className="mt-4">
                  <p className="mb-2 text-sm font-extrabold text-[#0f2040]">☰ تفاصيل سريعة</p>
                  <ul className="space-y-1.5 text-sm">
                    {internal.services.slice(0, 6).map((sv, i) => (
                      <li key={sv.name}>
                        <Link to="/stats-management" className="flex items-center gap-2 rounded-xl bg-slate-50 px-3 py-2 hover:bg-sky-50">
                          <i className={`h-2.5 w-2.5 shrink-0 rounded-full ${['bg-sky-500', 'bg-violet-500', 'bg-amber-500', 'bg-emerald-500', 'bg-red-500', 'bg-slate-400'][i % 6]}`} />
                          <span className="flex-1 font-bold text-slate-700">{sv.name}</span>
                          <span className="tabular-nums text-slate-500">{fmt(sv.count)} · {money(sv.amount)}</span>
                          <span className="grid h-6 w-6 place-items-center rounded-full bg-white text-xs text-slate-500 shadow-sm">‹</span>
                        </Link>
                      </li>
                    ))}
                  </ul>
                </div>
              )}
            </>
          )}
        </Section>}
      </div>

      {/* «شنو صاير اليوم» و«شغلي اليوم» والرسم وأكثر الكوادر — ترتيب (ع) 10-04 */}
      <TodayBoard finance={finance ?? null} />

      <div className="grid gap-4 lg:grid-cols-2">
        {!monitor && <Section title="🧠 ماتركس — تقييمات الموظفين (آخر ٧ أيام)" to="/ai-insights" linkLabel="كل المؤشرات ←">
          {signals === undefined ? <Loading /> : signals === null ? <Missing /> : matrix.length === 0 ? (
            <p className="text-sm text-slate-500">لا توجد أحكام على موظفين هذا الأسبوع ✅</p>
          ) : (
            <ul className="divide-y divide-slate-100">
              {matrix.slice(0, 8).map((m) => (
                <li key={m.id}>
                  <Link to={`/matrix/employee/${m.id}`} className="flex items-center gap-3 py-2 hover:bg-slate-50">
                    <span className="grid h-9 w-9 shrink-0 place-items-center rounded-full bg-sky-50 text-sm">👤</span>
                    <div className="min-w-0 flex-1">
                      <p className="truncate font-bold text-slate-700">{m.name}</p>
                      <p className="truncate text-xs text-slate-500" title={m.headline}>{m.headline}</p>
                    </div>
                    <span className="shrink-0 text-xs text-slate-400">{fmt(m.count)} حكم</span>
                    <span className={`shrink-0 rounded-full px-2.5 py-0.5 text-[11px] font-bold ${SEVERITY[m.top]?.cls || ''}`}>{SEVERITY[m.top]?.label || m.top}</span>
                    <span className="shrink-0 text-slate-300">‹</span>
                  </Link>
                </li>
              ))}
            </ul>
          )}
          <p className="mt-2 text-[11px] text-slate-400">الأحكام للتوجيه والمراجعة — ولا تنتج عنها أي غرامة تلقائياً.</p>
        </Section>}

        <Section title="🏆 ترتيب الأداء (هذا الشهر)" to="/kpi">
          {kpi === undefined ? <Loading /> : kpi === null ? <Missing /> : kpi.length === 0 ? (
            <p className="text-sm text-slate-500">لا توجد نقاط محسوبة بعد.</p>
          ) : (
            (() => {
              const rows = [...kpi].sort((a, b) => b.totalPoints - a.totalPoints).slice(0, 6)
              const max = Math.max(1, ...rows.map((r) => r.totalPoints))
              const medal = ['bg-amber-100 text-amber-700', 'bg-slate-200 text-slate-600', 'bg-orange-100 text-orange-700']
              const pill = ['bg-emerald-50 text-emerald-700', 'bg-sky-50 text-sky-700', 'bg-violet-50 text-violet-700']
              return (
                <ol className="space-y-2 text-sm">
                  {rows.map((k, i) => (
                    <li key={k.employeeId} className="flex items-center gap-3">
                      <span className={`grid h-7 w-7 shrink-0 place-items-center rounded-full text-xs font-extrabold ${medal[i] ?? 'bg-slate-100 text-slate-500'}`}>{i + 1}</span>
                      <span className="grid h-8 w-8 shrink-0 place-items-center rounded-full bg-sky-50 text-sm">👤</span>
                      <span className="w-36 truncate font-bold text-slate-700">{k.employeeName}</span>
                      <div className="h-2 flex-1 rounded-full bg-slate-100"><div className="h-2 rounded-full bg-gradient-to-l from-sky-500 to-indigo-500" style={{ width: `${(k.totalPoints / max) * 100}%` }} /></div>
                      <span className={`w-14 rounded-full px-2 py-0.5 text-center text-xs font-extrabold tabular-nums ${pill[i] ?? 'bg-slate-50 text-slate-700'}`}>{fmt(k.totalPoints)}</span>
                    </li>
                  ))}
                </ol>
              )
            })()
          )}
        </Section>
      </div>

      <OnlineNow />

      <Section title="🕒 سجل الدوام اليوم" to="/attendance" linkLabel="سجل الدوام ←">
        {attendance === undefined ? <Loading /> : attendance === null ? <Missing /> : (
          <>
            <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
              {/* (ع) 10-16: البطاقة تفلتر الأسماء جوّا بدل ما الأربعة يودّن لنفس الشاشة */}
              <Stat big icon="👥" tone="green" label="إجمالي الحضور اليوم" onClick={() => setAttFilter('all')} active={attFilter === 'all'} value={fmt(present)} hint={summary ? `من ${fmt(summary.employeeCount)} موظف — اضغط لعرض أسمائهم` : undefined} />
              <Stat big icon="🕘" tone="blue" label="على الدوام الآن" onClick={() => setAttFilter('active')} active={attFilter === 'active'} value={fmt(activeNow)} hint="سجّل حضوره ولم ينصرف بعد" />
              <Stat big icon="🚪" tone="amber" label="انصرفوا" onClick={() => setAttFilter('left')} active={attFilter === 'left'} value={fmt(present - activeNow)} hint="سجّلوا حضورهم ثم انصرفوا" />
              {summary && <Stat big icon="❌" tone="red" label="لم يسجّلوا حضوراً" onClick={() => setAttFilter('absent')} active={attFilter === 'absent'} value={fmt(Math.max(0, summary.employeeCount - present))} hint="من كل الموظفين (بمن فيهم أصحاب الإجازات والعطل)" />}
            </div>
            {attFilter === 'absent' ? (
              <div className="mt-3 flex flex-wrap items-center gap-1.5">
                <span className="text-xs font-bold text-slate-500">❌ لم يسجّلوا حضورهم اليوم</span>
                {absentees === null ? <span className="text-xs text-slate-400">جاري التحميل…</span>
                  : absentees.length === 0 ? <span className="text-xs text-emerald-600">سجّل الجميع ✓</span>
                  : absentees.map((e) => <span key={e.id} className="rounded-full bg-red-50 px-3 py-1 text-xs font-bold text-red-700">{e.name}</span>)}
              </div>
            ) : present > 0 && (
              <div className="mt-3 flex flex-wrap items-center gap-1.5">
                <span className="text-xs font-bold text-slate-500">👥 {attFilter === 'active' ? 'على الدوام الآن' : attFilter === 'left' ? 'انصرفوا' : 'الموظفون اليوم'}</span>
                {attendance.filter((a) => attFilter === 'all' || (attFilter === 'active' ? a.currentlyActive : !a.currentlyActive)).slice(0, 60).map((a) => (
                  <span key={a.employeeId}
                    className={`rounded-full px-3 py-1 text-xs font-bold ${a.currentlyActive ? 'bg-emerald-50 text-emerald-700' : 'bg-slate-100 text-slate-500'}`}
                    title={`أول دخول ${new Date(a.firstCheckIn).toLocaleTimeString('ar-IQ', { hour: '2-digit', minute: '2-digit' })}`}>
                    {a.employee?.name || '—'}
                  </span>
                ))}
              </div>
            )}
          </>
        )}
      </Section>

      {!monitor && <NewEmployeeCurves />}

      {/* ما موجودة بتصميم (ع) — نزلت جوّا لحد ما يقرر تبقى لو تنشال */}
      <div className="grid gap-4 lg:grid-cols-2">
      <Section title="🏢 الشركة بالأرقام (عام)">
        {summary === undefined ? <Loading /> : summary === null ? <Missing /> : (
          <div className="grid grid-cols-2 gap-2 sm:grid-cols-2">
            <Stat icon="👥" tone="violet" label="الموظفون" hint="موظف وموظفة — يفتح «إدارة الموظفين»" to="/staff-management-desk" value={fmt(summary.employeeCount)} />
            <Stat icon="🤝" tone="blue" label="الزبائن" hint="زبون بالنظام" to="/customers" value={fmt(summary.customerCount)} />
            <Stat icon="📦" tone="green" label="الحجوزات" hint="حجز بالنظام" to="/bookings" value={fmt(summary.bookingCount)} />
            <Stat icon="📡" tone="amber" label="أجهزة الـGPS" hint="جهاز مسجّل" to="/gps/devices" value={fmt(summary.gpsDeviceCount)} />
          </div>
        )}
      </Section>

        {pulse && (
          <Section title="🕐 تنتظر تنسيق">
            <Stat icon="🕐" label="حجوزات تنتظر تنسيق" to={drillTo('needs_coord')} value={fmt(pulse.needsCoordination)} tone={pulse.needsCoordination ? 'amber' : 'slate'}
              hint="مثبّتة وينقصها موعد أو كادر — اضغط لترى أين توقّف كلٌّ منها ولماذا" />
            <Stat icon="🏗️" label="متابعة المشاريع" to={drillTo('projects_follow')} value={fmt(pulse.projectsFollow ?? 0)} tone="slate"
              hint="حجوزات لدى إدارة المشاريع: مرحلة كل مشروع وآخر حركة عليه — ويظهر المتوقف منذ ٣٠ يوماً" />
          </Section>
        )}
      </div>
    </div>
  )
}

// ═══ لوحة الإجراءات ═══
function ActionsBoard() {
  return (
    <div className="space-y-4">
      {/* جدول الإجراءات بتصميم (ع) 10-04 — بدل مربعات العدّادات */}
      <ActionsTable />

      <div className="grid gap-4 lg:grid-cols-2">
        <StockForecastSection />
        <Section title="🔁 ماتركس — مقترح استبداله" to="/it-stats" linkLabel="إحصائيات الـIT ←">
          <ReplacementSuggestionsPanel part="any" compact />
        </Section>
      </div>

      <section className="rounded-2xl border border-slate-200 bg-white p-4 shadow-sm">
        <h3 className="mb-3 text-base font-extrabold text-[#0f2040]">⚡ إجراءات سريعة</h3>
        <div className="flex flex-wrap gap-2">
          {[
            { to: '/extra-tasks', label: '➕ إسناد مهمة إضافية' },
            { to: '/sales', label: '📅 حجز جديد' },
            { to: '/coordinator', label: '🗂️ تنسيق الحجوزات' },
            { to: '/weekly-report', label: '📊 التقرير الأسبوعي' },
            { to: '/finance', label: '🧾 تدقيق الحسابات' },
            { to: '/complaints', label: '📣 الشكاوى' },
            { to: '/staff-management-desk', label: '👥 إدارة الموظفين' },
            { to: '/permissions', label: '🔐 الصلاحيات والوصول' },
          ].map((a) => (
            <Link key={a.to} to={a.to}
              className="rounded-xl bg-brand-50 px-3 py-2 text-sm font-bold text-brand-700 transition-colors hover:bg-brand-100">
              {a.label}
            </Link>
          ))}
        </div>
      </section>
    </div>
  )
}

export default function AdminHome({ name }: { name?: string }) {
  const [params, setParams] = useSearchParams()
  const raw = params.get('board')
  // (دازاي 12-11) الشريط العلوي: «مكتب المدير»، «الهيكل التنظيمي»، «مكتب الإدارة» فقط.
  // داخل «مكتب المدير»: المتابعة، والإجراءات، وماتركس. وداخل ماتركس: الدردشة واقتراحات الذكاء.
  // الروابط القديمة تبقى تعمل: ?board=missions و?board=chat يفتحان ماتركس.
  const board: Board | 'desk' = raw === 'missions' || raw === 'chat' || raw === 'matrix' ? 'matrix' : raw === 'actions' || raw === 'follow' ? raw : 'desk'
  const rawView = params.get('view') ?? (raw === 'chat' ? 'chat' : '')
  const view: MatrixView = rawView === 'chat' || rawView === 'ideas' ? rawView : 'command'
  const pill = (active: boolean) =>
    `rounded-xl px-4 py-2 text-sm font-extrabold transition-colors ${active ? 'bg-[#0f2040] text-white' : 'bg-white text-slate-600 ring-1 ring-slate-200 hover:bg-slate-50'}`
  const sub = (b: Board, label: string) => (
    <button type="button" onClick={() => setParams({ board: b })} className={pill(board === b)}>{label}</button>
  )
  const mview = (v: MatrixView, label: string) => (
    <button type="button" onClick={() => setParams({ board: 'matrix', view: v })}
      className={`rounded-lg px-3 py-1.5 text-sm font-bold transition-colors ${view === v ? 'bg-violet-600 text-white' : 'bg-violet-50 text-violet-700 hover:bg-violet-100'}`}>
      {label}
    </button>
  )
  const loading = <div className="h-40 animate-pulse rounded-2xl bg-slate-100" />
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-2xl font-extrabold text-[#0f2040]">{name ? `أهلاً يا ${name}` : 'مدير النظام'}</h2>
          <p className="text-sm text-slate-500">كل ما في الشركة في مكان واحد — اطّلع وتصرّف.</p>
        </div>
        <div className="flex flex-wrap gap-2">
          <button type="button" onClick={() => setParams({})} className={pill(true)}>🏛️ مكتب المدير</button>
          <Link to="/org" className={pill(false)}>🏛️ الهيكل التنظيمي</Link>
          <Link to="/org/desk" className={pill(false)}>🏛️ مكتب الإدارة</Link>
        </div>
      </div>
      {board !== 'desk' && (
        <div className="flex flex-wrap items-center gap-2">
          <button type="button" onClick={() => setParams({})} className="rounded-xl px-3 py-2 text-sm font-bold text-slate-500 hover:bg-slate-100">→ مكتب المدير</button>
          {sub('follow', '📊 المتابعة')}
          {sub('actions', '⚡ الإجراءات')}
          {sub('matrix', '👁️ ماتركس')}
        </div>
      )}
      {board === 'desk' ? (
        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
          {([
            ['follow', '📊', 'المتابعة', 'الشركة بالأرقام، ومتابعة اليوم، والحسابات، والدوام، وترتيب الأداء.', 'from-sky-500 to-indigo-600'],
            ['actions', '⚡', 'الإجراءات', 'كل ما ينتظر قرارك أو متابعتك — في جدول واحد يأخذك إلى شاشته.', 'from-amber-500 to-orange-600'],
            ['matrix', '👁️', 'ماتركس', 'وجّه ماتركس بأمر، وتحدّث معه، وراجع اقتراحات الذكاء، واطّلع على ما اكتشفه والمراقبة والتوقعات.', 'from-violet-500 to-fuchsia-600'],
          ] as const).map(([b, icon, title, desc, grad]) => (
            <button key={b} type="button" onClick={() => setParams({ board: b })}
              className="group rounded-3xl border border-slate-200 bg-white p-6 text-right shadow-sm transition hover:-translate-y-1 hover:shadow-lg">
              <span className={`grid h-16 w-16 place-items-center rounded-2xl bg-gradient-to-br ${grad} text-3xl text-white shadow-md`}>{icon}</span>
              <h3 className="mt-4 text-xl font-extrabold text-[#0f2040]">{title}</h3>
              <p className="mt-1 text-sm text-slate-500">{desc}</p>
              <p className="mt-4 text-sm font-bold text-brand-600 group-hover:underline">افتح ←</p>
            </button>
          ))}
          {/* (دازاي 12-14) «بمكتب المدير فدشي اسمه مقاس الوحدات… تطلع بنسب مئويه» */}
          <Link to="/unit-measures"
            className="group rounded-3xl border border-slate-200 bg-white p-6 text-right shadow-sm transition hover:-translate-y-1 hover:shadow-lg">
            <span className="grid h-16 w-16 place-items-center rounded-2xl bg-gradient-to-br from-emerald-500 to-teal-600 text-3xl text-white shadow-md">📏</span>
            <h3 className="mt-4 text-xl font-extrabold text-[#0f2040]">مقاس الوحدات</h3>
            <p className="mt-1 text-sm text-slate-500">نسبة كل وحدة هذا الشهر من معادلاتها المعتمدة، مقارنة بالشهر الماضي.</p>
            <p className="mt-4 text-sm font-bold text-brand-600 group-hover:underline">افتح ←</p>
          </Link>
        </div>
      ) : board === 'follow' ? <FollowBoard /> : board === 'actions' ? <ActionsBoard /> : (
        <div className="space-y-4">
          <div className="flex flex-wrap gap-2">
            {mview('command', '👁️ القيادة')}
            {mview('chat', '💬 الدردشة')}
            {mview('ideas', '🧠 اقتراحات الذكاء')}
          </div>
          {view === 'chat' ? <MatrixChat variant="embed" /> : view === 'ideas' ? <Suspense fallback={loading}><AiSuggestionsPage /></Suspense> : (
            <div className="space-y-4"><MatrixOrders /><Suspense fallback={loading}><MatrixCommandCenter /></Suspense></div>
          )}
        </div>
      )}
    </div>
  )
}
