import { useState, type ReactNode } from 'react'
import { useSearchParams } from 'react-router-dom'
import { api, post, put, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { useSession } from '../lib/session'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, Stat, Tabs, fmtDate, fmtDateTime, thisMonth, shiftMonth } from '../ui/kit'
import { AddButton, ApproveButton, CancelButton, DetailsButton, RejectButton, SaveButton, WarnButton } from '../ui/buttons'
import { askInput, askNumber } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { MonthNav } from '../ui/attendance'
import {
  AI_ICON, AI_KIND_AR, AREA_AR, GRADE_AR, GRADE_CLASS, PRIO_TONE, SEV_TONE, SKILL_AR, STATUS_TONE, iqd, mapLink, num, whyText,
  type Checklist, type Fault, type Finding, type Generator, type Panel, type Report, type Task, type Why,
} from './power'

// ═══ المولدات والكهرباء — لوحة الإدارة (docs/rules/POWER.md) ═══
// اللوحة، المولدات وملف كل وحدة، اللوحات والقواطع، المهام والتقارير بتقييم الذكاء، الأعطال، الوقود والدهن،
// الإدامة (الخطط وقوائم الفحص)، التوريد، مراقبة الكادر، الكلف، وسجل قرارات الذكاء ويا «ليش».

type DayValue = { day: string; value: number }
type DayTasks = { day: string; done: number; late: number; new: number }
type Costs = { fuel: number; oil: number; parts: number; repairs: number; contractor: number; total: number }
type AIEntry = { id: string; at: string; kind: string; level: string; title: string; targetType: string | null; targetId: string | null; account: string | null; why: Why }
type Overview = {
  generators: Record<string, number>; availability30: number | null; kvaTotal: number; breakers: Record<string, number>; faults: Record<string, number>; mttrHours: number | null
  tasks: Record<string, number>; onTimePct: number | null; avgScore: number | null; fuelLiters30: number; cost30: Costs; runHours30: number
  fuelDaily: DayValue[]; tasksDaily: DayTasks[]; alerts: { id: string; name: string; level: string; what: string }[]; feed: AIEntry[]
  plans: { active: number; overdue: number; due7: number }; lowParts: number; openOrders: number
}
type Site = { id: string; code: string; name: string; kind: string; kindAr: string; area: string; addressText: string; lat: number | null; lng: number | null; contactName: string | null; contactPhone: string | null; active: boolean; generators: number; panels: number; openFaults: number }
type FuelLog = { id: string; generatorId: string; generator: string; kind: string; kindAr: string; liters: number; cost: number; supplier: string | null; receiptNo: string | null; runHours: number | null; onDay: string; note: string | null; anomaly: string | null; by: string; voidReason: string | null }
type Plan = { id: string; title: string; checklist: string; kind: string; targetType: string; target: string; site: string; everyDays: number | null; everyHours: number | null; priority: string; lastDoneAt: string | null; nextDueOn: string | null; hoursLeft: number | null; overdue: boolean; openTask: string | null }
type StaffCard = { id: string; name: string; skills: string[]; level: number | null; available: boolean; homeSite: string | null; maxOpen: number | null; openTasks: number; assigned30: number; done30: number; onTimePct: number | null; avgScore: number | null; returned30: number; avgAcceptMin: number | null; avgOnSiteMin: number | null; overdueNow: number; declined30: number; faultsFound30: number; flags30: number; lastReportAt: string | null; rating: string; ratingAr: string }
type Supplier = { id: string; code: string; kind: string; kindAr: string; name: string; contactName: string | null; phone: string | null; specialties: string[]; area: string | null; active: boolean; orders: number; spent: number; onTimePct: number | null; avgLeadDays: number | null; quality: number | null; jobs: number; score: number | null }
type Part = { id: string; code: string; name: string; partNo: string | null; category: string; categoryAr: string; unit: string; minQty: number; qty: number; lastCost: number | null; low: boolean; used90: number }
type Order = { id: string; code: string; supplier: string; kind: string; kindAr: string; title: string; generator: string | null; fault: string | null; lines: { partId?: string; name: string; qty: number; unitCost: number }[]; total: number; status: string; statusAr: string; neededBy: string | null; late: boolean; requestedBy: string; requestedAt: string; receivedAt: string | null; leadDays: number | null; quality: number | null }
type GenCost = { id: string; name: string; site: string; kva: number; costs: Costs; liters: number; runHours: number; kwh: number | null; perHour: number | null; perKwh: number | null; lph: number | null; ratedLph: number | null; faults: number; downtimeMin: number }
type Reading = { id: string; at: string; runHours: number; fuelPct: number | null; loadPct: number | null; kwh: number | null; voltage: number | null; freq: number | null; oilBar: number | null; coolantC: number | null; batteryV: number | null; flags: string[]; note: string | null; by: string }
type GenFile = { generator: Generator; readings: Reading[]; fuel: FuelLog[]; faults: Fault[]; tasks: Task[]; plans: Plan[]; cost90: Costs }
type BrkEvent = { id: string; breaker: string; panel: string; kind: string; kindAr: string; causeAr: string; loadA: number | null; result: string | null; note: string | null; by: string; at: string }

const TABS = [
  ['overview', '📊 اللوحة'], ['generators', '⚙️ المولدات'], ['electric', '🔌 الكهرباء والقواطع'], ['tasks', '🗂️ المهام'], ['reports', '📝 التقارير'],
  ['faults', '🛠️ الأعطال'], ['fuel', '⛽ الوقود والدهن'], ['maint', '🗓️ الإدامة والصيانة'], ['supply', '🚚 التوريد'], ['staff', '👷 الكادر'],
  ['costs', '💰 الكلف'], ['ai', '🤖 الذكاء'],
] as const
type TabKey = (typeof TABS)[number][0]

const list = <T,>(p: string) => api<{ list: T[] }>(p).then((d) => d.list)
const run = async (p: Promise<unknown>, ok: string, done?: () => void) => {
  try { await p; toast(ok); done?.() } catch (e) { toast(errMsg(e), true) }
}
const pct = (v: number | null | undefined) => (v == null ? '—' : Math.round(v) + '٪')
const ringTone = (v: number | null, warn = 50, danger = 25) => (v == null ? '' : v <= danger ? 'danger' : v <= warn ? 'warn' : '')

function Ring({ value, label, tone, text }: { value: number | null; label: string; tone?: string; text?: string }) {
  const v = Math.max(0, Math.min(100, value ?? 0))
  return (
    <div className="pw-gauge">
      <div className={'pw-ring ' + (tone ?? '')} style={{ ['--v' as string]: v }} role="img" aria-label={label + ': ' + (text ?? pct(value))}><span>{text ?? pct(value)}</span></div>
      {label}
    </div>
  )
}

// رسم أعمدة يومي (30 يوم) — كل عمود عليه رقمه بالتلميح
function Bars({ data, tone = '', unit, label }: { data: DayValue[]; tone?: string; unit: string; label: string }) {
  const max = Math.max(1, ...data.map((d) => d.value))
  return (
    <div role="img" aria-label={label}>
      <div className="pw-chart">
        {data.map((d) => <i key={d.day} className={(d.value ? tone : 'zero')} style={{ height: (d.value / max) * 100 + '%' }} title={fmtDate(d.day) + ': ' + num(d.value) + ' ' + unit} />)}
      </div>
      <div className="pw-chart-axis"><span>{data[0] && fmtDate(data[0].day)}</span><span>أعلى يوم: {num(max)} {unit}</span><span>{data.length > 0 && fmtDate(data[data.length - 1].day)}</span></div>
    </div>
  )
}

function TaskBars({ data }: { data: DayTasks[] }) {
  const max = Math.max(1, ...data.map((d) => d.done + d.late))
  return (
    <div role="img" aria-label="المهام المنجزة باليوم">
      <div className="pw-chart">
        {data.map((d) => (
          <div key={d.day} className="pw-stack" title={fmtDate(d.day) + ': ' + d.done + ' بالموعد · ' + d.late + ' متأخرة · ' + d.new + ' جديدة'}>
            <i className="ok" style={{ height: (d.done / max) * 100 + '%' }} />
            <i style={{ height: (d.late / max) * 100 + '%' }} />
          </div>
        ))}
      </div>
      <div className="pw-legend"><span><i className="ok" />بالموعد</span><span><i />متأخرة</span></div>
    </div>
  )
}

function WhyBox({ why }: { why: Why | null | undefined }) {
  const rows = whyText(why)
  if (!rows.length) return null
  return <div className="pw-why">{rows.map(([k, v]) => <div key={k}><b>{k}:</b> {v}</div>)}</div>
}

function Feed({ list: items, empty }: { list: AIEntry[]; empty: string }) {
  if (!items.length) return <Empty bare title={empty} reason="الذكاء يكتب هنا كل قرار ويا سببه — يشتغل كل 10 دقايق." icon="🤖" />
  return (
    <div className="pw-feed">
      {items.map((x) => (
        <div key={x.id}>
          <span className={'pw-dot ' + x.level} aria-hidden>{AI_ICON[x.kind] ?? '🤖'}</span>
          <div>
            <div className="spread"><b>{x.title}</b><span className="hint">{fmtDateTime(x.at)}</span></div>
            <div className="row hint"><Badge tone={x.level === 'danger' ? 'danger' : x.level === 'warn' ? 'warn' : 'info'}>{AI_KIND_AR[x.kind] ?? x.kind}</Badge>{x.account && <span>👤 {x.account}</span>}</div>
            <WhyBox why={x.why} />
          </div>
        </div>
      ))}
    </div>
  )
}

export default function Power() {
  const s = useSession()
  const [sp, setSp] = useSearchParams()
  const tab = (TABS.some(([k]) => k === sp.get('tab')) ? sp.get('tab') : 'overview') as TabKey
  const setTab = (k: TabKey) => setSp((p) => { p.set('tab', k); return p }, { replace: true })
  const can = { manage: s.can('power.manage'), dispatch: s.can('power.dispatch'), supply: s.can('power.supply') }
  const [busy, setBusy] = useState(false)
  const [n, setN] = useState(0)
  const runAI = async () => {
    setBusy(true)
    try {
      const r = await post<{ planned: number; assigned: number; reminded: number; reassigned: number; escalated: number; alerts: number }>('/power/ai/run')
      toast('🤖 الذكاء: ' + r.planned + ' مهمة من الخطط · ' + r.assigned + ' توزيع · ' + r.reminded + ' تذكير · ' + r.reassigned + ' نقل · ' + r.escalated + ' تصعيد · ' + r.alerts + ' تنبيه')
      setN((x) => x + 1)
    } catch (e) { toast(errMsg(e), true) } finally { setBusy(false) }
  }
  return (
    <>
      <PageHead title="المولدات والكهرباء" sub="الإدامة والصيانة، الوقود والدهن، القواطع والأعطال، التوريد — والذكاء يوزّع الشغل على الكادر ويقيّم تقاريرهم ويراقبهم.">
        {can.dispatch && <button className="btn" onClick={runAI} disabled={busy}>{busy ? 'يشتغل…' : '🤖 شغّل الذكاء هسه'}</button>}
      </PageHead>
      <Tabs value={tab} onChange={setTab} items={TABS.map(([k, v]) => ({ key: k, label: v }))} label="أقسام المولدات والكهرباء" />
      <div key={tab + n}>
        {tab === 'overview' && <OverviewTab go={setTab} />}
        {tab === 'generators' && <GeneratorsTab can={can} />}
        {tab === 'electric' && <ElectricTab can={can} />}
        {tab === 'tasks' && <TasksTab can={can} />}
        {tab === 'reports' && <ReportsTab can={can} />}
        {tab === 'faults' && <FaultsTab can={can} />}
        {tab === 'fuel' && <FuelTab can={can} />}
        {tab === 'maint' && <MaintTab can={can} />}
        {tab === 'supply' && <SupplyTab can={can} />}
        {tab === 'staff' && <StaffTab can={can} />}
        {tab === 'costs' && <CostsTab />}
        {tab === 'ai' && <AITab />}
      </div>
    </>
  )
}

type Can = { manage: boolean; dispatch: boolean; supply: boolean }

