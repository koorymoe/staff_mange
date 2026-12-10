import { useMemo, useState } from 'react'
import { Badge, Bar, ErrorBox, Health, Kpi, Loading, Tabs } from '../kit'
import { api, askText, errMsg, fmtDate, fmtDateTime, money, pct, post, short, toast, useLoad } from '../kitlib'
import ProjectForm from './ProjectForm'
import { BondsSheet, CertificatesSheet, SubcontractsSheet } from './Contracts'
import { SalesSheet } from './Sales'
import { SiteSheet } from './Site'
import { BillingsSheet, BoqSheet, ChangesSheet, CostsSheet, LogsSheet, RisksSheet, TaskModal } from './Sheets'
import { COST_CAT, EVENT, KIND, STATUS, STATUS_TONE, type Detail, type Options, type Task } from './types'

type TabKey = 'dash' | 'plan' | 'boq' | 'costs' | 'bills' | 'subs' | 'certs' | 'bonds' | 'sales' | 'site' | 'changes' | 'risks' | 'logs' | 'events'

// مساحة المشروع: لوحة المؤشرات وكل سجلاته — كل تعديل يمر على الخادم ويرجع يحسب المؤشرات.
export default function Workspace({ id, opts, onBack, startTab }: { id: string; opts: Options; onBack: () => void; startTab?: TabKey }) {
  const d = useLoad(() => api<Detail>('/pm/projects/' + id), [id])
  const [tab, setTab] = useState<TabKey>(startTab ?? 'dash')
  const [edit, setEdit] = useState(false)
  if (d.loading && !d.data) return <Loading />
  if (d.error && !d.data) return <div className="edx"><ErrorBox error={d.error} /><button className="btn" onClick={onBack}>→ رجوع</button></div>
  const x = d.data!
  const p = x.project
  const m = x.metrics
  const archive = async () => {
    const r = await askText('أرشفة ' + p.code + ' — شنو السبب؟')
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
        </div>
        <div className="row" style={{ gap: 8 }}>
          <button className="btn" onClick={() => setEdit(true)}>✎ تعديل</button>
          <button className="btn" onClick={d.reload}>↻</button>
          <button className="btn danger-soft" onClick={archive}>أرشفة</button>
        </div>
      </div>

      <Tabs<TabKey> value={tab} onChange={setTab} items={[
        { key: 'dash', label: 'اللوحة' }, { key: 'plan', label: 'الجدول الزمني', count: x.tasks.length }, { key: 'boq', label: 'جدول الكميات', count: x.boq.length },
        { key: 'costs', label: 'الكلفة الفعلية', count: x.costs.filter((c) => !c.voidedAt).length }, { key: 'bills', label: 'دفعات الزبون', count: x.billings.filter((b) => !b.voidedAt).length },
        { key: 'certs', label: 'المستخلصات', count: x.certificates.filter((c) => !c.voidedAt && c.status === 'draft').length || null },
        { key: 'subs', label: 'عقود الباطن', count: x.subcontracts.length || null },
        { key: 'bonds', label: 'الضمانات', count: x.bonds.filter((b) => b.status === 'active').length || null },
        { key: 'site', label: 'الموقع والجودة' },
        { key: 'sales', label: 'المبيعات' },
        { key: 'changes', label: 'الأوامر التغييرية', count: m.changesPending || null }, { key: 'risks', label: 'المخاطر', count: m.openRisks || null },
        { key: 'logs', label: 'يومية الموقع', count: x.logs.length }, { key: 'events', label: 'السجل' },
      ]} />

      {tab === 'dash' && <Dashboard x={x} />}
      {tab === 'plan' && <Schedule x={x} opts={opts} reload={d.reload} />}
      {tab === 'boq' && <BoqSheet x={x} reload={d.reload} />}
      {tab === 'costs' && <CostsSheet x={x} reload={d.reload} />}
      {tab === 'bills' && <BillingsSheet x={x} reload={d.reload} />}
      {tab === 'certs' && <CertificatesSheet x={x} reload={d.reload} />}
      {tab === 'subs' && <SubcontractsSheet x={x} reload={d.reload} />}
      {tab === 'bonds' && <BondsSheet x={x} reload={d.reload} />}
      {tab === 'sales' && <SalesSheet x={x} />}
      {tab === 'site' && <SiteSheet x={x} />}
      {tab === 'changes' && <ChangesSheet x={x} reload={d.reload} />}
      {tab === 'risks' && <RisksSheet x={x} opts={opts} reload={d.reload} />}
      {tab === 'logs' && <LogsSheet x={x} reload={d.reload} />}
      {tab === 'events' && (
        <div className="card">
          {x.events.length === 0 ? <p className="hint">ماكو حركات بعد.</p> : (
            <table className="table"><tbody>{x.events.map((e, i) => (
              <tr key={i}><td className="num muted" style={{ width: 120 }}>{fmtDateTime(e.createdAt)}</td><td><b>{e.actorName}</b> {EVENT[e.action] ?? e.action}</td><td className="muted">{e.detail}</td></tr>
            ))}</tbody></table>
          )}
        </div>
      )}
      {edit && <ProjectForm opts={opts} project={p} onClose={() => setEdit(false)} onSaved={() => { setEdit(false); d.reload() }} />}
    </div>
  )
}

