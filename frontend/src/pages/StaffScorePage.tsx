import ScoreLoadError from '../components/ScoreLoadError'
import { money } from '../utils/money'
import DisciplineBox from '../components/DisciplineBox'
import { useEffect, useState, type ReactNode } from 'react'
import { api, type StaffScore, type StaffScoreBoard, type StaffScoreDetail } from '../api'
import MatrixNote from '../components/MatrixNote'
import OwnerSwitch from '../components/OwnerSwitch'
import { GroupRanking, PairCompare, PendingHumanBadge } from '../components/StaffCompare'
import { SWITCH_MATRIX_SCORING } from '../systemSwitches'
import { useSession, isAdminOrOwner } from '../session'
import StaffPointsBoard from '../components/StaffPointsBoard'
import ScoreSteps from '../components/ScoreSteps'
import ScoreExplain from '../components/ScoreExplain'
import ServiceTimes from '../components/ServiceTimes'
import ScoreBeforeAfter from '../components/ScoreBeforeAfter'
import ScoreReviewPanel from '../components/ScoreReviewPanel'
import IdeasReviewPanel from '../components/IdeasReviewPanel'
import { roleLabel } from '../roleLabels'
import { fmtDate } from '../utils/date'
import { askInput } from '../ui/dialogs'
import { notify } from '../ui/notify'
import { apiRequest } from '../api'
import { swallow } from '../utils/swallow'
import PctWhy from '../ui/PctWhy'
import { roleLabelShort } from '../roleLabels'

// ═══ تقييم الموظفين — قرار (ع) 10-05 ═══
// النهائي = ٦٠٪ ماتركس (نقاط كل حجز ويوم دوام ومهمة ومشروع) + ٤٠٪ البشر
// (الليدر، الإداري، المراقب، الجودة). درجة تقييم بس — ماكو فلوس.

const pct = (v: number | null) => (v == null ? '—' : `${Math.round(v)}%`)
const tone = (v: number | null) => (v == null ? '#94a3b8' : v >= 80 ? '#059669' : v >= 60 ? '#d97706' : '#dc2626')
const SRC: Record<string, string> = { BOOKING: 'الحجوزات', DAY: 'الحضور', TASK: 'المهام', PROJECT: 'المشاريع', PROCUREMENT: 'المخازن', MONITOR: 'التدقيق', DUTY: 'واجب التقييم', REPORT: 'تقرير الإنجاز' }
const STAGE: Record<string, string> = { LEADER_CREW: 'الليدر', COORD_LEADER: 'الإداري', AUDIT: 'المراقب', QUALITY_CALL: 'الجودة', MONITOR_PERIODIC: 'المراقب (دوري)' }
// (دازاي 11-15) أسماء الأدوار من roleLabels.ts — جانت خريطة محلية

const GROUP_ORDER = ['LEADERS', 'TECHS', 'DECOR', 'COORDINATORS', 'SALES', 'TECHNICAL', 'FINANCE', 'PROCUREMENT', 'MONITORS', 'QUALITY', 'DESIGN', 'IT', 'PROJECTS', 'OTHERS']
const REV_SRC: Record<string, string> = { BOOKED: 'ما سجّله', WORK: 'ما عمل فيه (حصته من الكادر)', PROJECT: 'دفعات المشاريع التي يتولّاها' }

const RATERS: Record<string, string> = {
  TECHS: 'ليدرهم بعد كل حجز', LEADERS: 'المراقب + الإداري + الجودة', COORDINATORS: 'المراقب + الجودة',
  SALES: 'المراقب (كل نص شهر)', TECHNICAL: 'المراقب (كل نص شهر)', FINANCE: 'المراقب (كل نص شهر)',
  PROCUREMENT: 'المراقب (كل نص شهر) + ماتركس على الطلبات والسيارات والجرد',
  MONITORS: 'المدير والمالك (كل نص شهر) + ماتركس على سرعة التدقيق', OTHERS: 'المراقب (كل نص شهر)',
  QUALITY: 'المراقب (كل نص شهر)', DESIGN: 'المراقب (كل نص شهر)', IT: 'المراقب (كل نص شهر)',
  PROJECTS: 'المراقب (كل نص شهر) + ماتركس على متابعة المشاريع',
  DECOR: 'ليدرهم بعد كل حجز (والليدر: المراقب + الإداري + الجودة)',
}

