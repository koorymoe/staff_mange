import { EquipmentSheet } from './Equipment'
import { useMemo, useState } from 'react'
import { Badge, Bar, ErrorBox, Field, Health, Kpi, Loading, Modal, Tabs } from '../kit'
import { api, askText, errMsg, fmtDate, fmtDateTime, money, pct, post, short, toast, today, useLoad } from '../kitlib'
import ProjectForm from './ProjectForm'
import { ProjectReport } from './Report'
import { DisciplineChips, TemplateModal } from './Disciplines'
import { BondsSheet, CertificatesSheet, SubcontractsSheet } from './Contracts'
import { SalesSheet } from './Sales'
import { SiteSheet } from './Site'
import { SubmittalsSheet } from './Submittals'
import { TenderSheet } from './Tenders'
import { LettersSheet } from './Letters'
import { MeetingsSheet } from './Meetings'
import { PermitsSheet } from './Permits'
import { HandoverSheet } from './Handover'
import { DrawingsSheet } from './Drawings'
import { MaterialsSheet } from './Materials'
import { SafetySheet } from './Safety'
import { TestsSheet } from './Tests'
import { ReadinessSheet } from './Readiness'
import { CrewsSheet } from './Crews'
import { WeeklySheet } from './Weekly'
import { PayablesView } from './Payables'
import { ImportModal } from './Import'
import { CashFlowSheet } from './CashFlow'
import { LookaheadSheet } from './Lookahead'
import { BillingsSheet, BoqSheet, ChangesSheet, CostsSheet, LogsSheet, RisksSheet, TaskModal } from './Sheets'
import { COST_CAT, EVENT, KIND, STATUS, STATUS_TONE, type Detail, type Options, type Task } from './types'
import FormulaResultsCard from '../../components/FormulaResultsCard' // 🧮 (12-13)

export type TabKey = 'dash' | 'plan' | 'look' | 'boq' | 'tender' | 'costs' | 'cash' | 'bills' | 'subs' | 'certs' | 'bonds' | 'sales' | 'materials' | 'safety' | 'tests' | 'ready' | 'crews' | 'weekly' | 'payables' | 'drawings' | 'site' | 'submittals' | 'letters' | 'meetings' | 'permits' | 'handover' | 'changes' | 'risks' | 'logs' | 'equipment' | 'events'

