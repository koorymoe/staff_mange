import Modal from '../ui/Modal'
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import {
  api, type GroupPerformance, type LateFocus, type MatrixBusiness as MatrixBusinessData, type MatrixFeedItem,
  type MatrixProposal, type MatrixWatch,
} from '../api'
import MatrixBusiness from './MatrixBusiness'
import OwnerSwitch from './OwnerSwitch'
import { evidenceCards } from './matrixEvidence'
import { SWITCH_AI_WEB_LINKS, SWITCH_MATRIX_STAFF_EYE } from '../systemSwitches'
import MatrixEyeGraphic from './MatrixEyeGraphic'
import { GroupPerf } from './MatrixRoleEyes'
import { GROUP_LABEL, eyeColor, type EyeGroup, type EyeMood } from './matrixEyeColors'
import MatrixRoleChains from './MatrixRoleChains'
import MatrixWatchEyes from './MatrixWatchEyes'
import { MatrixLearning, MatrixProjectsEye } from './MatrixProjectsEye'
import MatrixDialect from './MatrixDialect'
import MatrixSuggestAccuracyPanel from './MatrixSuggestAccuracy'
import MatrixAutonomy from './MatrixAutonomy'
import MatrixProofModal, { type ProofKind } from './MatrixProofModal'
import PctWhy from '../ui/PctWhy'
import { pollVisible } from '../utils/poll'
import { askConfirm } from '../ui/dialogs'
import { swallow } from '../utils/swallow'

import { notify } from '../ui/notify'
import { money as fmtMoney } from '../utils/money'
// ═══ مركز قيادة ماتركس — شاشة المدير (تصميم (ع)) ═══
// كل رقم من بيانات حقيقية؛ لو ما تكفي نگول «بيانات قليلة» بدل رقم وهمي.
// «تنفيذ» = موافقة على اقتراح معلّق (نفس صندوق القرارات) — ماكو شي ينفّذ بلا ضغطة.

type GroupRep = { group: string; employees: MatrixWatch[]; red: number; alert: number }
type Focus = 'late' | 'perf' | 'profit'

const card = 'rounded-2xl border border-[var(--mx-border)] bg-[var(--mx-card)] shadow-[var(--mx-glow)]'
const fmtIQD = (n: number) => `${fmtMoney(Math.round(n))} د.ع` // (دازاي 11-15) من utils/money.ts

function groupMood(g: GroupRep): EyeMood {
  if (g.red > 0) return 'ANGRY'
  if (g.alert > 0) return 'ALERT'
  return g.employees.length > 0 && g.employees.every((e) => e.mood === 'PLEASED') ? 'PLEASED' : 'CALM'
}

function since(at: string) {
  const m = Math.max(0, Math.round((Date.now() - new Date(at).getTime()) / 60000))
  if (m < 60) return `قبل ${m} د`
  if (m < 1440) return `قبل ${Math.round(m / 60)} س`
  return `قبل ${Math.round(m / 1440)} يوم`
}

// مؤشر الأداء للعرض بس — مو نقاط ولا تقييم رسمي.
// نسبة الإنجاز (الجزئي بنص) − غياب/تأخير اليوم − البطء عن المتوقع.
// ⚠️ چان «١٠٠ − score×٣» فكل من عنده حجوزات مفتوحة يطلع ٠٪ «يحتاج دعم».
type Member = GroupPerformance['members'][number]
// غير الميدانيين: ما ينقاسون بحجوزات ولا سرعة — شغل دورهم بآخر ٣٠ يوم موجود
// لو لا، وحضورهم على جدولهم الحقيقي بس (بلا جدول = بلا خصم).
function perfIndex(m: Member, field = true) {
  if (!field) {
    const done = (m.metrics ?? []).reduce((a, x) => a + x.value, 0)
    let d = done > 0 ? 90 : 55
    if (m.absent) d -= 15
    else if (m.late > 0) d -= Math.min(20, m.late / 3)
    return Math.max(0, Math.min(100, Math.round(d)))
  }
  // الحجز المفتوح الي ما بدا بي أحد (ما انثبت، تأجّل، انتقل) ما ينحسب عليه:
  // چان موظف عليه حجوزات معلّقة بلا ذنبه يطلع ٠٪ «يحتاج دعم».
  const measured = m.jobs - (m.unstarted ?? 0)
  let v = measured > 0 ? ((m.completed + m.partial * 0.5) / measured) * 100 : 90
  if (m.absent) v -= 15
  else if (m.late > 0) v -= Math.min(20, m.late / 3)
  if (m.speed != null && m.speed > 1.15) v -= Math.min(25, (m.speed - 1) * 40)
  return Math.max(0, Math.min(100, Math.round(v)))
}
function confidence(samples: number) { return samples >= 20 ? 87 : samples >= 8 ? 72 : 50 }