// ═══ اللوحة ═══
function OverviewTab({ go }: { go: (k: TabKey) => void }) {
  const d = useLoad(() => api<Overview>('/power/overview'), [])
  if (d.error) return <ErrorBox error={d.error} />
  if (!d.data) return <Loading />
  const o = d.data
  const g = o.generators
  return (
    <div className="stack">
      <div className="pw-hero">
        <div>
          <h2>⚡ {g.total ?? 0} مولدة · {num(o.kvaTotal)} KVA · {o.breakers.total ?? 0} قاطع</h2>
          <p>آخر 30 يوم: {num(o.runHours30, 1)} ساعة تشغيل · {num(o.fuelLiters30)} لتر وقود · كلفة {iqd(o.cost30.total)}</p>
        </div>
        <div className="pw-kpis">
          <div><b>{pct(o.availability30)}</b><span>التوفر</span></div>
          <div><b>{o.mttrHours == null ? '—' : num(o.mttrHours, 1)}</b><span>ساعات التصليح (MTTR)</span></div>
          <div><b>{pct(o.onTimePct)}</b><span>المهام بالموعد</span></div>
          <div><b>{o.avgScore == null ? '—' : num(o.avgScore)}</b><span>معدل تقييم التقارير</span></div>
        </div>
      </div>
      <div className="stats">
        <Stat label="شغالة" value={g.running ?? 0} tone="green" icon="🟢" onClick={() => go('generators')} />
        <Stat label="واقفة (جاهزة)" value={g.standby ?? 0} tone="blue" icon="⏸️" onClick={() => go('generators')} />
        <Stat label="عاطلة / بالصيانة" value={(g.down ?? 0) + (g.maintenance ?? 0)} tone={(g.down ?? 0) > 0 ? 'red' : 'slate'} icon="⛔" onClick={() => go('faults')} />
        <Stat label="قواطع نازلة/عاطلة" value={(o.breakers.tripped ?? 0) + (o.breakers.faulty ?? 0)} tone={(o.breakers.tripped ?? 0) + (o.breakers.faulty ?? 0) > 0 ? 'amber' : 'slate'} icon="🔌" onClick={() => go('electric')} />
        <Stat label="أعطال مفتوحة" value={o.faults.open ?? 0} tone={(o.faults.critical ?? 0) > 0 ? 'red' : (o.faults.open ?? 0) > 0 ? 'amber' : 'green'} icon="🛠️" hint={(o.faults.critical ?? 0) + ' حرج'} onClick={() => go('faults')} />
        <Stat label="تقارير تنتظر المراجعة" value={o.tasks.review ?? 0} tone={(o.tasks.review ?? 0) > 0 ? 'violet' : 'slate'} icon="📝" onClick={() => go('reports')} />
        <Stat label="مهام شغالة" value={o.tasks.active ?? 0} tone="blue" icon="🗂️" hint={(o.tasks.overdue ?? 0) + ' متأخرة'} onClick={() => go('tasks')} />
        <Stat label="خطط تستحق خلال أسبوع" value={o.plans.due7} tone="slate" icon="🗓️" hint={o.plans.overdue + ' فايتة'} onClick={() => go('maint')} />
        <Stat label="قطع ناقصة بالمخزن" value={o.lowParts} tone={o.lowParts > 0 ? 'amber' : 'slate'} icon="📦" hint={o.openOrders + ' طلب مفتوح'} onClick={() => go('supply')} />
      </div>
      <div className="grid2">
        <div className="card"><h3 className="mt-0">⛽ الوقود باليوم (لتر)</h3><Bars data={o.fuelDaily} unit="لتر" label="الوقود المعبّى باليوم آخر 30 يوم" /></div>
        <div className="card"><h3 className="mt-0">🗂️ المهام المنجزة باليوم</h3><TaskBars data={o.tasksDaily} /></div>
      </div>
      <div className="grid2">
        <div className="card">
          <h3 className="mt-0">💰 كلفة 30 يوم</h3>
          <CostBreak c={o.cost30} />
        </div>
        <div className="card">
          <h3 className="mt-0">🚨 تنبيهات المولدات</h3>
          {o.alerts.length === 0 ? <Empty bare title="ماكو تنبيهات" reason="كل المولدات: الدهن بموعده، ماكو أعطال مفتوحة، والقراءات طبيعية." icon="✅" /> : (
            <div className="stack">{o.alerts.map((a, i) => <div key={i} className="spread"><span><Badge tone={a.level === 'danger' ? 'danger' : 'warn'}>{a.level === 'danger' ? 'خطر' : 'انتباه'}</Badge> {a.name}</span><span>{a.what}</span></div>)}</div>
          )}
        </div>
      </div>
      <div className="card">
        <div className="spread"><h3 className="mt-0">🤖 آخر قرارات الذكاء</h3><button className="btn soft sm" onClick={() => go('ai')}>كل السجل</button></div>
        <Feed list={o.feed.slice(0, 10)} empty="الذكاء بعده ما سوّى شي" />
      </div>
    </div>
  )
}

function CostBreak({ c }: { c: Costs }) {
  const rows: [string, number, string][] = [['⛽ وقود', c.fuel, 'amber'], ['🛢️ دهن', c.oil, 'volt'], ['🔩 قطع', c.parts, ''], ['🛠️ تصليح ومقاولين', c.repairs, 'danger']]
  const max = Math.max(1, ...rows.map((r) => r[1]))
  return (
    <div className="stack">
      {rows.map(([k, v, t]) => (
        <div key={k}><div className="spread"><span>{k}</span><b>{iqd(v)}</b></div><div className="bar"><i className={t === 'danger' ? 'danger' : t === 'amber' ? 'warn' : 'primary'} style={{ width: (v / max) * 100 + '%' }} /></div></div>
      ))}
      <div className="spread"><b>المجموع</b><b>{iqd(c.total)}</b></div>
    </div>
  )
}

// ═══ المولدات ═══
function GeneratorsTab({ can }: { can: Can }) {
  const d = useLoad(() => list<Generator>('/power/generators'), [])
  const sites = useLoad(() => list<Site>('/power/sites'), [])
  const [open, setOpen] = useState<string | null>(null)
  const [form, setForm] = useState<'' | 'site' | 'gen'>('')
  if (d.error) return <ErrorBox error={d.error} />
  if (!d.data) return <Loading />
  return (
    <div className="stack">
      {can.manage && <div className="row"><AddButton what="مولدة" onClick={() => setForm('gen')} /><button className="btn" onClick={() => setForm('site')}>+ موقع</button></div>}
      {d.data.length === 0 ? <Empty title="ماكو مولدات" reason="سجّل الموقع أول، وبعدها المولدة ويا استهلاك المصنع وفترة الدهن — منها يحسب الذكاء كل شي." icon="⚙️" /> : (
        <div className="pw-gens">
          {d.data.map((g) => (
            <button key={g.id} type="button" className={'card pw-gen ' + g.status} onClick={() => setOpen(g.id)}>
              <div className="spread"><h3>{g.name}</h3><Badge tone={STATUS_TONE[g.status]}>{g.statusAr}</Badge></div>
              <div className="hint"><code>{g.code}</code> · {g.site} · {g.brand} {g.model} · {num(g.kva)} KVA</div>
              <div className="pw-gauges">
                <Ring value={g.fuelPct} label="الوقود" tone={ringTone(g.fuelPct, 35, 20) || 'amber'} />
                <Ring value={g.loadPct} label="الحمل" tone={g.loadPct != null && g.loadPct < 30 ? 'warn' : 'volt'} />
                <Ring value={g.health} label="الصحة" tone={ringTone(g.health, 70, 40)} />
              </div>
              <div className="spread hint">
                <span>⏱️ {num(g.runHours, 1)} ساعة</span>
                <span>🛢️ {g.oilDueInH == null ? 'الدهن: ماكو سجل' : g.oilDueInH < 0 ? 'الدهن فايت ' + num(-g.oilDueInH) + ' س' : 'الدهن بعد ' + num(g.oilDueInH) + ' س'}</span>
              </div>
              {g.alerts.length > 0 && <div className="row">{g.alerts.map((a, i) => <Badge key={i} tone={a.level === 'danger' ? 'danger' : 'warn'}>{a.what}</Badge>)}</div>}
            </button>
          ))}
        </div>
      )}
      <div className="card">
        <h3 className="mt-0">📍 المواقع</h3>
        {!sites.data ? <Loading /> : sites.data.length === 0 ? <Empty bare title="ماكو مواقع" reason="الموقع = المحطة أو البناية أو موقع الزبون — ويا الإحداثيات حتى الذكاء يتأكد إن الفني وصل." /> : (
          <div className="table-wrap"><table className="table">
            <thead><tr><th>الموقع</th><th>النوع</th><th>العنوان</th><th>المسؤول</th><th>الأجهزة</th><th>أعطال</th></tr></thead>
            <tbody>{sites.data.map((x) => (
              <tr key={x.id}><td><code>{x.code}</code> {x.name}</td><td>{x.kindAr}</td>
                <td>{x.addressText}<div className="hint">{x.area}{mapLink(x.lat, x.lng) && <> · <a href={mapLink(x.lat, x.lng)!} target="_blank" rel="noreferrer">الخريطة</a></>}</div></td>
                <td>{x.contactName ?? '—'}<div className="hint" dir="ltr">{x.contactPhone}</div></td><td>{x.generators} مولدة · {x.panels} لوحة</td>
                <td>{x.openFaults > 0 ? <Badge tone="danger">{x.openFaults}</Badge> : '—'}</td></tr>
            ))}</tbody>
          </table></div>
        )}
      </div>
      {open && <GenFileModal id={open} can={can} onClose={() => setOpen(null)} onChange={d.reload} />}
      {form === 'gen' && <GenForm sites={sites.data ?? []} onClose={() => setForm('')} onDone={() => { setForm(''); d.reload() }} />}
      {form === 'site' && <SiteForm onClose={() => setForm('')} onDone={() => { setForm(''); sites.reload() }} />}
    </div>
  )
}

function GenFileModal({ id, can, onClose, onChange }: { id: string; can: Can; onClose: () => void; onChange: () => void }) {
  const d = useLoad(() => api<GenFile>('/power/generators/' + id), [id])
  const f = d.data
  const status = async (st: string) => {
    const note = await askInput('حالة المولدة', 'ليش؟ (يطلع بالسجل)')
    if (note) run(post('/power/generators/' + id + '/status', { status: st, note }), 'تحدثت الحالة', () => { d.reload(); onChange() })
  }
  return (
    <Modal title={f ? f.generator.code + ' — ' + f.generator.name : 'ملف المولدة'} onClose={onClose} size="xl">
      {d.error && <ErrorBox error={d.error} />}
      {!f ? <Loading /> : (
        <div className="stack">
          <div className="grid2">
            <dl className="facts">
              <dt>الموقع</dt><dd>{f.generator.site}</dd>
              <dt>الماركة</dt><dd>{f.generator.brand} {f.generator.model} <span className="hint" dir="ltr">{f.generator.serial}</span></dd>
              <dt>القدرة</dt><dd>{num(f.generator.kva)} KVA · {f.generator.phases} فاز · {f.generator.ampsCapacity ? num(f.generator.ampsCapacity) + ' أمبير للمشتركين' : 'بلا أمبيرات'}</dd>
              <dt>الخزان</dt><dd>{num(f.generator.tankL)} لتر · المصنع {num(f.generator.ratedLph, 1)} ل/س · الفعلي {num(f.generator.lph30, 1)} ل/س</dd>
              <dt>الدهن</dt><dd>{num(f.generator.oilL)} لتر كل {f.generator.oilIntervalH} ساعة</dd>
              <dt>العداد</dt><dd>{num(f.generator.runHours, 1)} ساعة · آخر قراءة {fmtDateTime(f.generator.lastReadingAt)}</dd>
            </dl>
            <div className="stack">
              <div className="spread"><Badge tone={STATUS_TONE[f.generator.status]}>{f.generator.statusAr}</Badge><span className="hint">من {fmtDateTime(f.generator.statusAt)}</span></div>
              {can.dispatch && <div className="row">{['running', 'standby', 'maintenance'].filter((x) => x !== f.generator.status).map((x) => <button key={x} className="btn soft sm" onClick={() => status(x)}>{{ running: '▶️ شغالة', standby: '⏸️ واقفة', maintenance: '🔧 بالصيانة' }[x]}</button>)}</div>}
              <div className="hint">كلفة 90 يوم</div><CostBreak c={f.cost90} />
            </div>
          </div>
          <h3>📈 القراءات</h3>
          {f.readings.length === 0 ? <Empty bare title="ماكو قراءات" reason="الفني أو المشغّل يسجّل القراءة يومياً من صفحته (العداد، الوقود، الحمل، الحرارة، الضغط)." /> : (
            <div className="table-wrap"><table className="table">
              <thead><tr><th>الوقت</th><th>العداد</th><th>وقود</th><th>حمل</th><th>فولت</th><th>هرتز</th><th>ضغط الدهن</th><th>حرارة</th><th>بطارية</th><th>منو</th></tr></thead>
              <tbody>{f.readings.slice(0, 30).map((r) => (
                <tr key={r.id}><td>{fmtDateTime(r.at)}{r.flags.length > 0 && <div>{r.flags.map((x) => <Badge key={x} tone="danger">{x}</Badge>)}</div>}</td><td>{num(r.runHours, 1)}</td>
                  <td>{pct(r.fuelPct)}</td><td>{pct(r.loadPct)}</td><td>{num(r.voltage, 1)}</td><td>{num(r.freq, 1)}</td><td>{num(r.oilBar, 1)}</td><td>{r.coolantC ?? '—'}°</td><td>{num(r.batteryV, 1)}</td><td className="hint">{r.by}</td></tr>
              ))}</tbody>
            </table></div>
          )}
          <h3>🛠️ الأعطال</h3>
          {f.faults.length === 0 ? <Empty bare title="ماكو أعطال" reason="هالمولدة ما تسجل عليها عطل." icon="✅" /> : <FaultList list={f.faults} />}
          <h3>🗓️ الخطط</h3>
          {f.plans.length === 0 ? <Empty bare title="ماكو خطط" reason="من «الإدامة والصيانة» ضيف خطة يومية/أسبوعية وصيانة 250 ساعة." /> : <PlanTable list={f.plans} />}
        </div>
      )}
    </Modal>
  )
}