// مساحة المشروع: لوحة المؤشرات وكل سجلاته — كل تعديل يمر على الخادم ويرجع يحسب المؤشرات.
export default function Workspace({ id, opts, onBack, startTab }: { id: string; opts: Options; onBack: () => void; startTab?: TabKey }) {
  const d = useLoad(() => api<Detail>('/pm/projects/' + id), [id])
  const [tab, setTab] = useState<TabKey>(startTab ?? 'dash')
  const [edit, setEdit] = useState(false)
  const [report, setReport] = useState(false)
  const [tpl, setTpl] = useState(false)
  const [imp, setImp] = useState(false)
  if (d.loading && !d.data) return <Loading />
  if (d.error && !d.data) return <div className="edx"><ErrorBox error={d.error} /><button className="btn" onClick={onBack}>→ رجوع</button></div>
  const x = d.data!
  const p = x.project
  const m = x.metrics
  const archive = async () => {
    const r = await askText('أرشفة ' + p.code + ' — ما السبب؟')
    if (!r) return
    try { await post('/pm/projects/' + p.id + '/archive', { reason: r }); toast('انأرشف'); onBack() } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <div className="edx stack">
      <div className="edx-head">
        <div>
          <button className="btn sm ghost" onClick={onBack}>→ كل المشاريع</button>
          <h1 style={{ marginTop: 6 }}>{p.name}</h1>
          <p>
            <b>{p.code}</b> · {KIND[p.kind]} · {p.clientName}{p.managerName ? ' · مدير المشروع: ' + p.managerName : ''} · فتحه {p.createdByName}
          </p>
          <div className="row" style={{ gap: 8, marginTop: 6 }}><Badge tone={STATUS_TONE[p.status]}>{STATUS[p.status]}</Badge><Health h={m.health} /></div>
          <DisciplineChips project={p} onSaved={d.reload} />
        </div>
        <div className="row" style={{ gap: 8 }}>
          <button className="btn" onClick={() => setTpl(true)}>📚 من القوالب</button>
          <button className="btn" onClick={() => setImp(true)}>📥 استيراد من Excel</button>
          <button className="btn" onClick={() => setReport(true)}>🖨 تقرير</button>
          <button className="btn" onClick={() => setEdit(true)}>✎ تعديل</button>
          <button className="btn" onClick={d.reload}>↻</button>
          <button className="btn danger-soft" onClick={archive}>أرشفة</button>
        </div>
      </div>

      <Tabs<TabKey> value={tab} onChange={setTab} items={[
        { key: 'dash', label: 'اللوحة' }, { key: 'plan', label: 'الجدول الزمني', count: x.tasks.length }, { key: 'look', label: 'الأسابيع القادمة' }, { key: 'boq', label: 'جدول الكميات', count: x.boq.length }, { key: 'tender', label: 'المناقصة' },
        { key: 'costs', label: 'الكلفة الفعلية', count: x.costs.filter((c) => !c.voidedAt).length }, { key: 'bills', label: 'دفعات الزبون', count: x.billings.filter((b) => !b.voidedAt).length },
        { key: 'cash', label: 'التدفق النقدي' },
        { key: 'certs', label: 'المستخلصات', count: x.certificates.filter((c) => !c.voidedAt && c.status === 'draft').length || null },
        { key: 'subs', label: 'عقود الباطن', count: x.subcontracts.length || null },
        { key: 'payables', label: 'فواتير الموردين' },
        { key: 'bonds', label: 'الضمانات', count: x.bonds.filter((b) => b.status === 'active').length || null },
        { key: 'crews', label: 'الفرق' },
        { key: 'materials', label: 'طلبات المواد' },
        { key: 'site', label: 'الموقع والجودة' },
        { key: 'safety', label: 'السلامة' },
        { key: 'tests', label: 'الاختبارات' },
        { key: 'drawings', label: 'المخططات' },
        { key: 'submittals', label: 'التقديمات والاعتماد' },
        { key: 'letters', label: 'المراسلات' },
        { key: 'meetings', label: 'الاجتماعات' },
        { key: 'permits', label: 'الرخص' },
        { key: 'handover', label: 'ملف التسليم' },
        { key: 'ready', label: 'جاهزية التسليم' },
        { key: 'weekly', label: 'التقرير الأسبوعي' },
        { key: 'sales', label: 'المبيعات' },
        { key: 'changes', label: 'الأوامر التغييرية', count: m.changesPending || null }, { key: 'risks', label: 'المخاطر', count: m.openRisks || null },
        { key: 'logs', label: 'يومية الموقع', count: x.logs.length }, { key: 'equipment', label: 'المعدات' }, { key: 'events', label: 'السجل' },
      ]} />

      {tab === 'dash' && <FormulaResultsCard module="pm_projects" id={p.id} variant="cmd" stamp={x} />}
      {tab === 'dash' && <Dashboard x={x} reload={d.reload} />}
      {tab === 'plan' && <Schedule x={x} opts={opts} reload={d.reload} />}
      {tab === 'boq' && <BoqSheet x={x} reload={d.reload} />}
      {tab === 'tender' && <TenderSheet x={x} reload={d.reload} />}
      {tab === 'letters' && <LettersSheet x={x} reload={d.reload} />}
      {tab === 'meetings' && <MeetingsSheet x={x} reload={d.reload} />}
      {tab === 'drawings' && <DrawingsSheet x={x} reload={d.reload} />}
      {tab === 'materials' && <MaterialsSheet x={x} reload={d.reload} />}
      {tab === 'safety' && <SafetySheet x={x} reload={d.reload} />}
      {tab === 'tests' && <TestsSheet x={x} reload={d.reload} />}
      {tab === 'ready' && <ReadinessSheet x={x} onTab={setTab} />}
      {tab === 'crews' && <CrewsSheet x={x} />}
      {tab === 'weekly' && <WeeklySheet x={x} reload={d.reload} />}
      {tab === 'payables' && <PayablesView pid={x.project.id} />}
      {tab === 'permits' && <PermitsSheet x={x} reload={d.reload} />}
      {tab === 'handover' && <HandoverSheet x={x} reload={d.reload} />}
      {tab === 'costs' && <CostsSheet x={x} reload={d.reload} />}
      {tab === 'cash' && <CashFlowSheet pid={x.project.id} />}
      {tab === 'look' && <LookaheadSheet pid={x.project.id} />}
      {tab === 'bills' && <BillingsSheet x={x} reload={d.reload} />}
      {tab === 'certs' && <CertificatesSheet x={x} reload={d.reload} />}
      {tab === 'subs' && <SubcontractsSheet x={x} reload={d.reload} />}
      {tab === 'bonds' && <BondsSheet x={x} reload={d.reload} />}
      {tab === 'sales' && <SalesSheet x={x} />}
      {tab === 'site' && <SiteSheet x={x} />}
      {tab === 'submittals' && <SubmittalsSheet x={x} reload={d.reload} />}
      {tab === 'changes' && <ChangesSheet x={x} reload={d.reload} />}
      {tab === 'risks' && <RisksSheet x={x} opts={opts} reload={d.reload} />}
      {tab === 'logs' && <LogsSheet x={x} reload={d.reload} />}
      {tab === 'equipment' && <EquipmentSheet x={x} reload={d.reload} />}
      {tab === 'events' && (
        <div className="card">
          {x.events.length === 0 ? <p className="hint">لا توجد حركات بعد.</p> : (
            <table className="table"><tbody>{x.events.map((e, i) => (
              <tr key={i}><td className="num muted" style={{ width: 120 }}>{fmtDateTime(e.createdAt)}</td><td><b>{e.actorName}</b> {EVENT[e.action] ?? e.action}</td><td className="muted">{e.detail}</td></tr>
            ))}</tbody></table>
          )}
        </div>
      )}
      {report && <ProjectReport x={x} onClose={() => setReport(false)} />}
      {tpl && <TemplateModal project={p} onClose={() => setTpl(false)} onSaved={d.reload} />}
      {imp && <ImportModal pid={p.id} onClose={() => setImp(false)} onSaved={d.reload} />}
      {edit && <ProjectForm opts={opts} project={p} onClose={() => setEdit(false)} onSaved={() => { setEdit(false); d.reload() }} />}
    </div>
  )
}