export default function MatrixCommandCenter() {
  const [groups, setGroups] = useState<GroupRep[] | null>(null)
  const [feed, setFeed] = useState<MatrixFeedItem[]>([])
  // (ع) 10-13: كل رقم فوگ ينضغط ويطلع مصدره موظف موظف
  const [proof, setProof] = useState<ProofKind | null>(null)
  const [late, setLate] = useState<LateFocus | null>(null)
  const [biz, setBiz] = useState<MatrixBusinessData | null>(null)
  const [props, setProps] = useState<MatrixProposal[]>([])
  const [perf, setPerf] = useState<GroupPerformance[]>([])
  const [focus, setFocus] = useState<Focus>('late')
  const [sel, setSel] = useState<string | null>(null)
  const [vehicles, setVehicles] = useState<{ n: number; high: number } | null>(null)
  const [err, setErr] = useState('')

  const loadAll = useCallback(() => {
    api.getRoleWatch().then((g) => {
      setGroups(g)
      Promise.all(g.filter((x) => x.employees.length > 0).map((x) => api.getGroupPerformance(x.group).catch(() => null)))
        .then((r) => setPerf(r.filter((x): x is GroupPerformance => !!x)))
    }).catch((e) => setErr(e instanceof Error ? e.message : 'تعذر جلب ماتركس'))
    api.getMatrixFeed().then(setFeed).catch(swallow)
    api.getLateFocus().then(setLate).catch(swallow)
    api.getMatrixBusiness().then(setBiz).catch(swallow)
    api.getMatrixProposals('PENDING').then(setProps).catch(swallow)
    api.getMatrixEyes().then((r) => { const v = r.eyes.find((e) => e.key === 'VEHICLES'); setVehicles({ n: v?.items.length ?? 0, high: v?.high ?? 0 }) }).catch(swallow)
  }, [])
  useEffect(() => {
    loadAll()
    return pollVisible(() => { api.getMatrixFeed().then(setFeed).catch(swallow) }, 60_000)
  }, [loadAll])

  if (err) return <p className="rounded-lg bg-red-50 p-3 text-red-600">{err}</p>
  if (!groups) return <p className="text-[var(--mx-muted)]">ماتركس يجمع البيانات…</p>

  const active = groups.filter((g) => g.employees.length > 0)
  const people = active.reduce((n, g) => n + g.employees.length, 0)
  const red = active.reduce((n, g) => n + g.red, 0)
  const attention = active.reduce((n, g) => n + g.red + g.alert, 0)
  const tasks = active.reduce((n, g) => n + g.employees.reduce((m, e) => m + e.workload.reduce((k, w) => k + w.done + w.left, 0), 0), 0)
  const stability = people ? Math.round(((people - red) / people) * 100) : 100

  return (
    <div dir="rtl" className="space-y-4 rounded-3xl bg-[var(--mx-bg)] p-3 text-[var(--mx-text)] sm:p-5">
      {proof && <MatrixProofModal kind={proof} groups={active} onClose={() => setProof(null)} />}
      {/* ── الرأس ── */}
      <div className="grid items-center gap-4 lg:grid-cols-[1fr_auto]">
        <div className="flex flex-wrap items-center gap-4">
          <BigSharingan />
          <div>
            <span className="mb-2 inline-flex items-center gap-1.5 rounded-full border border-emerald-400/30 bg-emerald-500/10 px-3 py-0.5 text-[11px] text-[var(--mx-ok)]">
              <span className="h-2 w-2 animate-pulse rounded-full bg-emerald-400" /> الذكاء التحليلي النشط الآن
            </span>
            <h2 className="text-3xl font-black text-[var(--mx-title)] sm:text-4xl">مركز قيادة <span className="bg-gradient-to-l from-sky-500 to-blue-600 bg-clip-text text-transparent">ماتركس</span></h2>
            <p className="mt-1 text-sm text-[var(--mx-muted)]">يراقب الأداء والموظفين والحجوزات والأرباح لحظياً</p>
          </div>
        </div>
        <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
          <Kpi value={`${stability}%`} label="استقرار النظام" tone="text-[var(--mx-ok)]" icon="〰️" onClick={() => setProof('stability')} />
          <Kpi value={attention} label="حالات تحتاج انتباه" tone="text-[var(--mx-bad)]" icon="⚠️" onClick={() => setProof('attention')} />
          <Kpi value={people} label="موظف تحت المراقبة" tone="text-[var(--mx-accent)]" icon="👥" onClick={() => setProof('people')} />
          <Kpi value={tasks} label="مهمة اليوم (منجز + باقٍ)" tone="text-[var(--mx-accent)]" icon="📦" onClick={() => setProof('tasks')} />
        </div>
      </div>

      {/* ── توقعات ماتركس — فوگ، من الحجوزات (قرار ع 10-13) ── */}
      <Predictions biz={biz} late={late} props={props} />

      {/* مفتاح (ع): يطفي عين ماتركس عن الموظفين ويرجّعها وقت ما يريد */}
      <div className="text-slate-900"><OwnerSwitch switchKey={SWITCH_MATRIX_STAFF_EYE} label="عين ماتركس عند الموظفين" hint="إذا انطفت، العين وتوجيهاتها تختفي من شاشات الموظفين. إنت والمدير تبقى عندكم، وماتركس يكمّل يحلّل." /></div>
      {/* (ع 12-18) 🌐 مفتاح المالك: كمال وماتركس يفتحون الروابط الي تندز بالمحادثة */}
      <div className="text-slate-900"><OwnerSwitch switchKey={SWITCH_AI_WEB_LINKS} label="🌐 كمال وماتركس يفتحان الروابط" hint="عند الإيقاف لا يفتحان أي رابط يُرسل في المحادثة. ويحتاج الموظف صلاحية «ماتركس يزور الروابط» ليفتح له ماتركس رابطاً." /></div>

      {/* ── يركّز الآن على ── */}
      <div className={`${card} p-3`}>
        <p className="mb-2 text-sm font-extrabold text-[var(--mx-accent)]">🎯 ماتركس يركّز الآن على</p>
        <div className="grid gap-2 sm:grid-cols-3">
          <FocusTab on={focus === 'late'} onClick={() => setFocus('late')} icon="📅" title="الحجوزات المتأخرة" sub="رصد وتنبؤ بالأسباب" />
          <FocusTab on={focus === 'perf'} onClick={() => setFocus('perf')} icon="👥" title="أداء الموظفين" sub="متابعة الإنتاجية والالتزام" />
          <FocusTab on={focus === 'profit'} onClick={() => setFocus('profit')} icon="📊" title="الأرباح اليومية" sub="تحليل الأداء والفرص" />
        </div>
      </div>

      {/* ── اكتشف + البث ── */}
      <div className="grid gap-4 xl:grid-cols-[3fr_2fr]">
        {/* الاقتراح لازم يخص التركيز: چان أول اقتراح معلّق (جلال) يطلع بكل مكان. */}
        <Discovery focus={focus} late={late} perf={perf} groups={active} biz={biz}
          proposal={focus === 'perf' ? (props.find((p) => p.employeeId) ?? null) : null} onDone={loadAll} />
        <Feed items={feed} />
      </div>

      {/* ── عيون ماتركس ── */}
      <div className={`${card} p-3`}>
        <p className="mb-3 text-sm font-extrabold text-[var(--mx-accent)]">👁️ عيون ماتركس <span className="text-[11px] font-normal text-[var(--mx-muted)]">كل عين تراقب مجموعة من الموظفين — اضغطها لتقريرها</span></p>
        <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 md:grid-cols-5 xl:grid-cols-9">
          {active.map((g) => {
            const grp = g.group as EyeGroup
            const mood = groupMood(g)
            const color = eyeColor(grp, mood)
            const bad = g.red > 0
            return (
              <button key={g.group} type="button" onClick={() => setSel(sel === g.group ? null : g.group)}
                className="flex flex-col items-center gap-1 rounded-xl border bg-[var(--mx-sunken)] p-2 text-center transition"
                style={{ borderColor: `color-mix(in srgb, ${color} ${sel === g.group ? 90 : 35}%, transparent)` }}>
                <MatrixEyeGraphic group={grp} mood={mood} width={70} />
                <span className="text-[12px] font-bold" style={{ color: `color-mix(in srgb, ${color} 72%, var(--mx-title))` }}>عن {GROUP_LABEL[grp] ?? g.group}</span>
                <span className="text-[11px] text-[var(--mx-muted)]">{g.employees.length} موظف</span>
                <span className={`rounded-full px-2 py-0.5 text-[10px] font-bold ${bad ? 'bg-red-500/15 text-[var(--mx-bad)]' : g.alert ? 'bg-amber-500/15 text-[var(--mx-warn)]' : 'bg-emerald-500/15 text-[var(--mx-ok)]'}`}>
                  ● {bad ? 'تحتاج انتباه' : g.alert ? 'منتبهة' : 'مستقر'}
                </span>
              </button>
            )
          })}
          {/* عين السيارات وعين ماتركس نفسه — بنفس الشبكة (طلب (ع) 10-05). */}
          {([['VEHICLES', vehicles ? `${vehicles.n} بند` : '…', vehicles?.high ? 'ANGRY' : vehicles?.n ? 'ALERT' : 'CALM'], ['MATRIX', 'شغله ودقته وكلفته', 'CALM']] as const).map(([k, sub, mood]) => {
            const color = eyeColor(k, mood)
            return (
              <button key={k} type="button" onClick={() => setSel(sel === k ? null : k)}
                className="flex flex-col items-center gap-1 rounded-xl border bg-[var(--mx-sunken)] p-2 text-center transition"
                style={{ borderColor: `color-mix(in srgb, ${color} ${sel === k ? 90 : 35}%, transparent)` }}>
                <MatrixEyeGraphic group={k} mood={mood} width={70} />
                <span className="text-[12px] font-bold" style={{ color: `color-mix(in srgb, ${color} 72%, var(--mx-title))` }}>عن {GROUP_LABEL[k]}</span>
                <span className="text-[11px] text-[var(--mx-muted)]">{sub}</span>
                <span className={`rounded-full px-2 py-0.5 text-[10px] font-bold ${mood === 'ANGRY' ? 'bg-red-500/15 text-[var(--mx-bad)]' : mood === 'ALERT' ? 'bg-amber-500/15 text-[var(--mx-warn)]' : 'bg-emerald-500/15 text-[var(--mx-ok)]'}`}>
                  ● {mood === 'ANGRY' ? 'تحتاج انتباه' : mood === 'ALERT' ? 'منتبهة' : 'مستقر'}
                </span>
              </button>
            )
          })}
        </div>
      </div>
      {sel === 'VEHICLES' && <MatrixWatchEyes key="v" initialTab="VEHICLES" />}
      {sel === 'MATRIX' && <div className="space-y-4"><MatrixAutonomy /><MatrixSuggestAccuracyPanel /></div>}
      {sel === 'SUPERVISORS' && <MatrixProjectsEye />}
      {sel && sel !== 'VEHICLES' && sel !== 'MATRIX' && sel !== 'SUPERVISORS' && <div><GroupPerf key={sel} group={sel} /></div>}

      {/* ── ماتركس ٢٠٥٠: سلسلة الحجز — كل دور ومحطاته ── */}
      <MatrixRoleChains />
      <MatrixWatchEyes />
      <MatrixSuggestAccuracyPanel />
      <MatrixAutonomy />
      <MatrixProjectsEye />
      <MatrixLearning />
      <MatrixDialect />

      {/* (ع) 10-13: صف «أداء الشركة · قائمة المراقبة · اسأل ماتركس» انشال، والتوقعات صعدت فوگ */}

      <details className="rounded-2xl border border-[var(--mx-border)] bg-[var(--mx-card)] text-[var(--mx-text)]">
        <summary className="cursor-pointer p-3 text-sm font-bold">💼 تفاصيل الأعمال والزبائن</summary>
        <div className="p-3 pt-0"><MatrixBusiness /></div>
      </details>
    </div>
  )
}