function SiteForm({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ name: '', kind: 'neighborhood', contactName: '', contactPhone: '', note: '', lat: '', lng: '', text: '' })
  const [busy, setBusy] = useState(false)
  const save = async () => {
    setBusy(true)
    const lat = f.lat.trim() ? Number(f.lat) : null
    const lng = f.lng.trim() ? Number(f.lng) : null
    await run(post('/power/sites', { name: f.name, kind: f.kind, contactName: f.contactName, contactPhone: f.contactPhone, note: f.note, lat, lng, address: { governorateCode: '', districtCode: '', subdistrictCode: '', localityId: '', text: f.text } }), 'انضاف الموقع', onDone)
    setBusy(false)
  }
  return (
    <Modal title="موقع جديد" onClose={onClose} footer={<><SaveButton busy={busy} onClick={save} type="button" /><CancelButton onClick={onClose} /></>}>
      <div className="stack">
        <Field label="الاسم"><input className="input" value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} /></Field>
        <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => setF({ ...f, kind: e.target.value })}>
          {Object.entries({ station: 'محطة', building: 'بناية/مقر', customer: 'موقع زبون', neighborhood: 'مولدة حي', other: 'غيرها' }).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
        </select></Field>
        <Field label="أقرب نقطة دالة"><input className="input" value={f.text} onChange={(e) => setF({ ...f, text: e.target.value })} /></Field>
        <div className="grid2">
          <Field label="خط العرض" hint="من الخريطة — حتى نتأكد من وصول الفني"><input className="input" inputMode="decimal" dir="ltr" value={f.lat} onChange={(e) => setF({ ...f, lat: e.target.value })} /></Field>
          <Field label="خط الطول"><input className="input" inputMode="decimal" dir="ltr" value={f.lng} onChange={(e) => setF({ ...f, lng: e.target.value })} /></Field>
        </div>
        <div className="grid2">
          <Field label="المسؤول بالموقع"><input className="input" value={f.contactName} onChange={(e) => setF({ ...f, contactName: e.target.value })} /></Field>
          <Field label="هاتفه"><input className="input" dir="ltr" placeholder="07xxxxxxxxx" value={f.contactPhone} onChange={(e) => setF({ ...f, contactPhone: e.target.value })} /></Field>
        </div>
      </div>
    </Modal>
  )
}

function GenForm({ sites, onClose, onDone }: { sites: Site[]; onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ siteId: sites[0]?.id ?? '', name: '', brand: '', model: '', serial: '', kva: '', fuel: 'diesel', phases: '3', tankL: '', ratedLph: '', oilL: '', oilIntervalH: '250', runHours: '0', ampsCapacity: '', commissionedOn: '' })
  const [busy, setBusy] = useState(false)
  const n = (v: string) => (v.trim() === '' ? null : Number(v))
  const save = async () => {
    setBusy(true)
    await run(post('/power/generators', { ...f, kva: n(f.kva) ?? 0, phases: Number(f.phases), tankL: n(f.tankL), ratedLph: n(f.ratedLph), oilL: n(f.oilL), oilIntervalH: n(f.oilIntervalH) ?? 250, runHours: n(f.runHours) ?? 0, ampsCapacity: n(f.ampsCapacity) }), 'انضافت المولدة', onDone)
    setBusy(false)
  }
  const inp = (k: keyof typeof f, label: string, hint?: string, ltr = false) => (
    <Field label={label} hint={hint}><input className="input" dir={ltr ? 'ltr' : undefined} inputMode={ltr ? 'decimal' : undefined} value={f[k]} onChange={(e) => setF({ ...f, [k]: e.target.value })} /></Field>
  )
  if (!sites.length) return <Modal title="مولدة جديدة" onClose={onClose}><Empty bare title="ماكو مواقع" reason="المولدة لازم على موقع — ضيف موقع أول." /></Modal>
  return (
    <Modal title="مولدة جديدة" onClose={onClose} size="lg" footer={<><SaveButton busy={busy} onClick={save} type="button" /><CancelButton onClick={onClose} /></>}>
      <div className="stack">
        <div className="grid2">
          <Field label="الموقع"><select className="input" value={f.siteId} onChange={(e) => setF({ ...f, siteId: e.target.value })}>{sites.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}</select></Field>
          {inp('name', 'الاسم')}
        </div>
        <div className="grid2">{inp('brand', 'الماركة')}{inp('model', 'الموديل')}{inp('serial', 'الرقم التسلسلي', 'ما يتكرر', true)}</div>
        <div className="grid2">
          {inp('kva', 'القدرة KVA', undefined, true)}
          <Field label="الوقود"><select className="input" value={f.fuel} onChange={(e) => setF({ ...f, fuel: e.target.value })}><option value="diesel">ديزل (كاز)</option><option value="petrol">بنزين</option><option value="gas">غاز</option></select></Field>
          <Field label="الفاز"><select className="input" value={f.phases} onChange={(e) => setF({ ...f, phases: e.target.value })}><option value="3">3 فاز</option><option value="1">فاز واحد</option></select></Field>
        </div>
        <div className="grid2">{inp('tankL', 'سعة الخزان (لتر)', undefined, true)}{inp('ratedLph', 'استهلاك المصنع (لتر/ساعة)', 'منه يكشف الذكاء الاستهلاك الغريب', true)}</div>
        <div className="grid2">{inp('oilL', 'كمية الدهن (لتر)', undefined, true)}{inp('oilIntervalH', 'تبديل الدهن كل (ساعة)', 'المعتاد 250', true)}{inp('runHours', 'العداد هسه', undefined, true)}</div>
        <div className="grid2">{inp('ampsCapacity', 'أمبيرات المشتركين (اختياري)', undefined, true)}<Field label="تاريخ التشغيل"><input className="input" type="date" value={f.commissionedOn} onChange={(e) => setF({ ...f, commissionedOn: e.target.value })} /></Field></div>
      </div>
    </Modal>
  )
}

// ═══ الكهرباء: اللوحات والقواطع ═══
function ElectricTab({ can }: { can: Can }) {
  const d = useLoad(() => list<Panel>('/power/panels'), [])
  const ev = useLoad(() => list<BrkEvent>('/power/breaker-events'), [])
  if (d.error) return <ErrorBox error={d.error} />
  if (!d.data) return <Loading />
  const all = d.data.flatMap((p) => p.breakers)
  const count = (st: string) => all.filter((b) => b.state === st).length
  return (
    <div className="stack">
      <div className="stats">
        <Stat label="القواطع" value={all.length} icon="🔌" />
        <Stat label="شغالة" value={count('on')} tone="green" icon="🟢" />
        <Stat label="نازلة" value={count('tripped')} tone={count('tripped') ? 'amber' : 'slate'} icon="⚠️" />
        <Stat label="عاطلة" value={count('faulty')} tone={count('faulty') ? 'red' : 'slate'} icon="⛔" />
        <Stat label="مقفولة LOTO" value={count('locked')} tone="violet" icon="🔒" />
        <Stat label="فصلت أكثر من مرة هالأسبوع" value={all.filter((b) => b.trips7 > 1).length} tone="amber" icon="🔁" />
      </div>
      {!can.manage ? null : <div className="hint">إضافة لوحة أو قاطع: من هنا أو من الـAPI — كل قاطع تفاضلي لازم حساسيته (mA).</div>}
      {d.data.length === 0 ? <Empty title="ماكو لوحات" reason="سجّل لوحات التوزيع وقواطعها حتى تنحسب الفصلات والأعطال وخطط الفحص." icon="🔌" /> : d.data.map((p) => (
        <div key={p.id} className="card">
          <div className="spread"><h3 className="mt-0"><code>{p.code}</code> {p.name}</h3><span className="hint">{p.kindAr} · {p.site}{p.ratedA ? ' · ' + p.ratedA + ' أمبير' : ''}{p.generator ? ' · من ' + p.generator : ''}</span></div>
          {p.breakers.length === 0 ? <Empty bare title="ماكو قواطع" reason="ضيف قواطع اللوحة (النوع والأمبير والأقطاب)." /> : (
            <div className="table-wrap"><table className="table">
              <thead><tr><th>القاطع</th><th>يغذي</th><th>النوع</th><th>الحالة</th><th>فصلات 7 أيام</th><th>آخر فحص</th></tr></thead>
              <tbody>{p.breakers.map((b) => (
                <tr key={b.id}><td><code>{b.code}</code></td><td>{b.label}</td>
                  <td>{b.kindAr} · {b.ratingA}A · {b.poles}P{b.curve ? ' · منحنى ' + b.curve : ''}{b.tripMa ? ' · ' + b.tripMa + 'mA' : ''}</td>
                  <td><span className={'pw-brk ' + b.state}><i />{b.stateAr}</span>{b.openFaults > 0 && <Badge tone="danger">عطل مفتوح</Badge>}</td>
                  <td>{b.trips7 > 0 ? <Badge tone={b.trips7 >= 3 ? 'danger' : 'warn'}>{b.trips7}</Badge> : '—'}</td><td>{fmtDate(b.lastTestOn)}</td></tr>
              ))}</tbody>
            </table></div>
          )}
        </div>
      ))}
      <div className="card">
        <h3 className="mt-0">📜 حركات القواطع</h3>
        {!ev.data ? <Loading /> : ev.data.length === 0 ? <Empty bare title="ماكو حركات" reason="الفني يسجّل كل فصل وإرجاع وقفل من صفحته — 3 فصلات بأسبوع = عطل يفتحه الذكاء." /> : (
          <div className="table-wrap"><table className="table">
            <thead><tr><th>الوقت</th><th>القاطع</th><th>الحركة</th><th>السبب</th><th>التيار</th><th>ملاحظة</th><th>منو</th></tr></thead>
            <tbody>{ev.data.map((x) => (
              <tr key={x.id}><td>{fmtDateTime(x.at)}</td><td>{x.breaker}<div className="hint">{x.panel}</div></td><td><Badge tone={x.kind === 'trip' || x.kind === 'faulty' ? 'warn' : x.kind === 'lockout' ? 'violet' : ''}>{x.kindAr}</Badge></td>
                <td>{x.causeAr || '—'}</td><td>{x.loadA != null ? x.loadA + 'A' : '—'}</td><td>{x.note ?? (x.result ? (x.result === 'pass' ? 'نجح' : 'فشل') : '—')}</td><td className="hint">{x.by}</td></tr>
            ))}</tbody>
          </table></div>
        )}
      </div>
    </div>
  )
}