function ScoreBadge({ v, big }: { v: number | null; big?: boolean }) {
  return <b className={big ? 'text-3xl' : 'text-lg'} style={{ color: tone(v) }}>{pct(v)}</b>
}

const r1 = (v: number | null | undefined) => (v == null ? '—' : Math.round(v * 10) / 10)
const SCORE_SRC = <>نقاط ماتركس للموظف بهذا الشهر (كل حجز ويوم دوام ومهمة ومشروع وطلب مخزن — ولكل نقطة سببها في القائمة أدناه)، وتقييمات البشر بالنجوم (الليدر، الإداري، المراقب، الجودة).</>

// نفس شكل ScoreBadge بس الرقم ينضغط ويطلّع منين جا.
function WhyBadge({ d, kind, big }: { d: StaffScoreDetail; kind: 'final' | 'matrix' | 'human' | 'reliability'; big?: boolean }) {
  const v = kind === 'final' ? d.final : kind === 'matrix' ? d.matrixPct : kind === 'human' ? d.humanPct : d.reliability
  const cls = big ? 'text-3xl' : 'text-lg'
  if (v == null && kind === 'final') return <b className="block text-sm text-slate-500">{d.lowEvidence ? 'لا توجد بيانات كافية بعد' : 'لا يوجد تقييم'}</b>
  if (v == null) return <ScoreBadge v={null} big={big} />
  let formula: ReactNode
  let meaning: ReactNode
  let title: string
  if (kind === 'matrix') {
    title = 'رقم ماتركس'
    formula = <>أخذ {d.earned} نقطة من أصل {d.max} نقطة ممكنة → {d.earned} ÷ {d.max} × 100 = <b>{pct(v)}</b></>
    meaning = <>نسبة ما حصل عليه من النقاط الممكنة في عمله الفعلي. كل قاعدة لم يلتزم بها تُنقص النقاط (انظر «أكثر ما خفّض تقييمه»). {d.techParts ? 'هذا رقم للعرض؛ النهائي من بنود دوره.' : 'وزنه ٦٠٪ من النهائي إن وُجد تقييم بشري.'}</>
  } else if (kind === 'human') {
    title = 'رقم البشر'
    formula = <>معدل نجومه {r1(d.humanAvg)}★ من {d.humanCount} تقييم، والنجمة = 20 → {r1(d.humanAvg)} × 20 = <b>{pct(v)}</b></>
    meaning = <>كيف يراه مقيّموه (من 5 نجوم). 5★ = 100. {d.techParts ? 'وزنه حسب بنود دوره.' : 'وزنه ٤٠٪ من النهائي إن وُجدت نقاط ماتركس.'}</>
  } else if (kind === 'reliability') {
    title = 'الاعتمادية'
    formula = <>معدل {d.reliabilityParts.length} أجزاء (كل جزء من 100): {d.reliabilityParts.map((p) => `${p.label} ${Math.round(p.pct)}`).join(' + ')} ÷ {d.reliabilityParts.length} = <b>{pct(v)}</b></>
    meaning = <>رقم منفصل عن التقييم: هل تعتمد عليه؟ الحضور والجرد والورق والمهام نسبة من نقاط ماتركس، والشكاوى تنزّل 25 لكل شكوى، والإجازات 10 لكل يوم فوق يومين، والمشكلات مع الزملاء وضياع العدّة 25 لكل وحدة، ونقاط الـKPI 20 لكل نقطة.</>
  } else {
    title = 'التقييم النهائي'
    formula = <ScoreSteps d={d} />
    meaning = <>درجة تقييم الموظف بهذا الشهر. 80 وفوق أخضر، 60–80 أصفر، أقل أحمر. تصعد إذا أخذ نقاط ماتركس كاملة ونجوم عالية وحضر بوقته.</>
  }
  return <b className={cls} style={{ color: tone(v) }}><PctWhy title={title} value={Math.round(v)} formula={formula} meaning={meaning}
    source={kind === 'reliability' ? <>نقاط ماتركس للحضور والجرد والورق والمهام، وشكاوى الزبائن، والإجازات، والمشاكل الوظيفية، وضياع العدّة، ونقاط الـKPI لهذا الشهر.</> : SCORE_SRC} /></b>
}

