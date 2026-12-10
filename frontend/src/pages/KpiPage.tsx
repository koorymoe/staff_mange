import { Fragment, useEffect, useRef, useState } from 'react'
import { thisPeriod } from '../utils/format'
import { orgAdmin } from '../orgDeskAccess'
import { useOutputRegulations } from '../orgOutputs'
import OutputClauseBinding from '../components/OutputClauseBinding'
import { useInlineQuestion } from '../useInlineQuestion'
import { api, type KpiCriterion, type KpiEvaluation, type Employee, type TechnicianKpi } from '../api'
import { useSession } from '../session'
import KpiBreakdownChart from '../components/KpiBreakdownChart'
import Pager from '../components/Pager'
import SearchBar from '../components/SearchBar'
import { matches } from '../utils/search'
import { useRoleTabs } from '../components/RoleSplit'

import { notify } from '../ui/notify'
// ═══ الخصم سالب دائماً — فحص السيرفر 10-23 ═══
// چانت الصفحة تجمع النقاط كما هي، والخصم اليدوي القديم موجب وخصم الجودة
// سالب، فالجودة تنقّص «انخصم» والموظف يطلع ٩ من ٨. «انخصم» = مقدار السالب
// بس؛ والمكافأة (+١ إكمال التدريب) ما تمسح خصماً ولا إلها مبلغ.
const deductedOf = (ev: { points: number }) => (ev.points < 0 ? -ev.points : 0)
const deductedIQD = (ev: { points: number; deductionAmount: number }) => (ev.points < 0 ? ev.deductionAmount : 0)

// نقاط الكي بي اي صارت تتحمّل من الباك إند (قابلة للإضافة والحذف من الواجهة
// بدل ما تكون مثبتة هنا بالكود) — راجع KpiCriterion بـ api.ts.
const POINTS_PER_WEEK = 8
const IQD_PER_POINT = 10_000

// منو يقدر يخصم نقاط. الكي بي اي مو خاص بالإداريين — المدير والمالك
// يخصمون من أي موظف بالشركة: فني، مصمم، مبيعات، محاسب... الكل.
// كانوا ناقصين من القائمة فما كان يطلعلهم فورم الخصم أصلاً.
const EVALUATOR_ROLES = ['ADMIN', 'OWNER', 'MONITOR', 'HR_COORDINATOR']

function getWeekStart(date: Date): Date {
  const d = new Date(date)
  const day = d.getDay()
  d.setDate(d.getDate() - day)
  d.setHours(0, 0, 0, 0)
  return d
}

function isThisWeek(dateStr: string): boolean {
  const weekStart = getWeekStart(new Date())
  const d = new Date(dateStr)
  return d >= weekStart
}

// (دازاي 11-28) شهر الشركة ٢٦ ← ٢٥
const getCurrentMonth = thisPeriod

const BREAKDOWN_LABELS: Record<string, string> = {
  completedBookings: 'الحجوزات المنجزة',
  completionSpeed: 'سرعة الإنجاز',
  workReports: 'تقارير العمل',
  attendance: 'الحضور',
  complaints: 'الشكاوى',
  manualDeductions: 'خصومات يدوية',
}

// ═══ تفسير كل رقم بنقاط الفنيين — (ع) 10-23 ═══
// «كل شغلة هيج شلون صارت لازم اكو تفسير وتفهيم للقارئ». نفس حساب الخادم
// (smart_kpi_service.go) بالكلام، حتى القارئ يعرف منين إجت كل نقطة.
function explainKpi(key: keyof TechnicianKpi['breakdown'], b: TechnicianKpi['breakdown']): string {
  switch (key) {
    case 'completedBookings':
      return `${b.completedBookings.count} حجز انتهى هذا الشهر وهو ضمن الكادر × ١٠ = ${b.completedBookings.points} نقطة.`
    case 'completionSpeed': {
      const s = b.completionSpeed
      if (!s.entries) return 'لا يوجد عمل مكتمل هذا الشهر ليُحسب المعدل — صفر نقطة.'
      const hrs = (s.avgMinutes / 60).toFixed(1)
      const from = s.basis === 'MISSION' ? 'من تكليف المهمة حتى إنجازها' : 'من تسجيل الحجز حتى إنجازه'
      return `معدل ${hrs} ساعة ${from} (${s.entries} عمل). حتى ساعتين = ٢٠، وحتى ٤ ساعات = ١٠، وأكثر = ٥.`
    }
    case 'workReports': {
      const w = b.workReports
      const parts = w.count - w.fullReports
      const lines = [`${w.fullReports} تقرير كامل (نظّف وصوّر وشرح للزبون) × ١٠ + ${parts} ناقص × ٥ = ${w.points} نقطة.`]
      if (w.count !== b.completedBookings.count && w.bookings != null) {
        const why: string[] = []
        if (w.extraVisits) why.push(`${w.extraVisits} تقرير إضافي لأن ${w.multiBookings} حجز فيه أكثر من زيارة (إنجاز جزئي — لكل زيارة تقرير)`)
        if (w.outsideMonth) why.push(`${w.outsideMonth} تقرير على حجوزات لم تنتهِ هذا الشهر`)
        if (w.noReport) why.push(`${w.noReport} حجز اكتمل ولا يوجد له تقرير`)
        if (why.length) lines.push(`لماذا ${w.count} تقرير مقابل ${b.completedBookings.count} حجز؟ ${why.join('، و')}.`)
      }
      return lines.join(' ')
    }
    case 'attendance':
      return `داوم ${b.attendance.daysPresent} يوم من ${b.attendance.totalDays} يوم مرّت بالشهر → النسبة × ٢٠ = ${b.attendance.points} نقطة.`
    case 'complaints':
      return b.complaints.count === 0
        ? 'لا توجد شكوى عليه هذا الشهر → +١٥ نقطة.'
        : `${b.complaints.count} شكوى عليه × −١٠ = ${b.complaints.points} نقطة.`
    case 'manualDeductions':
      return b.manualDeductions.count === 0
        ? 'لا يوجد تقييم يدوي هذا الشهر.'
        : `${b.manualDeductions.count} تقييم يدوي من شاشة الـKPI، مجموعها ${b.manualDeductions.points} نقطة (الخصم سالب).`
  }
  return ''
}