function Kpi({ value, label, tone, icon, onClick }: { value: string | number; label: string; tone: string; icon: string; onClick?: () => void }) {
  return (
    <button type="button" onClick={onClick} title="اضغط لترى مصدر الرقم"
      className={`${card} min-w-[120px] p-3 text-right transition hover:-translate-y-0.5 hover:border-[var(--mx-accent)]`}>
      <div className="flex items-start justify-between"><b className={`text-2xl ${tone}`}>{value}</b><span>{icon}</span></div>
      <p className="mt-1 text-[11px] text-[var(--mx-muted)]">{label} ‹</p>
    </button>
  )
}

function FocusTab({ on, onClick, icon, title, sub }: { on: boolean; onClick: () => void; icon: string; title: string; sub: string }) {
  return (
    <button type="button" onClick={onClick}
      className={`flex items-center justify-between gap-2 rounded-xl border px-3 py-2 text-right transition ${on ? 'border-[var(--mx-tab-on-bd)] bg-[var(--mx-tab-on)]' : 'border-[var(--mx-border)] bg-[var(--mx-sunken)] hover:border-[var(--mx-accent)]'}`}>
      <span><b className={`block text-sm ${on ? 'text-[var(--mx-tab-on-tx)]' : 'text-[var(--mx-title)]'}`}>{title}</b><span className="text-[11px] text-[var(--mx-muted)]">{sub}</span></span>
      <span className="text-xl">{icon}</span>
    </button>
  )
}

