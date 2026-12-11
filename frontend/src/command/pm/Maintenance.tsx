import { useState } from 'react'
import { Badge, Empty, ErrorBox, Field, Kpi, Loading, Modal } from '../kit'
import { api, askText, errMsg, fmtDate, money, post, toast, today, useLoad } from '../kitlib'
import type { Equipment } from './types'

// ═══ 🔧 صيانة المعدات والآليات (الموجة الثانية ٢٨) ═══
// بنود دورية بالساعات (من سجل التشغيل) أو بالأيام، وسجل الصيانة وكلفتها. الصيانة على بند تصفّر عدّه،
// وعلى مشروع تُكتب كلفتها مصروفاً عليه. القواعد كلها بالخادم.

type Plan = {
  id: string; equipmentId: string; equipmentCode: string; equipmentName: string; title: string; everyHours: number | null; everyDays: number | null
  lastOn: string; lastHours: number; serviced: boolean; hoursNow: number; hoursLeft: number | null; dueOn: string | null; daysLeft: number | null; state: 'due' | 'soon' | 'ok'
}
type Service = {
  id: string; equipmentId: string; equipmentCode: string; equipmentName: string; planTitle: string | null; kind: string; servicedOn: string; hoursAt: number
  description: string; vendor: string | null; cost: number | null; projectName: string | null; createdByName: string; voidedAt: string | null; voidReason: string | null
}
type Data = { plans: Plan[]; services: Service[]; summary: { due: number; soon: number; plans: number; costYear: number } }

const KIND: Record<string, string> = { preventive: 'صيانة دورية', repair: 'تصليح', inspection: 'فحص' }
const STATE = { due: { label: 'مستحقة', tone: 'danger' as const }, soon: { label: 'قريبة', tone: 'warn' as const }, ok: { label: 'سليمة', tone: 'ok' as const } }
const nul = (s: string) => (s.trim() ? s.trim() : null)
const num = (s: string) => (s.trim() ? Number(s) : null)

function left(p: Plan) {
  const parts: string[] = []
  if (p.hoursLeft != null) parts.push(p.hoursLeft <= 0 ? 'فات بـ' + -p.hoursLeft + ' ساعة' : 'باقٍ ' + p.hoursLeft + ' ساعة')
  if (p.daysLeft != null) parts.push(p.daysLeft <= 0 ? 'فات ' + -p.daysLeft + ' يوماً' : 'باقٍ ' + p.daysLeft + ' يوماً (' + fmtDate(p.dueOn) + ')')
  return parts.join(' · ')
}