// ─── Technician Tab ───────────────────────────────────────────────────────────

export function TechnicianTab() {
  const [leaderboard, setLeaderboard] = useState<TechnicianKpi[]>([])
  const [chartFor, setChartFor] = useState<{ id: string; name: string } | null>(null)
  const [month, setMonth] = useState(getCurrentMonth)
  const [loading, setLoading] = useState(true)
  // ⚠️ نخزن المعرّف مو نسخة الصف. چان يخزن الكائن نفسه، فلمن يتبدّل
  // الشهر يتحدّث الجدول والبطاقة تضل مفتوحة تعرض أرقام الشهر القديم.
  const [expandedId, setExpandedId] = useState<string | null>(null)

  useEffect(() => {
    // month can change after mount; re-arm loading via a microtask so the setState
    // isn't synchronous within the effect body (react-hooks/set-state-in-effect).
    queueMicrotask(() => setLoading(true))
    api
      .getKpiLeaderboard(month)
      .then(setLeaderboard)
      .catch(() => setLeaderboard([]))
      .finally(() => setLoading(false))
  }, [month])

  const rankBadge = (index: number) => {
    if (index === 0)
      return (
        <span className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-gradient-to-br from-yellow-300 to-yellow-500 text-sm font-extrabold text-yellow-900 shadow">
          1
        </span>
      )
    if (index === 1)
      return (
        <span className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-gradient-to-br from-gray-200 to-gray-400 text-sm font-extrabold text-gray-800 shadow">
          2
        </span>
      )
    if (index === 2)
      return (
        <span className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-gradient-to-br from-amber-500 to-amber-700 text-sm font-extrabold text-white shadow">
          3
        </span>
      )
    return (
      <span className="inline-flex h-8 w-8 items-center justify-center rounded-full bg-slate-100 text-sm font-bold text-slate-500">
        {index + 1}
      </span>
    )
  }

  return (
    <div>
      {/* Month selector */}
      <div className="mb-6 flex items-center gap-3">
        <label className="text-sm font-medium text-slate-600">الشهر:</label>
        <input
          type="month"
          value={month}
          onChange={(e) => setMonth(e.target.value)}
          className="rounded-xl border border-gray-300 px-4 py-2 text-right outline-none focus:border-brand-500"
        />
      </div>

      {loading ? (
        <p className="mt-6 text-slate-400">جاري التحميل…</p>
      ) : leaderboard.length === 0 ? (
        <p className="mt-6 text-center text-slate-400">لا يوجد فنيون لعرض النتائج</p>
      ) : (
        <>
          {/* Leaderboard table */}
          <div className="overflow-hidden rounded-2xl border border-white bg-white shadow-[0_4px_20px_rgba(15,32,64,0.06)]">
            <div className="overflow-x-auto">
              <table className="min-w-full divide-y divide-gray-200 text-right">
                <thead className="bg-gradient-to-l from-brand-500 to-brand-800 text-white">
                  <tr>
                    <th className="px-4 py-3 text-sm font-semibold">الترتيب</th>
                    <th className="px-4 py-3 text-sm font-semibold">الفني</th>
                    <th className="px-4 py-3 text-sm font-semibold">الحجوزات</th>
                    <th className="px-4 py-3 text-sm font-semibold">التقارير</th>
                    <th className="px-4 py-3 text-sm font-semibold">الحضور</th>
                    <th className="px-4 py-3 text-sm font-semibold">إجمالي النقاط</th>
                    <th className="px-4 py-3 text-sm font-semibold">تفاصيل</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {leaderboard.map((tech, i) => {
                    const open = !tech.limited && expandedId === tech.employeeId
                    return (
                    <Fragment key={tech.employeeId}>
                    <tr
                      className={`transition-colors hover:bg-slate-50 ${i < 3 ? 'bg-slate-50/50' : ''}`}
                    >
                      <td className="px-4 py-3">{rankBadge(i)}</td>
                      <td className="px-4 py-3 font-medium">{tech.employeeName}</td>
                      <td className="px-4 py-3 text-sm">
                        {tech.limited ? '—' : <>{tech.breakdown.completedBookings.count}</>}
                      </td>
                      <td className="px-4 py-3 text-sm">
                        {tech.limited ? '—' : <>{tech.breakdown.workReports.count}</>}
                      </td>
                      <td className="px-4 py-3 text-sm">
                        {tech.limited ? '—' : <>{tech.breakdown.attendance.daysPresent}/{tech.breakdown.attendance.totalDays}</>}
                      </td>
                      <td className="px-4 py-3">
                        <span
                          className={`rounded-full px-3 py-1 text-sm font-bold ${
                            tech.totalPoints >= 100
                              ? 'bg-green-100 text-green-700'
                              : tech.totalPoints >= 50
                                ? 'bg-amber-100 text-amber-700'
                                : 'bg-red-100 text-red-700'
                          }`}
                        >
                          {tech.totalPoints}
                        </span>
                      </td>
                      <td className="px-4 py-3">
                        <button
                          onClick={() => setExpandedId(open ? null : tech.employeeId)}
                          className="flex items-center gap-1 rounded-lg bg-brand-50 px-3 py-1 text-sm font-medium text-brand-700 transition-colors hover:bg-brand-100"
                        >
                          {open ? 'إخفاء' : 'عرض'}
                          <svg width="14" height="14" viewBox="0 0 24 24" fill="none"
                            stroke="currentColor" strokeWidth="2.5"
                            className={`transition-transform ${open ? 'rotate-180' : ''}`}>
                            <polyline points="6 9 12 15 18 9" />
                          </svg>
                        </button>
                      </td>
                    </tr>

                    {/* التفاصيل تنفتح جوّا اسم الفني نفسه. چانت تنرسم
                        بطاقة وحدة بعد الجدول كله، فالضغط على آخر فني
                        يخلي المراقب ينزل لآخر الصفحة حتى يقراها. */}
                    {open && (
                      <tr>
                        <td colSpan={7} className="bg-slate-50 px-4 py-4">
                          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3">
                            {(
                              Object.keys(tech.breakdown) as Array<
                                keyof TechnicianKpi['breakdown']
                              >
                            ).map((key) => {
                              const item = tech.breakdown[key]
                              return (
                                <div
                                  key={key}
                                  className="rounded-xl border border-slate-200 bg-white p-3 text-center"
                                >
                                  <p className="text-xs font-medium text-slate-500">
                                    {BREAKDOWN_LABELS[key]}
                                  </p>
                                  <p
                                    className={`mt-1 text-xl font-extrabold ${
                                      item.points >= 0 ? 'text-brand-700' : 'text-red-600'
                                    }`}
                                  >
                                    {item.points > 0 ? `+${item.points}` : item.points}
                                  </p>
                                  {'count' in item && (
                                    <p className="mt-0.5 text-[11px] text-slate-400">
                                      العدد: {item.count}
                                    </p>
                                  )}
                                  {'avgMinutes' in item && item.avgMinutes > 0 && (
                                    <p className="mt-0.5 text-[11px] text-slate-400">
                                      متوسط: {item.avgMinutes} دقيقة
                                    </p>
                                  )}
                                  {'daysPresent' in item && (
                                    <p className="mt-0.5 text-[11px] text-slate-400">
                                      {item.daysPresent}/{item.totalDays} يوم
                                    </p>
                                  )}
                                  {/* (ع) 10-23: «لازم نعرف منين جاية هاي النقاط» — الحساب نفسه بالكلام */}
                                  <p className="mt-2 border-t border-slate-100 pt-2 text-right text-xs leading-relaxed text-slate-600">
                                    {explainKpi(key, tech.breakdown)}
                                  </p>
                                </div>
                              )
                            })}
                          </div>
                          <div className="mt-3 flex flex-wrap items-center justify-between gap-3 rounded-xl bg-gradient-to-l from-brand-500 to-brand-800 px-4 py-3">
                            <p className="text-sm text-white/80">
                              إجمالي النقاط:{' '}
                              <span className="text-xl font-extrabold text-white">
                                {tech.totalPoints}
                              </span>
                            </p>
                            {/* المخطط يبيّن العمود الواطي بنظرة وحدة — الرقم لوحده
                                ما يكول للموظف شنو يسوي حتى يحسّنه. */}
                            <button
                              onClick={() => setChartFor({ id: tech.employeeId, name: tech.employeeName })}
                              className="rounded-lg bg-white/20 px-4 py-1.5 text-sm font-bold text-white hover:bg-white/30"
                            >
                              📊 عرض المخطط مفصّلاً
                            </button>
                          </div>
                        </td>
                      </tr>
                    )}
                    </Fragment>
                    )
                  })}
                </tbody>
              </table>
            </div>
          </div>

          {chartFor && (
            <KpiBreakdownChart
              employeeId={chartFor.id}
              employeeName={chartFor.name}
              onClose={() => setChartFor(null)}
            />
          )}
        </>
      )}
    </div>
  )
}

