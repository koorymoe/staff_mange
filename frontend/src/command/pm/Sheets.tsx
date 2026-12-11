import { useMemo, useState } from 'react'
import { Badge, Bar, ErrorBox, Field, Modal } from '../kit'
import { api, askText, errMsg, fmtDate, fmtDateTime, money, post, put, toast, today, useLoad } from '../kitlib'
import { DayLines, ResourceChart } from './Daily'
import { RateModal } from './BoqRate'
import { MeasureModal } from './Measure'
import { BILL_KIND, BILL_ST, CHANGE_ST, COST_CAT, daysAgo, riskTone, type Boq, type DailyReport, type Detail, type Options, type Risk, type Task } from './types'

// سجلات المشروع: كل ورقة تقرا من Detail وتكتب عبر الخادم وبعدها reload (المؤشرات تنحسب هناك).

const n = (s: string) => Number(String(s).replace(/,/g, '')) || 0
const nul = (s: string) => (s.trim() ? s.trim() : null)

function useSubmit(onDone: () => void) {
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const run = async (fn: () => Promise<unknown>, msg = 'حُفظ') => {
    setBusy(true); setErr(null)
    try { await fn(); toast(msg); onDone() } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  return { busy, err, run }
}

const why = async (q: string) => askText(q)

// ═══ المرحلة ═══
export function TaskModal({ x, opts, task, onClose, onSaved }: { x: Detail; opts: Options; task?: Task; onClose: () => void; onSaved: () => void }) {
  const next = String((x.tasks.length || 0) + 1)
  const [f, setF] = useState({
    code: task?.code ?? next, name: task?.name ?? '', weight: String(task?.weight ?? 1), plannedStart: task?.plannedStart ?? x.project.startDate ?? today(),
    plannedEnd: task?.plannedEnd ?? x.project.endDate ?? today(), actualStart: task?.actualStart ?? '', actualEnd: task?.actualEnd ?? '',
    progress: String(task?.progress ?? 0), ownerId: task?.ownerId ?? '', predecessorId: task?.predecessorId ?? '', sortOrder: String(task?.sortOrder ?? x.tasks.length),
  })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const s = useSubmit(onSaved)
  const save = () => s.run(() => {
    const body = { code: f.code, name: f.name, weight: n(f.weight), plannedStart: f.plannedStart, plannedEnd: f.plannedEnd, actualStart: nul(f.actualStart), actualEnd: nul(f.actualEnd),
      progress: Math.round(n(f.progress)), ownerId: nul(f.ownerId), predecessorId: nul(f.predecessorId), sortOrder: Math.round(n(f.sortOrder)) }
    return task ? put('/pm/tasks/' + task.id, body) : post('/pm/projects/' + x.project.id + '/tasks', body)
  })
  return (
    <Modal title={task ? 'المرحلة ' + task.code : 'مرحلة جديدة'} onClose={onClose}
      footer={<><button className="btn primary" disabled={s.busy} onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={s.err} />
      <div className="form">
        <Field label="الرقم"><input className="input num" value={f.code} onChange={(e) => set('code', e.target.value)} /></Field>
        <Field label="الاسم" wide><input className="input" value={f.name} onChange={(e) => set('name', e.target.value)} autoFocus /></Field>
        <Field label="الوزن" hint="أهميتها من المشروع"><input className="input num" value={f.weight} onChange={(e) => set('weight', e.target.value)} /></Field>
        <Field label="الإنجاز %"><input className="input num" type="number" min={0} max={100} value={f.progress} onChange={(e) => { set('progress', e.target.value); if (e.target.value === '100' && !f.actualEnd) set('actualEnd', today()) }} /></Field>
        <Field label="بداية مخططة"><input className="input" type="date" value={f.plannedStart} onChange={(e) => set('plannedStart', e.target.value)} /></Field>
        <Field label="نهاية مخططة"><input className="input" type="date" value={f.plannedEnd} onChange={(e) => set('plannedEnd', e.target.value)} /></Field>
        <Field label="بداية فعلية"><input className="input" type="date" value={f.actualStart} onChange={(e) => set('actualStart', e.target.value)} /></Field>
        <Field label="نهاية فعلية" hint="إجبارية عند 100%"><input className="input" type="date" value={f.actualEnd} onChange={(e) => set('actualEnd', e.target.value)} /></Field>
        <Field label="المسؤول"><select className="input" value={f.ownerId} onChange={(e) => set('ownerId', e.target.value)}><option value="">—</option>{opts.people.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}</select></Field>
        <Field label="تبدي بعد"><select className="input" value={f.predecessorId} onChange={(e) => set('predecessorId', e.target.value)}><option value="">—</option>{x.tasks.filter((k) => k.id !== task?.id).map((k) => <option key={k.id} value={k.id}>{k.code} {k.name}</option>)}</select></Field>
        <Field label="الترتيب"><input className="input num" value={f.sortOrder} onChange={(e) => set('sortOrder', e.target.value)} /></Field>
      </div>
    </Modal>
  )
}

// ═══ جدول الكميات ═══
function BoqModal({ x, item, onClose, onSaved }: { x: Detail; item?: Boq; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({
    code: item?.code ?? '', section: item?.section ?? '', description: item?.description ?? '', unit: item?.unit ?? 'عدد', qty: String(item?.qty ?? ''),
    unitCost: String(item?.unitCost ?? ''), unitPrice: String(item?.unitPrice ?? ''), doneQty: String(item?.doneQty ?? 0), taskId: item?.taskId ?? '',
  })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const s = useSubmit(onSaved)
  const margin = n(f.unitPrice) > 0 ? (n(f.unitPrice) - n(f.unitCost)) / n(f.unitPrice) : null
  const save = () => s.run(() => {
    const body = { code: f.code, section: f.section, description: f.description, unit: f.unit, qty: n(f.qty), unitCost: n(f.unitCost), unitPrice: n(f.unitPrice), doneQty: n(f.doneQty), taskId: nul(f.taskId) }
    return item ? put('/pm/boq/' + item.id, body) : post('/pm/projects/' + x.project.id + '/boq', body)
  })
  const sections = Array.from(new Set(x.boq.map((b) => b.section).filter(Boolean)))
  return (
    <Modal title={item ? 'البند ' + item.code : 'بند جديد'} onClose={onClose}
      footer={<><button className="btn primary" disabled={s.busy} onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={s.err} />
      <div className="form">
        <Field label="رقم البند"><input className="input num" value={f.code} onChange={(e) => set('code', e.target.value)} placeholder="A-01" /></Field>
        <Field label="القسم"><input className="input" list="pm-sections" value={f.section} onChange={(e) => set('section', e.target.value)} placeholder="المنظومة، التأسيس، الحماية…" /><datalist id="pm-sections">{sections.map((s2) => <option key={s2} value={s2} />)}</datalist></Field>
        <Field label="الوصف" wide><input className="input" value={f.description} onChange={(e) => set('description', e.target.value)} /></Field>
        <Field label="الوحدة"><input className="input" value={f.unit} onChange={(e) => set('unit', e.target.value)} /></Field>
        <Field label="الكمية"><input className="input num" value={f.qty} onChange={(e) => set('qty', e.target.value)} /></Field>
        <Field label="كلفة الوحدة علينا"><input className="input num" value={f.unitCost} onChange={(e) => set('unitCost', e.target.value)} /></Field>
        <Field label="سعر البيع للوحدة" hint={margin != null ? 'الهامش ' + (margin * 100).toFixed(1) + '%' : ''}><input className="input num" value={f.unitPrice} onChange={(e) => set('unitPrice', e.target.value)} /></Field>
        <Field label="المنجز (كمية)" hint="منه يُحسب الإنجاز إذا لم تكن هناك مراحل"><input className="input num" value={f.doneQty} onChange={(e) => set('doneQty', e.target.value)} /></Field>
        <Field label="المرحلة"><select className="input" value={f.taskId} onChange={(e) => set('taskId', e.target.value)}><option value="">—</option>{x.tasks.map((k) => <option key={k.id} value={k.id}>{k.code} {k.name}</option>)}</select></Field>
      </div>
      <p className="hint">الإجمالي: كلفة {money(n(f.qty) * n(f.unitCost))} · بيع {money(n(f.qty) * n(f.unitPrice))}</p>
    </Modal>
  )
}

export function BoqSheet({ x, reload }: { x: Detail; reload: () => void }) {
  const [open, setOpen] = useState<Boq | 'new' | null>(null)
  const [rate, setRate] = useState<Boq | null>(null)
  const [meas, setMeas] = useState<Boq | null>(null)
  const groups = useMemo(() => {
    const g = new Map<string, Boq[]>()
    for (const b of x.boq) g.set(b.section || 'عام', [...(g.get(b.section || 'عام') ?? []), b])
    return [...g.entries()]
  }, [x.boq])
  const tot = x.boq.reduce((a, b) => ({ cost: a.cost + b.qty * b.unitCost, sell: a.sell + b.qty * b.unitPrice, spent: a.spent + b.spent }), { cost: 0, sell: 0, spent: 0 })
  const archive = async (b: Boq) => {
    const r = await why('إزالة البند ' + b.code + ' — السبب؟')
    if (!r) return
    try { await post('/pm/boq/' + b.id + '/archive', { reason: r }); reload() } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <div className="stack">
      <div className="spread">
        <div className="row" style={{ gap: 16 }}>
          <span>الكلفة <b className="num">{money(tot.cost)}</b></span><span>البيع <b className="num">{money(tot.sell)}</b></span>
          <span>الهامش <b className="num">{tot.sell ? (((tot.sell - tot.cost) / tot.sell) * 100).toFixed(1) + '%' : '—'}</b></span>
          <span>المصروف على البنود <b className="num">{money(tot.spent)}</b></span>
        </div>
        <button className="btn primary" onClick={() => setOpen('new')}>＋ بند</button>
      </div>
      {x.boq.length === 0 ? <p className="hint">لا توجد بنود — جدول الكميات هو أساس الميزانية (BAC) ومنه يُحسب CPI والربح المتوقع.</p> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>الرقم</th><th>الوصف</th><th>الكمية</th><th>كلفة الوحدة</th><th>بيع الوحدة</th><th>الكلفة الكلية</th><th>المنجز</th><th>المصروف عليه</th><th /></tr></thead>
            <tbody>
              {groups.map(([sec, items]) => [
                <tr key={'h' + sec}><td colSpan={9} style={{ background: 'rgba(224,36,94,.08)', fontWeight: 800 }}>{sec}</td></tr>,
                ...items.map((b) => {
                  const over = b.spent > b.qty * b.unitCost && b.unitCost > 0
                  return (
                    <tr key={b.id}>
                      <td className="num">{b.code}</td><td>{b.description}</td><td className="num">{b.qty} {b.unit}</td>
                      <td className="num">{money(b.unitCost, false)}{b.rates > 0 && b.rateCost !== b.unitCost && <div className="hint" style={{ color: '#fda4af' }}>التحليل {money(b.rateCost, false)}</div>}</td>
                      <td className="num">{money(b.unitPrice, false)}{b.rates > 0 && b.ratePrice !== b.unitPrice && <div className="hint" style={{ color: '#fda4af' }}>التحليل {money(b.ratePrice, false)}</div>}</td><td className="num">{money(b.qty * b.unitCost, false)}</td>
                      <td style={{ minWidth: 110 }}><Bar actual={b.doneQty / b.qty} /><span className="hint">{b.doneQty} / {b.qty}</span></td>
                      <td className="num" style={{ color: over ? '#fda4af' : undefined }}>{money(b.spent, false)}{over && ' ⚠'}</td>
                      <td><div className="row" style={{ gap: 4 }}><button className="btn sm" onClick={() => setMeas(b)}>📏 ذرعة</button><button className="btn sm" onClick={() => setRate(b)}>🧮 تحليل{b.rates ? ' (' + b.rates + ')' : ''}</button><button className="btn sm" onClick={() => setOpen(b)}>تعديل</button><button className="btn sm ghost" onClick={() => archive(b)}>إزالة</button></div></td>
                    </tr>
                  )
                }),
              ])}
            </tbody>
          </table>
        </div>
      )}
      {open && <BoqModal x={x} item={open === 'new' ? undefined : open} onClose={() => setOpen(null)} onSaved={() => { setOpen(null); reload() }} />}
      {rate && <RateModal item={rate} onClose={() => setRate(null)} onChanged={reload} />}
      {meas && <MeasureModal item={meas} onClose={() => setMeas(null)} onChanged={reload} />}
    </div>
  )
}

// ═══ الكلفة الفعلية ═══
export function CostsSheet({ x, reload }: { x: Detail; reload: () => void }) {
  const [f, setF] = useState({ spentOn: today(), category: 'material', description: '', amount: '', vendor: '', boqItemId: '' })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const s = useSubmit(() => { setF((o) => ({ ...o, description: '', amount: '', vendor: '' })); reload() })
  const add = () => s.run(() => post('/pm/projects/' + x.project.id + '/costs', { spentOn: f.spentOn, category: f.category, description: f.description, amount: n(f.amount), vendor: nul(f.vendor), boqItemId: nul(f.boqItemId) }), 'سُجّل المصروف')
  const voidIt = async (id: string) => {
    const r = await why('إلغاء المصروف — السبب؟')
    if (!r) return
    try { await post('/pm/costs/' + id + '/void', { reason: r }); reload() } catch (e) { toast(errMsg(e), true) }
  }
  const total = x.costs.filter((c) => !c.voidedAt).reduce((a, c) => a + c.amount, 0)
  return (
    <div className="stack">
      <div className="card">
        <h3 style={{ marginTop: 0 }}>مصروف جديد</h3>
        <ErrorBox error={s.err} />
        <div className="form">
          <Field label="التاريخ"><input className="input" type="date" max={today()} value={f.spentOn} onChange={(e) => set('spentOn', e.target.value)} /></Field>
          <Field label="الفئة"><select className="input" value={f.category} onChange={(e) => set('category', e.target.value)}>{Object.entries(COST_CAT).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
          <Field label="المبلغ (د.ع)"><input className="input num" inputMode="numeric" value={f.amount} onChange={(e) => set('amount', e.target.value.replace(/[^\d,]/g, ''))} /></Field>
          <Field label="الوصف" wide><input className="input" value={f.description} onChange={(e) => set('description', e.target.value)} placeholder="ما الذي اشتُري أو صُرف" /></Field>
          <Field label="المورد / الجهة"><input className="input" value={f.vendor} onChange={(e) => set('vendor', e.target.value)} /></Field>
          <Field label="على بند"><select className="input" value={f.boqItemId} onChange={(e) => set('boqItemId', e.target.value)}><option value="">—</option>{x.boq.map((b) => <option key={b.id} value={b.id}>{b.code} {b.description}</option>)}</select></Field>
        </div>
        <button className="btn primary" style={{ marginTop: 10 }} disabled={s.busy} onClick={add}>سجّل</button>
      </div>
      <div className="card table-wrap" style={{ padding: 0 }}>
        <table className="table">
          <thead><tr><th>التاريخ</th><th>الفئة</th><th>الوصف</th><th>المورد</th><th>المبلغ</th><th>سجّله</th><th /></tr></thead>
          <tbody>
            {x.costs.map((c) => (
              <tr key={c.id} style={{ opacity: c.voidedAt ? 0.45 : 1 }}>
                <td className="num">{fmtDate(c.spentOn)}</td><td>{COST_CAT[c.category]}</td>
                <td>{c.description}{c.voidedAt && <div className="hint">ملغى: {c.voidReason}</div>}</td><td>{c.vendor ?? '—'}</td>
                <td className="num" style={{ textDecoration: c.voidedAt ? 'line-through' : undefined }}>{money(c.amount, false)}</td><td>{c.createdByName}</td>
                <td>{!c.voidedAt && <button className="btn sm ghost" onClick={() => voidIt(c.id)}>إلغاء</button>}</td>
              </tr>
            ))}
            <tr><td colSpan={4}><b>المجموع</b></td><td className="num"><b>{money(total)}</b></td><td colSpan={2} /></tr>
          </tbody>
        </table>
      </div>
    </div>
  )
}

// ═══ دفعات الزبون ═══
export function BillingsSheet({ x, reload }: { x: Detail; reload: () => void }) {
  const [add, setAdd] = useState(false)
  const step = async (id: string, action: 'invoice' | 'pay' | 'void', left = 0) => {
    let body: Record<string, unknown> = { action }
    if (action === 'pay') {
      const v = await askText('المبلغ المستلم (الباقي ' + money(left) + ')', String(left))
      if (!v) return
      body = { action, paidAmount: n(v) }
    }
    if (action === 'void') {
      const r = await why('إلغاء الدفعة — السبب؟')
      if (!r) return
      body = { action, reason: r }
    }
    try { await post('/pm/billings/' + id + '/step', body); toast('تمام'); reload() } catch (e) { toast(errMsg(e), true) }
  }
  const m = x.metrics
  return (
    <div className="stack">
      <div className="spread">
        <div className="row" style={{ gap: 16 }}>
          <span>مفوتر <b className="num">{money(m.billed)}</b></span><span>مستلم <b className="num">{money(m.collected)}</b></span>
          <span>ينتظر <b className="num">{money(m.receivable)}</b></span><span>باقي ما تفوتر <b className="num">{money(m.unbilled)}</b></span>
        </div>
        <button className="btn primary" onClick={() => setAdd(true)}>＋ دفعة</button>
      </div>
      <div className="card table-wrap" style={{ padding: 0 }}>
        <table className="table">
          <thead><tr><th>الدفعة</th><th>النوع</th><th>المبلغ</th><th>الاستحقاق</th><th>الحالة</th><th>المستلم</th><th /></tr></thead>
          <tbody>
            {x.billings.length === 0 && <tr><td colSpan={7} className="hint">لا توجد دفعات — أضف المقدمة والمستخلصات حسب العقد.</td></tr>}
            {x.billings.map((b) => {
              const late = !b.voidedAt && b.status !== 'paid' && b.dueDate && b.dueDate < x.today
              return (
                <tr key={b.id} style={{ opacity: b.voidedAt ? 0.45 : 1 }}>
                  <td>{b.title}{b.note && <div className="hint">{b.note}</div>}{b.voidedAt && <div className="hint">ملغاة: {b.voidReason}</div>}</td>
                  <td>{BILL_KIND[b.kind]}</td><td className="num">{money(b.amount, false)}</td>
                  <td className="num" style={{ color: late ? '#fda4af' : undefined }}>{fmtDate(b.dueDate)}{late && ' ⚠'}</td>
                  <td><Badge tone={b.status === 'paid' ? 'ok' : b.status === 'invoiced' ? 'info' : ''}>{BILL_ST[b.status]}</Badge></td>
                  <td className="num">{money(b.paidAmount, false)}{b.paidAt && <div className="hint">{fmtDateTime(b.paidAt)}</div>}</td>
                  <td><div className="row" style={{ gap: 4 }}>
                    {!b.voidedAt && b.status === 'planned' && <button className="btn sm soft" onClick={() => step(b.id, 'invoice')}>فوتر</button>}
                    {!b.voidedAt && b.status === 'invoiced' && <button className="btn sm success" onClick={() => step(b.id, 'pay', b.amount - b.paidAmount)}>استلام</button>}
                    {!b.voidedAt && b.paidAmount === 0 && <button className="btn sm ghost" onClick={() => step(b.id, 'void')}>إلغاء</button>}
                  </div></td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
      {add && <BillingModal x={x} onClose={() => setAdd(false)} onSaved={() => { setAdd(false); reload() }} />}
    </div>
  )
}

function BillingModal({ x, onClose, onSaved }: { x: Detail; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({ title: '', kind: x.billings.length === 0 && x.project.advancePct > 0 ? 'advance' : 'progress', amount: '', dueDate: '', note: '' })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const s = useSubmit(onSaved)
  const suggest = f.kind === 'advance' ? Math.round((x.metrics.revisedContract * x.project.advancePct) / 100) : f.kind === 'retention' ? Math.round(x.metrics.retention) : 0
  return (
    <Modal title="دفعة جديدة" onClose={onClose}
      footer={<><button className="btn primary" disabled={s.busy} onClick={() => s.run(() => post('/pm/projects/' + x.project.id + '/billings', { title: f.title, kind: f.kind, amount: n(f.amount), dueDate: nul(f.dueDate), note: nul(f.note) }))}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={s.err} />
      <div className="form">
        <Field label="العنوان" wide><input className="input" value={f.title} onChange={(e) => set('title', e.target.value)} placeholder="مثلاً: المستخلص رقم 1" autoFocus /></Field>
        <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => set('kind', e.target.value)}>{Object.entries(BILL_KIND).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <Field label="المبلغ (د.ع)" hint={suggest ? <button type="button" className="btn sm ghost" onClick={() => set('amount', String(suggest))}>حسب العقد: {money(suggest)}</button> : undefined}>
          <input className="input num" value={f.amount} onChange={(e) => set('amount', e.target.value.replace(/[^\d,]/g, ''))} />
        </Field>
        <Field label="تاريخ الاستحقاق"><input className="input" type="date" value={f.dueDate} onChange={(e) => set('dueDate', e.target.value)} /></Field>
        <Field label="ملاحظة" wide><input className="input" value={f.note} onChange={(e) => set('note', e.target.value)} /></Field>
      </div>
    </Modal>
  )
}

// ═══ الأوامر التغييرية ═══
export function ChangesSheet({ x, reload }: { x: Detail; reload: () => void }) {
  const [add, setAdd] = useState(false)
  const [f, setF] = useState({ title: '', reason: '', amount: '', days: '0' })
  const s = useSubmit(() => { setAdd(false); setF({ title: '', reason: '', amount: '', days: '0' }); reload() })
  const decide = async (id: string, decision: 'approved' | 'rejected') => {
    let note = ''
    if (decision === 'rejected') { const r = await why('سبب الرفض؟'); if (!r) return; note = r }
    try { await post('/pm/changes/' + id + '/decide', { decision, note }); toast(decision === 'approved' ? 'انوافق — العقد والمدة تحدّثن' : 'رُفض'); reload() } catch (e) { toast(errMsg(e), true) }
  }
  const signed = (v: string) => Number(v.replace(/[^\d-]/g, '')) || 0
  return (
    <div className="stack">
      <div className="spread">
        <p className="hint" style={{ margin: 0 }}>أي زيادة أو نقص في العمل بعد العقد. ولا تُحسب على العقد والمدة إلا بعد الموافقة — ومن طلبها لا يوافق عليها بنفسه.</p>
        <button className="btn primary" onClick={() => setAdd(true)}>＋ أمر تغييري</button>
      </div>
      <div className="card table-wrap" style={{ padding: 0 }}>
        <table className="table">
          <thead><tr><th>#</th><th>التغيير</th><th>المبلغ</th><th>الأيام</th><th>الحالة</th><th>من</th><th /></tr></thead>
          <tbody>
            {x.changes.length === 0 && <tr><td colSpan={7} className="hint">لا توجد أوامر تغييرية.</td></tr>}
            {x.changes.map((c) => (
              <tr key={c.id}>
                <td className="num">{c.code}</td><td><b>{c.title}</b><div className="hint">{c.reason}</div>{c.decisionNote && <div className="hint">القرار: {c.decisionNote}</div>}</td>
                <td className="num" style={{ color: c.amount < 0 ? '#fda4af' : '#67e8f9' }}>{c.amount > 0 ? '+' : ''}{money(c.amount, false)}</td>
                <td className="num">{c.days > 0 ? '+' : ''}{c.days}</td>
                <td><Badge tone={c.status === 'approved' ? 'ok' : c.status === 'rejected' ? 'danger' : 'warn'}>{CHANGE_ST[c.status]}</Badge></td>
                <td className="hint">طلبه {c.requestedByName}{c.decidedByName ? ' · قرره ' + c.decidedByName : ''}</td>
                <td><div className="row" style={{ gap: 4 }}>{c.status === 'pending' && <><button className="btn sm success" onClick={() => decide(c.id, 'approved')}>موافقة</button><button className="btn sm danger-soft" onClick={() => decide(c.id, 'rejected')}>رفض</button></>}</div></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {add && (
        <Modal title="أمر تغييري" onClose={() => setAdd(false)}
          footer={<><button className="btn primary" disabled={s.busy} onClick={() => s.run(() => post('/pm/projects/' + x.project.id + '/changes', { title: f.title, reason: f.reason, amount: signed(f.amount), days: signed(f.days) }), 'طُلب — ينتظر قراراً')}>اطلب</button><button className="btn" onClick={() => setAdd(false)}>إلغاء</button></>}>
          <ErrorBox error={s.err} />
          <div className="form">
            <Field label="العنوان" wide><input className="input" value={f.title} onChange={(e) => setF({ ...f, title: e.target.value })} autoFocus /></Field>
            <Field label="السبب" wide><textarea className="input" value={f.reason} onChange={(e) => setF({ ...f, reason: e.target.value })} /></Field>
            <Field label="تغيير المبلغ (د.ع)" hint="بالسالب للنقص"><input className="input num" value={f.amount} onChange={(e) => setF({ ...f, amount: e.target.value })} /></Field>
            <Field label="تغيير المدة (يوم)"><input className="input num" value={f.days} onChange={(e) => setF({ ...f, days: e.target.value })} /></Field>
          </div>
        </Modal>
      )}
    </div>
  )
}

// ═══ المخاطر ═══
export function RisksSheet({ x, opts, reload }: { x: Detail; opts: Options; reload: () => void }) {
  const [open, setOpen] = useState<Risk | 'new' | null>(null)
  const openRisks = x.risks.filter((r) => r.status === 'open')
  const cell = (p: number, i: number) => openRisks.filter((r) => r.probability === p && r.impact === i).length
  const close = async (r: Risk) => {
    const v = await askText('كيف حُلّ «' + r.title + '»؟', '', { multiline: true })
    if (!v) return
    try { await post('/pm/risks/' + r.id + '/close', { note: v }); reload() } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <div className="grid2" style={{ gridTemplateColumns: 'minmax(0, 1fr) minmax(0, 2fr)' }}>
      <div className="card">
        <h3 style={{ marginTop: 0 }}>المصفوفة (المفتوحة)</h3>
        <div className="pm-matrix">
          {[5, 4, 3, 2, 1].map((p) => [
            <div key={'a' + p} className="ax">{p}</div>,
            ...[1, 2, 3, 4, 5].map((i) => <div key={p + '-' + i} className="c" style={{ background: riskTone(p * i), opacity: cell(p, i) ? 1 : 0.28 }}>{cell(p, i) || ''}</div>),
          ])}
          <div />{[1, 2, 3, 4, 5].map((i) => <div key={'b' + i} className="ax">{i}</div>)}
        </div>
        <p className="hint">عمودي = الاحتمال · أفقي = الأثر · 15 فما فوق = إنذار أحمر باللوحة.</p>
      </div>
      <div className="stack">
        <div className="spread"><h3 style={{ margin: 0 }}>المخاطر والمشاكل</h3><button className="btn primary" onClick={() => setOpen('new')}>＋ خطر / مشكلة</button></div>
        {x.risks.length === 0 && <p className="hint">لا توجد مخاطر مسجلة. سجّل أي شيء قد يؤخّر أو يكلّف: شحنة، تصريح، طقس، دفعة…</p>}
        {x.risks.map((r) => (
          <div key={r.id} className="card" style={{ opacity: r.status === 'closed' ? 0.5 : 1, borderColor: r.status === 'open' && r.probability * r.impact >= 15 ? '#fb7185' : undefined }}>
            <div className="spread">
              <b>{r.kind === 'issue' ? '● مشكلة: ' : '◌ خطر: '}{r.title}</b>
              <span className="edx-badge" style={{ background: riskTone(r.probability * r.impact), color: '#fff', borderColor: 'transparent' }}>{r.probability}×{r.impact} = {r.probability * r.impact}</span>
            </div>
            {r.detail && <p className="hint" style={{ margin: '4px 0' }}>{r.detail}</p>}
            <div className="hint">المعالجة: {r.mitigation ?? '—'} · المسؤول: {r.ownerName ?? '—'} · الموعد: {fmtDate(r.dueDate)}</div>
            {r.status === 'closed' ? <div className="hint">✓ أُغلق: {r.closeNote}</div> : (
              <div className="row" style={{ gap: 6, marginTop: 8 }}><button className="btn sm" onClick={() => setOpen(r)}>تعديل</button><button className="btn sm success" onClick={() => close(r)}>حُلّ</button></div>
            )}
          </div>
        ))}
      </div>
      {open && <RiskModal x={x} opts={opts} risk={open === 'new' ? undefined : open} onClose={() => setOpen(null)} onSaved={() => { setOpen(null); reload() }} />}
    </div>
  )
}

function RiskModal({ x, opts, risk, onClose, onSaved }: { x: Detail; opts: Options; risk?: Risk; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({ kind: risk?.kind ?? 'risk', title: risk?.title ?? '', detail: risk?.detail ?? '', probability: String(risk?.probability ?? 3), impact: String(risk?.impact ?? 3), ownerId: risk?.ownerId ?? '', mitigation: risk?.mitigation ?? '', dueDate: risk?.dueDate ?? '' })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const s = useSubmit(onSaved)
  const save = () => s.run(() => {
    const body = { kind: f.kind, title: f.title, detail: nul(f.detail), probability: n(f.probability), impact: n(f.impact), ownerId: nul(f.ownerId), mitigation: nul(f.mitigation), dueDate: nul(f.dueDate) }
    return risk ? put('/pm/risks/' + risk.id, body) : post('/pm/projects/' + x.project.id + '/risks', body)
  })
  const lv = ['', '1 ضعيف', '2', '3 متوسط', '4', '5 عالي']
  return (
    <Modal title={risk ? 'تعديل الخطر' : 'خطر أو مشكلة'} onClose={onClose}
      footer={<><button className="btn primary" disabled={s.busy} onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={s.err} />
      <div className="form">
        <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => set('kind', e.target.value)}><option value="risk">خطر (ممكن يصير)</option><option value="issue">مشكلة (صايرة)</option></select></Field>
        <Field label="العنوان" wide><input className="input" value={f.title} onChange={(e) => set('title', e.target.value)} autoFocus /></Field>
        <Field label="الاحتمال"><select className="input" value={f.probability} onChange={(e) => set('probability', e.target.value)}>{[1, 2, 3, 4, 5].map((v) => <option key={v} value={v}>{lv[v]}</option>)}</select></Field>
        <Field label="الأثر"><select className="input" value={f.impact} onChange={(e) => set('impact', e.target.value)}>{[1, 2, 3, 4, 5].map((v) => <option key={v} value={v}>{lv[v]}</option>)}</select></Field>
        <Field label="المسؤول"><select className="input" value={f.ownerId} onChange={(e) => set('ownerId', e.target.value)}><option value="">—</option>{opts.people.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}</select></Field>
        <Field label="موعد المعالجة"><input className="input" type="date" value={f.dueDate} onChange={(e) => set('dueDate', e.target.value)} /></Field>
        <Field label="التفاصيل" wide><textarea className="input" value={f.detail} onChange={(e) => set('detail', e.target.value)} /></Field>
        <Field label="خطة المعالجة" wide><textarea className="input" value={f.mitigation} onChange={(e) => set('mitigation', e.target.value)} /></Field>
      </div>
    </Modal>
  )
}

// ═══ يومية الموقع + التقرير اليومي الكامل (الموجة الثانية ١٦) ═══
export function LogsSheet({ x, reload }: { x: Detail; reload: () => void }) {
  const [f, setF] = useState({ logDate: today(), workers: '', weather: '', summary: '', problems: '' })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const [range, setRange] = useState(() => ({ from: daysAgo(13), to: today() }))
  const [tick, setTick] = useState(0)
  const daily = useLoad(() => api<DailyReport>(`/pm/projects/${x.project.id}/daily?from=${range.from}&to=${range.to}`), [x.project.id, range.from, range.to, tick])
  const s = useSubmit(() => { setTick((t) => t + 1); reload() })
  const pick = (d: string) => {
    const l = x.logs.find((g) => g.logDate === d)
    setF(l ? { logDate: d, workers: String(l.workers), weather: l.weather ?? '', summary: l.summary, problems: l.problems ?? '' } : { logDate: d, workers: '', weather: '', summary: '', problems: '' })
  }
  const cur = x.logs.find((g) => g.logDate === f.logDate)
  // سطور اليوم المختار: من التقرير إذا اليوم داخل المدة، وإلا نوسّع المدة لتشمله
  const inRange = f.logDate >= range.from && f.logDate <= range.to
  return (
    <div className="stack">
      <div className="grid2">
        <div className="card">
          <h3 style={{ marginTop: 0 }}>يومية {fmtDate(f.logDate)}</h3>
          <ErrorBox error={s.err} />
          <div className="form">
            <Field label="اليوم"><input className="input" type="date" max={today()} value={f.logDate} onChange={(e) => pick(e.target.value)} /></Field>
            <Field label="عدد العمال"><input className="input num" value={f.workers} onChange={(e) => set('workers', e.target.value.replace(/\D/g, ''))} /></Field>
            <Field label="الجو"><input className="input" value={f.weather} onChange={(e) => set('weather', e.target.value)} placeholder="مشمس، غبار، مطر…" /></Field>
            <Field label="ما الذي أُنجز" wide><textarea className="input" value={f.summary} onChange={(e) => set('summary', e.target.value)} /></Field>
            <Field label="المشاكل والعوائق" wide><textarea className="input" value={f.problems} onChange={(e) => set('problems', e.target.value)} /></Field>
          </div>
          <button className="btn primary" style={{ marginTop: 10 }} disabled={s.busy}
            onClick={() => s.run(() => post('/pm/projects/' + x.project.id + '/logs', { logDate: f.logDate, workers: n(f.workers), weather: nul(f.weather), summary: f.summary, problems: nul(f.problems) }), 'حُفظت اليومية')}>حفظ اليومية</button>
          <p className="hint">يومية وحدة لكل يوم — إذا رجعت لنفس اليوم تتعدّل.</p>
        </div>
        <div className="card">
          <h3 style={{ marginTop: 0 }}>العمالة والمعدات والتوقفات · {fmtDate(f.logDate)}</h3>
          {!inRange && cur ? (
            <button className="btn soft" onClick={() => setRange({ from: f.logDate, to: f.logDate > range.to ? f.logDate : range.to })}>اعرض سطور هذا اليوم</button>
          ) : (
            <DayLines logId={cur?.id ?? null} date={f.logDate} lines={daily.data?.lines ?? []} onChange={() => { setTick((t) => t + 1); reload() }} />
          )}
        </div>
      </div>
      <div className="card stack">
        <div className="spread" style={{ flexWrap: 'wrap' }}>
          <h3 style={{ margin: 0 }}>مخطط الموارد</h3>
          <div className="row" style={{ gap: 8 }}>
            <input className="input" type="date" style={{ width: 160 }} value={range.from} max={range.to} onChange={(e) => e.target.value && setRange({ ...range, from: e.target.value })} />
            <span className="hint">إلى</span>
            <input className="input" type="date" style={{ width: 160 }} value={range.to} min={range.from} max={today()} onChange={(e) => e.target.value && setRange({ ...range, to: e.target.value })} />
          </div>
        </div>
        <ErrorBox error={daily.error} />
        {daily.data && <ResourceChart r={daily.data} />}
      </div>
      {x.logs.length === 0 && <p className="hint">لا توجد يوميات بعد.</p>}
      <div className="pm-cards">
        {x.logs.map((l) => {
          const dd = daily.data?.days.find((d) => d.date === l.logDate)
          return (
            <button key={l.id} className="pm-card" onClick={() => pick(l.logDate)}>
              <div className="top"><h4>{fmtDate(l.logDate)}</h4><span className="hint">{l.workers} عامل{l.weather ? ' · ' + l.weather : ''}</span></div>
              <div>{l.summary}</div>
              {l.problems && <div style={{ color: '#fda4af', fontSize: 13 }}>⚠ {l.problems}</div>}
              {dd && (dd.manHours > 0 || dd.stopHours > 0) && (
                <div className="meta">{dd.manHours ? dd.manHours + ' رجل·ساعة' : ''}{dd.equipHours ? ' · ' + dd.equipHours + ' معدة·ساعة' : ''}{dd.stopHours ? ' · توقف ' + dd.stopHours + ' س' : ''}</div>
              )}
              <div className="meta">{l.createdByName}</div>
            </button>
          )
        })}
      </div>
    </div>
  )
}