function Dashboard({ x, reload }: { x: Detail; reload: () => void }) {
  const m = x.metrics
  const p = x.project
  const cats = Object.entries(x.costByCategory).sort((a, b) => b[1] - a[1])
  const catMax = Math.max(1, ...cats.map((c) => c[1]))
  const tone = (v: number | null, good = 1, warn = 0.95) => (v == null ? '' : v >= good ? 'good' : v >= warn ? 'warn' : 'bad')
  return (
    <div className="stack">
      <div className="pm-kpis">
        <Kpi k="الإنجاز الفعلي" v={pct(m.actualPct)} h={'المخطط حتى اليوم ' + pct(m.plannedPct)} />
        <Kpi k="مؤشر الجدول SPI" v={m.spi?.toFixed(2) ?? '—'} h={m.spi == null ? 'يحتاج مراحل بتواريخ' : m.spi >= 1 ? 'سابقين الخطة' : 'متأخرين عن الخطة'} tone={tone(m.spi) as 'good'} />
        <Kpi k="مؤشر الكلفة CPI" v={m.cpi?.toFixed(2) ?? '—'} h={m.cpi == null ? 'يحتاج جدول كميات ومصاريف' : m.cpi >= 1 ? 'صارفين أقل من المنجز' : 'صارفين أكثر من المنجز'} tone={tone(m.cpi, 1, 0.97) as 'good'} />
        <Kpi k="العقد بعد التغييرات" v={short(m.revisedContract)} h={m.changesApproved ? 'منها تغييرات ' + money(m.changesApproved) : money(m.revisedContract)} />
        <Kpi k="الكلفة المتوقعة عند الإنجاز" v={short(m.forecastCost)} h={'الميزانية (BAC) ' + short(m.bac)} />
        <Kpi k="الربح المتوقع" v={short(m.forecastProfit)} h={m.forecastMargin != null ? 'هامش ' + pct(m.forecastMargin, 1) : ''} tone={m.forecastProfit < 0 ? 'bad' : 'good'} />
        <Kpi k="المستلم من الزبون" v={short(m.collected)} h={'مفوتر ينتظر ' + short(m.receivable)} tone="good" />
        <Kpi k="الصندوق (مستلم − مصروف)" v={short(m.cashPosition)} tone={m.cashPosition < 0 ? 'bad' : 'good'} />
        <Kpi k="النهاية" v={fmtDate(m.forecastEnd)} h={m.delayDays > 0 ? 'متأخر ' + m.delayDays + ' يوم عن ' + fmtDate(m.revisedEnd) : 'التعاقدية ' + fmtDate(m.revisedEnd)} tone={m.delayDays > 0 ? 'bad' : ''} />
      </div>

      <HandoverCard x={x} reload={reload} />

      <div className="grid2">
        <div className="card">
          <h3 style={{ marginTop: 0 }}>منحنى الإنجاز (S-Curve)</h3>
          <SCurve tasks={x.tasks} start={p.startDate} end={m.revisedEnd ?? p.endDate} today={x.today} actual={m.actualPct} />
          <p className="hint">الخط القرمزي = المخطط التراكمي من أوزان المراحل وتواريخها · النقطة السماوية = المنجز فعلاً اليوم.</p>
        </div>
        <div className="card">
          <h3 style={{ marginTop: 0 }}>الإنذارات</h3>
          {m.alerts.length === 0 ? <p className="hint">لا توجد إنذارات — المشروع يسير حسب الخطة.</p> : m.alerts.map((a, i) => <div key={i} className={'pm-alert ' + a.level}><span>{a.level === 'danger' ? '⛔' : '⚠'}</span><span>{a.text}</span></div>)}
        </div>
      </div>

      <div className="grid2">
        <div className="card">
          <h3 style={{ marginTop: 0 }}>القيمة المكتسبة</h3>
          <table className="ed-vals"><tbody>
            <tr><td>الميزانية BAC (كلفة جدول الكميات)</td><td className="num">{money(m.bac)}</td></tr>
            <tr><td>القيمة المخططة PV</td><td className="num">{money(m.pv)}</td></tr>
            <tr><td>القيمة المكتسبة EV</td><td className="num">{money(m.ev)}</td></tr>
            <tr><td>الكلفة الفعلية AC</td><td className="num">{money(m.ac)}</td></tr>
            <tr><td>سعر بيع جدول الكميات</td><td className="num">{money(m.sellBoq)}</td></tr>
            <tr><td>الضمان المستقطع ({p.retentionPct}%)</td><td className="num">{money(m.retention)}</td></tr>
            <tr><td>باقي ما تفوتر</td><td className="num">{money(m.unbilled)}</td></tr>
          </tbody></table>
        </div>
        <div className="card">
          <h3 style={{ marginTop: 0 }}>أين ذهبت الأموال</h3>
          {cats.length === 0 ? <p className="hint">لا توجد مصاريف بعد.</p> : cats.map(([k, v]) => (
            <div key={k} style={{ marginBottom: 8 }}>
              <div className="spread"><span>{COST_CAT[k] ?? k}</span><span className="num">{money(v)}</span></div>
              <div className="pm-bar"><i style={{ width: (v / catMax) * 100 + '%' }} /></div>
            </div>
          ))}
          <div className="ed-sum" style={{ marginTop: 12 }}>
            <div><span>العنوان</span><b style={{ fontSize: 13, direction: 'rtl' }}>{p.siteAddress ?? '—'}</b></div>
            <div><span>هاتف الزبون</span><b style={{ fontSize: 13 }}>{p.clientPhone ?? '—'}</b></div>
            <div><span>زبون الشركة</span><b style={{ fontSize: 13, direction: 'rtl' }}>{p.customerName ?? '—'}</b></div>
            <div><span>مشروع الشركة</span><b style={{ fontSize: 13, direction: 'rtl' }}>{p.companyProjectName ?? '—'}</b></div>
          </div>
        </div>
      </div>
    </div>
  )
}