function PlanModal({ eqs, onClose, onSaved }: { eqs: Equipment[]; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({ equipmentId: eqs[0]?.id ?? '', title: '', everyHours: '', everyDays: '', baseOn: '', baseHours: '' })
  const set = <K extends keyof typeof f>(k: K, v: (typeof f)[K]) => setF((o) => ({ ...o, [k]: v }))
  const [err, setErr] = useState<string | null>(null)
  const eq = eqs.find((q) => q.id === f.equipmentId)
  const save = async () => {
    try {
      await post('/pm/equipment/' + f.equipmentId + '/plans', { title: f.title, everyHours: num(f.everyHours), everyDays: num(f.everyDays), baseOn: nul(f.baseOn), baseHours: num(f.baseHours) })
      toast('أُضيف البند'); onSaved()
    } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title="بند صيانة دورية" onClose={onClose}
      footer={<><button className="btn primary" onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="المعدة"><select className="input" value={f.equipmentId} onChange={(e) => set('equipmentId', e.target.value)}>{eqs.map((q) => <option key={q.id} value={q.id}>{q.code} · {q.name}</option>)}</select></Field>
        <Field label="البند"><input className="input" value={f.title} onChange={(e) => set('title', e.target.value)} placeholder="تغيير الزيت والفلتر، فحص الرافعة السنوي…" /></Field>
        <Field label="كل كم ساعة تشغيل"><input className="input" inputMode="numeric" value={f.everyHours} onChange={(e) => set('everyHours', e.target.value.replace(/[^\d]/g, ''))} placeholder="مثلاً 250" /></Field>
        <Field label="أو كل كم يوم"><input className="input" inputMode="numeric" value={f.everyDays} onChange={(e) => set('everyDays', e.target.value.replace(/[^\d]/g, ''))} placeholder="مثلاً 365" /></Field>
        <Field label="آخر مرة أُنجز فيها"><input className="input" type="date" value={f.baseOn} onChange={(e) => set('baseOn', e.target.value)} /></Field>
        <Field label="ساعات المعدة وقتها"><input className="input" inputMode="decimal" value={f.baseHours} onChange={(e) => set('baseHours', e.target.value.replace(/[^\d.]/g, ''))} placeholder={eq ? 'الحالية ' + eq.hoursTotal : ''} /></Field>
      </div>
      <p className="hint">إن تُركا فارغين يبدأ العدّ من اليوم ومن ساعات التشغيل المسجلة حتى الآن.</p>
    </Modal>
  )
}

function ServiceModal({ eqs, plans, plan, onClose, onSaved }: { eqs: Equipment[]; plans: Plan[]; plan?: Plan; onClose: () => void; onSaved: () => void }) {
  const projects = useLoad(() => api<{ projects: { id: string; code: string; name: string; status: string }[] }>('/pm/portfolio'), [])
  const [f, setF] = useState({
    equipmentId: plan?.equipmentId ?? eqs[0]?.id ?? '', planId: plan?.id ?? '', kind: plan ? 'preventive' : 'repair', servicedOn: today(),
    description: plan?.title ?? '', vendor: '', cost: '', projectId: '', hoursAt: '',
  })
  const set = <K extends keyof typeof f>(k: K, v: (typeof f)[K]) => setF((o) => ({ ...o, [k]: v }))
  const [err, setErr] = useState<string | null>(null)
  const own = plans.filter((p) => p.equipmentId === f.equipmentId)
  const save = async () => {
    try {
      await post('/pm/equipment/' + f.equipmentId + '/services', {
        planId: nul(f.planId), kind: f.kind, servicedOn: f.servicedOn, description: f.description, vendor: nul(f.vendor),
        cost: num(f.cost), projectId: nul(f.projectId), hoursAt: num(f.hoursAt),
      })
      toast('سُجّلت الصيانة'); onSaved()
    } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title={plan ? 'إنجاز: ' + plan.title + ' — ' + plan.equipmentCode : 'تسجيل صيانة'} onClose={onClose}
      footer={<><button className="btn primary" onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        {!plan && <Field label="المعدة"><select className="input" value={f.equipmentId} onChange={(e) => { set('equipmentId', e.target.value); set('planId', '') }}>{eqs.map((q) => <option key={q.id} value={q.id}>{q.code} · {q.name}</option>)}</select></Field>}
        {!plan && <Field label="بند الخطة"><select className="input" value={f.planId} onChange={(e) => set('planId', e.target.value)}><option value="">بلا بند (تصليح أو فحص طارئ)</option>{own.map((p) => <option key={p.id} value={p.id}>{p.title}</option>)}</select></Field>}
        <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => set('kind', e.target.value)}>{Object.entries(KIND).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <Field label="التاريخ"><input className="input" type="date" value={f.servicedOn} onChange={(e) => set('servicedOn', e.target.value)} /></Field>
        <Field label="ما الذي أُنجز" wide><input className="input" value={f.description} onChange={(e) => set('description', e.target.value)} /></Field>
        <Field label="الجهة المنفذة"><input className="input" value={f.vendor} onChange={(e) => set('vendor', e.target.value)} placeholder="ورشتنا أو اسم الورشة" /></Field>
        <Field label="الكلفة (دينار)"><input className="input" inputMode="numeric" value={f.cost} onChange={(e) => set('cost', e.target.value.replace(/[^\d]/g, ''))} /></Field>
        <Field label="تُحمَّل على مشروع"><select className="input" value={f.projectId} onChange={(e) => set('projectId', e.target.value)}>
          <option value="">لا (مصاريف عامة)</option>
          {(projects.data?.projects ?? []).filter((p) => !['closed', 'cancelled'].includes(p.status)).map((p) => <option key={p.id} value={p.id}>{p.code} · {p.name}</option>)}
        </select></Field>
        <Field label="ساعات المعدة وقتها"><input className="input" inputMode="decimal" value={f.hoursAt} onChange={(e) => set('hoursAt', e.target.value.replace(/[^\d.]/g, ''))} placeholder="من سجل التشغيل" /></Field>
      </div>
    </Modal>
  )
}

/** قسم «الصيانة» بصفحة المعدات والآليات. */
export function MaintenancePanel({ eqs, onChanged }: { eqs: Equipment[]; onChanged: () => void }) {
  const d = useLoad(() => api<Data>('/pm/equipment-maintenance'), [])
  const [modal, setModal] = useState<{ k: 'plan' } | { k: 'service'; plan?: Plan } | null>(null)
  const [showVoid, setShowVoid] = useState(false)
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const { plans, services, summary: s } = d.data
  const done = () => { setModal(null); d.reload(); onChanged() }
  const retire = async (p: Plan) => {
    const r = await askText('إيقاف بند «' + p.title + '» للمعدة ' + p.equipmentCode + ' — السبب؟')
    if (!r) return
    try { await post('/pm/equipment-plans/' + p.id + '/retire', { reason: r }); toast('أُوقف البند'); done() } catch (e) { toast(errMsg(e), true) }
  }
  const voidS = async (x: Service) => {
    const r = await askText('إلغاء صيانة ' + x.equipmentCode + ' بتاريخ ' + fmtDate(x.servicedOn) + ' — السبب؟')
    if (!r) return
    try { await post('/pm/equipment-services/' + x.id + '/void', { reason: r }); toast('أُلغيت'); done() } catch (e) { toast(errMsg(e), true) }
  }
  const rows = services.filter((x) => showVoid || !x.voidedAt)
  return (
    <div className="stack">
      <div className="spread">
        <h3 style={{ margin: 0 }}>الصيانة</h3>
        <div className="row" style={{ gap: 6 }}>
          <button className="btn sm" disabled={!eqs.length} onClick={() => setModal({ k: 'plan' })}>＋ بند دوري</button>
          <button className="btn sm primary" disabled={!eqs.length} onClick={() => setModal({ k: 'service' })}>＋ صيانة أو تصليح</button>
        </div>
      </div>
      <div className="pm-kpis">
        <Kpi k="مستحقة الآن" v={s.due} tone={s.due ? 'bad' : ''} />
        <Kpi k="قريبة" v={s.soon} tone={s.soon ? 'warn' : ''} h="باقٍ 10% من الساعات أو 14 يوماً" />
        <Kpi k="بنود الخطة" v={s.plans} />
        <Kpi k="كلفة الصيانة هذه السنة" v={money(s.costYear, false)} />
      </div>
      {plans.length === 0 ? <Empty icon="🔧" title="لا توجد خطة صيانة" reason="أضف لكل معدة بنودها الدورية (تغيير الزيت كل 250 ساعة، الفحص السنوي…) والنظام يحسب ما استحق من ساعات التشغيل المسجلة." /> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>المعدة</th><th>البند</th><th>الدورة</th><th>آخر مرة</th><th>الحالة</th><th /></tr></thead>
            <tbody>{plans.map((p) => (
              <tr key={p.id}>
                <td><b>{p.equipmentCode}</b> {p.equipmentName}<div className="hint">{p.hoursNow} ساعة تشغيل</div></td>
                <td>{p.title}</td>
                <td className="hint">{[p.everyHours && 'كل ' + p.everyHours + ' ساعة', p.everyDays && 'كل ' + p.everyDays + ' يوماً'].filter(Boolean).join(' أو ')}</td>
                <td className="hint">{fmtDate(p.lastOn)} · {p.lastHours} ساعة{!p.serviced && <div>(بداية العدّ)</div>}</td>
                <td><Badge tone={STATE[p.state].tone}>{STATE[p.state].label}</Badge><div className="hint">{left(p)}</div></td>
                <td><div className="row" style={{ gap: 4 }}>
                  <button className="btn sm" onClick={() => setModal({ k: 'service', plan: p })}>أُنجزت</button>
                  <button className="btn sm ghost" onClick={() => retire(p)}>إيقاف</button>
                </div></td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
      <div className="spread">
        <h3 style={{ margin: 0 }}>سجل الصيانة</h3>
        <label className="row" style={{ gap: 6 }}><input type="checkbox" checked={showVoid} onChange={(e) => setShowVoid(e.target.checked)} /> أظهر الملغى</label>
      </div>
      {rows.length === 0 ? <p className="hint">لا توجد صيانة مسجلة بعد.</p> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>التاريخ</th><th>المعدة</th><th>ما أُنجز</th><th>الكلفة</th><th /></tr></thead>
            <tbody>{rows.map((x) => (
              <tr key={x.id} style={{ opacity: x.voidedAt ? 0.5 : 1 }}>
                <td style={{ whiteSpace: 'nowrap' }}>{fmtDate(x.servicedOn)}<div className="hint">{x.hoursAt} ساعة</div></td>
                <td><b>{x.equipmentCode}</b> {x.equipmentName}</td>
                <td>{x.description} <span className="hint">· {KIND[x.kind]}</span>
                  {x.planTitle && <div className="hint">بند: {x.planTitle}</div>}
                  {x.vendor && <div className="hint">نفّذها {x.vendor}</div>}
                  {x.voidedAt && <div className="hint">ملغاة: {x.voidReason}</div>}
                </td>
                <td>{x.cost == null ? '—' : money(x.cost, false)}{x.projectName && <div className="hint">على {x.projectName}</div>}</td>
                <td>{!x.voidedAt && <button className="btn sm ghost" onClick={() => voidS(x)}>إلغاء</button>}</td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
      {modal?.k === 'plan' && <PlanModal eqs={eqs} onClose={() => setModal(null)} onSaved={done} />}
      {modal?.k === 'service' && <ServiceModal eqs={eqs} plans={plans} plan={modal.plan} onClose={() => setModal(null)} onSaved={done} />}
    </div>
  )
}