export function ScoreBreakdown({ d, admin, mine, onChange }: { d: StaffScoreDetail; admin?: boolean; mine?: boolean; onChange?: () => void }) {
  const [all, setAll] = useState(false)
  const [asked, setAsked] = useState<Record<string, boolean>>({})
  // (دازاي 11-19) «النظام يعذر»: الموظف يعتذر عن محطة حجز خسر بيها، ومدير إدارته يقرر
  const excuse = async (p: StaffScoreDetail['points'][number]) => {
    const reason = await askInput('ما عذرك؟ (يطّلع عليه مدير إدارتك ويقرر)')
    if (!reason) return
    try {
      await apiRequest('/me/station-excuses', { method: 'POST', body: JSON.stringify({ bookingId: p.sourceId, stationKey: p.rule, reason }) })
      setAsked((a) => ({ ...a, [p.id]: true }))
      notify('أُرسل عذرك إلى مدير إدارتك', 'success')
    } catch (e) { notify(e instanceof Error ? e.message : 'تعذر الإرسال') }
  }
  const cancel = async (id: string) => {
    const note = (await askInput('لماذا تلغي هذه النقطة؟'))
    if (!note) return
    await api.cancelMatrixScore(id, note)
    onChange?.()
  }
  const lost = d.points.filter((p) => p.points < p.maxPoints || p.cancelledAt)
  const shown = all ? d.points : lost.slice(0, 20)
  return (
    <div className="space-y-3">
      <div className="grid grid-cols-3 gap-2 text-center">
        <div className="rounded-xl bg-slate-50 p-2"><p className="text-[11px] text-slate-500">النهائي</p><WhyBadge d={d} kind="final" big /></div>
        {d.techParts ? <>
          {/* (دازاي 11-18) الفني: بنود بأوزان + رأي ماتركس ٢٠٪ */}
          <div className="rounded-xl bg-amber-50 p-2"><p className="text-[11px] text-slate-500">البنود (٨٠٪)</p><p className="text-lg font-black">{Math.round(d.techParts.filter((p) => p.key !== 'MATRIX').reduce((s, p) => s + p.pct * p.weight / 100, 0) * 100 / 80)}%</p><p className="text-[11px] text-slate-500">حسب دوره</p></div>
          <div className="rounded-xl bg-violet-50 p-2"><p className="text-[11px] text-slate-500">رأي ماتركس (٢٠٪)</p><p className="text-lg font-black">{Math.round(d.techParts.find((p) => p.key === 'MATRIX')?.pct ?? 0)}%</p><p className="text-[11px] text-slate-500">{d.matrixNotes?.length ? d.matrixNotes.join(' · ') : 'لا توجد ملاحظات'}</p></div>
        </> : <>
        <div className="rounded-xl bg-violet-50 p-2"><p className="text-[11px] text-slate-500">ماتركس (٦٠٪)</p><WhyBadge d={d} kind="matrix" /><p className="text-[11px] text-slate-500">{d.earned} من {d.max} نقطة</p></div>
        <div className="rounded-xl bg-amber-50 p-2"><p className="text-[11px] text-slate-500">البشر (٤٠٪)</p><WhyBadge d={d} kind="human" /><p className="text-[11px] text-slate-500">{d.aiOnly ? 'ماتركس فقط — لا يُحتسب' : d.humanCount ? `${d.humanAvg?.toFixed(1)}★ من ${d.humanCount} تقييم` : 'لم يقيّمه أحد بعد'}</p></div>
        </>}
      </div>
      {d.techParts && (() => {
        // بلاغ #65 (11-30): الحسبة مكتوبة تحت الأرقام — الموظف چان يقارن النهائي بالاعتمادية
        const items = Math.round(d.techParts.filter((p) => p.key !== 'MATRIX').reduce((s2, p) => s2 + p.pct * p.weight / 100, 0) * 100 / 80)
        const mx = Math.round(d.techParts.find((p) => p.key === 'MATRIX')?.pct ?? 0)
        if (d.final == null) return null
        return <p className="rounded-lg bg-slate-50 px-2 py-1 text-center text-[11px] text-slate-600">النهائي = البنود {items}% × ٨٠٪ + رأي ماتركس {mx}% × ٢٠٪ ≈ <b>{Math.round(items * 0.8 + mx * 0.2)}%</b>{d.final != null && Math.abs(Math.round(items * 0.8 + mx * 0.2) - Math.round(d.final)) > 1 ? ` (بعد باقي التعديلات: ${Math.round(d.final)}%)` : ''}</p>
      })()}
      {d.discipline && <DisciplineBox d={d.discipline} />}
      {d.reliabilityParts.length > 0 && (
        <div className="rounded-xl border border-sky-200 bg-sky-50/50 p-2">
          <p className="mb-1 flex items-center justify-between text-xs font-extrabold text-sky-900"><span>🛡️ الاعتمادية — رقم منفصل، <u>ما يدخل</u> بالتقييم النهائي فوق</span><WhyBadge d={d} kind="reliability" /></p>
          <div className="grid gap-1 sm:grid-cols-2">
            {d.reliabilityParts.map((p) => (
              <p key={p.key} className="flex items-center justify-between gap-2 rounded-lg bg-white px-2 py-1 text-xs">
                <span>{p.label} <span className="text-slate-400">· {p.detail}</span></span><b style={{ color: tone(p.pct) }}><PctWhy title={p.label} value={Math.round(p.pct)}
                  formula={<>{p.detail} → <b>{Math.round(p.pct)}%</b></>}
                  meaning={<>جزء من الاعتمادية (من 100). {p.key === 'COMPLAINTS' ? 'كل شكوى زبون تنزّل 25.' : p.key === 'LEAVES' ? 'يومين إجازة بالشهر طبيعي، وكل يوم فوقهن ينزّل 10.' : p.key === 'PEERS' || p.key === 'TOOLS' ? 'كل وحدة تنزّل 25.' : p.key === 'KPI' ? 'كل نقطة KPI عليه تنزّل 20.' : 'النقاط التي حصل عليها من النقاط الممكنة في هذا البند.'}</>}
                  source={<>{p.key === 'COMPLAINTS' ? 'شكاوى الزبائن المسجّلة عليه بهذا الشهر.' : p.key === 'LEAVES' ? 'الإجازات والغيابات المسجّلة إله بهذا الشهر.' : p.key === 'PEERS' ? 'المشاكل الوظيفية المسجّلة عليه.' : p.key === 'TOOLS' ? 'سجل العُدّة التي فُقدت أو تلفت.' : p.key === 'KPI' ? 'نقاط الـKPI المسجّلة عليه.' : 'نقاط ماتركس لهذا البند بهذا الشهر.'}</>} /></b>
              </p>
            ))}
          </div>
        </div>
      )}
      <div className="flex flex-wrap gap-2 text-xs">
        {Object.entries(d.bySource).map(([k, [e, m]]) => (
          <span key={k} className="rounded-full bg-slate-100 px-2 py-1">{SRC[k] ?? k}: <b>{e}/{m}</b></span>
        ))}
      </div>
      {d.revenueKind && (
        <div className={`rounded-xl border p-2 text-xs ${d.salaryCoverage == null ? 'border-slate-200 bg-slate-50' : d.salaryCoverage >= 100 ? 'border-emerald-200 bg-emerald-50/60' : 'border-amber-200 bg-amber-50/60'}`} data-testid="revenue">
          <p className="font-extrabold">💰 أدخل للشركة هذا الشهر: {money(d.revenue ?? 0)}
            <span className="font-normal text-slate-500"> · من {d.revenueJobs ?? 0} {d.revenueKind === 'PROJECT' ? 'مشروع' : 'حجز'} {REV_SRC[d.revenueKind]}</span></p>
          {d.salaryCoverage != null
            ? <p className="mt-0.5">يغطي راتبه: <PctWhy title="تغطية الراتب" value={Math.round(d.salaryCoverage)}
                formula={<>ما أدخله {money(d.revenue ?? 0)} ÷ راتب الأيام التي مضت من الفترة × 100 = <b>{Math.round(d.salaryCoverage)}٪</b></>}
                meaning={<>يجب أن يُدخل كل موظف أكثر من راتبه. تحت ١٠٠٪ ينخفض تقييمه النهائي بنسبة النقص (ومن لم يُدخل شيئاً ينخفض إلى النصف)، وفوق ١٠٠٪ يحصل على زيادة حتى ١٠ نقاط.</>}
                source={<>فواتير الحجوزات (غير المسودة والملغية) {REV_SRC[d.revenueKind]}، والراتب من ملف الموظف.</>} /></p>
            : <p className="mt-0.5 text-slate-500">لا يوجد راتب مسجّل، فلا تُحتسب التغطية.</p>}
        </div>
      )}
      {!!d.extraJobs && (
        <div className="rounded-xl border border-emerald-100 bg-emerald-50/60 p-2 text-xs" data-testid="extra-work">
          <p className="mb-1 font-extrabold text-emerald-800">➕ شغل إضافي برّا دوره: {d.extraJobs} (+{r1(d.extraBonus)} نقطة)</p>
          <p className="mb-1 text-slate-600">لا يُقيَّم عليه كأصحاب هذا العمل — يُسجَّل هنا ويرفع تقييمه فقط.</p>
          {(d.extraList ?? []).slice(0, 10).map((x) => <p key={x}>• {x}</p>)}
        </div>
      )}
      {d.topLosses.length > 0 && (
        <div className="rounded-xl border border-red-100 bg-red-50/50 p-2 text-xs">
          <p className="mb-1 font-extrabold text-red-800">أكثر ما خفّض تقييمه</p>
          {d.topLosses.map((l) => <p key={l.rule}>• <b>{l.title}</b>: خسر {l.lost} نقطة ({l.count} مرة).{l.advice && <span className="text-slate-600"> 💡 {l.advice}</span>}</p>)}
        </div>
      )}
      <div>
        <div className="mb-1 flex items-center justify-between">
          <p className="text-xs font-extrabold text-slate-700">{all ? 'كل نقاط ماتركس' : 'أين خسر النقاط'}</p>
          <button type="button" onClick={() => setAll(!all)} className="text-xs text-sky-700 underline">{all ? 'ما خسره فقط' : `عرض الكل (${d.points.length})`}</button>
        </div>
        <div className="max-h-80 space-y-1 overflow-y-auto">
          {shown.map((p) => (
            <div key={p.id} className={`flex items-start justify-between gap-2 rounded-lg px-2 py-1.5 text-xs ${p.cancelledAt ? 'bg-slate-50 text-slate-400 line-through' : p.points === p.maxPoints ? 'bg-emerald-50' : p.points === 0 ? 'bg-red-50' : 'bg-amber-50'}`}>
              <span>{p.reason}{p.cancelNote && <span className="no-underline"> (انلغت: {p.cancelNote})</span>}</span>
              <span className="flex shrink-0 items-center gap-1"><b>{p.points}/{p.maxPoints}</b>
                {mine && p.source === 'BOOKING' && !p.cancelledAt && p.points < p.maxPoints && (asked[p.id]
                  ? <span className="text-[10px] text-slate-500">⏳ عذرك ينتظر</span>
                  : <button type="button" onClick={() => void excuse(p)} className="rounded border border-slate-300 bg-white px-1 text-[10px]">اعتذر</button>)}
                {admin && !p.cancelledAt && p.points < p.maxPoints && <button type="button" onClick={() => void cancel(p.id)} className="rounded border border-slate-300 bg-white px-1 text-[10px]">غلط؟</button>}
              </span>
            </div>
          ))}
          {shown.length === 0 && <p className="text-xs text-slate-400">لا يوجد.</p>}
        </div>
      </div>
      {d.aiOnly && <p className="rounded-lg bg-indigo-50 px-2 py-1.5 text-xs font-bold text-indigo-700">🤖 تقييمه من ماتركس فقط: يقرأ تقاريره ويحللها. لا تُحتسب تقييمات البشر، ولا يُطلب من أحد تقييمه.</p>}
      {d.human.length > 0 && !d.aiOnly && (
        <div>
          <p className="mb-1 text-xs font-extrabold text-slate-700">تقييمات البشر</p>
          <div className="space-y-1">
            {d.human.map((h, i) => (
              <p key={i} className="rounded-lg bg-amber-50/60 px-2 py-1 text-xs">{'★'.repeat(h.score)}{'☆'.repeat(5 - h.score)} · {STAGE[h.stage] ?? h.stage}{h.raterName && ` (${h.raterName})`}{h.code && ` · حجز ${h.code}`}{h.note && ` — «${h.note}»`}</p>
            ))}
          </div>
        </div>
      )}
    </div>
  )
}