// التسليم وفترة الضمان: قبل التسليم زر، وبعده شريط الفترة وكم باقي.
function HandoverCard({ x, reload }: { x: Detail; reload: () => void }) {
  const p = x.project
  const [open, setOpen] = useState(false)
  if (!p.handoverDate) {
    if (!['contracted', 'active', 'on_hold', 'closing'].includes(p.status)) return null
    return (
      <div className="card spread">
        <div><h3 style={{ margin: 0 }}>🛡 التسليم وفترة الضمان</h3><p className="hint" style={{ margin: '4px 0 0' }}>المشروع بعده ما تسلّم. التسليم يبدي فترة الضمان، وأي نقص بعده ينعلّم «عيب ضمان».</p></div>
        <button className="btn primary" onClick={() => setOpen(true)}>تسليم المشروع</button>
        {open && <HandoverModal x={x} onClose={() => setOpen(false)} onDone={() => { setOpen(false); reload() }} />}
      </div>
    )
  }
  const s = t(p.handoverDate), e = p.dlpEnd ? t(p.dlpEnd) : s, now = t(x.today)
  const left = Math.round((e - now) / DAY)
  const frac = e > s ? (now - s) / (e - s) : 1
  return (
    <div className="card">
      <div className="spread">
        <h3 style={{ margin: 0 }}>🛡 فترة الضمان</h3>
        <Badge tone={left < 0 ? 'ok' : left <= 30 ? 'warn' : 'info'}>{left < 0 ? 'خلصت' : 'باقي ' + left + ' يوم'}</Badge>
      </div>
      <p className="hint" style={{ margin: '6px 0 8px' }}>
        تسلّم بـ{fmtDate(p.handoverDate)}{p.handoverByName ? ' (' + p.handoverByName + ')' : ''} · {p.dlpMonths} شهر حتى {fmtDate(p.dlpEnd)}{p.handoverNote ? ' · ' + p.handoverNote : ''}
      </p>
      <Bar actual={frac} />
    </div>
  )
}