// ── «ماتركس اكتشف» ──
function Discovery({ focus, late, perf, groups, biz, proposal, onDone }: {
  focus: Focus; late: LateFocus | null; perf: GroupPerformance[]; groups: GroupRep[]; biz: MatrixBusinessData | null; proposal: MatrixProposal | null; onDone: () => void
}) {
  const [modal, setModal] = useState<'sim' | 'evidence' | 'details' | null>(null)
  const [busy, setBusy] = useState(false)

  const view = useMemo(() => {
    if (focus === 'late') {
      if (!late) return null
      const ch = late.changePct
      return {
        title: late.recent.late === 0 ? 'لا توجد حجوزات متأخرة في آخر ٧ أيام ✅'
          : ch != null && ch > 0 ? `زيادة ملحوظة في الحجوزات المتأخرة خلال الأيام السبعة الأخيرة` : `${late.recent.late} حجز متأخر في آخر ٧ أيام`,
        sub: `تأخّر ${late.recent.late} من ${late.recent.total} حجز (${late.recentPct}%)` + (ch != null ? ` — ${ch > 0 ? 'ارتفاع' : 'انخفاض'} ${Math.abs(ch)}% مقارنةً بالأيام السبعة التي قبلها (${late.prevPct}%).` : '.'),
        cause: late.cause, impact: late.impact, suggestion: late.suggestion, severity: late.severity, link: '/bookings',
        evidence: { 'حجوزات آخر ٧ أيام': late.recent.total, 'متأخرة': late.recent.late, 'مفتوحة وموعدها فات': late.recent.openNow, 'بلا كادر': late.recent.unstaffed, 'جزئية': late.recent.partial, 'نسبة التأخير قبلها': `${late.prevPct}%` } as Record<string, unknown>,
      }
    }
    if (focus === 'perf') {
      const p = perf.flatMap((g) => g.problems.map((x) => ({ ...x, group: g.group })))[0]
      const members = perf.flatMap((g) => g.members)
      const slow = members.filter((m) => m.speed != null && m.speed >= 1.4).length
      if (!p) return { title: 'أداء الكادر مستقر ✅', sub: `${members.length} موظف — لا توجد مشكلة بارزة الآن.`, cause: '—', impact: '—', suggestion: 'استمروا بالوتيرة نفسها.', severity: 'LOW' as const, link: '', evidence: { 'موظفين': members.length } }
      return {
        title: p.text, sub: `بمجموعة ${GROUP_LABEL[p.group as EyeGroup] ?? p.group}. ${slow ? `${slow} موظف يطوّلون أكثر من المتوقع بـ٤٠٪+.` : ''}`,
        cause: perf.find((g) => g.group === p.group)?.field === false
          ? 'من شغل الدور المسجّل بالنظام بآخر ٣٠ يوم، والحضور مقابل الجدول المسجّل.'
          : 'من مقارنة وقت كل حجز بالمتوقع لنفس الخدمة، والحضور مقابل الجدول.',
        impact: perf.find((g) => g.group === p.group)?.field === false ? 'طابور الدور يتراكم ويتأخر على باقي الأقسام.' : 'تأخّر الحجوزات وضغط على باقي الكادر.',
        suggestion: p.fixes[0] ?? '—', severity: 'MEDIUM' as const, link: p.link ?? '',
        evidence: perfEvidence(p.group, perf, groups),
      }
    }
    if (!biz) return null
    // (ع) 10-13: المقارنة حجوزات بحجوزات — دفعات المشاريع تنسجّل بالجملة وتخرّب النسبة
    const bRev = biz.mtd.revenue - (biz.mtd.projectRevenue ?? 0)
    const bLast = biz.mtd.lastRevenue - (biz.mtd.lastProjectRevenue ?? 0)
    const ch = bLast > 0 ? Math.round(((bRev - bLast) / bLast) * 100) : null
    return {
      title: ch == null ? `إيراد الحجوزات حتى اليوم ${fmtIQD(bRev)}` : `إيراد الحجوزات ${ch >= 0 ? 'أعلى' : 'أقل'} بـ${Math.abs(ch)}% من الفترة نفسها في الشهر الماضي`,
      sub: `${biz.mtd.bookings} حجز منجز هذا الشهر مقابل ${biz.mtd.lastBookings} — ${fmtIQD(bRev)} مقابل ${fmtIQD(bLast)}. ودفعات مشاريع سُجّلت هذا الشهر ${fmtIQD(biz.mtd.projectRevenue ?? 0)}.`,
      cause: ch != null && ch < 0 ? 'حجوزات منجزة أقل، أو فواتير لم تُسجَّل بعد.' : 'وتيرة الإنجاز والفوترة.',
      impact: biz.forecast.insufficient ? biz.forecast.basis : `المتوقع لآخر الشهر ${fmtIQD(biz.forecast.expected)}.`,
      suggestion: ch != null && ch < 0 ? 'تابع الزبائن الذين استفسروا ولم يحجزوا، وسجّل الفواتير المعلّقة.' : 'ركّز على الحجوزات المفتوحة لتتحول إلى إيراد.',
      severity: (ch != null && ch <= -15 ? 'HIGH' : 'LOW') as 'HIGH' | 'LOW', link: '/leader-invoices',
      evidence: { 'حجوزات الشهر': biz.mtd.bookings, 'إيراد الحجوزات': fmtIQD(bRev), 'نفس الفترة قبل': fmtIQD(bLast), 'دفعات مشاريع هذا الشهر': fmtIQD(biz.mtd.projectRevenue ?? 0), 'أساس التوقع': biz.forecast.basis } as Record<string, unknown>,
    }
  }, [focus, late, perf, groups, biz])

  // (ع): «من يگلي موظفين مقصرين يطلعلي منو، ووين مقصرين، واذا اكو سبب».
  const weak = useMemo(() => perf.flatMap((g) => g.members.map((m) => {
    const field = g.field !== false
    const why: string[] = []
    if (m.absent) why.push('لم يسجّل حضور اليوم (لديه جدول، وليس في إجازة)')
    else if (m.late > 0) why.push(`تأخّر اليوم ${m.late} دقيقة عن جدوله`)
    if (field) {
      const stuck = m.open - (m.unstarted ?? 0)
      if (stuck > 0) why.push(`${stuck} حجز بدا بي وما خلّصه`)
      if (m.partial > 0) why.push(`${m.partial} حجز جزئي`)
      if (m.speed != null && m.speed >= 1.4) why.push(`يطوّل ×${m.speed.toFixed(1)} عن المتوقع لنفس الخدمة`)
    } else {
      const done = (m.metrics ?? []).filter((x) => x.label !== 'عمليات بالنظام').reduce((a, x) => a + x.value, 0)
      if ((m.metrics ?? []).length > 1 && done === 0) why.push('لم يجد النظام عملاً مسجّلاً له في آخر ٣٠ يوماً (هل يعمل خارج النظام؟)')
    }
    return { ...m, group: g.group, idx: perfIndex(m, field), field, why }
  })).filter((m) => m.idx < 75 && m.why.length > 0).sort((a, b) => a.idx - b.idx), [perf])

  const approve = async () => {
    if (!proposal || !(await askConfirm(`توافق على اقتراح ماتركس؟\n\n${proposal.title}`))) return
    setBusy(true)
    try { await api.approveMatrixProposal(proposal.id); onDone() } catch (e) { notify(e instanceof Error ? e.message : 'تعذّر التنفيذ') } finally { setBusy(false) }
  }

  const sev = view?.severity === 'HIGH' ? ['أهمية عالية', 'border-red-400/40 text-[var(--mx-bad)]'] : view?.severity === 'MEDIUM' ? ['أهمية متوسطة', 'border-amber-400/40 text-[var(--mx-warn)]'] : ['أهمية منخفضة', 'border-emerald-400/40 text-[var(--mx-ok)]']
  return (
    <section className={`${card} p-4`}>
      <div className="mb-3 flex items-center justify-between">
        <h3 className="text-lg font-extrabold text-[var(--mx-accent)]">✨ ماتركس اكتشف</h3>
        {view && <span className={`rounded-full border px-2.5 py-0.5 text-[11px] ${sev[1]}`}>{sev[0]}</span>}
      </div>
      {!view ? <p className="text-sm text-[var(--mx-muted)]">ماتركس يحلّل…</p> : (
        <>
          <div className="rounded-xl border border-[var(--mx-border)] bg-[var(--mx-sunken)] p-3">
            <b className="block text-base text-[var(--mx-title)]">{view.title}</b>
            <p className="mt-1 text-sm text-[var(--mx-muted)]">{view.sub}</p>
          </div>
          <div className="mt-3 grid gap-2 md:grid-cols-3">
            <Box title="🔗 السبب المحتمل" text={view.cause} />
            <Box title="📊 التأثير المتوقع" text={view.impact} />
            <Box title="💡 اقتراح ماتركس" text={proposal ? proposal.title : view.suggestion} />
          </div>
          <div className={`mt-3 grid gap-2 ${proposal ? 'sm:grid-cols-4' : 'sm:grid-cols-3'}`}>
            {proposal ? (
              <button disabled={busy} onClick={approve} className="rounded-xl bg-gradient-to-l from-blue-500 to-blue-700 py-2.5 font-extrabold text-white shadow-[0_0_20px_rgba(59,130,246,0.5)] disabled:opacity-50">🚀 تنفيذ</button>
            ) : view.link ? (
              <Link to={view.link} className="rounded-xl bg-gradient-to-l from-blue-500 to-blue-700 py-2.5 text-center font-extrabold text-white">ودّيني ←</Link>
            ) : <span className="rounded-xl bg-[var(--mx-sunken)] py-2.5 text-center text-sm text-[var(--mx-muted)]">لا يوجد ما يحتاج قراراً</span>}
            <button onClick={() => setModal('details')} className="rounded-xl border border-[var(--mx-border)] py-2.5 font-bold text-[var(--mx-accent)]">
              {focus === 'late' ? `📋 الحجوزات (${late?.items?.length ?? 0})` : focus === 'perf' ? `👥 من هم؟ (${weak.length})` : `📋 أين الإيراد (${biz?.uninvoiced?.length ?? 0})`}
            </button>
            {proposal && <button onClick={() => setModal('sim')} className="rounded-xl border border-[var(--mx-border)] py-2.5 font-bold text-[var(--mx-accent)]">📊 محاكاة</button>}
            <button onClick={() => setModal('evidence')} className="rounded-xl border border-[var(--mx-border)] py-2.5 font-bold text-[var(--mx-accent)]">📄 عرض الأدلة</button>
          </div>
        </>
      )}
      {modal && view && (
        <Modal onClose={() => setModal(null)} size="md" bodyClassName="bg-[var(--mx-card)] p-5 text-[var(--mx-text)]">
            {modal === 'details' ? (
              <div className="max-h-[70vh] overflow-y-auto">
                {focus === 'late' ? (
                  <>
                    <h4 className="mb-3 font-extrabold">📋 الحجوزات المتأخرة (آخر ٧ أيام)</h4>
                    {(late?.items ?? []).length === 0 ? <p className="text-sm text-[var(--mx-muted)]">لا يوجد ✅</p> : (
                      <ul className="space-y-2 text-sm">
                        {(late?.items ?? []).map((b) => (
                          <li key={b.id} className="rounded-lg bg-[var(--mx-sunken)] p-2">
                            <div className="flex flex-wrap items-center justify-between gap-2">
                              <Link to={`/bookings?focus=${b.id}`} className="font-extrabold text-[var(--mx-accent)] hover:underline">📋 {b.code} ←</Link>
                              <span className="text-xs font-bold text-[var(--mx-bad)]">{b.status === 'COMPLETED' ? `خلص متأخر ${b.daysLate} يوم` : `مفتوح — فات موعده بـ${b.daysLate} يوم`}</span>
                            </div>
                            <p className="mt-1 text-xs text-[var(--mx-muted)]">
                              {b.customer ?? '—'} · {b.service ?? '—'} · 📅 {new Date(b.scheduledAt).toLocaleDateString('ar-IQ', { timeZone: 'Asia/Baghdad' })}
                              {' · '}{b.unstaffed ? <b className="text-[var(--mx-warn)]">بلا كادر</b> : <>👷 {b.leader ?? 'بلا ليدر'}</>}
                              {b.partial && <b className="text-[var(--mx-warn)]"> · جزئي</b>}
                            </p>
                            <p className="mt-0.5 text-xs">💬 {b.reason ?? <span className="text-[var(--mx-muted)]">لا يوجد سبب مكتوب</span>}</p>
                          </li>
                        ))}
                      </ul>
                    )}
                  </>
                ) : focus === 'profit' ? (
                  <>
                    <h4 className="mb-2 font-extrabold">🧾 منجزة هذا الشهر وليس عليها فاتورة</h4>
                    <p className="mb-2 text-[11px] text-[var(--mx-muted)]">إيراد لم يُحسب بعد — كل واحدة تُفتح على الحجز. (القديم OLD والكشف مستثنيان.)</p>
                    {(biz?.uninvoiced ?? []).length === 0 ? <p className="text-sm text-[var(--mx-muted)]">كلها مفوترة ✅</p> : (
                      <ul className="space-y-1.5 text-sm">
                        {(biz?.uninvoiced ?? []).map((b) => (
                          <li key={b.id} className="flex flex-wrap items-center justify-between gap-2 rounded-lg bg-[var(--mx-sunken)] p-2">
                            <Link to={`/bookings?focus=${b.id}`} className="font-extrabold text-[var(--mx-accent)] hover:underline">📋 {b.code} ←</Link>
                            <span className="text-xs text-[var(--mx-muted)]">{b.customer ?? '—'} · {b.service ?? '—'} · 👷 {b.leader ?? 'بلا ليدر'} · خلص {new Date(b.completedAt).toLocaleDateString('ar-IQ', { timeZone: 'Asia/Baghdad' })}</span>
                          </li>
                        ))}
                      </ul>
                    )}
                    {(biz?.inquirers ?? []).length > 0 && (
                      <>
                        <h4 className="mb-2 mt-4 font-extrabold">📞 زبائن استفسروا أكثر من مرة وما حجزوا</h4>
                        <ul className="space-y-1.5 text-sm">
                          {(biz?.inquirers ?? []).slice(0, 15).map((c) => (
                            <li key={c.id} className="flex items-center justify-between gap-2 rounded-lg bg-[var(--mx-sunken)] p-2">
                              <Link to={`/customers?q=${encodeURIComponent(c.name)}`} className="font-bold text-[var(--mx-accent)] hover:underline">👤 {c.name} ←</Link>
                              <span className="text-xs text-[var(--mx-muted)]">{c.archived} استفسار · آخرها {new Date(c.lastAt).toLocaleDateString('ar-IQ', { timeZone: 'Asia/Baghdad' })}</span>
                            </li>
                          ))}
                        </ul>
                      </>
                    )}
                  </>
                ) : (
                  <>
                    <h4 className="mb-3 font-extrabold">👥 الموظفون الذين يحتاجون متابعة، وفي أي جانب</h4>
                    {weak.length === 0 ? <p className="text-sm text-[var(--mx-muted)]">لا أحد يحتاج متابعة الآن ✅</p> : (
                      <ul className="space-y-2 text-sm">
                        {weak.map((m) => (
                          <li key={m.id} className="rounded-lg bg-[var(--mx-sunken)] p-2">
                            <div className="flex flex-wrap items-center justify-between gap-2">
                              <Link to={`/matrix/employee/${m.id}`} className="font-extrabold text-[var(--mx-accent)] hover:underline">👤 {m.name} — تقريره ←</Link>
                              <span className="text-xs text-[var(--mx-muted)]">{GROUP_LABEL[m.group as EyeGroup] ?? m.group} · مؤشر <PctWhy title={`مؤشر أداء ${m.name}`} value={m.idx}
                                formula={m.field ? (
                                  <>({m.completed} حجز مكتمل + نصف {m.partial} جزئي) ÷ {m.jobs - (m.unstarted ?? 0)} حجز مَقيس (من أصل {m.jobs}، ناقص {m.unstarted ?? 0} لم يبدأ بها أحد) × ١٠٠
                                    {m.absent ? ' − ١٥ لأنه غائب اليوم' : m.late > 0 ? ` − ${Math.round(Math.min(20, m.late / 3))} عن تأخيره اليوم ${m.late} دقيقة (الدقائق ÷ ٣، وبحد أقصى ٢٠)` : ''}
                                    {m.speed != null && m.speed > 1.15 ? ` − ${Math.round(Math.min(25, (m.speed - 1) * 40))} لأنه أبطأ من المتوقع (×${m.speed.toFixed(2)})` : ''} = <b>{m.idx}%</b>. وإذا لم يُقَس أي حجز نبدأ من ٩٠.</>
                                ) : (
                                  <>هذا موظف غير ميداني: يبدأ من ٩٠ إذا كان لديه عمل دور مسجّل في آخر ٣٠ يوماً ({(m.metrics ?? []).reduce((a, x) => a + x.value, 0)} مهمة)، ومن ٥٥ إذا لم يوجد
                                    {m.absent ? '، − ١٥ لأنه غائب اليوم' : m.late > 0 ? `، − ${Math.round(Math.min(20, m.late / 3))} عن تأخيره اليوم ${m.late} دقيقة` : ''} = <b>{m.idx}%</b>.</>
                                )}
                                meaning={<>رقم للعرض فقط لنعرف من يحتاج متابعة — ليس نقاطاً ولا تقييماً رسمياً ولا غرامة. من هو دون ٧٥% ولديه سبب واضح يظهر في هذه القائمة. ويرتفع عندما يُنجز حجوزاته ويحضر في وقته.</>}
                                source={<>حجوزات الموظف وتقارير إنجازها، وحضوره اليوم مقابل جدوله، وسرعته مقارنة بالوقت المتوقع لنفس الخدمة — من شاشة أداء المجموعة.</>} /></span>
                            </div>
                            <ul className="mt-1 list-inside list-disc text-xs">{m.why.map((w) => <li key={w}>{w}</li>)}</ul>
                          </li>
                        ))}
                      </ul>
                    )}
                    <p className="mt-2 text-[11px] text-[var(--mx-muted)]">الأسباب أرقام من النظام — التفاصيل والسبب الذي كتبه الموظف في تقريره. لا نقاط ولا غرامات.</p>
                  </>
                )}
              </div>
            ) : modal === 'evidence' ? (
              <>
                <h4 className="mb-3 font-extrabold">📄 الأدلة (أرقام من النظام)</h4>
                <dl className="space-y-1 text-sm">{Object.entries(view.evidence).map(([k, v]) => {
                  const [label, id] = k.split('|')
                  return (
                    <div key={k} className="flex justify-between gap-3 border-b border-[var(--mx-border)] py-1">
                      <dt className="text-[var(--mx-muted)]">{id ? <Link to={`/matrix/employee/${id}`} className="font-bold text-[var(--mx-accent)] hover:underline">{label} ←</Link> : label}</dt>
                      <dd className="text-left font-bold">{String(v)}</dd>
                    </div>
                  )
                })}</dl>
                {proposal?.evidence && (
                  <div className="mt-3">
                    <p className="mb-1 text-xs font-bold text-[var(--mx-muted)]">💡 أدلة اقتراح ماتركس: {proposal.employeeName ?? ''}</p>
                    <div className="grid grid-cols-2 gap-2">
                      {evidenceCards(proposal).map((c) => (
                        <div key={c.label} className="rounded-lg bg-[var(--mx-sunken)] p-2 text-center"><span>{c.icon}</span><p className="text-[10px] text-[var(--mx-muted)]">{c.label}</p><b className="text-xs">{c.value}</b></div>
                      ))}
                    </div>
                  </div>
                )}
                {view.link && <Link to={view.link} className="mt-3 inline-block text-sm font-bold text-[var(--mx-info)]">ودّيني للمشكلة ←</Link>}
              </>
            ) : proposal && (
              <>
                <h4 className="mb-2 font-extrabold">📊 محاكاة — ماذا سيحدث لو وافقت</h4>
                <p className="mb-2 text-sm text-[var(--mx-text)]">{proposal.title}</p>
                <div className="rounded-lg bg-[var(--mx-sunken)] p-3 text-sm">
                  {proposal.kind === 'PREDICTION' && <>تُرسل هذه الرسالة إلى الموظف (يراها هو فقط):<br /><b>{String(proposal.payload?.message ?? '')}</b></>}
                  {proposal.kind === 'GUIDE_RULE' && <>تُضاف تعليمة لماتركس على شاشة <b dir="ltr">{String(proposal.payload?.route ?? '')}</b>:<br /><b>{String(proposal.payload?.text ?? '')}</b></>}
                  {proposal.kind === 'RULE_TUNE' && <>{proposal.payload?.enabled ? 'تتفعّل' : 'تتعطّل'} تعليمة موجودة.</>}
                </div>
                <p className="mt-2 text-[11px] text-[var(--mx-muted)]">لا غرامات ولا نقاط — والمحاكاة لم تغيّر شيئاً.</p>
              </>
            )}
            <button onClick={() => setModal(null)} className="mt-4 rounded-lg border border-[var(--mx-border)] px-4 py-1.5 text-sm">سكّر</button>
        </Modal>
      )}
    </section>
  )
}