// ═══ المهام ═══
function TasksTab({ can }: { can: Can }) {
  const [st, setSt] = useState<'active' | 'review' | 'done' | 'all'>('active')
  const d = useLoad(() => list<Task>('/power/tasks?status=' + st), [st])
  const [form, setForm] = useState(false)
  const [open, setOpen] = useState<Task | null>(null)
  return (
    <div className="stack">
      <div className="spread">
        <div className="seg">{([['active', 'الشغالة'], ['review', 'تنتظر المراجعة'], ['done', 'المنتهية'], ['all', 'الكل']] as const).map(([k, v]) => <button key={k} className={st === k ? 'on' : ''} onClick={() => setSt(k)}>{v}</button>)}</div>
        {can.dispatch && <AddButton what="مهمة" onClick={() => setForm(true)} />}
      </div>
      {d.error && <ErrorBox error={d.error} />}
      {!d.data ? <Loading /> : d.data.length === 0 ? <Empty title="ماكو مهام هنا" reason={st === 'active' ? 'كل الشغل خلصان — الذكاء يفتح مهام الخطط لحاله ويوزّعها.' : 'غيّر الفلتر من فوگ.'} icon="🗂️" /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>المهمة</th><th>الجهاز</th><th>الأولوية</th><th>الموعد</th><th>الحالة</th><th>الفني</th><th>التقييم</th><th></th></tr></thead>
          <tbody>{d.data.map((t) => (
            <tr key={t.id}>
              <td><code>{t.code}</code> {t.title}<div className="hint">{t.kindAr}{t.createdByAi && ' · 🤖 فتحها الذكاء'}{t.faultCode && ' · ' + t.faultCode}</div></td>
              <td>{t.target ?? '—'}<div className="hint">{t.site}</div></td>
              <td><Badge tone={PRIO_TONE[t.priority]}>{t.priorityAr}</Badge></td>
              <td>{fmtDateTime(t.dueAt)}{t.overdue && <div><Badge tone="danger">متأخرة</Badge></div>}</td>
              <td><Badge tone={STATUS_TONE[t.status]}>{t.statusAr}</Badge></td>
              <td>{t.assignee ?? <span className="hint">بعدها ما انطت</span>}{t.byAi && t.assignee && <div className="hint">🤖 الذكاء وزّعها</div>}</td>
              <td>{t.aiScore != null ? <b>{t.aiScore}</b> : '—'}</td>
              <td><DetailsButton onClick={() => setOpen(t)} /></td>
            </tr>
          ))}</tbody>
        </table></div>
      )}
      {open && <TaskModal t={open} can={can} onClose={() => setOpen(null)} onDone={() => { setOpen(null); d.reload() }} />}
      {form && <TaskForm onClose={() => setForm(false)} onDone={() => { setForm(false); d.reload() }} />}
    </div>
  )
}

function Timeline({ t }: { t: Task }) {
  const steps: [string, string | null][] = [['انفتحت', t.createdAt], ['انطت', t.assignedAt], ['استلمها', t.acceptedAt], ['وصل الموقع', t.arrivedAt], ['رفع التقرير', t.submittedAt]]
  const now = steps.findIndex((x) => !x[1])
  return (
    <div className="steps" style={{ ['--n' as string]: steps.length }}>
      {steps.map(([k, at], i) => <div key={k} className={'step' + (at ? ' done' : i === now ? ' now' : '')}><i>{at ? '✓' : i + 1}</i>{k}<small>{at ? fmtDateTime(at) : ''}</small></div>)}
    </div>
  )
}

function TaskModal({ t, can, onClose, onDone }: { t: Task; can: Can; onClose: () => void; onDone: () => void }) {
  const staff = useLoad(() => (can.dispatch ? list<{ id: string; name: string; open: number; available: boolean; skills: string[] }>('/power/field-staff') : Promise.resolve([])), [])
  const [to, setTo] = useState('')
  const r = t.aiReason
  const cancel = async () => {
    const reason = await askInput('إلغاء ' + t.code, 'سبب الإلغاء')
    if (reason) run(post('/power/tasks/' + t.id + '/cancel', { reason }), 'انلغت', onDone)
  }
  return (
    <Modal title={t.code + ' — ' + t.title} onClose={onClose} size="lg">
      <div className="stack">
        <div className="row"><Badge tone={STATUS_TONE[t.status]}>{t.statusAr}</Badge><Badge tone={PRIO_TONE[t.priority]}>{t.priorityAr}</Badge><span className="hint">{t.kindAr} · {t.target} · {t.site}</span></div>
        <Timeline t={t} />
        {t.note && <div className="pw-why"><b>ملاحظة المشرف:</b> {t.note}</div>}
        {t.reviewNote && <div className="alert">سبب الإرجاع: {t.reviewNote}</div>}
        {r?.chosen && (
          <div className="card">
            <h3 className="mt-0">🤖 ليش انطت لـ{r.chosen.name}؟</h3>
            <div className="hint">{r.rule} · المهارة المطلوبة: {r.skill || 'أي'} · فحص {r.considered} موظف</div>
            {[r.chosen, ...(r.runnersUp ?? [])].map((c, i) => (
              <div key={c.id} className="mt-2">
                <div className="spread"><b>{i === 0 ? '🥇 ' : '• '}{c.name}</b><span>{num(c.score, 1)} نقطة{!c.skillOk && ' · بلا المهارة'}</span></div>
                <div className="pw-parts">{Object.entries(c.parts).map(([k, v]) => <span key={k}>{k}: {num(v, 1)}</span>)}</div>
                {c.note && <div className="hint">{c.note}</div>}
              </div>
            ))}
          </div>
        )}
        {can.dispatch && !['approved', 'cancelled', 'submitted'].includes(t.status) && (
          <div className="row">
            <select className="input w-sm" value={to} onChange={(e) => setTo(e.target.value)} aria-label="الفني">
              <option value="">— انطيها لـ —</option>
              {(staff.data ?? []).map((x) => <option key={x.id} value={x.id} disabled={!x.available}>{x.name} ({x.open} مفتوحة · {x.skills.map((k) => SKILL_AR[k] ?? k).join('، ')})</option>)}
            </select>
            <button className="btn primary" disabled={!to} onClick={() => run(post('/power/tasks/' + t.id + '/assign', { accountId: to }), 'انطت', onDone)}>انطيها</button>
            <RejectButton onClick={cancel}>✕ إلغاء المهمة</RejectButton>
          </div>
        )}
        {t.reportId && <ReportView id={t.reportId} can={can} onDone={onDone} />}
      </div>
    </Modal>
  )
}

function TaskForm({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const gens = useLoad(() => list<Generator>('/power/generators'), [])
  const panels = useLoad(() => list<Panel>('/power/panels'), [])
  const cls = useLoad(() => list<Checklist>('/power/checklists'), [])
  const [f, setF] = useState({ kind: 'inspection', title: '', target: '', checklistId: '', priority: 'normal', dueAt: '', note: '' })
  const [busy, setBusy] = useState(false)
  const targets: { v: string; label: string; site: string; type: string }[] = [
    ...(gens.data ?? []).map((g) => ({ v: 'generator:' + g.id, label: '⚙️ ' + g.code + ' ' + g.name, site: g.siteId, type: 'generator' })),
    ...(panels.data ?? []).flatMap((p) => [{ v: 'panel:' + p.id, label: '🔲 ' + p.code + ' ' + p.name, site: p.siteId, type: 'panel' }, ...p.breakers.map((b) => ({ v: 'breaker:' + b.id, label: '🔌 ' + b.code + ' ' + b.label, site: p.siteId, type: 'breaker' }))]),
  ]
  const tg = targets.find((x) => x.v === f.target)
  const save = async () => {
    if (!tg) return toast('اختار الجهاز', true)
    setBusy(true)
    const [type, id] = f.target.split(':')
    await run(post('/power/tasks', {
      kind: f.kind, title: f.title, siteId: tg.site, generatorId: type === 'generator' ? id : '', panelId: type === 'panel' ? id : '', breakerId: type === 'breaker' ? id : '',
      checklistId: f.checklistId, priority: f.priority, dueAt: f.dueAt ? new Date(f.dueAt + ':00+03:00').toISOString() : '', note: f.note,
    }), 'انفتحت المهمة — الذكاء يوزّعها', onDone)
    setBusy(false)
  }
  return (
    <Modal title="مهمة جديدة" onClose={onClose} size="lg" footer={<><SaveButton busy={busy} onClick={save} type="button" /><CancelButton onClick={onClose} /></>}>
      <div className="stack">
        <div className="grid2">
          <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => setF({ ...f, kind: e.target.value })}>{Object.entries({ inspection: 'إدامة وفحص', maintenance: 'صيانة', repair: 'تصليح', reading: 'قراءة', fuel: 'وقود' }).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
          <Field label="الأولوية"><select className="input" value={f.priority} onChange={(e) => setF({ ...f, priority: e.target.value })}>{Object.entries({ urgent: 'عاجلة', high: 'عالية', normal: 'عادية', low: 'واطية' }).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        </div>
        <Field label="العنوان"><input className="input" value={f.title} onChange={(e) => setF({ ...f, title: e.target.value })} /></Field>
        <Field label="الجهاز"><select className="input" value={f.target} onChange={(e) => setF({ ...f, target: e.target.value, checklistId: '' })}><option value="">—</option>{targets.map((x) => <option key={x.v} value={x.v}>{x.label}</option>)}</select></Field>
        <Field label="قائمة الفحص" hint="البنود وطريقة الفحص اللي يمشي عليها الفني"><select className="input" value={f.checklistId} onChange={(e) => setF({ ...f, checklistId: e.target.value })}>
          <option value="">بلا قائمة (ملاحظات وصور)</option>{(cls.data ?? []).filter((c) => c.active && (!tg || c.target === tg.type)).map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}</select></Field>
        <Field label="الموعد" hint="فاضي = خلال 24 ساعة"><input className="input" type="datetime-local" value={f.dueAt} onChange={(e) => setF({ ...f, dueAt: e.target.value })} /></Field>
        <Field label="ملاحظة للفني"><textarea className="input" rows={2} value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} /></Field>
        <div className="hint">🤖 الذكاء يوزّعها على الأنسب (المهارة، الحمل، الجودة، الالتزام، العدالة، معرفة الموقع) ويكتب ليش.</div>
      </div>
    </Modal>
  )
}

// ═══ التقارير ═══
function ReportsTab({ can }: { can: Can }) {
  const [pending, setPending] = useState(true)
  const d = useLoad(() => list<Report>('/power/reports' + (pending ? '?pending=1' : '')), [pending])
  const [open, setOpen] = useState<string | null>(null)
  return (
    <div className="stack">
      <div className="seg"><button className={pending ? 'on' : ''} onClick={() => setPending(true)}>تنتظر المراجعة</button><button className={!pending ? 'on' : ''} onClick={() => setPending(false)}>كل التقارير</button></div>
      {d.error && <ErrorBox error={d.error} />}
      {!d.data ? <Loading /> : d.data.length === 0 ? <Empty title={pending ? 'ماكو تقارير تنتظر' : 'ماكو تقارير'} reason={pending ? 'كل التقارير انراجعت — الجديدة تطلع هنا ويا تقييم الذكاء.' : 'التقارير تنرفع من صفحة الفني بالموقع.'} icon="📝" /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>المهمة</th><th>الفني</th><th>الوقت</th><th>بالموقع</th><th>تقييم الذكاء</th><th>الملاحظات</th><th>القرار</th><th></th></tr></thead>
          <tbody>{d.data.map((r) => (
            <tr key={r.id}>
              <td><code>{r.taskCode}</code> {r.taskTitle}</td><td>{r.by}</td><td>{fmtDateTime(r.submittedAt)}</td><td>{r.minutesOnSite != null ? r.minutesOnSite + ' د' : '—'}</td>
              <td><b>{r.aiScore}</b> <Badge tone={r.aiGrade === 'excellent' ? 'ok' : r.aiGrade === 'good' ? 'info' : r.aiGrade === 'fair' ? 'warn' : 'danger'}>{GRADE_AR[r.aiGrade]}</Badge></td>
              <td>{r.flags.length ? r.flags.map((x) => <Badge key={x} tone="warn">{x}</Badge>) : <span className="hint">—</span>}</td>
              <td>{r.decision ? <Badge tone={r.decision === 'approved' ? 'ok' : 'danger'}>{r.decision === 'approved' ? 'انقبل' : 'ترجّع'}</Badge> : <Badge tone="warn">ينتظر</Badge>}</td>
              <td><DetailsButton onClick={() => setOpen(r.id)} /></td>
            </tr>
          ))}</tbody>
        </table></div>
      )}
      {open && <Modal title="التقرير" onClose={() => setOpen(null)} size="lg"><ReportView id={open} can={can} onDone={() => { setOpen(null); d.reload() }} /></Modal>}
    </div>
  )
}

