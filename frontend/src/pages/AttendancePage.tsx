import LateExcusePanel from '../components/LateExcusePanel'
import ScoreReviewPanel from '../components/ScoreReviewPanel'
import { Fragment, useEffect, useMemo, useState, useCallback } from 'react'
import { useNavigate } from 'react-router-dom'
import { useSession, isAdminOrOwner } from '../session'
import { api, LEAVE_KINDS, type MonthlyAttendanceReport, type EmployeeDailyAttendanceSummary, type OpenSessionResponse, type DailyAttendance, type LeaveRequest, type LeaveKind } from '../api'
import { countAbsentDays, countLateDays, isLateDay, isWeekend, movementsOf, type Movement } from '../attendanceStats'
import { todayBaghdad } from '../utils/format'
import { BTN_SUCCESS } from '../ui/classes'

/* ───── helpers ───── */

function fmtTime(iso: string | null): string {
  if (!iso) return '—'
  return new Date(iso).toLocaleTimeString('ar-IQ', { hour: '2-digit', minute: '2-digit' })
}

function fmtHours(minutes: number): string {
  const h = Math.floor(minutes / 60)
  const m = minutes % 60
  if (h === 0) return `${m} دقيقة`
  if (m === 0) return `${h} ساعة`
  return `${h} ساعة و ${m} دقيقة`
}

function elapsedSince(iso: string): string {
  const diffMs = Date.now() - new Date(iso).getTime()
  if (diffMs < 0) return '٠ دقائق'
  const diffMin = Math.floor(diffMs / 60000)
  return fmtHours(diffMin)
}

function currentMonthKey(): string {
  const now = new Date()
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`
}

function shiftMonth(month: string, delta: number): string {
  const [y, m] = month.split('-').map(Number)
  const d = new Date(y, m - 1 + delta, 1)
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}`
}

function monthLabel(month: string): string {
  const [y, m] = month.split('-').map(Number)
  return new Date(y, m - 1, 1).toLocaleDateString('ar-IQ', { year: 'numeric', month: 'long' })
}

/* ───── Component ───── */