function HandoverModal({ x, onClose, onDone }: { x: Detail; onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ date: today(), dlpMonths: '12', note: '' })
  const [err, setErr] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const save = async () => {
    setBusy(true); setErr(null)
    try {
      await post('/pm/projects/' + x.project.id + '/handover', { date: f.date, dlpMonths: Number(f.dlpMonths), note: f.note.trim() || null })
      toast('انسلّم المشروع وبدت فترة الضمان'); onDone()
    } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  return (
    <Modal title={'تسليم ' + x.project.code + ' للزبون'} onClose={onClose}
      footer={<><button className="btn primary" disabled={busy} onClick={save}>تسليم</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <p className="hint">ما ينسلّم وعليه نقص حرج أو عدم مطابقة عالية مفتوحة. التسليم يصير مرة وحدة.</p>
      <div className="form">
        <Field label="تاريخ التسليم"><input className="input" type="date" value={f.date} max={today()} onChange={(e) => setF({ ...f, date: e.target.value })} /></Field>
        <Field label="فترة الضمان (شهر)"><input className="input" type="number" min={0} max={60} value={f.dlpMonths} onChange={(e) => setF({ ...f, dlpMonths: e.target.value })} /></Field>
        <Field label="ملاحظة (محضر الاستلام، ومن استلم)" wide><textarea className="input" value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} /></Field>
      </div>
    </Modal>
  )
}

const DAY = 86400000
const t = (s: string) => Date.parse(s + 'T00:00:00Z')