function Findings({ list: fs }: { list: Finding[] }) {
  return <div>{fs.map((f, i) => <div key={i} className={'pw-find ' + f.level}><span aria-hidden>{f.level === 'ok' ? '✓' : f.level === 'warn' ? '⚠' : '✕'}</span><span><b>{AREA_AR[f.area] ?? f.area}:</b> {f.text}{f.points ? ' (−' + f.points + ')' : ''}</span></div>)}</div>
}

export function ReportView({ id, can, onDone, filesBase = '/api/v1/power/files/' }: { id: string; can?: Can; onDone?: () => void; filesBase?: string }) {
  const d = useLoad(() => list<Report>('/power/reports?id=' + id).then((x) => x[0]), [id])
  const r = d.data
  const [busy, setBusy] = useState(false)
  const decide = async (decision: 'approved' | 'returned') => {
    let note = ''
    if (decision === 'returned') {
      const v = await askInput('إرجاع التقرير', 'ليش؟ (الفني يشوفه)')
      if (!v) return
      note = v
    }
    setBusy(true)
    await run(post('/power/reports/' + id + '/review', { decision, note }), decision === 'approved' ? 'انقبل' : 'ترجّع للفني', onDone)
    setBusy(false)
  }
  const approveWith = async () => {
    const v = await askNumber('قبول بدرجة غير', 'الدرجة النهائية (0–100)', { min: 0, max: 100, integer: true })
    if (v == null) return
    setBusy(true)
    await run(post('/power/reports/' + id + '/review', { decision: 'approved', finalScore: v }), 'انقبل', onDone)
    setBusy(false)
  }
  if (d.error) return <ErrorBox error={d.error} />
  if (!r) return <Loading />
  const photosFor = (code: string | null) => r.photos.filter((p) => p.itemCode === code)
  return (
    <div className="stack">
      <div className="score-hero">
        <div className={'pw-score ' + GRADE_CLASS[r.aiGrade]}>{r.finalScore ?? r.aiScore}</div>
        <div>
          <b>{r.taskCode} · {r.by}</b>
          <div className="hint">{r.checklist ?? 'تقرير'} · انرفع {fmtDateTime(r.submittedAt)} · {r.minutesOnSite != null ? r.minutesOnSite + ' دقيقة بالموقع' : ''}{r.runHours != null && ' · العداد ' + num(r.runHours, 1)}</div>
          <div className="row">{r.flags.map((x) => <Badge key={x} tone="warn">{x}</Badge>)}{mapLink(r.lat, r.lng) && <a href={mapLink(r.lat, r.lng)!} target="_blank" rel="noreferrer">📍 مكان الرفع</a>}</div>
        </div>
      </div>
      <div className="card"><h3 className="mt-0">🧮 تقييم الذكاء — {GRADE_AR[r.aiGrade]} ({r.aiScore}/100)</h3><Findings list={r.findings} /></div>
      {r.repair && <div className="card"><h3 className="mt-0">🛠️ التصليح — {r.repair.fixed ? '✅ انحل' : '⏳ ما انحل بعد'}</h3><dl className="facts"><dt>السبب الجذري</dt><dd>{r.repair.rootCause || '—'}</dd><dt>شنو انسوّى</dt><dd>{r.repair.resolution || '—'}</dd></dl></div>}
      {r.items && r.items.length > 0 && (
        <div className="checklist">
          {r.items.map((it) => {
            const a = r.answers[it.code]
            const bad = a && ((it.type === 'check' && a.ok === false) || (it.type === 'number' && a.value != null && ((it.min != null && a.value < it.min) || (it.max != null && a.value > it.max))))
            return (
              <div key={it.code} className={bad ? 'short' : ''}>
                <div><b>{it.label}</b>{it.critical && <span className="hint"> · حرج</span>}{a?.note && <div className="hint">📝 {a.note}</div>}
                  {photosFor(it.code).length > 0 && <div className="pw-photos">{photosFor(it.code).map((p) => <a key={p.fileId} href={filesBase + p.fileId} target="_blank" rel="noreferrer"><img src={filesBase + p.fileId} alt={'صورة ' + it.label} loading="lazy" /></a>)}</div>}</div>
                <div>{!a ? <Badge tone="danger">ما انجاوب</Badge> : it.type === 'check' ? <Badge tone={a.ok ? 'ok' : 'danger'}>{a.ok ? 'سليم' : 'مو سليم'}</Badge> : it.type === 'number' ? <b>{num(a.value, 1)} {it.unit}</b> : <span>{a.text || '—'}</span>}</div>
              </div>
            )
          })}
        </div>
      )}
      {r.notes && <div className="pw-why"><b>ملاحظات الفني:</b> {r.notes}</div>}
      {photosFor(null).length > 0 && <div><h3>📷 الصور</h3><div className="pw-photos">{photosFor(null).map((p, i) => <a key={p.fileId} href={filesBase + p.fileId} target="_blank" rel="noreferrer"><img src={filesBase + p.fileId} alt={'صورة ' + (i + 1)} loading="lazy" /></a>)}</div></div>}
      {r.decision ? (
        <div className={r.decision === 'approved' ? 'pw-why' : 'alert'}>{r.decision === 'approved' ? '✓ انقبل' : '↩ ترجّع'} — {r.decidedBy}{r.decisionNote && ': ' + r.decisionNote}{r.finalScore != null && ' · الدرجة ' + r.finalScore}</div>
      ) : can?.dispatch && (
        <div className="row">
          <ApproveButton disabled={busy} onClick={() => decide('approved')}>✓ قبول بتقييم الذكاء</ApproveButton>
          <button className="btn" disabled={busy} onClick={approveWith}>قبول بدرجة غير</button>
          <WarnButton disabled={busy} onClick={() => decide('returned')}>↩ إرجاع للفني</WarnButton>
        </div>
      )}
    </div>
  )
}

// ═══ الأعطال ═══
function FaultList({ list: fs, can, onDone }: { list: Fault[]; can?: Can; onDone?: () => void }) {
  const [open, setOpen] = useState<Fault | null>(null)
  return (
    <>
      <div className="table-wrap"><table className="table">
        <thead><tr><th>العطل</th><th>الجهاز</th><th>الفئة</th><th>الشدة</th><th>الجهاز يشتغل؟</th><th>الحالة</th><th>التصليح</th><th></th></tr></thead>
        <tbody>{fs.map((f) => (
          <tr key={f.id}>
            <td><code>{f.code}</code> {f.description.slice(0, 70)}{f.description.length > 70 && '…'}<div className="hint">{fmtDateTime(f.reportedAt)} · {f.source === 'staff' ? '👤 ' + (f.reporter ?? '') : f.source === 'report' ? '📝 من تقرير' : f.source === 'breaker' ? '🔌 من القاطع' : '🤖 الذكاء'}</div></td>
            <td>{f.target}<div className="hint">{f.site}</div></td>
            <td>{f.category}<div className="hint">{f.natureAr}</div></td>
            <td><Badge tone={SEV_TONE[f.severity]}>{f.severityAr}</Badge></td>
            <td><Badge tone={f.equipmentState === 'down' ? 'danger' : f.equipmentState === 'partial' ? 'warn' : 'ok'}>{f.equipmentStateAr}</Badge></td>
            <td><Badge tone={STATUS_TONE[f.status]}>{f.statusAr}</Badge>{f.downtimeMin != null && <div className="hint">توقف {num(f.downtimeMin / 60, 1)} ساعة</div>}</td>
            <td>{f.task ? <><code>{f.task}</code> {f.assignee}</> : '—'}{f.repairCost > 0 && <div className="hint">{iqd(f.repairCost)}{f.contractor && ' · ' + f.contractor}</div>}</td>
            <td><DetailsButton onClick={() => setOpen(f)} /></td>
          </tr>
        ))}</tbody>
      </table></div>
      {open && <FaultModal f={open} can={can} onClose={() => setOpen(null)} onDone={() => { setOpen(null); onDone?.() }} />}
    </>
  )
}

function FaultModal({ f, can, onClose, onDone }: { f: Fault; can?: Can; onClose: () => void; onDone: () => void }) {
  const sups = useLoad(() => (can?.dispatch ? list<Supplier>('/power/suppliers') : Promise.resolve([])), [])
  const [res, setRes] = useState({ rootCause: '', resolution: '', repairCost: '', contractorId: '' })
  const [busy, setBusy] = useState(false)
  const set = async (status: string, body: object = {}) => {
    setBusy(true)
    await run(post('/power/faults/' + f.id + '/status', { status, ...body }), 'تحدث العطل', onDone)
    setBusy(false)
  }
  return (
    <Modal title={f.code + ' — ' + f.category} onClose={onClose} size="lg">
      <div className="stack">
        <div className="row"><Badge tone={SEV_TONE[f.severity]}>{f.severityAr}</Badge><Badge tone={STATUS_TONE[f.status]}>{f.statusAr}</Badge><Badge>{f.natureAr}</Badge><Badge tone={f.equipmentState === 'down' ? 'danger' : 'warn'}>{f.equipmentStateAr}</Badge></div>
        <p>{f.description}</p>
        <dl className="facts">
          <dt>الجهاز</dt><dd>{f.target} · {f.site}</dd>
          <dt>المصدر</dt><dd>{f.reporter ?? '🤖 الذكاء'} · {fmtDateTime(f.reportedAt)}</dd>
          {f.rootCause && <><dt>السبب الجذري</dt><dd>{f.rootCause}</dd></>}
          {f.resolution && <><dt>الحل</dt><dd>{f.resolution}</dd></>}
          {f.repairCost > 0 && <><dt>الكلفة</dt><dd>{iqd(f.repairCost)} {f.contractor && '· ' + f.contractor}</dd></>}
          {f.task && <><dt>مهمة التصليح</dt><dd><code>{f.task}</code> · {f.assignee}</dd></>}
        </dl>
        {f.photos.length > 0 && <div className="pw-photos">{f.photos.map((p, i) => <a key={p} href={'/api/v1/power/files/' + p} target="_blank" rel="noreferrer"><img src={'/api/v1/power/files/' + p} alt={'صورة العطل ' + (i + 1)} loading="lazy" /></a>)}</div>}
        {can?.dispatch && f.status === 'open' && <button className="btn" disabled={busy} onClick={() => set('in_progress')}>🔧 قيد التصليح</button>}
        {can?.dispatch && (f.status === 'open' || f.status === 'in_progress') && (
          <div className="card stack">
            <h3 className="mt-0">✅ انحل</h3>
            <Field label="السبب الجذري"><input className="input" value={res.rootCause} onChange={(e) => setRes({ ...res, rootCause: e.target.value })} /></Field>
            <Field label="شنو انسوّى (إجباري)"><textarea className="input" rows={2} value={res.resolution} onChange={(e) => setRes({ ...res, resolution: e.target.value })} /></Field>
            <div className="grid2">
              <Field label="الكلفة (دينار)"><input className="input" inputMode="numeric" dir="ltr" value={res.repairCost} onChange={(e) => setRes({ ...res, repairCost: e.target.value.replace(/[^\d]/g, '') })} /></Field>
              <Field label="الفني المصلّح (مقاول)"><select className="input" value={res.contractorId} onChange={(e) => setRes({ ...res, contractorId: e.target.value })}><option value="">— كادرنا —</option>{(sups.data ?? []).filter((x) => x.kind === 'contractor').map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}</select></Field>
            </div>
            <SaveButton busy={busy} type="button" onClick={() => set('resolved', { rootCause: res.rootCause, resolution: res.resolution, repairCost: Number(res.repairCost || 0), contractorId: res.contractorId })}>✅ انحل</SaveButton>
          </div>
        )}
        {can?.dispatch && f.status === 'resolved' && <ApproveButton disabled={busy} onClick={() => set('closed')}>✓ تأكدت — سكّر العطل</ApproveButton>}
      </div>
    </Modal>
  )
}