function Dashboard({ x }: { x: Detail }) {
  const m = x.metrics
  const p = x.project
  const cats = Object.entries(x.costByCategory).sort((a, b) => b[1] - a[1])
  const catMax = Math.max(1, ...cats.map((c) => c[1]))
  const tone = (v: number | null, good = 1, warn = 0.95) => (v == null ? '' : v >= good ? 'good' : v >= warn ? 'warn' : 'bad')
  return (
    <div className="stack">
      <div className="pm-kpis">
        <Kpi k="الإنجاز الفعلي" v={pct(m.actualPct)} h={'المفروض لهاليوم ' + pct(m.plannedPct)} />
        <Kpi k="مؤشر الجدول SPI" v={m.spi?.toFixed(2) ?? '—'} h={m.spi == null ? 'يحتاج مراحل بتواريخ' : m.spi >= 1 ? 'سابقين الخطة' : 'متأخرين عن الخطة'} tone={tone(m.spi) as 'good'} />
        <Kpi k="مؤشر الكلفة CPI" v={m.cpi?.toFixed(2) ?? '—'} h={m.cpi == null ? 'يحتاج جدول كميات ومصاريف' : m.cpi >= 1 ? 'صارفين أقل من المنجز' : 'صارفين أكثر من المنجز'} tone={tone(m.cpi, 1, 0.97) as 'good'} />
        <Kpi k="العقد بعد التغييرات" v={short(m.revisedContract)} h={m.changesApproved ? 'منها تغييرات ' + money(m.changesApproved) : money(m.revisedContract)} />
        <Kpi k="الكلفة المتوقعة عند الإنجاز" v={short(m.forecastCost)} h={'الميزانية (BAC) ' + short(m.bac)} />
        <Kpi k="الربح المتوقع" v={short(m.forecastProfit)} h={m.forecastMargin != null ? 'هامش ' + pct(m.forecastMargin, 1) : ''} tone={m.forecastProfit < 0 ? 'bad' : 'good'} />
        <Kpi k="المستلم من الزبون" v={short(m.collected)} h={'مفوتر ينتظر ' + short(m.receivable)} tone="good" />
        <Kpi k="الصندوق (مستلم − مصروف)" v={short(m.cashPosition)} tone={m.cashPosition < 0 ? 'bad' : 'good'} />
        <Kpi k="النهاية" v={fmtDate(m.forecastEnd)} h={m.delayDays > 0 ? 'متأخر ' + m.delayDays + ' يوم عن ' + fmtDate(m.revisedEnd) : 'التعاقدية ' + fmtDate(m.revisedEnd)} tone={m.delayDays > 0 ? 'bad' : ''} />
      </div>

      <div className="grid2">
        <div className="card">
          <h3 style={{ marginTop: 0 }}>منحنى الإنجاز (S-Curve)</h3>
          <SCurve tasks={x.tasks} start={p.startDate} end={m.revisedEnd ?? p.endDate} today={x.today} actual={m.actualPct} />
          <p className="hint">الخط القرمزي = المخطط التراكمي من أوزان المراحل وتواريخها · النقطة السماوية = المنجز فعلاً اليوم.</p>
        </div>
        <div className="card">
          <h3 style={{ marginTop: 0 }}>الإنذارات</h3>
          {m.alerts.length === 0 ? <p className="hint">ماكو إنذارات — المشروع ماشي حسب الخطة.</p> : m.alerts.map((a, i) => <div key={i} className={'pm-alert ' + a.level}><span>{a.level === 'danger' ? '⛔' : '⚠'}</span><span>{a.text}</span></div>)}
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
          <h3 style={{ marginTop: 0 }}>وين راحت الفلوس</h3>
          {cats.length === 0 ? <p className="hint">ماكو مصاريف بعد.</p> : cats.map(([k, v]) => (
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
  if (!pts) return <p className="hint">ضيف مراحل بالجدول الزمني حتى يطلع المنحنى.</p>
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
  const tasks = x.tasks
  const range = useMemo(() => {
    if (tasks.length === 0) return null
    const s = Math.min(...tasks.map((k) => t(k.plannedStart)))
    const e = Math.max(...tasks.map((k) => t(k.plannedEnd))) + DAY
    return { s, e, span: e - s }
  }, [tasks])
  const pos = (v: number) => (range ? ((v - range.s) / range.span) * 100 : 0)
  const months = useMemo(() => {
    if (!range) return []
    const out: { at: number; label: string }[] = []
    const d = new Date(range.s); d.setUTCDate(1); d.setUTCMonth(d.getUTCMonth() + 1)
    while (d.getTime() < range.e) { out.push({ at: d.getTime(), label: (d.getUTCMonth() + 1) + '/' + String(d.getUTCFullYear()).slice(2) }); d.setUTCMonth(d.getUTCMonth() + 1) }
    return out
  }, [range])
  const todayT = t(x.today)
  const archive = async (k: Task) => {
    const r = await askText('شيل المرحلة «' + k.name + '» — السبب؟')
    if (!r) return
    try { await post('/pm/tasks/' + k.id + '/archive', { reason: r }); reload() } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <div className="stack">
      <div className="spread">
        <p className="hint" style={{ margin: 0 }}>الوزن = أهمية المرحلة من المشروع (مثلاً كلفتها). الإنجاز الكلي = مجموع (الوزن × إنجاز المرحلة). اضغط على أي مرحلة تحدّثها.</p>
        <button className="btn primary" onClick={() => setOpen('new')}>＋ مرحلة</button>
      </div>
      {range ? (
        <div className="pm-gantt">
          <div className="pm-gantt-row pm-gantt-head"><div className="lbl muted">المرحلة</div><div className="lane">{months.map((mo) => <span key={mo.at} style={{ insetInlineStart: pos(mo.at) + '%' }}>{mo.label}</span>)}</div></div>
          {tasks.map((k) => {
            const late = t(k.plannedEnd) < todayT && k.progress < 100
            return (
              <div className="pm-gantt-row" key={k.id}>
                <div className="lbl" title={k.name}><b>{k.code}</b> {k.name}<div className="hint">{k.ownerName ?? '—'} · {k.progress}%</div></div>
                <div className="lane">
                  {months.map((mo) => <span key={mo.at} className="pm-grid-line" style={{ insetInlineStart: pos(mo.at) + '%' }} />)}
                  {todayT >= range.s && todayT <= range.e && <span className="pm-today" style={{ insetInlineStart: pos(todayT) + '%' }} />}
                  <div className={'pm-gbar' + (late ? ' late' : '') + (k.progress === 100 ? ' done' : '')} onClick={() => setOpen(k)}
                    style={{ insetInlineStart: pos(t(k.plannedStart)) + '%', width: Math.max(1.2, pos(t(k.plannedEnd) + DAY) - pos(t(k.plannedStart))) + '%' }}
                    title={k.plannedStart + ' ← ' + k.plannedEnd}>
                    <i style={{ width: k.progress + '%' }} /><em>{k.progress}%</em>
                  </div>
                </div>
              </div>
            )
          })}
        </div>
      ) : <p className="hint">ماكو مراحل بعد — ضيف أول مرحلة (مثلاً: التوريد، التأسيس، التركيب، الفحص والتسليم).</p>}

      {tasks.length > 0 && (
        <div className="table-wrap card" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>#</th><th>المرحلة</th><th>الوزن</th><th>المخطط</th><th>الفعلي</th><th>الإنجاز</th><th>المسؤول</th><th /></tr></thead>
            <tbody>{tasks.map((k) => (
              <tr key={k.id}>
                <td className="num">{k.code}</td><td>{k.name}</td><td className="num">{k.weight}</td>
                <td className="num">{fmtDate(k.plannedStart)} ← {fmtDate(k.plannedEnd)}</td>
                <td className="num">{k.actualStart ? fmtDate(k.actualStart) : '—'} ← {k.actualEnd ? fmtDate(k.actualEnd) : '—'}</td>
                <td style={{ minWidth: 120 }}><Bar actual={k.progress / 100} /><span className="hint">{k.progress}%</span></td>
                <td>{k.ownerName ?? '—'}</td>
                <td><div className="row" style={{ gap: 4 }}><button className="btn sm" onClick={() => setOpen(k)}>تحديث</button><button className="btn sm ghost" onClick={() => archive(k)}>شيل</button></div></td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
      {open && <TaskModal x={x} opts={opts} task={open === 'new' ? undefined : open} onClose={() => setOpen(null)} onSaved={() => { setOpen(null); reload() }} />}
    </div>
  )
}