/** المخطط التراكمي من المراحل (وزن × نسبة المدة) على 40 نقطة، والمنجز اليوم. */
function SCurve({ tasks, start, end, today, actual }: { tasks: Task[]; start: string | null; end: string | null; today: string; actual: number }) {
  const pts = useMemo(() => {
    if (tasks.length === 0) return null
    const s = Math.min(...tasks.map((x) => t(x.plannedStart)), start ? t(start) : Infinity)
    const e = Math.max(...tasks.map((x) => t(x.plannedEnd)), end ? t(end) : -Infinity)
    const W = tasks.reduce((a, x) => a + x.weight, 0) || 1
    const frac = (x: Task, at: number) => { const a = t(x.plannedStart), b = t(x.plannedEnd) + DAY; return at <= a ? 0 : at >= b ? 1 : (at - a) / (b - a) }
    const out: [number, number][] = []
    for (let i = 0; i <= 40; i++) { const at = s + ((e + DAY - s) * i) / 40; out.push([i / 40, tasks.reduce((a, x) => a + x.weight * frac(x, at), 0) / W]) }
    const tx = Math.max(0, Math.min(1, (t(today) + DAY - s) / (e + DAY - s)))
    return { out, tx, s, e }
  }, [tasks, start, end, today])
  if (!pts) return <p className="hint"> أضف مراحل إلى الجدول الزمني ليظهر المنحنى.</p>
  const X = (v: number) => 30 + v * 450, Y = (v: number) => 170 - v * 150
  return (
    <svg viewBox="0 0 500 190" direction="ltr" style={{ width: '100%', height: 'auto', direction: 'ltr' }} role="img" aria-label="منحنى الإنجاز">
      {[0, 0.25, 0.5, 0.75, 1].map((g) => <g key={g}><line x1={30} x2={480} y1={Y(g)} y2={Y(g)} stroke="rgba(255,255,255,.08)" /><text x={24} y={Y(g) + 4} fill="rgba(255,255,255,.45)" fontSize="10" textAnchor="end">{g * 100}%</text></g>)}
      <polyline fill="none" stroke="#e0245e" strokeWidth="2.5" points={pts.out.map(([a, b]) => X(a) + ',' + Y(b)).join(' ')} />
      <line x1={X(pts.tx)} x2={X(pts.tx)} y1={Y(0)} y2={Y(1)} stroke="#22d3ee" strokeDasharray="3 4" opacity=".6" />
      <circle cx={X(pts.tx)} cy={Y(actual)} r="6" fill="#22d3ee" style={{ filter: 'drop-shadow(0 0 6px #22d3ee)' }} />
      <text x={30} y={186} fill="rgba(255,255,255,.45)" fontSize="10">{new Date(pts.s).toISOString().slice(0, 10)}</text>
      <text x={480} y={186} fill="rgba(255,255,255,.45)" fontSize="10" textAnchor="end">{new Date(pts.e).toISOString().slice(0, 10)}</text>
    </svg>
  )
}