function FaultsTab({ can }: { can: Can }) {
  const [open, setOpen] = useState(true)
  const d = useLoad(() => list<Fault>('/power/faults' + (open ? '?open=1' : '')), [open])
  const all = d.data ?? []
  return (
    <div className="stack">
      <div className="seg"><button className={open ? 'on' : ''} onClick={() => setOpen(true)}>المفتوحة</button><button className={!open ? 'on' : ''} onClick={() => setOpen(false)}>كل الأعطال</button></div>
      {d.error && <ErrorBox error={d.error} />}
      {!d.data ? <Loading /> : all.length === 0 ? <Empty title={open ? 'ماكو أعطال مفتوحة' : 'ماكو أعطال'} reason="الأعطال تنفتح من الفني، أو من بند حرج فشل بالتقرير، أو من القاطع (3 فصلات بأسبوع أو قصر/تسريب)." icon="✅" /> : (
        <>
          <div className="stats">
            <Stat label="مولدات" value={all.filter((f) => f.domain === 'generator').length} tone="amber" icon="⚙️" />
            <Stat label="كهرباء" value={all.filter((f) => f.domain === 'electric').length} tone="blue" icon="🔌" />
            <Stat label="حرجة" value={all.filter((f) => f.severity === 'critical').length} tone="red" icon="🚨" />
            <Stat label="الجهاز ما يشتغل" value={all.filter((f) => f.equipmentState === 'down').length} tone="red" icon="⛔" />
            <Stat label="فتحها الذكاء" value={all.filter((f) => f.source !== 'staff').length} tone="violet" icon="🤖" />
          </div>
          <FaultList list={all} can={can} onDone={d.reload} />
        </>
      )}
    </div>
  )
}

// ═══ الوقود والدهن ═══
function FuelTab({ can }: { can: Can }) {
  const [days, setDays] = useState(30)
  const d = useLoad(() => list<FuelLog>('/power/fuel?days=' + days), [days])
  const all = (d.data ?? []).filter((x) => !x.voidReason)
  const fuel = all.filter((x) => x.kind === 'fuel')
  const voidIt = async (x: FuelLog) => {
    const reason = await askInput('إلغاء السجل', 'ليش؟ (السجل يبقى مشطوب)')
    if (reason) run(post('/power/void/fuel/' + x.id, { reason }), 'انلغى', d.reload)
  }
  return (
    <div className="stack">
      <div className="seg">{[7, 30, 90].map((n) => <button key={n} className={days === n ? 'on' : ''} onClick={() => setDays(n)}>{n} يوم</button>)}</div>
      <div className="stats">
        <Stat label="لترات الوقود" value={num(fuel.reduce((a, x) => a + x.liters, 0))} tone="amber" icon="⛽" />
        <Stat label="كلفة الوقود" value={iqd(fuel.reduce((a, x) => a + x.cost, 0))} tone="slate" icon="💵" />
        <Stat label="تبديل دهن" value={all.filter((x) => x.kind === 'oil_change').length} tone="blue" icon="🛢️" />
        <Stat label="استهلاك غير طبيعي" value={all.filter((x) => x.anomaly).length} tone={all.some((x) => x.anomaly) ? 'red' : 'green'} icon="🚨" hint="أكثر من 1.3× المصنع أو المعدل" />
      </div>
      {d.error && <ErrorBox error={d.error} />}
      {!d.data ? <Loading /> : d.data.length === 0 ? <Empty title="ماكو سجلات" reason="الفني يسجّل كل تعبئة بالعداد والوصل — منها ينحسب الاستهلاك لتر/ساعة ويتكشف الغريب." icon="⛽" /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>اليوم</th><th>المولدة</th><th>النوع</th><th>لتر</th><th>المبلغ</th><th>المورد · الوصل</th><th>العداد</th><th>منو</th>{can.dispatch && <th></th>}</tr></thead>
          <tbody>{d.data.map((x) => (
            <tr key={x.id} className={x.voidReason ? 'inactive' : ''}>
              <td>{fmtDate(x.onDay)}</td><td>{x.generator}</td><td>{x.kindAr}{x.anomaly && <div><Badge tone="danger">🚨 {x.anomaly}</Badge></div>}{x.voidReason && <div className="hint">ملغي: {x.voidReason}</div>}</td>
              <td>{num(x.liters)}</td><td>{iqd(x.cost)}</td><td>{x.supplier ?? '—'}<div className="hint">{x.receiptNo}</div></td><td>{num(x.runHours, 1)}</td><td className="hint">{x.by}</td>
              {can.dispatch && <td>{!x.voidReason && <RejectButton sm onClick={() => voidIt(x)}>✕ إلغاء</RejectButton>}</td>}
            </tr>
          ))}</tbody>
        </table></div>
      )}
    </div>
  )
}

// ═══ الإدامة والصيانة ═══
function PlanTable({ list: ps, onStop }: { list: Plan[]; onStop?: (p: Plan) => void }) {
  return (
    <div className="table-wrap"><table className="table">
      <thead><tr><th>الخطة</th><th>الجهاز</th><th>كل</th><th>آخر مرة</th><th>الموعد الجاي</th><th>مهمة مفتوحة</th>{onStop && <th></th>}</tr></thead>
      <tbody>{ps.map((p) => (
        <tr key={p.id}>
          <td>{p.title}<div className="hint">{p.checklist}</div></td><td>{p.target}<div className="hint">{p.site}</div></td>
          <td>{[p.everyDays && p.everyDays + ' يوم', p.everyHours && p.everyHours + ' ساعة تشغيل'].filter(Boolean).join(' أو ')}</td>
          <td>{fmtDateTime(p.lastDoneAt)}</td>
          <td>{p.everyHours && p.hoursLeft != null ? <span>{p.hoursLeft <= 0 ? <Badge tone="danger">فايتة {num(-p.hoursLeft)} س</Badge> : 'بعد ' + num(p.hoursLeft) + ' ساعة'}</span> : fmtDate(p.nextDueOn)}{p.overdue && <Badge tone="danger">فايتة</Badge>}</td>
          <td>{p.openTask ? <code>{p.openTask}</code> : '—'}</td>
          {onStop && <td><RejectButton sm onClick={() => onStop(p)}>⏹ إيقاف</RejectButton></td>}
        </tr>
      ))}</tbody>
    </table></div>
  )
}

function MaintTab({ can }: { can: Can }) {
  const plans = useLoad(() => list<Plan>('/power/plans'), [])
  const cls = useLoad(() => list<Checklist>('/power/checklists'), [])
  const [show, setShow] = useState<Checklist | null>(null)
  const [form, setForm] = useState(false)
  const stop = async (p: Plan) => {
    const reason = await askInput('إيقاف الخطة', 'ليش؟')
    if (reason) run(post('/power/plans/' + p.id + '/stop', { reason }), 'توقفت', plans.reload)
  }
  return (
    <div className="stack">
      <div className="card">
        <div className="spread"><h3 className="mt-0">🗓️ خطط الإدامة والصيانة</h3>{can.manage && <AddButton what="خطة" onClick={() => setForm(true)} />}</div>
        <p className="hint">كل خطة = قائمة فحص على جهاز، كل كم يوم و/أو كل كم ساعة تشغيل. الذكاء يفتح المهمة بموعدها (مرة وحدة بالدورة) ويوزّعها.</p>
        {!plans.data ? <Loading /> : plans.data.length === 0 ? <Empty bare title="ماكو خطط" reason="ابدي بالفحص اليومي لمولدات الأحياء، الأسبوعي للكل، والصيانة كل 250 ساعة." /> : <PlanTable list={plans.data} onStop={can.manage ? stop : undefined} />}
      </div>
      <div className="card">
        <h3 className="mt-0">📋 قوائم الفحص (نقاط الإدامة وطريقة الفحص)</h3>
        {!cls.data ? <Loading /> : (
          <div className="grid2">
            {cls.data.map((c) => (
              <button key={c.id} type="button" className="tile" onClick={() => setShow(c)}>
                <span>{c.target === 'generator' ? '⚙️' : c.target === 'breaker' ? '🔌' : '🔲'} {c.name}</span>
                <span className="hint">{c.items.length} بند · {c.items.filter((i) => i.critical).length} حرج · {c.minPhotos} صورة · {c.minMinutes} دقيقة · {c.plans} خطة</span>
                {c.reference && <span className="hint">📚 {c.reference}</span>}
              </button>
            ))}
          </div>
        )}
      </div>
      {show && (
        <Modal title={show.name} onClose={() => setShow(null)} size="lg">
          <p className="hint">{show.reference} · أقل شي {show.minPhotos} صورة و{show.minMinutes} دقيقة بالموقع</p>
          <div className="card" style={{ padding: 0 }}>
            {show.items.map((it, i) => (
              <div key={it.code} className="pw-item">
                <b>{i + 1}. {it.label} {it.critical && <span className="pw-crit">⚠ حرج — فشله يفتح عطل</span>}</b>
                <span className="hint">{it.type === 'check' ? 'سليم / مو سليم' : it.type === 'number' ? 'رقم' + (it.unit ? ' (' + it.unit + ')' : '') + (it.min != null || it.max != null ? ' · ' + (it.min ?? '') + '–' + (it.max ?? '') : '') : 'نص'}</span>
                <div className="pw-method">🔍 طريقة الفحص: {it.method}</div>
              </div>
            ))}
          </div>
        </Modal>
      )}
      {form && <PlanForm checklists={cls.data ?? []} onClose={() => setForm(false)} onDone={() => { setForm(false); plans.reload() }} />}
    </div>
  )
}