function Box({ title, text }: { title: string; text: string }) {
  return (
    <div className="rounded-xl border border-[var(--mx-border)] bg-[var(--mx-sunken)] p-3">
      <b className="text-sm text-[var(--mx-info)]">{title}</b>
      <p className="mt-1 text-[13px] leading-6 text-[var(--mx-text)]">{text}</p>
    </div>
  )
}

// ── البث المباشر ──
const FEED_ICON: Record<MatrixFeedItem['kind'], [string, string, string]> = {
  BOOKING: ['📅', 'text-[var(--mx-info)]', '/bookings'],
  INVOICE: ['💵', 'text-[var(--mx-ok)]', '/leader-invoices'],
  ACTION: ['🤖', 'text-[var(--mx-violet)]', '/?board=matrix'],
  ESCALATED: ['⚠️', 'text-[var(--mx-bad)]', '/?board=matrix'],
  PROPOSAL: ['💡', 'text-[var(--mx-warn)]', '/matrix/decisions'],
}
function Feed({ items }: { items: MatrixFeedItem[] }) {
  return (
    <section className={`${card} p-4`}>
      <h3 className="text-lg font-extrabold text-[var(--mx-accent)]">📡 البث المباشر لماتركس</h3>
      <p className="mb-3 text-[11px] text-[var(--mx-muted)]">مراقبة لحظية لأهم الأحداث في النظام</p>
      {items.length === 0 ? <p className="text-sm text-[var(--mx-muted)]">لا توجد أحداث في آخر ٣ أيام.</p> : (
        <ul className="max-h-[330px] space-y-2 overflow-y-auto">
          {items.map((it, i) => {
            const [icon, cls, to] = FEED_ICON[it.kind]
            return (
              <li key={i}>
                <Link to={to} className="flex items-center gap-3 rounded-xl border border-[var(--mx-border)] bg-[var(--mx-sunken)] p-2.5 hover:border-[var(--mx-accent)]">
                  <span className={`text-xl ${cls}`}>{icon}</span>
                  <span className="min-w-0 flex-1"><b className="block truncate text-[13px] text-[var(--mx-title)]">{it.title}</b><span className="block truncate text-[11px] text-[var(--mx-muted)]">{it.sub} · {since(it.at)}</span></span>
                  <span className="text-[var(--mx-muted)]">‹</span>
                </Link>
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}

// ── توقعات ماتركس (أعمال بس — بلا توقعات شخصية) ──
// (ع) 10-15: لكل توقع ثلاث أرقام — لحد اليوم · الشهر السابق لنفس اليوم · المتوقع —
// والثقة **حقيقية** (نسبة توقعاته الصح بالأشهر المحكومة)، وسجل صح/غلط يتعلّم منه.
function Predictions({ biz, late, props }: { biz: MatrixBusinessData | null; late: LateFocus | null; props: MatrixProposal[] }) {
  const [showHist, setShowHist] = useState(false)
  // (ل) 11-12 دازاي: ثقة «التوقعات المعلّقة» من دقة التوقعات الي فاتت — مو رقم ثابت
  const [acc, setAcc] = useState<Awaited<ReturnType<typeof api.getPredictionAccuracy>> | null>(null)
  useEffect(() => { api.getPredictionAccuracy().then(setAcc).catch(swallow) }, [])
  const items: { text: string; change: number | null; conf: number | null; changeWhy?: ReactNode; confWhy: ReactNode; confMeaning?: ReactNode; confSource?: ReactNode; confProof?: ReactNode }[] = []
  if (late) items.push({ text: `الحجوزات المتأخرة: ${late.recentPct}% من آخر ٧ أيام (${late.recent.late} من ${late.recent.total})`, change: late.changePct == null ? null : -late.changePct, conf: confidence(late.recent.total),
    changeWhy: <>نسبة التأخير الآن {late.recentPct}% ({late.recent.late} من {late.recent.total}) وقبلها بأسبوع {late.prevPct}% ({late.previous.late} من {late.previous.total}). التغيّر = ({late.recentPct} − {late.prevPct}) ÷ {late.prevPct} × ١٠٠ = {late.changePct}%، ونعكس إشارته هنا ليعني الموجب (الأخضر) أن التأخير قلّ.</>,
    confWhy: <>تُحسب من عدد حجوزات آخر ٧ أيام ({late.recent.total}): ٢٠ أو أكثر = ٨٧%، من ٨ إلى ١٩ = ٧٢%، أقل من ٨ = ٥٠%. أي كلما زادت البيانات ارتفعت الثقة — وليست حكماً على صحة توقع سابق.</> })
  const pred = props.filter((p) => p.kind === 'PREDICTION').length
  if (pred) items.push({ text: `${pred} توقّع ينتظر قرارك (موظفون لن يُنجزوا عمل اليوم)`, change: null, conf: acc?.pct ?? null,
    confWhy: acc && acc.judged > 0
      ? <>في آخر {acc.days} يوماً توقّع ماتركس {acc.judged} مرة أن موظفاً لن يُنجز عمله. وصحّ التوقع في <b>{acc.correct}</b> منها (بقي عليه عمل فعلاً عند نهاية الدوام) = {acc.correct} ÷ {acc.judged} = <b>{acc.pct}%</b>.</>
      : <>لم يُحكم على أي توقع بعد — أول حكم يكون عند نهاية دوام اليوم (الساعة ٥)، وبعدها تُحسب الثقة.</>,
    confMeaning: <>نسبة توقعات ماتركس الصحيحة من هذا النوع. يُحكم على كل توقع عند نهاية الدوام: ننظر إلى المهمة نفسها عند الموظف نفسه — إن بقي عليه منها = <b>صحيح</b>، وإن أنجزها = <b>خطأ</b>. ⚠️ إذا وافقت على التوقع وأُرسل تذكير للموظف فأنجز بسببه، يُحسب «خطأ» — أي قد تكون الثقة الحقيقية أعلى قليلاً.</>,
    confSource: <>اقتراحات «توقع» في صندوق القرارات خلال آخر ٣٠ يوماً، مع الحكم على كل منها في نهاية يومه (حتى المرفوضة أو المنتهية).</>,
    confProof: acc && acc.recent.length > 0 && (
      <ul className="space-y-1 text-[12px]">
        {acc.recent.map((r, i) => (
          <li key={i}>{r.verdict === 'CORRECT' ? '✓ صح' : '✗ غلط'} · {new Date(r.createdAt).toLocaleDateString('en-GB')} · {r.title}{r.leftAtEnd != null && <span className="text-slate-500"> — بنهاية الدوام باقي {r.leftAtEnd}</span>}</li>
        ))}
      </ul>
    ) })
  const fc = biz?.forecast
  const hist = fc?.history ?? []
  const okN = hist.filter((h) => h.verdict === 'CORRECT').length
  const months = [...new Set(hist.map((h) => h.month))]
  const proj = biz?.mtd.projectRevenue ?? 0
  const rows = biz && fc ? [
    { title: '📦 الحجوزات المنجزة', now: String(biz.mtd.bookings), last: String(biz.mtd.lastBookings), exp: `${fc.expectedJobs} حجز`,
      range: null as string | null, calib: fc.jobsCalibrationPct ?? 0, conf: fc.jobsConfidence ?? null, curr: biz.mtd.bookings, prev: biz.mtd.lastBookings },
    { title: '💰 إيراد الحجوزات', now: fmtIQD(biz.mtd.revenue - proj), last: fmtIQD(biz.mtd.lastRevenue - (biz.mtd.lastProjectRevenue ?? 0)),
      exp: fmtIQD(Math.max(0, fc.expected - proj)), range: fc.low && fc.high ? `${fmtIQD(Math.max(0, fc.low - proj))} – ${fmtIQD(fc.high - proj)}` : null,
      calib: fc.calibrationPct ?? 0, conf: fc.confidence ?? null,
      curr: biz.mtd.revenue - proj, prev: biz.mtd.lastRevenue - (biz.mtd.lastProjectRevenue ?? 0) },
  ] : []
  return (
    <section className={`${card} p-4`}>
      <h3 className="text-sm font-extrabold text-[var(--mx-accent)]">📉 توقعات ماتركس</h3>
      <p className="mb-2 text-[11px] text-[var(--mx-muted)]">
        عند انتهاء كل شهر، يقارن ماتركس توقعه (يوم ١٥) بالنتيجة: ±١٠٪ = صحيح ✓، وأكثر = خطأ ✗ — ويصحّح توقعاته القادمة من أخطائه.
      </p>
      {fc?.insufficient && <p className="mb-2 text-[11px] text-amber-500">البيانات ما تكفي للتوقع بعد.</p>}
      <div className="space-y-2">
        {rows.map((r) => {
          const ch = r.prev > 0 ? Math.round(((r.curr - r.prev) / r.prev) * 100) : null
          return (
            <div key={r.title} className="rounded-xl border border-[var(--mx-border)] bg-[var(--mx-sunken)] p-2">
              <div className="mb-1 flex items-center gap-2">
                <span className="text-[12px] font-bold text-[var(--mx-text)]">{r.title}</span>
                <span className={`rounded-lg px-1.5 py-0.5 text-[10px] font-bold ${ch == null ? 'text-[var(--mx-muted)]' : ch >= 0 ? 'bg-emerald-500/15 text-[var(--mx-ok)]' : 'bg-red-500/15 text-[var(--mx-bad)]'}`}>
                  {ch == null ? '—' : <>{ch >= 0 ? '↗ +' : '↘ '}<PctWhy title={`${r.title}: الفرق عن الشهر السابق`} value={ch}
                    formula={<>({r.now} حتى اليوم − {r.last} الشهر السابق لنفس اليوم) ÷ {r.last} × ١٠٠ = <b>{ch}%</b></>}
                    meaning={<>مقدار ارتفاع هذا الشهر حتى اليوم أو انخفاضه عن الأيام نفسها من الشهر الماضي. الموجب = أفضل. دفعات المشاريع مطروحة من الإيراد لأنها تُسجَّل دفعة واحدة فتُفسد المقارنة.</>}
                    source={<>الحجوزات المنجزة من جدول الحجوزات حسب تاريخ إنجازها (بتوقيت بغداد) ومبلغها الصافي.</>} /> عن الشهر السابق</>}
                </span>
                <span className="mr-auto rounded-full border border-[var(--mx-border)] px-1.5 py-0.5 text-[10px] text-[var(--mx-accent)]" title="نسبة توقعات ماتركس الصحيحة في آخر ٦ أشهر محكومة">
                  {r.conf == null ? 'ثقة: جديد — ما زال يتعلّم' : <>ثقة حقيقية <PctWhy title={`ثقة توقع ${r.title}`} value={r.conf}
                    formula={<>من آخر الأشهر المحكومة (حتى ٦ أشهر) لهذا التوقع: عدد الأشهر التي كان توقعها «صحيحاً» ÷ عدد الأشهر المحكومة × ١٠٠ = <b>{r.conf}%</b>. ويبيّن سجل الدقة أدناه كل شهر.</>}
                    meaning={<>«صحيح» يعني أن توقع يوم ١٥ جاء ضمن ±١٠٪ من النتيجة الحقيقية آخر الشهر. وكلما ارتفعت صدقت توقعاته أكثر. وتحتاج شهرين محكومين على الأقل، وإلا تظهر «جديد».</>}
                    source={<>سجل أحكام التوقعات الذي يحفظه ماتركس أول كل شهر (التوقع مقابل الحجوزات المنجزة فعلاً).</>} /></>}
                </span>
              </div>
              <div className="grid grid-cols-3 gap-1 text-center">
                <div className="rounded-lg bg-[var(--mx-card)] p-1"><p className="text-[10px] text-[var(--mx-muted)]">حتى اليوم</p><p className="text-[13px] font-bold text-[var(--mx-text)]">{r.now}</p></div>
                <div className="rounded-lg bg-[var(--mx-card)] p-1"><p className="text-[10px] text-[var(--mx-muted)]">الشهر السابق لنفس اليوم</p><p className="text-[13px] font-bold text-[var(--mx-text)]">{r.last}</p></div>
                <div className="rounded-lg bg-[var(--mx-card)] p-1 ring-1 ring-[var(--mx-accent)]"><p className="text-[10px] text-[var(--mx-muted)]">المتوقع لآخر الشهر</p><p className="text-[13px] font-bold text-[var(--mx-accent)]">{r.exp}</p>
                  {r.range && <p className="text-[9px] text-[var(--mx-muted)]">{r.range}</p>}</div>
              </div>
              {r.calib !== 0 && <p className="mt-1 text-[10px] text-[var(--mx-muted)]">🧠 مصحّح حسب أخطائه السابقة ({r.calib > 0 ? 'كان يبالغ ' : 'كان يقلّل '}<PctWhy title="تصحيح التوقع" value={Math.round(Math.abs(r.calib))} suffix="٪"
                formula={<>معدّل خطأ آخر ٣ أحكام لنفس التوقع (يحتاج حكمين على الأقل)، وكل خطأ = (التوقع − الحقيقي) ÷ الحقيقي × ١٠٠. المعدّل الآن {Math.round(r.calib)}٪ (محصور بين −٣٠ و+٣٠).</>}
                meaning={<>الموجب يعني أنه كان يتوقع أكثر مما يحدث فيخفض توقعه، والسالب يرفعه. ويُطبَّق التصحيح على الجزء الذي لم يحدث بعد من الشهر فقط — أما المنجز حتى اليوم فثابت.</>}
                source={<>سجل أحكام التوقعات الشهرية (سجل دقة ماتركس تحت).</>} />)</p>}
            </div>
          )
        })}
        {proj > 0 && <p className="text-[11px] text-[var(--mx-muted)]">+ دفعات مشاريع مقبوضة هذا الشهر {fmtIQD(proj)} (لا تدخل في التوقع)</p>}
      </div>
      {items.length > 0 && (
        <ul className="mt-2 space-y-2">
          {items.map((it, i) => (
            <li key={i} className="flex items-center gap-2 rounded-xl border border-[var(--mx-border)] bg-[var(--mx-sunken)] p-2">
              <span className={`min-w-[60px] rounded-lg px-2 py-1 text-center text-xs font-bold ${it.change == null ? 'bg-slate-600/30 text-[var(--mx-text)]' : it.change >= 0 ? 'bg-emerald-500/15 text-[var(--mx-ok)]' : 'bg-red-500/15 text-[var(--mx-bad)]'}`}>
                {it.change == null ? '—' : <>{it.change >= 0 ? '↗ +' : '↘ '}<PctWhy title="تغيّر التأخير" value={it.change} formula={it.changeWhy}
                  meaning={<>مقارنة آخر ٧ أيام بالأيام السبعة التي قبلها. الأخضر الموجب = انخفض التأخير، والأحمر = زاد. ولا تُحسب إلا إذا كان في الأسبوع السابق ٣ حجوزات أو أكثر ونسبة تأخير أعلى من الصفر.</>}
                  source={<>الحجوزات في آخر ١٤ يوماً من جدول الحجوزات: موعدها ووقت إنجازها.</>} /></>}
              </span>
              <span className="flex-1 text-[12px] text-[var(--mx-text)]">{it.text}</span>
              <span className="rounded-full border border-[var(--mx-border)] px-1.5 py-0.5 text-[10px] text-[var(--mx-accent)]" title="الثقة حسب كمية البيانات"><PctWhy title="الثقة" value={it.conf} formula={it.confWhy}
                meaning={it.confMeaning ?? <>مدى الاعتماد على هذا الرقم. ٥٠% أو أقل = بيانات قليلة، فخذه بحذر.</>}
                source={it.confSource ?? <>عدد السجلات التي بُني عليها الرقم في النظام.</>}>{it.confProof}</PctWhy>{it.conf != null && it.conf <= 50 && ' · بيانات قليلة'}</span>
            </li>
          ))}
        </ul>
      )}
      <button onClick={() => setShowHist((v) => !v)} className="mt-2 text-[11px] font-bold text-[var(--mx-accent)] underline">
        📒 سجل دقة ماتركس {hist.length ? `— صح ${okN} من ${hist.length}` : ''}
      </button>
      {showHist && (
        <div className="mt-1 space-y-1">
          {months.length === 0 && <p className="text-[11px] text-[var(--mx-muted)]">لا يوجد شهر محكوم بعد — أول حكم يكون في أول يوم من الشهر القادم.</p>}
          {months.map((m) => (
            <div key={m} className="rounded-lg border border-[var(--mx-border)] p-1.5 text-[11px] text-[var(--mx-text)]">
              <b>{m}</b>
              {hist.filter((h) => h.month === m).map((h) => (
                <p key={h.kind} className={h.verdict === 'CORRECT' ? 'text-[var(--mx-ok)]' : 'text-[var(--mx-bad)]'}>
                  {h.verdict === 'CORRECT' ? '✓ صح' : '✗ غلط'} · {h.kind === 'JOBS' ? 'الحجوزات' : 'الإيراد'}: توقّع {h.kind === 'JOBS' ? Math.round(h.forecast) : fmtIQD(h.forecast)} — طلع {h.kind === 'JOBS' ? Math.round(h.actual) : fmtIQD(h.actual)} ({h.errorPct > 0 ? '+' : ''}<PctWhy title={`خطأ توقع ${h.month}`} value={Math.round(h.errorPct)} suffix="٪"
                    formula={<>({h.kind === 'JOBS' ? Math.round(h.forecast) : fmtIQD(h.forecast)} توقّع − {h.kind === 'JOBS' ? Math.round(h.actual) : fmtIQD(h.actual)} طلع) ÷ {h.kind === 'JOBS' ? Math.round(h.actual) : fmtIQD(h.actual)} × ١٠٠ = <b>{Math.round(h.errorPct)}٪</b></>}
                    meaning={<>الموجب = توقّع أكثر مما حدث، والسالب = أقل. ضمن ±١٠٪ يُحسب «صحيحاً». وإذا لم يكن في الشهر أي منجز وكان قد توقع شيئاً، يُحسب خطأ ١٠٠٪.</>}
                    source={<>توقع يوم ١٥ المحفوظ لهذا الشهر، مقابل الحجوزات المنجزة فعلاً بنفس الشهر من جدول الحجوزات.</>} />)
                </p>
              ))}
            </div>
          ))}
          <p className="text-[10px] text-[var(--mx-muted)]">الشهر الحالي: يُحكم على التوقع في أول يوم من الشهر القادم.</p>
        </div>
      )}
    </section>
  )
}

const FIELD_GROUPS = new Set(['TECHS', 'LEADERS'])
function perfEvidence(group: string, perf: GroupPerformance[], groups: GroupRep[]): Record<string, unknown> {
  const out: Record<string, unknown> = {}
  if (FIELD_GROUPS.has(group)) {
    for (const m of (perf.find((g) => g.group === group)?.members ?? []).slice(0, 8)) {
      const speed = m.speed == null ? '' : m.speed > 10 ? '، السرعة: بيانات تحتاج مراجعة' : `، السرعة ×${m.speed}`
      out[`${m.name}|${m.id}`] = `حجوزات ${m.jobs}: منجز ${m.completed}، جزئي ${m.partial}، مفتوح ${m.open}${speed}${m.absent ? '، ما حضر اليوم' : m.late ? `، تأخّر ${m.late}د` : ''}`
    }
    return out
  }
  for (const e of (groups.find((g) => g.group === group)?.employees ?? []).slice(0, 8)) {
    const work = e.workload.length
      ? e.workload.map((w) => `${w.label}: ${w.done ? `${w.verb} ${w.done}، ` : ''}${w.left ? `باقي ${w.left}` : 'خالص ✓'}`).join(' · ')
      : 'لا يوجد عمل مسجّل عليه اليوم'
    out[`${e.name ?? '—'}|${e.id ?? ''}`] = work + (e.open ? ` · ${e.open} تذكير مفتوح` : '')
  }
  return out
}

// ═══ العين الكبيرة بمركز القيادة — قرار (ع) 10-13 ═══
// شارنغان دائمي (نفس عين المالك)، وضغطتين عليها تحوّلها مانغكيو دقيقة
// وترجع. هنا بس — عين الشريط العلوي ما تتأثر.
// (ع) 10-13: بلا حواجب — نرسمها دايماً «هادئة» (الشارنغان يفرض اللون الأحمر)
function BigSharingan() {
  const [mangekyo, setMangekyo] = useState(false)
  const t = useRef(0)
  useEffect(() => () => window.clearTimeout(t.current), [])
  // رمشة طبيعية كل ٣–٦ ثواني
  const [blink, setBlink] = useState(false)
  useEffect(() => {
    let id = 0
    const loop = () => { id = window.setTimeout(() => { setBlink(true); window.setTimeout(() => setBlink(false), 140); loop() }, 3000 + Math.random() * 3000) }
    loop()
    return () => window.clearTimeout(id)
  }, [])
  const toggle = () => {
    window.clearTimeout(t.current)
    setMangekyo(true)
    t.current = window.setTimeout(() => setMangekyo(false), 60_000)
  }
  return (
    <button type="button" onDoubleClick={toggle} title="ضغطتين: مانغكيو شارنغان لمدة دقيقة"
      className={`shrink-0 select-none transition ${mangekyo ? 'drop-shadow-[0_0_40px_rgba(220,38,38,0.85)]' : 'drop-shadow-[0_0_30px_rgba(185,28,28,0.55)]'}`}
      style={{ ['--eye' as string]: '#b91c1c' }}>
      <MatrixEyeGraphic group="ADMINS" mood="CALM" width={190} lid={blink ? 0.06 : 0.95} sharingan={mangekyo ? 2 : 1} />
    </button>
  )
}