function Schedule({ x, opts, reload }: { x: Detail; opts: Options; reload: () => void }) {
  const [open, setOpen] = useState<Task | 'new' | null>(null)
  const [show, setShow] = useState({ base: true, fc: true })
  const tasks = x.tasks
  const sc = x.schedule
  const cpm = useMemo(() => Object.fromEntries(sc.cpm.rows.map((r) => [r.id, r])), [sc])
  const base = sc.baseline
  const range = useMemo(() => {
    if (tasks.length === 0) return null
    const all = tasks.flatMap((k) => [t(k.plannedStart), t(k.plannedEnd)])
      .concat(sc.cpm.rows.flatMap((r) => [t(r.forecastStart), t(r.forecastEnd)]))
      .concat(Object.values(base).flatMap((b) => [t(b.plannedStart), t(b.plannedEnd)]))
    return { s: Math.min(...all), e: Math.max(...all) + DAY, span: Math.max(...all) + DAY - Math.min(...all) }
  }, [tasks, sc, base])
  const pos = (v: number) => (range ? ((v - range.s) / range.span) * 100 : 0)
  const months = useMemo(() => {
    if (!range) return []
    const out: { at: number; label: string }[] = []
    const d = new Date(range.s); d.setUTCDate(1); d.setUTCMonth(d.getUTCMonth() + 1)
    while (d.getTime() < range.e) { out.push({ at: d.getTime(), label: (d.getUTCMonth() + 1) + '/' + String(d.getUTCFullYear()).slice(2) }); d.setUTCMonth(d.getUTCMonth() + 1) }
    return out
  }, [range])
  const todayT = t(x.today)
  const span = (a: string, b: string) => ({ insetInlineStart: pos(t(a)) + '%', width: Math.max(1.2, pos(t(b) + DAY) - pos(t(a))) + '%' })
  const archive = async (k: Task) => {
    const r = await askText('إزالة المرحلة «' + k.name + '» — السبب؟')
    if (!r) return
    try { await post('/pm/tasks/' + k.id + '/archive', { reason: r }); reload() } catch (e) { toast(errMsg(e), true) }
  }
  const freeze = async () => {
    const label = await askText('تجميد الجدول الحالي كخط أساس — اسمه؟', sc.baselines.length ? 'بعد الأمر التغييري' : 'عند توقيع العقد')
    if (!label) return
    try { await post('/pm/projects/' + x.project.id + '/baselines', { label }); toast('انجمّد خط الأساس'); reload() } catch (e) { toast(errMsg(e), true) }
  }
  const lastBase = sc.baselines[0]
  return (
    <div className="stack">
      {tasks.length > 0 && (
        <div className="pm-kpis">
          <Kpi k="النهاية حسب المسار الحرج" v={fmtDate(sc.cpm.forecastFinish)} h={'المخطط ' + fmtDate(sc.cpm.plannedFinish)} tone={sc.cpm.slipDays > 0 ? 'bad' : 'good'} />
          <Kpi k="الانزلاق" v={sc.cpm.slipDays > 0 ? sc.cpm.slipDays + ' يوم' : sc.cpm.slipDays < 0 ? 'سابقين ' + -sc.cpm.slipDays + ' يوم' : 'على الموعد'} tone={sc.cpm.slipDays > 0 ? 'bad' : ''} />
          <div className="pm-kpi" style={{ gridColumn: 'span 2' }}>
            <div className="k">المسار الحرج — أي يوم تأخير فيها يؤخّر المشروع كله</div>
            <div className="cpm-chain">{sc.cpm.criticalPath.length ? sc.cpm.criticalPath.map((n, i) => <span key={i}>{n}</span>) : <span className="hint">كل المراحل الباقية فيها فسحة</span>}</div>
          </div>
          <div className="pm-kpi">
            <div className="k">خط الأساس</div>
            <div className="v" style={{ fontSize: 15 }}>{lastBase ? '#' + lastBase.seq + ' ' + lastBase.label : '—'}</div>
            <div className="h">{lastBase ? lastBase.createdByName + ' · ' + fmtDateTime(lastBase.createdAt) : 'جمّده عند توقيع العقد لتقارن به'}</div>
            <button className="btn sm" style={{ marginTop: 6 }} onClick={freeze}>📌 جمّد الجدول الحالي</button>
          </div>
        </div>
      )}
      <div className="spread">
        <div className="row" style={{ gap: 12 }}>
          <span className="hint">الوزن = أهمية المرحلة. اضغط على أي مرحلة تحدّثها.</span>
          <label className="row hint" style={{ gap: 4 }}><input type="checkbox" checked={show.fc} onChange={(e) => setShow((o) => ({ ...o, fc: e.target.checked }))} /> التوقع</label>
          {lastBase && <label className="row hint" style={{ gap: 4 }}><input type="checkbox" checked={show.base} onChange={(e) => setShow((o) => ({ ...o, base: e.target.checked }))} /> خط الأساس</label>}
        </div>
        <button className="btn primary" onClick={() => setOpen('new')}>＋ مرحلة</button>
      </div>
      {range ? (
        <div className="pm-gantt">
          <div className="pm-gantt-row pm-gantt-head"><div className="lbl muted">المرحلة</div><div className="lane">{months.map((mo) => <span key={mo.at} style={{ insetInlineStart: pos(mo.at) + '%' }}>{mo.label}</span>)}</div></div>
          {tasks.map((k) => {
            const late = t(k.plannedEnd) < todayT && k.progress < 100
            const c = cpm[k.id]
            const b = base[k.id]
            return (
              <div className={'pm-gantt-row' + (c?.critical ? ' crit' : '')} key={k.id}>
                <div className="lbl" title={k.name}><b>{k.code}</b> {k.name}<div className="hint">{k.ownerName ?? '—'} · {k.progress}%{c?.critical ? ' · حرجة' : c && !c.done ? ' · فسحة ' + c.float + ' يوم' : ''}</div></div>
                <div className="lane">
                  {months.map((mo) => <span key={mo.at} className="pm-grid-line" style={{ insetInlineStart: pos(mo.at) + '%' }} />)}
                  {todayT >= range.s && todayT <= range.e && <span className="pm-today" style={{ insetInlineStart: pos(todayT) + '%' }} />}
                  {show.base && b && <span className="pm-gbase" style={span(b.plannedStart, b.plannedEnd)} title={'خط الأساس: ' + b.plannedStart + ' ← ' + b.plannedEnd} />}
                  <div className={'pm-gbar' + (late ? ' late' : '') + (k.progress === 100 ? ' done' : '') + (c?.critical ? ' crit' : '')} onClick={() => setOpen(k)}
                    style={span(k.plannedStart, k.plannedEnd)} title={k.plannedStart + ' ← ' + k.plannedEnd}>
                    <i style={{ width: k.progress + '%' }} /><em>{k.progress}%</em>
                  </div>
                  {show.fc && c && !c.done && <span className={'pm-gfc' + (c.slip > 0 ? ' slip' : '')} style={span(c.forecastStart, c.forecastEnd)} title={'التوقع: ' + c.forecastStart + ' ← ' + c.forecastEnd} />}
                </div>
              </div>
            )
          })}
        </div>
      ) : <p className="hint">لا توجد مراحل بعد — أضف أول مرحلة (مثلاً: التوريد، التأسيس، التركيب، الفحص والتسليم).</p>}
      {range && <p className="hint" style={{ margin: 0 }}>الشريط = المخطط · الخط تحته = التوقع من اليوم (وردي إذا كان متأخراً) · الإطار الباهت = خط الأساس · الحدّ القرمزي = على المسار الحرج.</p>}

      {tasks.length > 0 && (
        <div className="table-wrap card" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>#</th><th>المرحلة</th><th>الوزن</th><th>المخطط</th><th>الفعلي</th><th>التوقع</th><th>الفسحة</th><th>الإنجاز</th><th>المسؤول</th><th /></tr></thead>
            <tbody>{tasks.map((k) => {
              const c = cpm[k.id]
              const b = base[k.id]
              const vsBase = b ? Math.round((t(c?.forecastEnd ?? k.plannedEnd) - t(b.plannedEnd)) / DAY) : null
              return (
                <tr key={k.id}>
                  <td className="num">{k.code}</td><td>{k.name}{c?.cycle && <div style={{ color: '#f472b6', fontSize: 12 }}>⚠ سابقتها تصنع حلقة</div>}</td><td className="num">{k.weight}</td>
                  <td className="num">{fmtDate(k.plannedStart)} ← {fmtDate(k.plannedEnd)}{b && (b.plannedEnd !== k.plannedEnd || b.plannedStart !== k.plannedStart) && <div className="hint">الأساس {fmtDate(b.plannedStart)} ← {fmtDate(b.plannedEnd)}</div>}</td>
                  <td className="num">{k.actualStart ? fmtDate(k.actualStart) : '—'} ← {k.actualEnd ? fmtDate(k.actualEnd) : '—'}</td>
                  <td className="num">{c ? fmtDate(c.forecastEnd) : '—'}{c && c.slip !== 0 && <div style={{ fontSize: 12, color: c.slip > 0 ? '#e0245e' : '#67e8f9' }}>{c.slip > 0 ? '+' + c.slip : c.slip} عن المخطط</div>}
                    {vsBase !== null && vsBase !== 0 && <div className="hint">{vsBase > 0 ? '+' + vsBase : vsBase} عن الأساس</div>}</td>
                  <td>{c?.done ? <span className="hint">خلصت</span> : c?.critical ? <Badge tone="danger">حرجة</Badge> : c ? <span className="num">{c.float} يوم</span> : '—'}</td>
                  <td style={{ minWidth: 120 }}><Bar actual={k.progress / 100} /><span className="hint">{k.progress}%</span></td>
                  <td>{k.ownerName ?? '—'}</td>
                  <td><div className="row" style={{ gap: 4 }}><button className="btn sm" onClick={() => setOpen(k)}>تحديث</button><button className="btn sm ghost" onClick={() => archive(k)}>إزالة</button></div></td>
                </tr>
              )
            })}</tbody>
          </table>
        </div>
      )}
      {open && <TaskModal x={x} opts={opts} task={open === 'new' ? undefined : open} onClose={() => setOpen(null)} onSaved={() => { setOpen(null); reload() }} />}
    </div>
  )
}