function PlanForm({ checklists, onClose, onDone }: { checklists: Checklist[]; onClose: () => void; onDone: () => void }) {
  const gens = useLoad(() => list<Generator>('/power/generators'), [])
  const panels = useLoad(() => list<Panel>('/power/panels'), [])
  const [f, setF] = useState({ title: '', checklistId: '', target: '', everyDays: '', everyHours: '', priority: 'normal', leadDays: '0', firstDue: '' })
  const [busy, setBusy] = useState(false)
  const cl = checklists.find((c) => c.id === f.checklistId)
  const targets = cl?.target === 'generator' ? (gens.data ?? []).map((g) => ({ id: g.id, label: g.code + ' ' + g.name }))
    : cl?.target === 'panel' ? (panels.data ?? []).map((p) => ({ id: p.id, label: p.code + ' ' + p.name }))
      : cl?.target === 'breaker' ? (panels.data ?? []).flatMap((p) => p.breakers.map((b) => ({ id: b.id, label: b.code + ' ' + b.label + ' (' + p.name + ')' }))) : []
  const save = async () => {
    setBusy(true)
    const n = (v: string) => (v.trim() ? Number(v) : null)
    await run(post('/power/plans', { title: f.title, checklistId: f.checklistId, targetType: cl?.target ?? '', targetId: f.target, everyDays: n(f.everyDays), everyHours: n(f.everyHours), priority: f.priority, leadDays: Number(f.leadDays || 0), firstDue: f.firstDue }), 'انضافت الخطة', onDone)
    setBusy(false)
  }
  return (
    <Modal title="خطة إدامة/صيانة" onClose={onClose} footer={<><SaveButton busy={busy} onClick={save} type="button" /><CancelButton onClick={onClose} /></>}>
      <div className="stack">
        <Field label="القائمة"><select className="input" value={f.checklistId} onChange={(e) => setF({ ...f, checklistId: e.target.value, target: '', title: f.title || (checklists.find((c) => c.id === e.target.value)?.name ?? '') })}><option value="">—</option>{checklists.filter((c) => c.active).map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}</select></Field>
        <Field label="الجهاز"><select className="input" value={f.target} onChange={(e) => setF({ ...f, target: e.target.value })} disabled={!cl}><option value="">—</option>{targets.map((t) => <option key={t.id} value={t.id}>{t.label}</option>)}</select></Field>
        <Field label="العنوان"><input className="input" value={f.title} onChange={(e) => setF({ ...f, title: e.target.value })} /></Field>
        <div className="grid2">
          <Field label="كل كم يوم"><input className="input" inputMode="numeric" dir="ltr" value={f.everyDays} onChange={(e) => setF({ ...f, everyDays: e.target.value.replace(/[^\d]/g, '') })} /></Field>
          <Field label="أو كل كم ساعة تشغيل"><input className="input" inputMode="numeric" dir="ltr" value={f.everyHours} onChange={(e) => setF({ ...f, everyHours: e.target.value.replace(/[^\d]/g, '') })} /></Field>
        </div>
        <div className="grid2">
          <Field label="الأولوية"><select className="input" value={f.priority} onChange={(e) => setF({ ...f, priority: e.target.value })}>{Object.entries({ urgent: 'عاجلة', high: 'عالية', normal: 'عادية', low: 'واطية' }).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
          <Field label="أول موعد"><input className="input" type="date" value={f.firstDue} onChange={(e) => setF({ ...f, firstDue: e.target.value })} /></Field>
        </div>
      </div>
    </Modal>
  )
}

// ═══ التوريد ═══
function SupplyTab({ can }: { can: Can }) {
  const sups = useLoad(() => list<Supplier>('/power/suppliers'), [])
  const parts = useLoad(() => list<Part>('/power/parts'), [])
  const orders = useLoad(() => list<Order>('/power/orders'), [])
  const [sub, setSub] = useState<'orders' | 'parts' | 'suppliers'>('orders')
  const [form, setForm] = useState<'' | 'supplier' | 'order'>('')
  const step = async (o: Order, st: 'ordered' | 'received' | 'cancelled') => {
    if (st === 'received') {
      const q = await askNumber('استلام ' + o.code, 'تقييم الجودة (1–5)', { min: 1, max: 5, integer: true })
      if (q == null) return
      return run(post('/power/orders/' + o.id + '/step', { step: st, quality: q }), 'استلمنا — المخزن زاد', orders.reload)
    }
    if (st === 'cancelled') {
      const reason = await askInput('إلغاء ' + o.code, 'ليش؟')
      if (!reason) return
      return run(post('/power/orders/' + o.id + '/step', { step: st, reason }), 'انلغى', orders.reload)
    }
    run(post('/power/orders/' + o.id + '/step', { step: st }), 'انطلب من المورد', orders.reload)
  }
  return (
    <div className="stack">
      <div className="spread">
        <div className="seg">{([['orders', '🧾 الطلبات'], ['parts', '📦 القطع والمخزن'], ['suppliers', '🏭 الموردين والفنيين']] as const).map(([k, v]) => <button key={k} className={sub === k ? 'on' : ''} onClick={() => setSub(k)}>{v}</button>)}</div>
        {can.supply && <div className="row"><AddButton what="طلب" onClick={() => setForm('order')} /><button className="btn" onClick={() => setForm('supplier')}>+ مورد</button></div>}
      </div>
      {sub === 'orders' && (!orders.data ? <Loading /> : orders.data.length === 0 ? <Empty title="ماكو طلبات" reason="طلب قطع أو وقود أو شغل مقاول — الاستلام يزيد المخزن ويقيّم المورد." icon="🧾" /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>الطلب</th><th>المورد</th><th>الأسطر</th><th>المجموع</th><th>نحتاجه بـ</th><th>الحالة</th>{can.supply && <th></th>}</tr></thead>
          <tbody>{orders.data.map((o) => (
            <tr key={o.id}>
              <td><code>{o.code}</code> {o.title}<div className="hint">{o.kindAr}{o.generator && ' · ' + o.generator}{o.fault && ' · ' + o.fault} · {o.requestedBy}</div></td>
              <td>{o.supplier}</td><td className="hint">{o.lines.map((l) => l.name + ' × ' + num(l.qty)).join('، ')}</td><td>{iqd(o.total)}</td>
              <td>{fmtDate(o.neededBy)}{o.late && <div><Badge tone="danger">متأخر</Badge></div>}</td>
              <td><Badge tone={STATUS_TONE[o.status]}>{o.statusAr}</Badge>{o.quality != null && <div className="hint">جودة {o.quality}/5 · {num(o.leadDays, 1)} يوم</div>}</td>
              {can.supply && <td className="row">{o.status === 'requested' && <button className="btn soft sm" onClick={() => step(o, 'ordered')}>انطلب</button>}
                {(o.status === 'requested' || o.status === 'ordered') && <><ApproveButton sm onClick={() => step(o, 'received')}>✓ استلمنا</ApproveButton><RejectButton sm onClick={() => step(o, 'cancelled')}>✕ إلغاء</RejectButton></>}</td>}
            </tr>
          ))}</tbody>
        </table></div>
      ))}
      {sub === 'parts' && (!parts.data ? <Loading /> : parts.data.length === 0 ? <Empty title="ماكو قطع" reason="سجّل الفلاتر والدهن والبطاريات والقواطع الاحتياط ويا أقل كمية — النقص ينبّه لحاله." icon="📦" /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>القطعة</th><th>الفئة</th><th>الكمية</th><th>أقل كمية</th><th>صرف 90 يوم</th><th>آخر سعر</th></tr></thead>
          <tbody>{parts.data.map((p) => (
            <tr key={p.id}><td><code>{p.code}</code> {p.name}<div className="hint" dir="ltr">{p.partNo}</div></td><td>{p.categoryAr}</td>
              <td><b>{num(p.qty, 1)}</b> {p.unit}{p.low && <div><Badge tone="danger">ناقص</Badge></div>}</td><td>{num(p.minQty)}</td><td>{num(p.used90, 1)}</td><td>{iqd(p.lastCost)}</td></tr>
          ))}</tbody>
        </table></div>
      ))}
      {sub === 'suppliers' && (!sups.data ? <Loading /> : sups.data.length === 0 ? <Empty title="ماكو موردين" reason="موردين القطع والوقود، والفنيين المصلحين (مقاولين) — ويا تخصصاتهم." icon="🏭" /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>المورد</th><th>النوع</th><th>التخصص</th><th>التقييم</th><th>بالموعد</th><th>مدة التوريد</th><th>الجودة</th><th>الصرف</th></tr></thead>
          <tbody>{sups.data.map((x) => (
            <tr key={x.id}><td><code>{x.code}</code> {x.name}<div className="hint">{x.contactName} <span dir="ltr">{x.phone}</span> · {x.area}</div></td><td>{x.kindAr}</td>
              <td className="hint">{x.specialties.join('، ')}</td><td>{x.score != null ? <Badge tone={x.score >= 80 ? 'ok' : x.score >= 60 ? 'warn' : 'danger'}>{x.score}</Badge> : '—'}</td>
              <td>{pct(x.onTimePct)}</td><td>{x.avgLeadDays != null ? num(x.avgLeadDays, 1) + ' يوم' : '—'}</td><td>{x.quality != null ? num(x.quality, 1) + '/5' : '—'}{x.jobs > 0 && <div className="hint">{x.jobs} تصليح</div>}</td><td>{iqd(x.spent)}</td></tr>
          ))}</tbody>
        </table></div>
      ))}
      {form === 'supplier' && <SupplierForm onClose={() => setForm('')} onDone={() => { setForm(''); sups.reload() }} />}
      {form === 'order' && <OrderForm sups={sups.data ?? []} parts={parts.data ?? []} onClose={() => setForm('')} onDone={() => { setForm(''); orders.reload() }} />}
    </div>
  )
}

function SupplierForm({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ kind: 'parts', name: '', contactName: '', phone: '', area: '', specialties: '' })
  const [busy, setBusy] = useState(false)
  const save = async () => {
    setBusy(true)
    await run(post('/power/suppliers', { ...f, specialties: f.specialties.split(/[،,]/).map((x) => x.trim()).filter(Boolean) }), 'انضاف المورد', onDone)
    setBusy(false)
  }
  return (
    <Modal title="مورد جديد" onClose={onClose} footer={<><SaveButton busy={busy} onClick={save} type="button" /><CancelButton onClick={onClose} /></>}>
      <div className="stack">
        <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => setF({ ...f, kind: e.target.value })}><option value="parts">مورد قطع ومواد</option><option value="fuel">مورد وقود</option><option value="contractor">فني مصلّح (مقاول)</option></select></Field>
        <Field label="الاسم"><input className="input" value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} /></Field>
        <div className="grid2">
          <Field label="المسؤول"><input className="input" value={f.contactName} onChange={(e) => setF({ ...f, contactName: e.target.value })} /></Field>
          <Field label="الهاتف"><input className="input" dir="ltr" placeholder="07xxxxxxxxx" value={f.phone} onChange={(e) => setF({ ...f, phone: e.target.value })} /></Field>
        </div>
        <Field label="المنطقة"><input className="input" value={f.area} onChange={(e) => setF({ ...f, area: e.target.value })} /></Field>
        <Field label="التخصصات" hint="افصل بفارزة: فلاتر، بطاريات، محركات ديزل…"><input className="input" value={f.specialties} onChange={(e) => setF({ ...f, specialties: e.target.value })} /></Field>
      </div>
    </Modal>
  )
}

function OrderForm({ sups, parts, onClose, onDone }: { sups: Supplier[]; parts: Part[]; onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ supplierId: '', kind: 'parts', title: '', neededBy: '', note: '' })
  const [lines, setLines] = useState<{ partId: string; name: string; qty: string; unitCost: string }[]>([{ partId: '', name: '', qty: '1', unitCost: '' }])
  const [busy, setBusy] = useState(false)
  const total = lines.reduce((a, l) => a + Number(l.qty || 0) * Number(l.unitCost || 0), 0)
  const save = async () => {
    setBusy(true)
    await run(post('/power/orders', { ...f, lines: lines.map((l) => ({ partId: l.partId || undefined, name: l.name || parts.find((p) => p.id === l.partId)?.name || '', qty: Number(l.qty || 0), unitCost: Number(l.unitCost || 0) })) }), 'انضاف الطلب', onDone)
    setBusy(false)
  }
  return (
    <Modal title="طلب توريد" onClose={onClose} size="lg" footer={<><SaveButton busy={busy} onClick={save} type="button" /><CancelButton onClick={onClose} /></>}>
      <div className="stack">
        <div className="grid2">
          <Field label="المورد"><select className="input" value={f.supplierId} onChange={(e) => setF({ ...f, supplierId: e.target.value })}><option value="">—</option>{sups.filter((s) => s.active).map((s) => <option key={s.id} value={s.id}>{s.name} ({s.kindAr})</option>)}</select></Field>
          <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => setF({ ...f, kind: e.target.value })}><option value="parts">قطع ومواد</option><option value="fuel">وقود</option><option value="service">شغل مقاول</option></select></Field>
        </div>
        <Field label="العنوان"><input className="input" value={f.title} onChange={(e) => setF({ ...f, title: e.target.value })} /></Field>
        {lines.map((l, i) => (
          <div key={i} className="grid2">
            <Field label={'سطر ' + (i + 1)}><select className="input" value={l.partId} onChange={(e) => setLines(lines.map((x, j) => (j === i ? { ...x, partId: e.target.value } : x)))}><option value="">— بند حر (اكتبه) —</option>{parts.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}</select></Field>
            {!l.partId && <Field label="الوصف"><input className="input" value={l.name} onChange={(e) => setLines(lines.map((x, j) => (j === i ? { ...x, name: e.target.value } : x)))} /></Field>}
            <Field label="الكمية"><input className="input" inputMode="decimal" dir="ltr" value={l.qty} onChange={(e) => setLines(lines.map((x, j) => (j === i ? { ...x, qty: e.target.value.replace(/[^\d.]/g, '') } : x)))} /></Field>
            <Field label="سعر الوحدة (دينار)"><input className="input" inputMode="numeric" dir="ltr" value={l.unitCost} onChange={(e) => setLines(lines.map((x, j) => (j === i ? { ...x, unitCost: e.target.value.replace(/[^\d]/g, '') } : x)))} /></Field>
          </div>
        ))}
        <div className="spread"><button className="btn soft sm" type="button" onClick={() => setLines([...lines, { partId: '', name: '', qty: '1', unitCost: '' }])}>+ سطر</button><b>المجموع: {iqd(total)}</b></div>
        <Field label="نحتاجه بـ"><input className="input" type="date" value={f.neededBy} onChange={(e) => setF({ ...f, neededBy: e.target.value })} /></Field>
      </div>
    </Modal>
  )
}