export default function StaffScorePage() {
  const { employee } = useSession()
  const admin = isAdminOrOwner(employee)
  const [month, setMonth] = useState('')
  const [b, setB] = useState<StaffScoreBoard | null>(null)
  const [sel, setSel] = useState<string | null>(null)
  const [d, setD] = useState<StaffScoreDetail | null>(null)
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const [tab, setTab] = useState('')
  // قرار (ع) 10-10: «مقارنة» — ترتيب الأفضل للأسوأ، و«قارن بموظف آخر»
  const [view, setView] = useState<'list' | 'compare' | 'points' | 'explain' | 'times' | 'beforeAfter'>('points')
  const [cmpA, setCmpA] = useState<string | null>(null)
  const [cmpB, setCmpB] = useState<string | null>(null)
  const [reload, setReload] = useState(0)
  const load = () => setReload((n) => n + 1)
  useEffect(() => {
    let alive = true
    api.getStaffScoreBoard(month).then((r) => { if (alive) setB(r) })
      .catch((e) => { if (alive) setErr(e instanceof Error ? e.message : 'تعذر') })
    return () => { alive = false }
  }, [month, reload])
  // (دازاي 11-16) موظف تغيّر دوره هالشهر: المدير يختار يشوف تقييمه بدوره القديم لو الحالي
  // الاختيار مربوط بالموظف والشهر — تغيّر أحدهم يرجع للدور الحالي
  const [rv, setRv] = useState({ key: '', view: '' })
  const rvKey = `${sel}|${month}`
  const roleView = rv.key === rvKey ? rv.view : ''
  const setRoleView = (view: string) => setRv({ key: rvKey, view })
  const [dErr, setDErr] = useState('')
  const dKey = `${rvKey}|${roleView}`
  useEffect(() => {
    if (!sel) return
    let alive = true
    api.getStaffScore(sel, month, roleView).then((r) => { if (alive) { setD(r); setDErr('') } })
      .catch((e) => { swallow(e); if (alive) { setD(null); setDErr(dKey) } })
    return () => { alive = false }
  }, [sel, month, roleView, reload, dKey])
  const reloadDetail = load
  const run = async () => { setBusy(true); try { await api.runStaffScore(); load() } finally { setBusy(false) } }

  if (err) return <ScoreLoadError onRetry={() => { setErr(''); load() }} />
  if (!b) return <p className="text-slate-400">ماتركس يحسب…</p>
  // قرار (ع) 10-06: كل مجموعة ترتيبها وحدها (الليدرية، الفنيين، المبيعات…).
  const groups = GROUP_ORDER.filter((g) => b.staff.some((s) => s.group === g))
  const g = groups.includes(tab) ? tab : groups[0] ?? ''
  const shown = b.staff.filter((s) => s.group === g)
  // (دازاي 11-21 — المتنبي) التحسّن عن معدّل آخر ٣ أشهر، وإلا عن الشهر الماضي
  const trend = (s: StaffScore) => {
    const d = s.trend ?? (s.final != null && s.prevFinal != null ? s.final - s.prevFinal : null)
    return d == null || Math.abs(d) < 2 ? '' : d > 0 ? ` ↑+${Math.round(d)}` : ` ↓${Math.round(d)}`
  }

  return (
    <div dir="rtl" className="space-y-4">
      <ScoreReviewPanel />
      <IdeasReviewPanel />
      <div className="flex flex-wrap items-end justify-between gap-2">
        <div>
          <h2 className="text-2xl font-bold text-brand-900">🏅 تقييم الموظفين</h2>
          <p className="text-sm text-slate-500">النهائي = بنود كل دور ٨٠٪ + رأي ماتركس ٢٠٪. ومن يعمل خارج النظام أو «ماتركس فقط» يبقى على الحساب السابق. و«الاعتمادية» رقم منفصل، وليست التقييم النهائي.</p>
        </div>
        <div className="flex items-center gap-2">
          <input type="month" value={month || b.month} onChange={(e) => { if (!e.target.value) return; setB(null); setD(null); setMonth(e.target.value) }} className="rounded-lg border border-slate-200 px-2 py-1 text-sm" />
          {b.from && <span className="text-xs text-slate-500" dir="ltr">{b.from.slice(5).replace('-', '/')} ← {b.to?.slice(5).replace('-', '/')}</span>}
          {admin && <button type="button" disabled={busy} onClick={() => void run()} className="rounded-lg bg-[#0f2040] px-3 py-1.5 text-xs font-bold text-white disabled:opacity-50">🔄 احسب الآن</button>}
        </div>
      </div>
      {admin && <OwnerSwitch switchKey={SWITCH_MATRIX_SCORING} label="ماتركس يقيّم الموظفين بالنقاط تلقائياً" hint="مفعّل = يحسب كل ساعة. متوقف = لا يحسب تلقائياً (يمكنك الحساب يدوياً بزر «احسب الآن» للتجربة)." />}
      {!b.on && <p className="rounded-xl bg-amber-50 p-2 text-xs text-amber-900">⏸️ الحساب التلقائي مطفي. الأرقام هنا من آخر حساب يدوي.</p>}
      <MatrixNote>{b.insights.join(' ')}</MatrixNote>
      <div className="flex flex-wrap gap-1.5">
        {groups.map((k) => (
          <button key={k} type="button" onClick={() => { setTab(k); setSel(null) }}
            className={`rounded-full px-3 py-1 text-sm font-bold ${g === k ? 'bg-[#0f2040] text-white' : 'bg-white text-slate-700 ring-1 ring-slate-200'}`}>
            {b.staff.find((s) => s.group === k)?.groupLabel} <span className="text-xs opacity-70">{b.staff.filter((s) => s.group === k).length}</span>
          </button>
        ))}
      </div>
      <div className="flex gap-1.5">
        {([['points', '🏅 رصيد النقاط'], ['list', '📋 التقييم'], ['compare', '⚖️ المقارنة'], ['explain', '❓ على أي أساس يُقيَّم'], ['times', '⏱️ الأوقات القياسية'], ['beforeAfter', '🔁 قبل/بعد']] as const).map(([k, l]) => (
          <button key={k} type="button" onClick={() => setView(k)}
            className={`rounded-lg px-3 py-1.5 text-sm font-bold ${view === k ? 'bg-[#0f2040] text-white' : 'bg-white text-slate-700 ring-1 ring-slate-200'}`}>{l}</button>
        ))}
      </div>
      {view === 'compare' && <GroupRanking staff={shown} />}
      {view === 'explain' && <ScoreExplain group={g} />}
      {view === 'times' && <ServiceTimes />}
      {view === 'beforeAfter' && <ScoreBeforeAfter staff={b.staff} />}
      {view === 'points' && g && <StaffPointsBoard month={month || b.month} group={g} />}
      {g && view !== 'points' && view !== 'explain' && view !== 'times' && view !== 'beforeAfter' && <p className="text-xs text-slate-500">👥 من يقيّم {b.staff.find((s) => s.group === g)?.groupLabel}: {RATERS[g]}</p>}
      {view === 'list' && <div className="grid gap-4 lg:grid-cols-[1fr_1.2fr]">
        <div className="space-y-1.5">
          {shown.map((s, i) => (
            <div key={s.id} className="flex items-stretch gap-1">
            <button type="button" onClick={() => { setCmpA(null); setSel(sel === s.id ? null : s.id) }}
              className={`flex w-full items-center justify-between gap-2 rounded-xl border px-3 py-2 text-right ${sel === s.id ? 'border-[#0f2040] bg-white shadow' : 'border-slate-200 bg-white/80 hover:bg-white'}`}>
              <span className="flex items-center gap-2">
                <span className="w-5 text-xs text-slate-400">{s.final == null ? '' : i + 1}</span>
                <span><b className="text-sm">{s.name}</b> <span className="text-xs text-slate-500">{roleLabelShort(s.role)}</span>
                  {s.noHuman && <PendingHumanBadge />}</span>
              </span>
              <span className="flex items-center gap-3 text-xs">
                <span className="hidden text-slate-500 sm:inline">ماتركس {pct(s.matrixPct)} · بشر {pct(s.humanPct)}</span>
                <span title="الاعتمادية" className="rounded-full px-2 py-0.5 font-bold" style={{ color: tone(s.reliability), background: 'var(--sf-sunken, #f1f5f9)' }}>🛡️ {pct(s.reliability)}</span>
                <span className="w-14 text-left">{s.final == null ? <span className="text-xs font-bold text-slate-500">{s.lowEvidence ? 'لا توجد بيانات كافية بعد' : 'لا يوجد تقييم'}</span> : <ScoreBadge v={s.final} />}{trend(s)}</span>
              </span>
            </button>
            <button type="button" title="قارن بموظف آخر" onClick={() => { setSel(null); setCmpA(s.id); setCmpB(null) }}
              className={`shrink-0 rounded-xl border px-2 text-xs font-bold ${cmpA === s.id ? 'border-violet-600 bg-violet-600 text-white' : 'border-slate-200 bg-white text-violet-700 hover:bg-violet-50'}`}>⚖️<span className="hidden sm:inline"> قارن</span></button>
            </div>
          ))}
        </div>
        <div className="rounded-2xl border border-slate-200 bg-white p-3 lg:sticky lg:top-4 lg:self-start">
          {cmpA && shown.some((s) => s.id === cmpA) ? (
            <PairCompare a={shown.find((s) => s.id === cmpA)!} b={shown.find((s) => s.id === cmpB) ?? null}
              peers={shown} onPick={(id) => setCmpB(id || null)} onClose={() => setCmpA(null)} />
          ) : !sel && <p className="p-6 text-center text-sm text-slate-400">اختر موظفاً لترى كيف حُسب تقييمه نقطةً بنقطة — أو اضغط «⚖️ قارن» بجانب اسمه.</p>}
          {sel && d?.id !== sel && (dErr === dKey
            ? <ScoreLoadError onRetry={() => { setDErr(''); load() }} />
            : <p className="text-sm text-slate-500">جاري التحميل…</p>)}
          {!cmpA && d && d.id === sel && <><p className="mb-2 text-base font-extrabold">{d.name}</p>
            {d.roleViews && d.roleViews.length > 1 && (
              <div className="mb-3 rounded-xl bg-sky-50 p-3 text-xs">
                <p className="mb-2 font-bold text-sky-900">🔁 تغيّر دوره هذا الشهر — هل تريد عرض تقييمه بصفته:</p>
                <div className="flex flex-wrap gap-2">
                  {d.roleViews.map((v) => (
                    <button key={v.key} type="button" onClick={() => setRoleView(v.key === 'prev' ? 'prev' : '')}
                      className={`rounded-lg px-3 py-1.5 font-bold ${d.roleView === v.key ? 'bg-sky-700 text-white' : 'bg-white text-sky-800 ring-1 ring-sky-200 hover:bg-sky-100'}`}>
                      {roleLabel(v.role)}{v.isLeader ? ' (ليدر)' : ''} · {fmtDate(v.from)} ← {fmtDate(v.to)}
                    </button>
                  ))}
                </div>
                <p className="mt-2 text-sky-800">يُحسب كل دور على فترته فقط: نقاطه، وتقييماته، والمال الذي أدخله، وراتبه حسب الأيام. وتحسبه لوحة الترتيب بدوره الحالي.</p>
              </div>
            )}
            <ScoreBreakdown d={d} admin={admin} onChange={reloadDetail} /></>}
        </div>
      </div>}
    </div>
  )
}