export default function AttendancePage({ embedded }: { embedded?: boolean } = {}) {
  const { employee, permissions } = useSession()
  const navigate = useNavigate()

  const [openSession, setOpenSession] = useState<OpenSessionResponse | null>(null)
  const [loading, setLoading] = useState(true)
  const [justCheckedIn, setJustCheckedIn] = useState(false)
  const [justCheckedOut, setJustCheckedOut] = useState(false)
  const [elapsed, setElapsed] = useState('')
  const [month, setMonth] = useState(currentMonthKey())
  const [report, setReport] = useState<MonthlyAttendanceReport | null>(null)
  const [todaySummary, setTodaySummary] = useState<EmployeeDailyAttendanceSummary[]>([])
  const [error, setError] = useState('')
  const [viewedEmployeeId, setViewedEmployeeId] = useState<string>('')
  // «عرض السجل» و«عرض التفاصيل» يفتحون نفس اللوحة — الحركات الكاملة
  const [showAllMovements, setShowAllMovements] = useState(false)
  const [myLeaves, setMyLeaves] = useState<LeaveRequest[]>([])
  const [panel, setPanel] = useState<'att' | 'sum' | 'leave' | null>(null)

  const loadMyLeaves = useCallback(() => {
    api.getMyLeaves().then(setMyLeaves).catch(() => setMyLeaves([]))
  }, [])
  useEffect(() => { loadMyLeaves() }, [loadMyLeaves])

  const isAdmin = isAdminOrOwner(employee) || employee?.role === 'MONITOR' || permissions.includes('monitoring')
  // تصدير جدول الدوام مو لكل موظف — للمراقب ومدير النظام والمالك بس،
  // أو لمن ينطيه المدير صلاحية المراقبة صراحةً.
  const canExport = isAdmin
  // (ع) 10-13: المالك والمدير ما عدهم «جدول دوامي» — يشوفون دوام الموظفين بس
  const isTop = isAdminOrOwner(employee)

  const loadOpenSession = useCallback(() => {
    if (!employee) return
    api.getMyOpenSession().then(setOpenSession).catch(() => setOpenSession(null)).finally(() => setLoading(false))
  }, [employee])

  const targetEmployeeId = viewedEmployeeId || employee?.id || ''

  const loadReport = useCallback(() => {
    if (!targetEmployeeId) return
    api.getMonthlyAttendance(targetEmployeeId, month).then(setReport).catch(() => setReport(null))
  }, [targetEmployeeId, month])

  useEffect(() => { loadOpenSession() }, [loadOpenSession])
  useEffect(() => { loadReport() }, [loadReport])
  useEffect(() => {
    if (isAdmin) api.getTodaySummary().then(setTodaySummary).catch(() => setTodaySummary([]))
  }, [isAdmin])

  const today = openSession?.open ?? null

  useEffect(() => {
    if (!today?.checkIn) return
    // Initializing the elapsed-time display synchronously (before the 60s tick) so the
    // timer doesn't show a stale/blank value for a minute is intentional here.
    // eslint-disable-next-line react-hooks/set-state-in-effect
    setElapsed(elapsedSince(today.checkIn))
    const interval = setInterval(() => setElapsed(elapsedSince(today.checkIn)), 60000)
    return () => clearInterval(interval)
  }, [today])

  const handleCheckIn = useCallback(async () => {
    try {
      setError('')
      await api.checkIn()
      loadOpenSession()
      loadReport()
      setJustCheckedIn(true)
      setTimeout(() => navigate('/'), 2000)
    } catch (e) {
      setError(e instanceof Error ? e.message : 'تعذر تسجيل الحضور')
    }
  }, [navigate, loadReport, loadOpenSession])

  const handleCheckOut = useCallback(async () => {
    try {
      setError('')
      await api.checkOut()
      loadOpenSession()
      loadReport()
      setJustCheckedOut(true)
    } catch (e) {
      setError(e instanceof Error ? e.message : 'تعذر تسجيل الانصراف')
    }
  }, [loadReport, loadOpenSession])

  if (!employee || loading) return null

  /* ── Just checked in: success screen ── */
  if (justCheckedIn && today) {
    return (
      <div dir="rtl" className="flex min-h-[80vh] items-center justify-center p-4">
        <div className="w-full max-w-md rounded-2xl bg-white p-10 text-center shadow-[0_4px_20px_rgba(15,32,64,0.06)]">
          <div className="mx-auto mb-6 flex h-24 w-24 items-center justify-center rounded-full bg-green-100">
            <svg className="h-14 w-14 text-green-600" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2.5}>
              <path strokeLinecap="round" strokeLinejoin="round" d="M5 13l4 4L19 7" />
            </svg>
          </div>
          <h2 className="mb-2 text-2xl font-bold text-green-700">شكراً! تم تسجيل حضورك</h2>
          <p className="text-lg text-gray-600">وقت الحضور: {fmtTime(today.checkIn)}</p>
          <p className="mt-4 text-sm text-gray-400">جارٍ التحويل إلى لوحة التحكم...</p>
        </div>
      </div>
    )
  }

  // ── أرقام الشهر ──
  const shiftStart = employee.shiftStart ?? null
  const lateDays = countLateDays(report, shiftStart)
  const absentDays = countAbsentDays(report, month)
  const todayMinutes = openSession?.totalMinutes ?? 0

  // حركات اليوم: من جلسات اليوم نفسه بالتقرير الشهري
  const todayKey = todayBaghdad()
  const todayRecord: DailyAttendance | null =
    report?.days.find((d) => d.date.slice(0, 10) === todayKey) ?? null
  const movements = movementsOf(todayRecord)

  return (
    <div dir="rtl" className="w-full space-y-5 p-4">
      {!embedded && <LateExcusePanel />}
      {!embedded && <ScoreReviewPanel />}
      {/* ═══ العنوان ═══ — يختفي لمن الشاشة مضمَّنة (مثلاً بالرئيسية)،
          حتى ما تصير ترويستان فوگ بعض. */}
      {!embedded && (
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-3">
            <span className="flex h-11 w-11 items-center justify-center rounded-xl bg-sky-50 text-xl">🕐</span>
            <div>
              <h1 className="text-2xl font-black text-[#0f2040]">{isTop ? 'جدول دوام الموظفين' : 'جدول دوامي'}</h1>
              <p className="text-xs text-slate-500">{isTop ? 'حضور الموظفين اليوم، واختر موظفاً للاطلاع على سجله الشهري' : 'متابعة حضورك وانصرافك وطلبات الإجازة من مكان واحد'}</p>
            </div>
          </div>
          <span className="rounded-lg bg-white px-3 py-1.5 text-xs font-bold text-slate-600 shadow-sm">
            📅 {new Date().toLocaleDateString('ar-IQ', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' })}
          </span>
        </div>
      )}

      {error && (
        <div className="rounded-xl border-2 border-red-300 bg-red-50 px-4 py-3 text-sm font-bold text-red-700">{error}</div>
      )}

      {/* ═══ ترتيب (ع) 10-08: ثلاث بطاقات تنفتح — الحضور، ملخص اليوم، طلب إجازة ═══ */}
      {isTop && <AdminTable records={todaySummary} />}

      {!isTop && (
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <ActionCard
          tone="emerald" icon="👆" title={today ? 'متواجد بالشركة' : 'تسجيل حضور'}
          subtitle={today ? `من ${fmtTime(today.checkIn)} · ${elapsed}` : 'اضغط لتسجيل حضورك الآن'}
          open={panel === 'att'} onClick={() => setPanel(panel === 'att' ? null : 'att')}
        />
        <ActionCard
          tone="sky" icon="📄" title="ملخص اليوم"
          subtitle={`${fmtHours(todayMinutes)} · ${todayRecord ? todayRecord.sessions.length : 0} جلسات`}
          open={panel === 'sum'} onClick={() => setPanel(panel === 'sum' ? null : 'sum')}
        />
        <ActionCard
          tone="amber" icon="✈️" title="طلب إجازة"
          subtitle="قدّم طلب إجازة جديد أو راجع طلباتك السابقة"
          open={panel === 'leave'} onClick={() => setPanel(panel === 'leave' ? null : 'leave')}
        />
      </div>
      )}

      {panel === 'att' && (
        <div className="rounded-2xl border border-slate-200 bg-white p-6 shadow-sm">
          <div className="flex flex-col items-center gap-5 sm:flex-row-reverse sm:items-center sm:justify-between">
            {/* الدائرة */}
            <div className="relative flex h-40 w-40 shrink-0 items-center justify-center">
              <span className={`absolute inset-0 rounded-full ${today ? 'bg-emerald-100' : 'bg-slate-100'}`} />
              <span className={`absolute inset-4 rounded-full ${today ? 'bg-emerald-200/70' : 'bg-slate-200/70'}`} />
              {today && <span className="absolute inset-0 animate-ping rounded-full bg-emerald-300 opacity-30" />}
              <button
                onClick={today ? undefined : handleCheckIn}
                disabled={!!today}
                className={`relative z-10 flex h-24 w-24 items-center justify-center rounded-full shadow-lg transition ${
                  today
                    ? 'bg-gradient-to-br from-emerald-500 to-emerald-600 cursor-default'
                    : 'bg-gradient-to-br from-sky-500 to-sky-600 hover:scale-105'
                }`}
                aria-label={today ? 'متواجد' : 'سجّل حضورك'}
              >
                <svg className="h-11 w-11 text-white" fill="none" viewBox="0 0 24 24" stroke="currentColor" strokeWidth={2}>
                  <path strokeLinecap="round" strokeLinejoin="round" d="M9 12l2 2 4-4m5.618-4.016A11.955 11.955 0 0112 2.944a11.955 11.955 0 01-8.618 3.04A12.02 12.02 0 003 9c0 5.591 3.824 10.29 9 11.622 5.176-1.332 9-6.03 9-11.622 0-1.042-.133-2.052-.382-3.016z" />
                </svg>
              </button>
            </div>

            {/* النص والأزرار */}
            <div className="flex-1 text-center sm:text-right">
              <h3 className="text-2xl font-black text-[#0f2040]">
                {today ? 'متواجد بالشركة' : 'ما سجّلت حضورك بعد'}
              </h3>
              <p className={`mt-1 text-sm font-bold ${today ? 'text-emerald-600' : 'text-slate-500'}`}>
                {today ? '✅ تم تسجيل الحضور بنجاح' : 'اضغط الزر حتى تسجّل حضورك'}
              </p>

              {today && (
                <div className="mt-4 inline-block rounded-xl border border-slate-200 bg-slate-50 px-5 py-3">
                  <p className="text-[11px] text-slate-500">وقت الحضور</p>
                  <p className="text-lg font-black text-emerald-700">{fmtTime(today.checkIn)}</p>
                  <p className="mt-0.5 text-[11px] text-slate-500">هذه الجلسة: {elapsed}</p>
                </div>
              )}

              {justCheckedOut && (
                <p className="mt-3 text-sm font-bold text-emerald-600">شكراً لك، أحسنت العمل اليوم!</p>
              )}

              <div className="mt-5 flex flex-wrap justify-center gap-2 sm:justify-start">
                {today ? (
                  <button
                    onClick={handleCheckOut}
                    className="rounded-xl bg-[#2c5aad] px-5 py-2.5 text-sm font-bold text-white shadow-md transition hover:bg-[#24488c]"
                  >
                    ⬅️ تسجيل الانصراف
                  </button>
                ) : (
                  <button
                    onClick={handleCheckIn}
                    className={BTN_SUCCESS}
                  >
                    ✅ تسجيل الحضور
                  </button>
                )}
                <button
                  onClick={() => setShowAllMovements((v) => !v)}
                  className="rounded-xl border border-slate-300 bg-white px-5 py-2.5 text-sm font-bold text-slate-600 transition hover:bg-slate-50"
                >
                  ☰ عرض السجل
                </button>
              </div>
            </div>
          </div>
        </div>
      )}

      {panel === 'sum' && (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
            <div className="space-y-2.5">
              <SummaryRow icon="🕐" label="إجمالي ساعات اليوم" value={fmtHours(todayMinutes)} />
              <SummaryRow
                icon="⏱️" label="الجلسة الحالية"
                value={today ? `${fmtTime(today.checkIn)} — الآن` : 'لا توجد جلسة مفتوحة'}
              />
              <SummaryRow icon="🔁" label="عدد جلسات اليوم" value={todayRecord ? `${todayRecord.sessions.length}` : '0'} />
            </div>
          </div>
          <MovementsPanel movements={movements} expanded={showAllMovements} onToggle={() => setShowAllMovements((v) => !v)} />
        </div>
      )}

      {/* «طلب الإجازة يكون من داخل» — جزء من جدول دوامك. */}
      {panel === 'leave' && <LeavePanel onSubmitted={loadMyLeaves} leaves={myLeaves} />}

      {/* المالك والمدير: اختيار الموظف فوگ السجل */}
      {isTop && (
        <div className="flex items-center gap-3 rounded-2xl bg-white p-4 shadow-[0_4px_20px_rgba(15,32,64,0.06)]">
          <label className="text-sm font-semibold text-gray-600">سجل الدوام الشهري للموظف:</label>
          <select value={viewedEmployeeId} onChange={(e) => setViewedEmployeeId(e.target.value)}
            className="rounded-lg border border-gray-200 px-3 py-1.5 text-sm">
            <option value="">— اختر موظفاً —</option>
            {todaySummary.filter(s => s.employeeId !== employee.id).map(s => (
              <option key={s.employeeId} value={s.employeeId}>{s.employee?.name || s.employeeId}</option>
            ))}
          </select>
        </div>
      )}

      {/* ═══ سجل الدوام الشهري — كل أيام الشهر بجدول واحد ═══ */}
      {(!isTop || viewedEmployeeId) && <MonthlyView
        month={month} setMonth={setMonth} report={report}
        employeeId={targetEmployeeId} canExport={canExport}
        shiftStart={shiftStart} lateDays={lateDays} absentDays={absentDays}
        leaves={viewedEmployeeId ? [] : myLeaves}
      />}

      {/* Employee picker for admins */}
      {isAdmin && !isTop && (
        <div className="flex items-center gap-3 rounded-2xl bg-white p-4 shadow-[0_4px_20px_rgba(15,32,64,0.06)]">
          <label className="text-sm font-semibold text-gray-600">عرض سجل موظف آخر:</label>
          <select
            value={viewedEmployeeId}
            onChange={(e) => setViewedEmployeeId(e.target.value)}
            className="rounded-lg border border-gray-200 px-3 py-1.5 text-sm"
          >
            <option value="">أنا ({employee.name})</option>
            {todaySummary.filter(s => s.employeeId !== employee.id).map(s => (
              <option key={s.employeeId} value={s.employeeId}>{s.employee?.name || s.employeeId}</option>
            ))}
          </select>
        </div>
      )}

      {/* Admin table */}
      {isAdmin && !isTop && <AdminTable records={todaySummary} />}
    </div>
  )
}

/* ───── بطاقة تنفتح (ترتيب 10-08) ───── */

const ACTION_TONES = {
  emerald: { card: 'border-emerald-200 bg-emerald-50/70', icon: 'bg-emerald-100 text-emerald-700', title: 'text-emerald-900' },
  sky: { card: 'border-sky-200 bg-sky-50/70', icon: 'bg-sky-100 text-sky-700', title: 'text-sky-900' },
  amber: { card: 'border-amber-200 bg-amber-50/70', icon: 'bg-amber-100 text-amber-700', title: 'text-amber-900' },
} as const

function ActionCard({ tone, icon, title, subtitle, open, onClick }: {
  tone: keyof typeof ACTION_TONES; icon: string; title: string; subtitle: string; open: boolean; onClick: () => void
}) {
  const t = ACTION_TONES[tone]
  return (
    <button type="button" onClick={onClick} aria-expanded={open}
      className={`flex items-center gap-3 rounded-2xl border p-4 text-right shadow-sm transition hover:shadow-md ${t.card} ${open ? 'ring-2 ring-offset-1 ring-slate-300' : ''}`}>
      <span className={`flex h-12 w-12 shrink-0 items-center justify-center rounded-xl text-2xl ${t.icon}`}>{icon}</span>
      <span className="min-w-0 flex-1">
        <span className={`block text-base font-extrabold ${t.title}`}>{title}</span>
        <span className="block truncate text-xs text-slate-500">{subtitle}</span>
      </span>
      <span className={`flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-white text-slate-500 shadow-sm transition ${open ? 'rotate-180' : ''}`}>⌄</span>
    </button>
  )
}

/* ───── سطر بملخص اليوم ───── */

function SummaryRow({ icon, label, value }: { icon: string; label: string; value: string }) {
  return (
    <div className="flex items-center justify-between gap-2 rounded-xl border border-slate-100 bg-slate-50/60 px-3 py-2.5">
      <div className="min-w-0">
        <p className="text-[11px] text-slate-500">{label}</p>
        <p className="truncate text-xs font-bold text-slate-800">{value}</p>
      </div>
      <span className="shrink-0 text-base">{icon}</span>
    </div>
  )
}

/* ───── آخر الحركات ─────
 *
 * الخروج بنص اليوم والرجوع بعده = استراحة، مو انصراف. التمييز
 * يخلي الموظف يشوف يومه مثل ما صار فعلاً، بدل «تسجيل انصراف» أربع
 * مرات بيوم واحد. */

function MovementsPanel({ movements, expanded, onToggle }: {
  movements: Movement[]; expanded: boolean; onToggle: () => void
}) {
  const shown = expanded ? movements : movements.slice(0, 4)
  const style: Record<Movement['kind'], { color: string; icon: string }> = {
    in:    { color: 'text-emerald-600 bg-emerald-50', icon: '→' },
    break: { color: 'text-amber-600 bg-amber-50',     icon: '⏸' },
    back:  { color: 'text-sky-600 bg-sky-50',         icon: '↩' },
    out:   { color: 'text-slate-600 bg-slate-100',    icon: '←' },
  }

  return (
    <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
      <h2 className="mb-4 flex items-center gap-2 text-sm font-extrabold text-[#0f2040]">🕓 آخر الحركات</h2>

      {shown.length === 0 ? (
        <p className="py-6 text-center text-xs text-slate-400">لا توجد حركات اليوم</p>
      ) : (
        <div className="space-y-2.5">
          {shown.map((m, i) => (
            <div key={`${m.at}-${i}`} className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2.5">
                <span className={`flex h-7 w-7 items-center justify-center rounded-full text-xs font-bold ${style[m.kind].color}`}>
                  {style[m.kind].icon}
                </span>
                <span className="text-xs font-bold text-slate-700">{m.label}</span>
              </div>
              <div className="text-left">
                <p className="text-[11px] font-bold text-slate-600">{fmtTime(m.at)}</p>
                <p className="text-[10px] text-slate-400">اليوم</p>
              </div>
            </div>
          ))}
        </div>
      )}

      {movements.length > 4 && (
        <button
          onClick={onToggle}
          className="mt-4 flex w-full items-center justify-between rounded-xl border border-slate-200 px-3 py-2 text-xs font-bold text-slate-600 transition hover:bg-slate-50"
        >
          <span>{expanded ? 'عرض أقل' : `عرض جميع الحركات (${movements.length})`}</span>
          <span>{expanded ? '⌄' : '‹'}</span>
        </button>
      )}
    </div>
  )
}

/* ───── Monthly attendance table ───── */

type DayRow = {
  key: string; date: Date; rec: DailyAttendance | null
  kind: 'present' | 'open' | 'late' | 'weekend' | 'leave' | 'leavePending' | 'absent'
  note: string
}
const DAY_BADGE: Record<DayRow['kind'], { text: string; cls: string }> = {
  present: { text: 'مكتمل', cls: 'bg-emerald-50 text-emerald-700 border-emerald-200' },
  open: { text: 'قيد العمل', cls: 'bg-sky-50 text-sky-700 border-sky-200' },
  late: { text: 'متأخر', cls: 'bg-amber-50 text-amber-700 border-amber-200' },
  weekend: { text: 'إجازة أسبوعية', cls: 'bg-rose-50 text-rose-600 border-rose-200' },
  leave: { text: 'إجازة', cls: 'bg-orange-50 text-orange-700 border-orange-200' },
  leavePending: { text: 'إجازة (بانتظار)', cls: 'bg-orange-50 text-orange-600 border-orange-200' },
  absent: { text: 'بلا بصمة', cls: 'bg-slate-100 text-slate-600 border-slate-200' },
}
const FILTERS: [string, string][] = [['all', 'كل الأيام'], ['present', 'حضور'], ['late', 'تأخير'], ['leave', 'إجازات'], ['absent', 'بلا بصمة']]
const ymd = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`

/** كل أيام الشهر (لحد اليوم إذا الشهر الحالي) — الحضور والجمعة والإجازات والأيام بلا بصمة. */
function buildDays(report: MonthlyAttendanceReport | null, month: string, shiftStart: string | null, leaves: LeaveRequest[]): DayRow[] {
  const [y, m] = month.split('-').map(Number)
  if (!y || !m) return []
  const byDay = new Map((report?.days ?? []).map((d) => [d.date.slice(0, 10), d]))
  const now = new Date()
  const isCurrent = now.getFullYear() === y && now.getMonth() + 1 === m
  const last = isCurrent ? now.getDate() : new Date(y, m, 0).getDate()
  const rows: DayRow[] = []
  for (let day = 1; day <= last; day++) {
    const date = new Date(y, m - 1, day)
    const key = ymd(date)
    const rec = byDay.get(key) ?? null
    const lv = leaves.find((l) => l.startDate.slice(0, 10) <= key && l.endDate.slice(0, 10) >= key && (l.status === 'APPROVED' || l.status === 'PRELIMINARY' || l.status === 'PENDING'))
    let kind: DayRow['kind']
    let note = ''
    if (rec) {
      kind = rec.stillOpen ? 'open' : isLateDay(rec, shiftStart) ? 'late' : 'present'
      if (rec.sessions.length > 1) note = `${rec.sessions.length} جلسات`
      if (rec.assumed) note = [note, '⚠️ انصراف مفترض'].filter(Boolean).join(' · ')
    } else if (lv) {
      kind = lv.status === 'APPROVED' ? 'leave' : 'leavePending'
      note = [lv.kindLabel, lv.reason].filter(Boolean).join(' — ')
    } else if (isWeekend(date)) {
      kind = 'weekend'
    } else {
      kind = 'absent'
    }
    rows.push({ key, date, rec, kind, note })
  }
  return rows
}

function MonthlyView({ month, setMonth, report, employeeId, canExport, shiftStart, lateDays, absentDays, leaves }: {
  canExport: boolean
  month: string
  setMonth: (m: string) => void
  report: MonthlyAttendanceReport | null
  employeeId: string
  shiftStart: string | null
  lateDays: number
  absentDays: number
  leaves: LeaveRequest[]
}) {
  const canGoForward = month < currentMonthKey()
  const [exporting, setExporting] = useState(false)
  const [filter, setFilter] = useState('all')
  const [openKey, setOpenKey] = useState<string | null>(null)
  const days = useMemo(() => buildDays(report, month, shiftStart, leaves), [report, month, shiftStart, leaves])
  const shown = days.filter((d) => filter === 'all'
    || (filter === 'present' && (d.kind === 'present' || d.kind === 'open' || d.kind === 'late'))
    || (filter === 'late' && d.kind === 'late')
    || (filter === 'leave' && (d.kind === 'leave' || d.kind === 'leavePending' || d.kind === 'weekend'))
    || (filter === 'absent' && d.kind === 'absent'))

  const handleExport = async () => {
    if (!employeeId) return
    setExporting(true)
    try {
      await api.exportEmployeeAttendance(employeeId, month)
    } finally {
      setExporting(false)
    }
  }

  const badge = (d: DayRow) => {
    const b = DAY_BADGE[d.kind]
    const text = d.kind === 'leave' && d.note ? d.note.split(' — ')[0] : b.text
    return <span className={`inline-block whitespace-nowrap rounded-lg border px-2.5 py-1 text-[11px] font-bold ${b.cls}`}>{text}</span>
  }
  const sessionsOf = (d: DayRow) => d.rec && (
    <div className="space-y-1 rounded-xl bg-slate-50 p-3 text-xs text-slate-600">
      {d.rec.sessions.map((x, i) => (
        <p key={i}>🔁 {fmtTime(x.checkIn)} ← {x.checkOut ? fmtTime(x.checkOut) : 'مفتوحة'}{x.assumedNote ? ` · ${x.assumedNote}` : ''}</p>
      ))}
    </div>
  )

  return (
    <div className="overflow-hidden rounded-2xl border border-slate-200 bg-white shadow-sm">
      {/* الرأس: العنوان يمين، والتنقل والتصفية يسار */}
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-slate-100 px-4 py-4 sm:px-6">
        <h2 className="flex items-center gap-2 text-lg font-extrabold text-[#0f2040]">🗓️ سجل الدوام الشهري</h2>
        <div className="flex flex-wrap items-center gap-2">
          <select value={filter} onChange={(e) => setFilter(e.target.value)} aria-label="تصفية"
            className="rounded-xl border border-slate-200 bg-white px-3 py-2 text-xs font-bold text-slate-600">
            {FILTERS.map(([k, l]) => <option key={k} value={k}>⚲ {l}</option>)}
          </select>
          <span className="rounded-xl border border-slate-200 px-3 py-2 text-xs font-bold text-slate-700">📅 {monthLabel(month)}</span>
          <button onClick={() => setMonth(shiftMonth(month, -1))} className="flex h-9 w-9 items-center justify-center rounded-full border border-slate-200 hover:bg-slate-50" aria-label="الشهر السابق">›</button>
          <button onClick={() => canGoForward && setMonth(shiftMonth(month, 1))} disabled={!canGoForward}
            className="flex h-9 w-9 items-center justify-center rounded-full border border-slate-200 hover:bg-slate-50 disabled:opacity-30" aria-label="الشهر التالي">‹</button>
          {canExport && (
            <button onClick={handleExport} disabled={exporting || !report || report.days.length === 0}
              className="rounded-xl bg-emerald-50 px-3 py-2 text-xs font-bold text-emerald-900 hover:bg-emerald-100 disabled:opacity-40">
              {exporting ? 'جارٍ التصدير...' : '⬇️ Excel'}
            </button>
          )}
        </div>
      </div>

      {/* الأرقام الأربعة */}
      {report && (
        <div className="grid grid-cols-2 gap-px border-b border-slate-100 bg-slate-100 sm:grid-cols-4">
          <MiniStat icon="🕐" label="إجمالي الساعات" value={fmtHours(report.totalMinutes)} tone="text-sky-700" />
          <MiniStat icon="📅" label="أيام الحضور" value={`${report.daysPresent} أيام`} tone="text-emerald-700" />
          <MiniStat
            icon="⏰" label="أيام التأخير"
            value={shiftStart ? `${lateDays} يوم` : 'لا يوجد دوام محدد'}
            tone={lateDays > 0 ? 'text-amber-700' : 'text-slate-600'}
            hint={shiftStart ? `الدوام ${shiftStart}` : 'حدد وقت الدوام بملف الموظف'}
          />
          <MiniStat
            icon="🚫" label="أيام بلا بصمة"
            value={`${absentDays} يوم`}
            tone={absentDays > 0 ? 'text-red-700' : 'text-slate-600'}
            hint="كل الأيام دوام — وممكن تكون إجازة مصدّقة"
          />
        </div>
      )}

      {shown.length === 0 ? (
        <p className="p-8 text-center text-gray-400">لا توجد أيام ضمن هذه التصفية</p>
      ) : (
        <>
          {/* الحاسبة: جدول */}
          <div className="hidden overflow-x-auto md:block">
            <table className="w-full text-right text-sm">
              <thead className="bg-slate-50 text-xs text-slate-500">
                <tr>
                  <th className="px-4 py-3 font-semibold">اليوم</th>
                  <th className="px-4 py-3 font-semibold">التاريخ</th>
                  <th className="px-4 py-3 font-semibold">وقت الحضور</th>
                  <th className="px-4 py-3 font-semibold">وقت الانصراف</th>
                  <th className="px-4 py-3 font-semibold">عدد الساعات</th>
                  <th className="px-4 py-3 font-semibold">الحالة</th>
                  <th className="px-4 py-3 font-semibold">ملاحظات</th>
                  <th className="px-2 py-3" />
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-100">
                {shown.map((d) => (
                  <Fragment key={d.key}>
                    <tr className={`hover:bg-slate-50 ${d.kind === 'open' ? 'bg-sky-50/50' : ''}`}>
                      <td className="px-4 py-3 font-bold text-slate-800">{d.date.toLocaleDateString('ar-IQ', { weekday: 'long' })}</td>
                      <td className="px-4 py-3 font-mono text-slate-500" dir="ltr">{d.key.split('-').reverse().join('/')}</td>
                      <td className="px-4 py-3 text-slate-600">{d.rec ? fmtTime(d.rec.firstCheckIn) : '—'}</td>
                      <td className="px-4 py-3 text-slate-600">{d.rec ? (d.rec.stillOpen ? <span className="font-semibold text-sky-700">لم ينصرف بعد</span> : fmtTime(d.rec.lastCheckOut)) : '—'}</td>
                      <td className="px-4 py-3 text-slate-600">{d.rec ? fmtHours(d.rec.totalMinutes) : '—'}</td>
                      <td className="px-4 py-3">{badge(d)}</td>
                      <td className="max-w-[16rem] truncate px-4 py-3 text-xs text-slate-500" title={d.note}>{d.note || '—'}</td>
                      <td className="px-2 py-3">
                        {d.rec && (
                          <button onClick={() => setOpenKey(openKey === d.key ? null : d.key)} aria-label="التفاصيل"
                            className="flex h-8 w-8 items-center justify-center rounded-full border border-slate-200 text-slate-500 hover:bg-white">⋯</button>
                        )}
                      </td>
                    </tr>
                    {openKey === d.key && <tr><td colSpan={8} className="px-4 pb-3">{sessionsOf(d)}</td></tr>}
                  </Fragment>
                ))}
              </tbody>
            </table>
          </div>

          {/* الموبايل: بطاقة لكل يوم */}
          <div className="divide-y divide-slate-100 md:hidden">
            {shown.map((d) => (
              <div key={d.key} className={`px-4 py-3 ${d.kind === 'open' ? 'bg-sky-50/50' : ''}`}>
                <div className="flex items-center justify-between gap-2">
                  <div>
                    <p className="text-sm font-bold text-slate-800">{d.date.toLocaleDateString('ar-IQ', { weekday: 'long' })}</p>
                    <p className="font-mono text-[11px] text-slate-400" dir="ltr">{d.key.split('-').reverse().join('/')}</p>
                  </div>
                  {badge(d)}
                </div>
                {d.rec && (
                  <button onClick={() => setOpenKey(openKey === d.key ? null : d.key)} className="mt-2 grid w-full grid-cols-3 gap-2 text-center text-xs">
                    <span className="rounded-lg bg-slate-50 py-1.5"><span className="block text-[10px] text-slate-400">حضور</span>{fmtTime(d.rec.firstCheckIn)}</span>
                    <span className="rounded-lg bg-slate-50 py-1.5"><span className="block text-[10px] text-slate-400">انصراف</span>{d.rec.stillOpen ? 'لم ينصرف بعد' : fmtTime(d.rec.lastCheckOut)}</span>
                    <span className="rounded-lg bg-slate-50 py-1.5"><span className="block text-[10px] text-slate-400">ساعات</span>{fmtHours(d.rec.totalMinutes)}</span>
                  </button>
                )}
                {d.note && <p className="mt-1.5 text-[11px] text-slate-500">{d.note}</p>}
                {openKey === d.key && <div className="mt-2">{sessionsOf(d)}</div>}
              </div>
            ))}
          </div>
        </>
      )}
    </div>
  )
}

/* ───── Admin attendance table (today summary + correction) ───── */

function AdminTable({ records }: { records: EmployeeDailyAttendanceSummary[] }) {
  const [exporting, setExporting] = useState(false)

  const handleExport = async () => {
    setExporting(true)
    try {
      await api.exportTodayAttendance()
    } finally {
      setExporting(false)
    }
  }

  return (
    <div className="overflow-hidden rounded-2xl bg-white shadow-[0_4px_20px_rgba(15,32,64,0.06)]">
      <div className="flex items-center justify-between bg-gradient-to-l from-[#0f2040] to-[#2c5aad] px-8 py-5 text-white">
        <div>
          <h2 className="text-xl font-bold">حضور الموظفين اليوم</h2>
          <p className="mt-1 text-sm text-blue-200">ملخص كل جلسات كل موظف باليوم الحالي</p>
        </div>
        <button
          onClick={handleExport}
          disabled={exporting}
          className="rounded-lg bg-white/10 px-4 py-1.5 text-xs font-bold text-white hover:bg-white/20 disabled:opacity-40"
        >
          {exporting ? 'جارٍ التصدير...' : 'تصدير إكسل لكل الموظفين'}
        </button>
      </div>

      {records.length === 0 ? (
        <p className="p-8 text-center text-gray-400">لا توجد سجلات حضور اليوم</p>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full text-right text-sm">
            <thead className="bg-gray-50 text-gray-600">
              <tr>
                <th className="px-6 py-3 font-semibold">اسم الموظف</th>
                <th className="px-6 py-3 font-semibold">وقت الدخول الأول</th>
                <th className="px-6 py-3 font-semibold">وقت الخروج الأخير</th>
                <th className="px-6 py-3 font-semibold">عدد الجلسات</th>
                <th className="px-6 py-3 font-semibold">مجموع الساعات اليوم</th>
                <th className="px-6 py-3 font-semibold">الحالة</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-gray-100">
              {records.map((r) => {
                const status = r.currentlyActive ? 'نشط الآن' : 'منتهي'
                const color = r.currentlyActive ? 'text-green-600 bg-green-50' : 'text-amber-600 bg-amber-50'
                return (
                  <tr key={r.employeeId} className="hover:bg-gray-50">
                    <td className="px-6 py-4 font-medium text-gray-800">{r.employee?.name || '—'}</td>
                    <td className="px-6 py-4 text-gray-600">{fmtTime(r.firstCheckIn)}</td>
                    <td className="px-6 py-4 text-gray-600">{fmtTime(r.lastCheckOut)}</td>
                    <td className="px-6 py-4 text-gray-600">{r.sessionsCount}</td>
                    <td className="px-6 py-4 text-gray-600">{fmtHours(r.totalMinutes)}</td>
                    <td className="px-6 py-4">
                      <span className={`inline-block rounded-full px-3 py-1 text-xs font-bold ${color}`}>{status}</span>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}

/* ───── رقم صغير بترويسة الجدول الشهري ───── */

function MiniStat({ icon, label, value, tone, hint }: {
  icon: string; label: string; value: string; tone: string; hint?: string
}) {
  return (
    <div className="bg-white p-4 text-center" title={hint}>
      <div className="mb-1 flex items-center justify-center gap-1.5">
        <span className="text-sm">{icon}</span>
        <p className="text-[11px] text-slate-500">{label}</p>
      </div>
      <p className={`text-base font-black ${tone}`}>{value}</p>
    </div>
  )
}

/* ───── طلب الإجازة من داخل جدول الدوام ─────
 *
 * الموظف كان لازم يترك شاشة دوامه ويروح لصفحة الإجازات المنفصلة.
 * وهاي نقلة غلط: الإجازة **جزء من جدول دوامك** — تطلبها وأنت تشوف
 * رصيد حضورك وأيامك قدامك، مو بشاشة معزولة ما تعرض إلا الطلبات. */

function LeavePanel({ onSubmitted, leaves }: {
  onSubmitted: () => void
  leaves: LeaveRequest[]
}) {
  const todayKey = todayBaghdad()
  const [kind, setKind] = useState<LeaveKind>('REGULAR')
  const [from, setFrom] = useState(todayKey)
  const [to, setTo] = useState(todayKey)
  const [reason, setReason] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const [done, setDone] = useState(false)

  const meta = LEAVE_KINDS.find((k) => k.value === kind)

  const submit = async () => {
    if (!from) { setErr('حدد تاريخ البداية'); return }
    if (to && to < from) { setErr('تاريخ النهاية قبل البداية'); return }
    setBusy(true); setErr(null)
    try {
      await api.createLeave({ startDate: from, endDate: to || from, reason: reason.trim() || null, kind })
      // ⚠️ ما نفضّي التواريخ إلا بعد النجاح: تفضيتها عند الفشل تخلي
      // الموظف يعيد تعبئة كلشي بلا ما يعرف ليش راح.
      setReason(''); setDone(true)
      setTimeout(() => setDone(false), 4000)
      onSubmitted()
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'تعذر إرسال الطلب')
    } finally {
      setBusy(false)
    }
  }

  const statusTone: Record<string, string> = {
    PENDING:     'bg-amber-50 text-amber-700',
    PRELIMINARY: 'bg-sky-50 text-sky-700',
    APPROVED:    'bg-emerald-50 text-emerald-700',
    REJECTED:    'bg-red-50 text-red-700',
    CANCELLED:   'bg-slate-100 text-slate-500',
  }

  return (
    <div className="space-y-4">
      {/* النموذج */}
      <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
        <h2 className="text-sm font-extrabold text-[#0f2040]">📅 طلب إجازة</h2>
        <p className="mt-0.5 text-[11px] text-slate-500">من داخل جدول دوامك مباشرة</p>

        <div className="mt-4 space-y-2.5">
          <div>
            <label className="mb-1 block text-[11px] font-medium text-slate-600">نوع الإجازة</label>
            <select
              value={kind}
              onChange={(e) => setKind(e.target.value as LeaveKind)}
              className="w-full rounded-lg border border-slate-300 px-3 py-2 text-xs outline-none focus:border-sky-500"
            >
              {LEAVE_KINDS.map((k) => (
                <option key={k.value} value={k.value}>{k.label}</option>
              ))}
            </select>
            {meta?.note && <p className="mt-1 text-[10px] text-slate-500">{meta.note}</p>}
          </div>

          <div className="grid grid-cols-2 gap-2">
            <div>
              <label className="mb-1 block text-[11px] font-medium text-slate-600">من تاريخ</label>
              <input
                type="date" value={from}
                onChange={(e) => { setFrom(e.target.value); if (to < e.target.value) setTo(e.target.value) }}
                className="w-full rounded-lg border border-slate-300 px-2 py-2 text-xs outline-none focus:border-sky-500"
              />
            </div>
            <div>
              <label className="mb-1 block text-[11px] font-medium text-slate-600">إلى تاريخ</label>
              <input
                type="date" value={to} min={from}
                onChange={(e) => setTo(e.target.value)}
                className="w-full rounded-lg border border-slate-300 px-2 py-2 text-xs outline-none focus:border-sky-500"
              />
            </div>
          </div>

          <div>
            <label className="mb-1 block text-[11px] font-medium text-slate-600">السبب</label>
            <textarea
              value={reason} onChange={(e) => setReason(e.target.value)}
              rows={2} placeholder="اكتب سبب الإجازة"
              className="w-full resize-y rounded-lg border border-slate-300 px-3 py-2 text-xs outline-none focus:border-sky-500"
            />
          </div>

          {err && <p className="rounded-lg bg-red-50 px-3 py-2 text-[11px] font-bold text-red-700">{err}</p>}
          {done && <p className="rounded-lg bg-emerald-50 px-3 py-2 text-[11px] font-bold text-emerald-700">✅ أُرسل الطلب — تابع حالته في الأسفل</p>}

          <button
            onClick={submit} disabled={busy}
            className="w-full rounded-xl bg-[#2c5aad] py-2.5 text-xs font-bold text-white shadow-md transition hover:bg-[#24488c] disabled:opacity-50"
          >
            {busy ? 'جارٍ الإرسال...' : 'إرسال الطلب'}
          </button>
        </div>
      </div>

      {/* آخر الطلبات */}
      <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
        <h2 className="mb-3 text-sm font-extrabold text-[#0f2040]">📋 طلبات الإجازة الأخيرة</h2>
        {leaves.length === 0 ? (
          <p className="py-4 text-center text-[11px] text-slate-400">لا توجد طلبات حتى الآن</p>
        ) : (
          <div className="space-y-2">
            {leaves.slice(0, 4).map((l) => (
              <div key={l.id} className="rounded-xl border border-slate-100 bg-slate-50/60 px-3 py-2">
                <div className="flex items-center justify-between gap-2">
                  <span className="text-[11px] font-bold text-slate-700">{l.kindLabel || 'إجازة'}</span>
                  <span className={`rounded-full px-2 py-0.5 text-[10px] font-bold ${statusTone[l.status] || 'bg-slate-100 text-slate-600'}`}>
                    ● {l.statusLabel}
                  </span>
                </div>
                <p className="mt-1 text-[10px] text-slate-500">
                  {new Date(l.startDate).toLocaleDateString('ar-IQ', { day: 'numeric', month: 'short' })}
                  {' ← '}
                  {new Date(l.endDate).toLocaleDateString('ar-IQ', { day: 'numeric', month: 'short' })}
                  {' · '}{l.days} {l.days === 1 ? 'يوم' : 'أيام'}
                </p>
              </div>
            ))}
          </div>
        )}
      </div>

    </div>
  )
}