// ═══ الكادر ═══
const RATING_TONE: Record<string, '' | 'ok' | 'info' | 'warn' | 'danger'> = { excellent: 'ok', good: 'info', watch: 'warn', poor: 'danger', none: '' }

function StaffTab({ can }: { can: Can }) {
  const d = useLoad(() => list<StaffCard>('/power/staff'), [])
  const [edit, setEdit] = useState<StaffCard | null>(null)
  const [who, setWho] = useState<StaffCard | null>(null)
  if (d.error) return <ErrorBox error={d.error} />
  if (!d.data) return <Loading />
  return (
    <div className="stack">
      <p className="hint">كل فني آخر 30 يوم: الذكاء يقيّم كل تقرير (الاكتمال، الصور، الوقت بالموقع، الموعد، الاتساق، الملاحظات) ويراقب الاستلام والتأخير. التقييم للمتابعة والتدريب — ماكو غرامات.</p>
      {d.data.length === 0 ? <Empty title="ماكو كادر ميداني" reason="انطي دور فيه «power.field» للفنيين، وبعدها حدد مهاراتهم هنا." icon="👷" /> : (
        <div className="pw-gens">
          {d.data.map((c) => (
            <div key={c.id} className="card stack">
              <div className="spread"><b>{c.name}</b><Badge tone={RATING_TONE[c.rating]}>{c.ratingAr}</Badge></div>
              <div className="hint">{c.skills.map((k) => SKILL_AR[k] ?? k).join('، ') || 'بلا مهارات'} · مستوى {c.level ?? '—'}{c.homeSite && ' · ' + c.homeSite}{!c.available && ' · ⛔ مو متاح'}</div>
              <div className="pw-gauges">
                <Ring value={c.avgScore} label="معدل التقييم" text={c.avgScore == null ? '—' : String(Math.round(c.avgScore))} tone={ringTone(c.avgScore, 70, 50)} />
                <Ring value={c.onTimePct} label="بالموعد" tone={ringTone(c.onTimePct, 80, 60) || 'volt'} />
                <Ring value={c.assigned30 ? (c.done30 / c.assigned30) * 100 : null} label="المنجز" text={c.done30 + '/' + c.assigned30} tone="amber" />
              </div>
              <dl className="facts">
                <dt>يستلم خلال</dt><dd>{c.avgAcceptMin != null ? num(c.avgAcceptMin) + ' دقيقة' : '—'}</dd>
                <dt>بالموقع</dt><dd>{c.avgOnSiteMin != null ? num(c.avgOnSiteMin) + ' دقيقة/مهمة' : '—'}</dd>
                <dt>مرجّع · معتذر</dt><dd>{c.returned30} · {c.declined30}</dd>
                <dt>ملاحظات الذكاء</dt><dd>{c.flags30 > 0 ? <Badge tone="warn">{c.flags30}</Badge> : '—'}</dd>
                <dt>أعطال كشفها</dt><dd>{c.faultsFound30}</dd>
                <dt>هسه</dt><dd>{c.openTasks} مفتوحة{c.overdueNow > 0 && <> · <Badge tone="danger">{c.overdueNow} متأخرة</Badge></>}</dd>
                <dt>آخر تقرير</dt><dd>{fmtDateTime(c.lastReportAt)}</dd>
              </dl>
              <div className="row"><DetailsButton onClick={() => setWho(c)}>📝 تقاريره</DetailsButton>{can.manage && <button className="btn soft sm" onClick={() => setEdit(c)}>✏️ المهارات</button>}</div>
            </div>
          ))}
        </div>
      )}
      {edit && <StaffForm c={edit} onClose={() => setEdit(null)} onDone={() => { setEdit(null); d.reload() }} />}
      {who && <StaffReports c={who} can={can} onClose={() => setWho(null)} />}
    </div>
  )
}

function StaffReports({ c, can, onClose }: { c: StaffCard; can: Can; onClose: () => void }) {
  const d = useLoad(() => list<Report>('/power/reports?by=' + c.id), [c.id])
  const [open, setOpen] = useState<string | null>(null)
  return (
    <Modal title={'تقارير ' + c.name} onClose={onClose} size="lg">
      {!d.data ? <Loading /> : d.data.length === 0 ? <Empty bare title="ماكو تقارير" reason="بعده ما رفع تقرير." /> : open ? <><button className="btn soft sm" onClick={() => setOpen(null)}>→ رجوع للقائمة</button><ReportView id={open} can={can} onDone={() => { setOpen(null); d.reload() }} /></> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>المهمة</th><th>الوقت</th><th>بالموقع</th><th>التقييم</th><th>ملاحظات</th><th></th></tr></thead>
          <tbody>{d.data.map((r) => (
            <tr key={r.id}><td><code>{r.taskCode}</code> {r.taskTitle}</td><td>{fmtDateTime(r.submittedAt)}</td><td>{r.minutesOnSite ?? '—'} د</td>
              <td><b>{r.finalScore ?? r.aiScore}</b> {GRADE_AR[r.aiGrade]}</td><td>{r.flags.map((x) => <Badge key={x} tone="warn">{x}</Badge>)}</td><td><DetailsButton onClick={() => setOpen(r.id)} /></td></tr>
          ))}</tbody>
        </table></div>
      )}
    </Modal>
  )
}

function StaffForm({ c, onClose, onDone }: { c: StaffCard; onClose: () => void; onDone: () => void }) {
  const sites = useLoad(() => list<Site>('/power/sites'), [])
  const [f, setF] = useState({ skills: c.skills, level: String(c.level ?? 2), homeSiteId: '', maxOpen: String(c.maxOpen ?? 6), available: c.available, note: '' })
  const [busy, setBusy] = useState(false)
  const save = async () => {
    setBusy(true)
    await run(put('/power/staff/' + c.id, { accountId: c.id, skills: f.skills, level: Number(f.level), homeSiteId: f.homeSiteId, maxOpen: Number(f.maxOpen), available: f.available, note: f.note }), 'انحفظ', onDone)
    setBusy(false)
  }
  return (
    <Modal title={'مهارات ' + c.name} onClose={onClose} footer={<><SaveButton busy={busy} onClick={save} type="button" /><CancelButton onClick={onClose} /></>}>
      <div className="stack">
        <Field label="المهارات"><div className="row">{Object.entries(SKILL_AR).map(([k, v]) => (
          <label key={k} className="check"><input type="checkbox" checked={f.skills.includes(k)} onChange={(e) => setF({ ...f, skills: e.target.checked ? [...f.skills, k] : f.skills.filter((x) => x !== k) })} /> {v}</label>
        ))}</div></Field>
        <div className="grid2">
          <Field label="المستوى"><select className="input" value={f.level} onChange={(e) => setF({ ...f, level: e.target.value })}><option value="1">1 — متدرب</option><option value="2">2 — فني</option><option value="3">3 — أول</option></select></Field>
          <Field label="أكثر مهام مفتوحة"><input className="input" inputMode="numeric" dir="ltr" value={f.maxOpen} onChange={(e) => setF({ ...f, maxOpen: e.target.value.replace(/[^\d]/g, '') })} /></Field>
        </div>
        <Field label="الموقع الأساسي"><select className="input" value={f.homeSiteId} onChange={(e) => setF({ ...f, homeSiteId: e.target.value })}><option value="">—</option>{(sites.data ?? []).map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}</select></Field>
        <label className="check"><input type="checkbox" checked={f.available} onChange={(e) => setF({ ...f, available: e.target.checked })} /> متاح ياخذ شغل</label>
      </div>
    </Modal>
  )
}

// ═══ الكلف ═══
function CostsTab() {
  const [month, setMonth] = useState(thisMonth())
  const d = useLoad(() => api<{ list: GenCost[]; month: string; total: Costs }>('/power/costs?month=' + month), [month])
  return (
    <div className="stack">
      <MonthNav month={month} onChange={setMonth} />
      {d.error && <ErrorBox error={d.error} />}
      {!d.data ? <Loading /> : (
        <>
          <div className="stats">
            <Stat label="المجموع" value={iqd(d.data.total.total)} tone="slate" icon="💰" />
            <Stat label="الوقود" value={iqd(d.data.total.fuel)} tone="amber" icon="⛽" />
            <Stat label="القطع والدهن" value={iqd(d.data.total.parts + d.data.total.oil)} tone="blue" icon="🔩" />
            <Stat label="التصليح والمقاولين" value={iqd(d.data.total.repairs)} tone="red" icon="🛠️" />
          </div>
          {d.data.list.length === 0 ? <Empty title="ماكو كلف بهالشهر" reason="غيّر الشهر من فوگ." icon="💰" /> : (
            <div className="table-wrap"><table className="table">
              <thead><tr><th>المولدة</th><th>الوقود</th><th>القطع</th><th>التصليح</th><th>المجموع</th><th>ساعات</th><th>لتر/ساعة</th><th>كلفة الساعة</th><th>كلفة الكيلوواط</th><th>توقف</th></tr></thead>
              <tbody>{d.data.list.map((g) => (
                <tr key={g.id}><td>{g.name}<div className="hint">{g.site} · {num(g.kva)} KVA</div></td><td>{iqd(g.costs.fuel)}<div className="hint">{num(g.liters)} لتر</div></td><td>{iqd(g.costs.parts + g.costs.oil)}</td><td>{iqd(g.costs.repairs)}</td>
                  <td><b>{iqd(g.costs.total)}</b></td><td>{num(g.runHours, 1)}</td>
                  <td>{num(g.lph, 1)}{g.ratedLph != null && g.lph != null && <div className="hint">{g.lph > g.ratedLph * 1.1 ? <Badge tone="danger">فوگ المصنع ({num(g.ratedLph)})</Badge> : 'المصنع ' + num(g.ratedLph)}</div>}</td>
                  <td>{iqd(g.perHour)}</td><td>{iqd(g.perKwh)}</td><td>{g.downtimeMin ? num(g.downtimeMin / 60, 1) + ' س' : '—'}</td></tr>
              ))}</tbody>
            </table></div>
          )}
          <div className="row"><button className="btn soft sm" onClick={() => setMonth(shiftMonth(month, -1))}>الشهر اللي قبله</button></div>
        </>
      )}
    </div>
  )
}

// ═══ الذكاء ═══
function AITab() {
  const [kind, setKind] = useState('')
  const d = useLoad(() => list<AIEntry>('/power/ai' + (kind ? '?kind=' + kind : '')), [kind])
  const counts: ReactNode = (
    <div className="seg" style={{ flexWrap: 'wrap', display: 'flex' }}>
      <button className={kind === '' ? 'on' : ''} onClick={() => setKind('')}>الكل</button>
      {Object.entries(AI_KIND_AR).map(([k, v]) => <button key={k} className={kind === k ? 'on' : ''} onClick={() => setKind(k)}>{AI_ICON[k]} {v}</button>)}
    </div>
  )
  return (
    <div className="stack">
      <div className="pw-why">
        <b>شلون يشتغل الذكاء؟</b> كل 10 دقايق: يفتح مهام الخطط اللي حل موعدها · يوزّعها بالنقاط (الحِمل، الجودة، الالتزام، العدالة، معرفة الموقع، الخبرة) · يذكّر اللي ما استلم بعد ساعتين وينقلها بعد 6 ويصعّد بعد نقلتين · يصعّد اللي تأخر أو ظل بالموقع بلا تقرير · ينبّه على القراءات الغريبة والوقود والدهن والمخزن. ويقيّم كل تقرير لحظة رفعه. <b>كل قرار مكتوب سببه</b> — ومزوّد الذكاء الخارجي مطفي، فماكو اسم ولا صورة تطلع برا.
      </div>
      {counts}
      {d.error && <ErrorBox error={d.error} />}
      {!d.data ? <Loading /> : <div className="card"><Feed list={d.data} empty="ماكو قرارات بهالنوع" /></div>}
    </div>
  )
}