// ─── Administrative Tab ───────────────────────────────────────────────────────

export function AdministrativeTab() {
  const { employee: currentUser, permissions } = useSession()
  const question = useInlineQuestion()
  const regulations = useOutputRegulations(orgAdmin(currentUser))
  const [clauseNotice, setClauseNotice] = useState('')
  const loadVersion = useRef({ version: 0 })
  const [evaluations, setEvaluations] = useState<KpiEvaluation[]>([])
  const [employees, setEmployees] = useState<Employee[]>([])
  const [criteria, setCriteria] = useState<KpiCriterion[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const [selectedEmployeeId, setSelectedEmployeeId] = useState('')
  const [deductCriteria, setDeductCriteria] = useState<string | null>(null)
  const [deductPoints, setDeductPoints] = useState(1)
  const [deductNotes, setDeductNotes] = useState('')
  // نشر المخالفة بلوحة الإعلانات — اختياري، ولمدة 3 أيام بس
  const [announceDeduction, setAnnounceDeduction] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [newCriterionLabel, setNewCriterionLabel] = useState('')
  // ملخص الأسبوع چان يعرض كل موظف نشط — ٤٥ صف أغلبهم 8/8 وبلا خصم،
  // وهذا الجدار هو الي يخلي الصفحة تنزل قبل ما توصل للسجل.
  const [showAllWeekly, setShowAllWeekly] = useState(false)
  const [weeklyRole, setWeeklyRole] = useState('')
  const [historyQuery, setHistoryQuery] = useState('')
  const [historyPage, setHistoryPage] = useState(1)
  const [historyPerPage, setHistoryPerPage] = useState(10)

  const isEvaluator = currentUser && (EVALUATOR_ROLES.includes(currentUser.role) || permissions.includes('auditing') || permissions.includes('kpi_management'))
  const canManageCriteria = currentUser?.role === 'ADMIN' || permissions.includes('kpi_criteria_management')

  const load = () => {
    const version = ++loadVersion.current.version
    Promise.all([api.getKpiEvaluations(), api.getEmployees(), api.getKpiCriteria()])
      .then(([evals, emps, crit]) => {
        if (version !== loadVersion.current.version) return
        setError(null)
        setEvaluations(evals)
        // ⚠️ كانت تشيل الفنيين ومدير النظام من القائمة. الكي بي اي مو
        // خاص بالإداريين — المدير يخصم من أي موظف بالشركة، والفني منهم.
        setEmployees(emps)
        setCriteria(crit)
      })
      .catch((e) => {
        if (version === loadVersion.current.version) setError(e.message)
      })
      .finally(() => {
        if (version === loadVersion.current.version) setLoading(false)
      })
  }

  useEffect(() => {
    const clock = loadVersion.current
    load()
    return () => { clock.version++ }
  }, [])

  // التقييمات الملغاة (المسترجعة) ما تدخل بحساب النقاط المتبقية ولا الخصم المالي
  const weeklyEvals = evaluations.filter((ev) => isThisWeek(ev.createdAt) && !ev.cancelled)

  // الشهر الحالي — نفس منطق الأسبوع بس بنطاق أوسع
  const isThisMonth = (iso: string) => {
    const d = new Date(iso)
    const now = new Date()
    return d.getFullYear() === now.getFullYear() && d.getMonth() === now.getMonth()
  }
  const monthlyEvals = evaluations.filter((ev) => isThisMonth(ev.createdAt) && !ev.cancelled)

  const monthlyByEmployee = monthlyEvals.reduce<
    Record<string, { name: string; totalPoints: number; totalIQD: number; count: number }>
  >((acc, ev) => {
    if (!acc[ev.employeeId]) {
      acc[ev.employeeId] = { name: ev.employee.name, totalPoints: 0, totalIQD: 0, count: 0 }
    }
    acc[ev.employeeId].totalPoints += deductedOf(ev)
    acc[ev.employeeId].totalIQD += deductedIQD(ev)
    acc[ev.employeeId].count += 1
    return acc
  }, {})

  // أكثر سبب تكرر بالشهر — يخلي المدير يشوف المشكلة المتكررة مو الحالات
  const monthlyTopReasons = Object.entries(
    monthlyEvals.reduce<Record<string, number>>((acc, ev) => {
      // السبب ينكتب «المعيار: تفاصيل» — نأخذ المعيار بس للتجميع
      const key = (ev.reason || 'بدون سبب').split(':')[0].trim()
      acc[key] = (acc[key] ?? 0) + 1
      return acc
    }, {}),
  ).sort((a, b) => b[1] - a[1]).slice(0, 5)

  const monthTotalPoints = monthlyEvals.reduce((n, ev) => n + deductedOf(ev), 0)
  const monthTotalIQD = monthlyEvals.reduce((n, ev) => n + deductedIQD(ev), 0)

  const weeklyByEmployee = weeklyEvals.reduce<
    Record<string, { name: string; totalPoints: number; totalIQD: number; deductions: KpiEvaluation[] }>
  >((acc, ev) => {
    if (!acc[ev.employeeId]) {
      acc[ev.employeeId] = { name: ev.employee.name, totalPoints: 0, totalIQD: 0, deductions: [] }
    }
    acc[ev.employeeId].totalPoints += deductedOf(ev)
    acc[ev.employeeId].totalIQD += deductedIQD(ev)
    if (ev.points < 0) acc[ev.employeeId].deductions.push(ev)
    return acc
  }, {})

  // صفوف ملخص الأسبوع: الي انخصم منهم بس، والباقين ينعدّون بسطر تحت
  // الجدول مع زر يعرضهم. المعلومة ما تضيع، بس الصفحة ما تبقى جداراً
  // من ٤٥ صف كلهم 8/8 وبلا خصم.
  const allWeeklyRows = employees
    .filter((e) => e.status === 'ACTIVE')
    .map((emp) => {
      const data = weeklyByEmployee[emp.id]
      const deducted = data?.totalPoints || 0
      return { emp, deducted, remaining: POINTS_PER_WEEK - deducted, iqd: data?.totalIQD || 0 }
    })
    .sort((a, b) => b.deducted - a.deducted)
  // قرار (ع) 10-08: كل دور ينفصل عن الثاني.
  const weeklyTabs = useRoleTabs(allWeeklyRows.map((r) => ({ ...r, role: r.emp.role })), weeklyRole, setWeeklyRole)
  const cleanWeeklyCount = weeklyTabs.list.filter((r) => r.deducted === 0).length
  const weeklyRows = showAllWeekly ? weeklyTabs.list : weeklyTabs.list.filter((r) => r.deducted > 0)

  const myWeekly = currentUser ? weeklyByEmployee[currentUser.id] : null
  const myDeductedPoints = myWeekly?.totalPoints || 0
  const myRemainingPoints = POINTS_PER_WEEK - myDeductedPoints

  // السجل چان ينرسم كامل بلا حد ويكبر للأبد. بحث + ترقيم بنفس مكوّن
  // Pager الي تستعمله شاشات الحجوزات والعملاء.
  // ⚠️ الترشيح بـmatches مو includes: يعالج الهمزة والتاء المربوطة
  // والأرقام الهندية، فالبحث بـ«احمد» يلگي «أحمد».
  const filteredEvals = evaluations.filter((ev) =>
    !historyQuery.trim() ||
    matches([ev.employee.name, ev.evaluator.name, ev.reason], historyQuery),
  )
  const historyStart = (historyPage - 1) * historyPerPage
  const pagedEvals = filteredEvals.slice(historyStart, historyStart + historyPerPage)

  const getPointColor = (deducted: number) => {
    if (deducted === 0) return 'text-green-600'
    if (deducted <= 3) return 'text-amber-600'
    return 'text-red-600'
  }

  const getBarColor = (deducted: number) => {
    if (deducted === 0) return 'bg-green-500'
    if (deducted <= 3) return 'bg-amber-500'
    return 'bg-red-500'
  }

  const handleDeduct = async () => {
    if (!currentUser || !selectedEmployeeId || !deductCriteria) return
    const criteriaLabel = criteria.find((c) => c.id === deductCriteria)?.label || ''
    const reason = deductNotes ? `${criteriaLabel}: ${deductNotes}` : criteriaLabel
    setSubmitting(true)
    try {
      await api.createKpiEvaluation({
        employeeId: selectedEmployeeId,
        evaluatorId: currentUser.id,
        points: deductPoints,
        reason,
        announce: announceDeduction,
      })
      setDeductCriteria(null)
      setDeductPoints(1)
      setDeductNotes('')
      setAnnounceDeduction(false)
      load()
    } catch (err) {
      notify(err instanceof Error ? err.message : 'حدث خطأ')
    } finally {
      setSubmitting(false)
    }
  }

  const handleDelete = async (id: string) => {
    if (!(await question.ask('هل أنت متأكد من حذف هذا التقييم؟'))) return
    try {
      await api.deleteKpiEvaluation(id)
      load()
    } catch (err) {
      notify(err instanceof Error ? err.message : 'حدث خطأ')
    }
  }

  // إرجاع نقطة: ما تنحذف — تضل بالسجل معلّمة "ملغاة" حتى المراقب يشوف تاريخها
  const handleCancel = async (id: string) => {
    if (!(await question.ask('استرجاع هذه النقطة؟ سيتوقف أثرها المالي لكنها تبقى في السجل.'))) return
    try {
      await api.cancelKpiEvaluation(id)
      load()
    } catch (err) {
      notify(err instanceof Error ? err.message : 'حدث خطأ')
    }
  }

  const handleAddCriterion = async () => {
    if (!newCriterionLabel.trim()) return
    try {
      await api.createKpiCriterion(newCriterionLabel.trim())
      setNewCriterionLabel('')
      load()
    } catch (err) {
      notify(err instanceof Error ? err.message : 'حدث خطأ')
    }
  }

  const handleDeleteCriterion = async (id: string) => {
    if (!(await question.ask('حذف نقطة مؤشر الأداء هذه نهائياً؟'))) return
    try {
      await api.deleteKpiCriterion(id)
      load()
    } catch (err) {
      notify(err instanceof Error ? err.message : 'حدث خطأ')
    }
  }

  if (loading) return <p className="mt-6 text-slate-400">جاري التحميل…</p>
  if (error)
    return (
      <p className="mt-6 rounded-lg bg-red-50 p-4 text-red-600">
        تعذر الاتصال بالخادم: {error}
      </p>
    )

  return (
    <div>
      {/* My weekly points */}
      {currentUser && currentUser.role !== 'TECHNICIAN' && (
        <div className="rounded-2xl border border-white bg-white p-6 shadow-[0_4px_20px_rgba(15,32,64,0.06)]">
          <div className="flex items-center justify-between">
            <div>
              <p className="text-sm text-slate-500">نقاطك هذا الأسبوع</p>
              <p className={`mt-1 text-3xl font-extrabold ${getPointColor(myDeductedPoints)}`}>
                {myRemainingPoints} / {POINTS_PER_WEEK}
              </p>
            </div>
            <div className="text-left">
              <p className="text-sm text-slate-500">إجمالي الخصم</p>
              <p className="mt-1 text-2xl font-bold text-red-600">
                {(myWeekly?.totalIQD || 0).toLocaleString()} د.ع
              </p>
            </div>
          </div>
          <div className="mt-4 h-4 w-full overflow-hidden rounded-full bg-slate-100">
            <div
              className={`h-full rounded-full transition-all ${getBarColor(myDeductedPoints)}`}
              style={{ width: `${(myRemainingPoints / POINTS_PER_WEEK) * 100}%` }}
            />
          </div>
          {myWeekly && myWeekly.deductions.length > 0 && (
            <div className="mt-4 space-y-2">
              <p className="text-sm font-medium text-slate-600">سجل الخصومات</p>
              {myWeekly.deductions.map((ev) => (
                <div
                  key={ev.id}
                  className="flex items-center justify-between rounded-xl bg-red-50 px-4 py-2"
                >
                  <div>
                    <span className="font-medium text-red-700">-{Math.abs(ev.points)} نقطة</span>
                    <span className="mr-3 text-sm text-slate-600">{ev.reason}</span>
                  </div>
                  <span className="text-sm text-slate-400">
                    {new Date(ev.createdAt).toLocaleDateString('ar-IQ')}
                  </span>
                </div>
              ))}
            </div>
          )}
        </div>
      )}

      {/* إدارة نقاط الكي بي اي — إضافة/حذف (صلاحية kpi_criteria_management) */}
      {question.dialog}
      {clauseNotice && <p role="status" className="org-ui org-notice">{clauseNotice}</p>}
      {regulations.error && (
        <p role="alert" className="org-ui org-error">
          لائحة الفقرات: {regulations.error}{' '}
          <button onClick={regulations.retry}>أعد جلب الفقرات</button>
        </p>
      )}
      {canManageCriteria && (
        <div className="mt-6 rounded-2xl border border-white bg-white p-6 shadow-[0_4px_20px_rgba(15,32,64,0.06)]">
          <h3 className="mb-4 text-lg font-bold text-brand-800">إدارة نقاط الكي بي اي</h3>
          <div className="flex gap-2">
            <input
              value={newCriterionLabel}
              onChange={(e) => setNewCriterionLabel(e.target.value)}
              placeholder="عنوان نقطة جديدة..."
              className="flex-1 rounded-xl border border-gray-300 px-4 py-2.5 text-right outline-none focus:border-brand-500"
            />
            <button
              onClick={handleAddCriterion}
              className="rounded-xl bg-gradient-to-l from-brand-500 to-brand-800 px-5 py-2.5 font-medium text-white"
            >
              إضافة
            </button>
          </div>
          <div className="mt-4 flex flex-wrap gap-2">
            {criteria.map((c) => (
              <div
                key={c.id}
                className="w-full min-w-0 rounded-2xl bg-slate-100 px-4 py-3 text-sm text-slate-700"
              >
                <div className="flex items-center justify-between gap-2"><span>{c.label}</span>
                <button
                  onClick={() => handleDeleteCriterion(c.id)}
                  className="text-red-500 hover:text-red-700"
                  title="حذف"
                >
                  ✕
                </button>
                </div>
                <OutputClauseBinding
                  kind="criterion" id={c.id} clause={c.clause} clauses={regulations.clauses}
                  onSaved={(clause) => {
                    setCriteria((rows) => rows.map((row) => row.id === c.id ? { ...row, clause } : row))
                    setClauseNotice('حُفظ ربط فقرة معيار مؤشر الأداء.')
                    load()
                  }}
                />
              </div>
            ))}
          </div>
        </div>
      )}

      {/* Evaluator section */}
      {isEvaluator && (
        <>
          <div className="mt-6 rounded-2xl border border-white bg-white p-6 shadow-[0_4px_20px_rgba(15,32,64,0.06)]">
            <h3 className="text-lg font-bold text-brand-800">خصم نقاط موظف</h3>
            <p className="mb-4 mt-1 text-sm text-slate-500">
              يشمل كل موظفي الشركة — فنيين، مصممين، مبيعات، محاسبة، إداريين.
            </p>
            <div className="mb-4">
              <label className="mb-1 block text-sm font-medium text-slate-600">اختر الموظف</label>
              <select
                value={selectedEmployeeId}
                onChange={(e) => setSelectedEmployeeId(e.target.value)}
                className="w-full rounded-xl border border-gray-300 px-4 py-3 text-right outline-none focus:border-brand-500"
              >
                <option value="">اختر الموظف</option>
                {employees
                  .filter((e) => e.status === 'ACTIVE')
                  .map((emp) => {
                    const empWeekly = weeklyByEmployee[emp.id]
                    const remaining = POINTS_PER_WEEK - (empWeekly?.totalPoints || 0)
                    return (
                      <option key={emp.id} value={emp.id}>
                        {emp.name} ({remaining}/{POINTS_PER_WEEK} نقطة)
                      </option>
                    )
                  })}
              </select>
            </div>

            {selectedEmployeeId && (
              <>
                {(() => {
                  const empW = weeklyByEmployee[selectedEmployeeId]
                  const deducted = empW?.totalPoints || 0
                  const remaining = POINTS_PER_WEEK - deducted
                  return (
                    <div className="mb-4 flex items-center gap-4">
                      <div className="flex-1">
                        <div className="h-3 w-full overflow-hidden rounded-full bg-slate-100">
                          <div
                            className={`h-full rounded-full ${getBarColor(deducted)}`}
                            style={{ width: `${(remaining / POINTS_PER_WEEK) * 100}%` }}
                          />
                        </div>
                      </div>
                      <span className={`font-bold ${getPointColor(deducted)}`}>
                        {remaining}/{POINTS_PER_WEEK}
                      </span>
                    </div>
                  )
                })()}

                <p className="mb-3 text-sm font-medium text-slate-600">اختر معيار الخصم</p>
                <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                  {criteria.map((c) => (
                    <button
                      key={c.id}
                      type="button"
                      onClick={() => setDeductCriteria(deductCriteria === c.id ? null : c.id)}
                      className={`rounded-2xl border-2 p-4 text-center transition-all ${
                        deductCriteria === c.id
                          ? 'border-red-400 bg-red-50 shadow-md'
                          : 'border-slate-200 bg-white hover:border-red-200 hover:bg-red-50/50'
                      }`}
                    >
                      <span className="mt-1 block text-xs font-medium text-slate-700">
                        {c.label}
                      </span>
                    </button>
                  ))}
                  {criteria.length === 0 && (
                    <p className="col-span-full text-center text-sm text-slate-400">لا توجد نقاط كي بي اي بعد</p>
                  )}
                </div>

                {deductCriteria && (
                  <div className="mt-4 rounded-xl border border-red-100 bg-red-50/50 p-4">
                    <p className="mb-3 font-medium text-red-800">
                      خصم: {criteria.find((c) => c.id === deductCriteria)?.label}
                    </p>
                    <div className="grid grid-cols-2 gap-4">
                      <div>
                        <label className="mb-1 block text-sm font-medium text-slate-600">
                          عدد النقاط
                        </label>
                        <select
                          value={deductPoints}
                          onChange={(e) => setDeductPoints(Number(e.target.value))}
                          className="w-full rounded-xl border border-gray-300 px-4 py-3 text-right outline-none focus:border-brand-500"
                        >
                          {Array.from({ length: 8 }, (_, i) => i + 1).map((n) => (
                            <option key={n} value={n}>
                              {n} نقطة ({(n * IQD_PER_POINT).toLocaleString()} د.ع)
                            </option>
                          ))}
                        </select>
                      </div>
                      <div>
                        <label className="mb-1 block text-sm font-medium text-slate-600">
                          ملاحظات
                        </label>
                        <input
                          value={deductNotes}
                          onChange={(e) => setDeductNotes(e.target.value)}
                          className="w-full rounded-xl border border-gray-300 px-4 py-3 text-right outline-none focus:border-brand-500"
                          placeholder="تفاصيل إضافية..."
                        />
                      </div>
                    </div>
                    {/* نشر المخالفة بالشريط — قرار المدير، ولثلاثة أيام
                        بعدها تنطفي لحالها */}
                    <label className="mt-3 flex cursor-pointer items-start gap-2 rounded-xl border border-amber-200 bg-amber-50 px-4 py-3">
                      <input
                        type="checkbox"
                        checked={announceDeduction}
                        onChange={(e) => setAnnounceDeduction(e.target.checked)}
                        className="mt-0.5"
                      />
                      <span className="text-sm text-amber-900">
                        <span className="font-bold">📢 انشرها بلوحة الإعلانات</span>
                        <span className="block text-xs text-amber-700">
                          تظهر في الشريط المتحرك لكل الموظفين مدة ٣ أيام، ثم تختفي تلقائياً.
                        </span>
                      </span>
                    </label>
                    <button
                      onClick={handleDeduct}
                      disabled={submitting}
                      className="mt-3 w-full rounded-xl bg-red-600 px-6 py-3 font-bold text-white shadow transition-all hover:bg-red-700 disabled:opacity-50"
                    >
                      {submitting ? 'جاري الحفظ...' : `خصم ${deductPoints} نقطة`}
                    </button>
                  </div>
                )}
              </>
            )}
          </div>

          {/* Weekly overview */}
          <div className="mt-6 overflow-hidden rounded-2xl border border-white bg-white shadow-[0_4px_20px_rgba(15,32,64,0.06)]">
            <div className="p-5">
              <h3 className="text-lg font-bold text-brand-800">ملخص الأسبوع</h3>
              <div className="mt-3">{weeklyTabs.tabs}</div>
            </div>
            <div className="overflow-x-auto">
              <table className="min-w-full divide-y divide-gray-200 text-right">
                <thead className="bg-gradient-to-l from-brand-500 to-brand-800 text-white">
                  <tr>
                    <th className="px-4 py-3 text-sm font-semibold">الموظف</th>
                    <th className="px-4 py-3 text-sm font-semibold">النقاط المتبقية</th>
                    <th className="px-4 py-3 text-sm font-semibold">الخصومات</th>
                    <th className="px-4 py-3 text-sm font-semibold">المبلغ (د.ع)</th>
                    <th className="px-4 py-3 text-sm font-semibold">الحالة</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {weeklyRows.map(({ emp, deducted, remaining, iqd }) => (
                      <tr key={emp.id} className="transition-colors hover:bg-slate-50">
                        <td className="px-4 py-3 font-medium">{emp.name}</td>
                        <td className="px-4 py-3">
                          <div className="flex items-center gap-2">
                            <div className="h-2.5 w-20 overflow-hidden rounded-full bg-slate-100">
                              <div
                                className={`h-full rounded-full ${getBarColor(deducted)}`}
                                style={{ width: `${(remaining / POINTS_PER_WEEK) * 100}%` }}
                              />
                            </div>
                            <span className={`text-sm font-bold ${getPointColor(deducted)}`}>
                              {remaining}/{POINTS_PER_WEEK}
                            </span>
                          </div>
                        </td>
                        <td className="px-4 py-3">
                          {deducted > 0 ? (
                            <span className="rounded-full bg-red-100 px-3 py-1 text-sm font-bold text-red-700">
                              -{deducted}
                            </span>
                          ) : (
                            <span className="rounded-full bg-green-100 px-3 py-1 text-sm font-bold text-green-700">
                              0
                            </span>
                          )}
                        </td>
                        <td className="px-4 py-3 font-bold text-red-600">
                          {iqd > 0 ? `${iqd.toLocaleString()} د.ع` : '-'}
                        </td>
                        <td className="px-4 py-3">
                          <span
                            className={`inline-block h-3 w-3 rounded-full ${
                              deducted === 0
                                ? 'bg-green-500'
                                : deducted <= 3
                                  ? 'bg-amber-500'
                                  : 'bg-red-500'
                            }`}
                          />
                        </td>
                      </tr>
                    ))}
                  {weeklyRows.length === 0 && (
                    <tr>
                      <td colSpan={5} className="px-4 py-6 text-center text-slate-400">
                        {cleanWeeklyCount > 0
                          ? 'لا يوجد أي خصم هذا الأسبوع — الجميع ملتزمون 👌'
                          : 'لا يوجد موظفون'}
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
            {cleanWeeklyCount > 0 && (
              <button
                onClick={() => setShowAllWeekly(!showAllWeekly)}
                className="w-full border-t border-slate-100 px-5 py-3 text-sm font-medium text-brand-700 transition-colors hover:bg-slate-50"
              >
                {showAllWeekly
                  ? 'أخفِ من ليس عليهم خصم'
                  : `${cleanWeeklyCount} موظف بلا خصم هذا الأسبوع — اعرضهم`}
              </button>
            )}
          </div>

          {/* ملخص الشهر — جنب ملخص الأسبوع. الأسبوعي يبيّن الحالة
              الحالية (شكد باقي لكل موظف)، والشهري يبيّن الاتجاه: منو
              أكثر واحد انخصم، وشنو السبب المتكرر. */}
          <div className="mt-6 overflow-hidden rounded-2xl border border-white bg-white shadow-[0_4px_20px_rgba(15,32,64,0.06)]">
            <div className="flex flex-wrap items-center justify-between gap-3 p-5">
              <h3 className="text-lg font-bold text-brand-800">ملخص الشهر</h3>
              <div className="flex flex-wrap gap-2 text-xs font-bold">
                <span className="rounded-full bg-slate-100 px-3 py-1 text-slate-600">
                  مخالفات: {monthlyEvals.length}
                </span>
                <span className="rounded-full bg-red-100 px-3 py-1 text-red-700">
                  نقاط مخصومة: {monthTotalPoints}
                </span>
                <span className="rounded-full bg-amber-100 px-3 py-1 text-amber-800">
                  إجمالي الخصم: {monthTotalIQD.toLocaleString()} د.ع
                </span>
                <span className="rounded-full bg-emerald-100 px-3 py-1 text-emerald-700">
                  موظفين بلا مخالفة: {employees.filter((e) => e.status === 'ACTIVE' && !monthlyByEmployee[e.id]).length}
                </span>
              </div>
            </div>

            {monthlyEvals.length === 0 ? (
              <p className="px-5 pb-6 text-sm text-slate-400">لا توجد أي مخالفة هذا الشهر — الجميع ملتزمون 👌</p>
            ) : (
              <div className="grid grid-cols-1 gap-0 lg:grid-cols-3">
                {/* الموظفين حسب الخصم */}
                <div className="overflow-x-auto lg:col-span-2">
                  <table className="min-w-full divide-y divide-gray-200 text-right">
                    <thead className="bg-slate-50">
                      <tr>
                        <th className="px-4 py-2 text-sm font-semibold text-slate-600">الموظف</th>
                        <th className="px-4 py-2 text-sm font-semibold text-slate-600">عدد المخالفات</th>
                        <th className="px-4 py-2 text-sm font-semibold text-slate-600">النقاط</th>
                        <th className="px-4 py-2 text-sm font-semibold text-slate-600">الخصم (د.ع)</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-slate-100">
                      {Object.entries(monthlyByEmployee)
                        .sort((a, b) => a[1].totalPoints - b[1].totalPoints)
                        .map(([id, m]) => (
                          <tr key={id} className="hover:bg-slate-50">
                            <td className="px-4 py-2 font-medium">{m.name}</td>
                            <td className="px-4 py-2 text-slate-600">{m.count}</td>
                            <td className="px-4 py-2">
                              <span className="rounded-full bg-red-100 px-3 py-1 text-sm font-bold text-red-700">
                                {m.totalPoints}
                              </span>
                            </td>
                            <td className="px-4 py-2 font-bold text-red-600">
                              {m.totalIQD > 0 ? m.totalIQD.toLocaleString() : '-'}
                            </td>
                          </tr>
                        ))}
                    </tbody>
                  </table>
                </div>

                {/* الأسباب المتكررة — هاي الي تقول للمدير وين المشكلة */}
                <div className="border-t border-slate-100 p-5 lg:border-r lg:border-t-0">
                  <h4 className="mb-3 text-sm font-bold text-slate-700">أكثر الأسباب تكراراً</h4>
                  <div className="space-y-2">
                    {monthlyTopReasons.map(([reason, n]) => (
                      <div key={reason}>
                        <div className="flex items-center justify-between text-xs">
                          <span className="text-slate-600">{reason}</span>
                          <span className="font-bold text-slate-500">{n}</span>
                        </div>
                        <div className="mt-1 h-2 w-full overflow-hidden rounded-full bg-slate-100">
                          <div
                            className="h-full rounded-full bg-brand-500"
                            style={{ width: `${(n / monthlyTopReasons[0][1]) * 100}%` }}
                          />
                        </div>
                      </div>
                    ))}
                  </div>
                </div>
              </div>
            )}
          </div>

          {/* Full history */}
          <div className="mt-6 overflow-hidden rounded-2xl border border-white bg-white shadow-[0_4px_20px_rgba(15,32,64,0.06)]">
            <div className="space-y-3 p-5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h3 className="text-lg font-bold text-brand-800">سجل التقييمات</h3>
                <span className="rounded-full bg-slate-100 px-3 py-1 text-xs font-bold text-slate-600">
                  {filteredEvals.length} تقييم
                </span>
              </div>
              <SearchBar
                value={historyQuery}
                onChange={(v) => {
                  setHistoryQuery(v)
                  setHistoryPage(1)
                }}
                placeholder="ابحث باسم الموظف أو المقيّم أو السبب..."
              />
            </div>
            <div className="overflow-x-auto">
              <table className="min-w-full divide-y divide-gray-200 text-right">
                <thead className="bg-gradient-to-l from-brand-500 to-brand-800 text-white">
                  <tr>
                    <th className="px-4 py-3 text-sm font-semibold">الموظف</th>
                    <th className="px-4 py-3 text-sm font-semibold">المقيّم</th>
                    <th className="px-4 py-3 text-sm font-semibold">النقاط</th>
                    <th className="px-4 py-3 text-sm font-semibold">السبب</th>
                    <th className="px-4 py-3 text-sm font-semibold">مبلغ الخصم</th>
                    <th className="px-4 py-3 text-sm font-semibold">التاريخ</th>
                    <th className="px-4 py-3 text-sm font-semibold">إجراءات</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100">
                  {pagedEvals.map((ev) => (
                    <tr key={ev.id} className={`transition-colors hover:bg-slate-50 ${ev.cancelled ? 'opacity-50' : ''}`}>
                      <td className="px-4 py-3 font-medium">{ev.employee.name}</td>
                      <td className="px-4 py-3 text-slate-500">{ev.evaluator.name}</td>
                      <td className="px-4 py-3">
                        <span className={`rounded-full px-3 py-1 text-sm font-bold ${ev.cancelled ? 'bg-slate-100 text-slate-400 line-through' : 'bg-brand-50 text-brand-700'}`}>
                          {ev.points > 0 ? `+${ev.points}` : ev.points}
                        </span>
                      </td>
                      <td className="px-4 py-3 text-slate-600">
                        {ev.reason || '-'}
                        {ev.cancelled && (
                          <div className="mt-1 text-xs font-bold text-amber-600">
                            {ev.cancelNote === 'MONTHLY_RESET' ? '↩️ رجعت بالتصفير الشهري' : <>⚠ ملغاة {ev.cancelledByEmployee ? `(بواسطة ${ev.cancelledByEmployee.name})` : ''}</>}
                            {ev.cancelledAt && ` — ${new Date(ev.cancelledAt).toLocaleDateString('ar-IQ')}`}
                          </div>
                        )}
                      </td>
                      <td className={`px-4 py-3 font-bold ${ev.cancelled ? 'text-slate-300 line-through' : 'text-red-600'}`}>
                        {ev.deductionAmount.toLocaleString()} د.ع
                      </td>
                      <td className="px-4 py-3 text-slate-500">
                        {new Date(ev.createdAt).toLocaleDateString('ar-IQ')}
                      </td>
                      <td className="px-4 py-3">
                        <div className="flex gap-2">
                          {!ev.cancelled && (
                            <button
                              onClick={() => handleCancel(ev.id)}
                              className="rounded-lg bg-amber-100 px-3 py-1 text-sm font-medium text-amber-700 transition-colors hover:bg-amber-200"
                            >
                              استرجاع
                            </button>
                          )}
                          <button
                            onClick={() => handleDelete(ev.id)}
                            className="rounded-lg bg-red-100 px-3 py-1 text-sm font-medium text-red-700 transition-colors hover:bg-red-200"
                          >
                            حذف
                          </button>
                        </div>
                      </td>
                    </tr>
                  ))}
                  {filteredEvals.length === 0 && (
                    <tr>
                      <td colSpan={7} className="px-4 py-6 text-center text-slate-400">
                        {historyQuery.trim()
                          ? `لا يوجد تقييم يطابق «${historyQuery}»`
                          : 'لا توجد تقييمات بعد'}
                      </td>
                    </tr>
                  )}
                </tbody>
              </table>
            </div>
            {filteredEvals.length > 0 && (
              <div className="border-t border-slate-100 px-5 py-3">
                <Pager
                  page={historyPage}
                  perPage={historyPerPage}
                  total={filteredEvals.length}
                  unit="تقييم"
                  onPage={setHistoryPage}
                  onPerPage={setHistoryPerPage}
                />
              </div>
            )}
          </div>
        </>
      )}
    </div>
  )
}

// ─── Main Page ────────────────────────────────────────────────────────────────

export default function KpiPage({ embedded }: { embedded?: boolean } = {}) {
  const [activeTab, setActiveTab] = useState<'technician' | 'admin'>('technician')

  return (
    <div>
      {!embedded && (
      <div>
        <h2 className="text-2xl font-bold text-brand-900">تقييم الأداء (KPI)</h2>
        <p className="mt-1 text-slate-500">نظام النقاط الذكي للفنيين والنقاط الإدارية</p>
      </div>
      )}

      {/* Tabs */}
      <div className="mt-6 flex gap-2">
        <button
          onClick={() => setActiveTab('technician')}
          className={`rounded-xl px-6 py-3 text-sm font-bold transition-all ${
            activeTab === 'technician'
              ? 'bg-gradient-to-l from-brand-500 to-brand-800 text-white shadow'
              : 'border bg-white text-slate-600 hover:bg-slate-50'
          }`}
        >
          نقاط الفنيين
        </button>
        <button
          onClick={() => setActiveTab('admin')}
          className={`rounded-xl px-6 py-3 text-sm font-bold transition-all ${
            activeTab === 'admin'
              ? 'bg-gradient-to-l from-brand-500 to-brand-800 text-white shadow'
              : 'border bg-white text-slate-600 hover:bg-slate-50'
          }`}
        >
          نقاط إدارية
        </button>
      </div>

      {/* Tab content */}
      <div className="mt-6">
        {activeTab === 'technician' ? <TechnicianTab /> : <AdministrativeTab />}
      </div>
    </div>
  )
}
