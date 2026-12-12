import { useMemo, useState } from 'react'
import { Badge, Empty, ErrorBox, Field, Kpi, Loading, Modal, PageHead } from '../kit'
import { api, askText, errMsg, fmtDate, money, post, toast, today, useLoad, type Tone } from '../kitlib'
import type { Detail } from './types'
import { PurchaseModal } from './Purchases'

// ═══ 📦 طلبات المواد من الموقع للمخزن (الموجة الثانية ٣١) ═══
// الموقع يطلب من كتالوج المخزن بكمية وموعد، والمخزن يوافق سطراً سطراً أو يرفض، ثم يصرف على دفعات من
// موقع مخزن (حركة صرف لمشروع، وكلفتها على المشروع)، والموقع يؤكد الاستلام. القواعد كلها بالخادم.

type Line = {
  id: string; productId: string; product: string; model: string | null; unit: string | null
  qty: number; approvedQty: number | null; issuedQty: number; stock: number; note: string | null
}
type IssueLine = { lineId: string; product: string; unit: string | null; qty: number; unitCost: number | null }
type Issue = {
  id: string; code: string; location: string; issuedOn: string; cost: number | null; receivedOn: string | null; receivedBy: string | null
  waitDays: number | null; createdByName: string; voidedAt: string | null; voidReason: string | null; lines: IssueLine[]
}
type Req = {
  id: string; projectId: string; projectName: string; projectCode: string; code: string; neededBy: string; daysLeft: number
  note: string | null; status: 'submitted' | 'approved' | 'rejected' | 'cancelled' | 'closed'; decidedOn: string | null; decidedByName: string | null
  decisionNote: string | null; closedAt: string | null; closeNote: string | null; createdByName: string; createdAt: string
  lines: Line[]; issues: Issue[]; remaining: number; shortage: boolean
}
type Summary = { submitted: number; toIssue: number; late: number; shortage: number; unreceived: number; cost: number }
type Data = { requests: Req[]; summary: Summary }
export type Product = { id: string; name: string; model: string | null; unit: string | null; stock: number; byLocation: Record<string, number> }
export type Catalog = { products: Product[]; locations: { id: string; name: string }[] }

const q = (v: number) => (Math.round(v * 100) / 100).toLocaleString('en-US')
const nul = (s: string) => (s.trim() ? s.trim() : null)
const left = (l: Line) => Math.max(0, (l.approvedQty ?? 0) - l.issuedQty)

function state(r: Req): { label: string; tone: Tone | '' } {
  switch (r.status) {
    case 'submitted': return { label: 'بانتظار قرار المخزن', tone: 'warn' }
    case 'approved': return r.daysLeft < 0 ? { label: 'متأخر عن موعده', tone: 'danger' } : { label: 'موافق عليه، قيد الصرف', tone: 'info' }
    case 'closed': return { label: r.closeNote ? 'أُغلق' : 'صُرف كاملاً', tone: 'ok' }
    case 'rejected': return { label: 'مرفوض', tone: 'danger' }
    default: return { label: 'ملغى', tone: '' }
  }
}

function RequestModal({ pid, cat, onClose, onSaved }: { pid: string; cat: Catalog; onClose: () => void; onSaved: () => void }) {
  const [neededBy, setNeededBy] = useState(today())
  const [note, setNote] = useState('')
  const [rows, setRows] = useState<{ name: string; qty: string; note: string }[]>([{ name: '', qty: '', note: '' }])
  const [err, setErr] = useState<string | null>(null)
  const byName = useMemo(() => new Map(cat.products.map((p) => [p.name, p])), [cat])
  const set = (i: number, k: 'name' | 'qty' | 'note', v: string) => setRows((o) => o.map((r, j) => (j === i ? { ...r, [k]: v } : r)))
  const save = async () => {
    const lines = []
    for (const r of rows) {
      if (!r.name.trim() && !r.qty.trim()) continue
      const p = byName.get(r.name.trim())
      if (!p) { setErr('اختر «' + (r.name || 'المادة') + '» من الكتالوج'); return }
      lines.push({ productId: p.id, qty: Number(r.qty), note: nul(r.note) })
    }
    try {
      await post('/pm/projects/' + pid + '/materials', { neededBy, note: nul(note), lines })
      toast('أُرسل الطلب للمخزن'); onSaved()
    } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title="طلب مواد للمخزن" onClose={onClose}
      footer={<><button className="btn primary" onClick={save}>إرسال الطلب</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="مطلوبة قبل"><input className="input" type="date" value={neededBy} onChange={(e) => setNeededBy(e.target.value)} /></Field>
        <Field label="ملاحظات" wide><input className="input" value={note} onChange={(e) => setNote(e.target.value)} placeholder="لأي عمل، ومن يستلم بالموقع" /></Field>
      </div>
      <datalist id="mr-products">{cat.products.map((p) => <option key={p.id} value={p.name}>{p.model ?? ''}</option>)}</datalist>
      <div className="table-wrap">
        <table className="table">
          <thead><tr><th>المادة</th><th>الكمية</th><th>بالمخزن</th><th>ملاحظة</th></tr></thead>
          <tbody>{rows.map((r, i) => {
            const p = byName.get(r.name.trim())
            return (
              <tr key={i}>
                <td><input className="input" list="mr-products" aria-label="المادة" value={r.name} onChange={(e) => set(i, 'name', e.target.value)} placeholder="ابحث في الكتالوج" /></td>
                <td style={{ width: 110 }}><input className="input" type="number" min={0} step="any" aria-label="الكمية" value={r.qty} onChange={(e) => set(i, 'qty', e.target.value)} /></td>
                <td className="hint" style={{ whiteSpace: 'nowrap' }}>{p ? q(p.stock) + ' ' + (p.unit ?? '') : '—'}</td>
                <td><input className="input" aria-label="ملاحظة" value={r.note} onChange={(e) => set(i, 'note', e.target.value)} /></td>
              </tr>
            )
          })}</tbody>
        </table>
      </div>
      <button className="btn sm" onClick={() => setRows((o) => [...o, { name: '', qty: '', note: '' }])}>＋ مادة</button>
    </Modal>
  )
}

function DecideModal({ r, onClose, onSaved }: { r: Req; onClose: () => void; onSaved: () => void }) {
  const [qty, setQty] = useState<Record<string, string>>(() => Object.fromEntries(r.lines.map((l) => [l.id, String(l.qty)])))
  const [note, setNote] = useState('')
  const [err, setErr] = useState<string | null>(null)
  const send = async (decision: 'approved' | 'rejected') => {
    try {
      await post('/pm/materials/' + r.id + '/decide', {
        decision, note: nul(note), lines: decision === 'approved' ? r.lines.map((l) => ({ lineId: l.id, approvedQty: Number(qty[l.id] || 0) })) : [],
      })
      toast(decision === 'approved' ? 'وُوفق على الطلب' : 'رُفض الطلب'); onSaved()
    } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title={'قرار المخزن: ' + r.code + (r.projectName ? ' · ' + r.projectName : '')} onClose={onClose}
      footer={<><button className="btn primary" onClick={() => send('approved')}>موافقة</button><button className="btn" onClick={() => send('rejected')}>رفض الطلب كله</button><button className="btn ghost" onClick={onClose}>إغلاق</button></>}>
      <ErrorBox error={err} />
      <p className="hint">عدّل الكمية الموافق عليها لكل مادة. صفر يعني أن المادة لن تُصرف من المخزن.</p>
      <div className="table-wrap">
        <table className="table">
          <thead><tr><th>المادة</th><th>المطلوب</th><th>بالمخزن</th><th>الموافق عليه</th></tr></thead>
          <tbody>{r.lines.map((l) => (
            <tr key={l.id}>
              <td>{l.product}{l.note && <div className="hint">{l.note}</div>}</td>
              <td>{q(l.qty)} {l.unit}</td>
              <td style={l.stock < l.qty ? { color: 'var(--cmd-crimson)' } : undefined}>{q(l.stock)}</td>
              <td style={{ width: 120 }}><input className="input" type="number" min={0} step="any" aria-label={'الموافق عليه ' + l.product} value={qty[l.id]} onChange={(e) => setQty((o) => ({ ...o, [l.id]: e.target.value }))} /></td>
            </tr>
          ))}</tbody>
        </table>
      </div>
      <Field label="ملاحظة القرار (إلزامية عند الرفض)" wide><input className="input" value={note} onChange={(e) => setNote(e.target.value)} /></Field>
    </Modal>
  )
}

function IssueModal({ r, cat, onClose, onSaved }: { r: Req; cat: Catalog; onClose: () => void; onSaved: () => void }) {
  const [loc, setLoc] = useState(cat.locations[0]?.id ?? '')
  const [on, setOn] = useState(today())
  const prod = useMemo(() => new Map(cat.products.map((p) => [p.id, p])), [cat])
  const open = r.lines.filter((l) => left(l) > 0)
  const avail = (l: Line) => prod.get(l.productId)?.byLocation[loc] ?? 0
  const [qty, setQty] = useState<Record<string, string>>(() => Object.fromEntries(open.map((l) => [l.id, String(Math.min(left(l), prod.get(l.productId)?.byLocation[cat.locations[0]?.id ?? ''] ?? 0))])))
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    try {
      await post('/pm/materials/' + r.id + '/issue', { locationId: loc, issuedOn: on, lines: open.map((l) => ({ lineId: l.id, qty: Number(qty[l.id] || 0) })) })
      toast('صُرفت الدفعة'); onSaved()
    } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title={'صرف دفعة: ' + r.code + (r.projectName ? ' · ' + r.projectName : '')} onClose={onClose}
      footer={<><button className="btn primary" onClick={save}>صرف</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="من موقع المخزن"><select className="input" value={loc} onChange={(e) => setLoc(e.target.value)}>{cat.locations.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}</select></Field>
        <Field label="تاريخ الصرف"><input className="input" type="date" value={on} onChange={(e) => setOn(e.target.value)} /></Field>
      </div>
      <div className="table-wrap">
        <table className="table">
          <thead><tr><th>المادة</th><th>الباقي للصرف</th><th>بهذا الموقع</th><th>يُصرف الآن</th></tr></thead>
          <tbody>{open.map((l) => (
            <tr key={l.id}>
              <td>{l.product}</td>
              <td>{q(left(l))} {l.unit}</td>
              <td style={avail(l) < left(l) ? { color: 'var(--cmd-crimson)' } : undefined}>{q(avail(l))}</td>
              <td style={{ width: 120 }}><input className="input" type="number" min={0} step="any" aria-label={'يُصرف ' + l.product} value={qty[l.id]} onChange={(e) => setQty((o) => ({ ...o, [l.id]: e.target.value }))} /></td>
            </tr>
          ))}</tbody>
        </table>
      </div>
      <p className="hint">تُسجَّل حركة صرف للمشروع في المخزن، وتُكتب كلفة الدفعة مصروف مواد على المشروع من متوسط كلفة الاستلام.</p>
    </Modal>
  )
}

function ReceiveModal({ i, onClose, onSaved }: { i: Issue; onClose: () => void; onSaved: () => void }) {
  const [on, setOn] = useState(today())
  const [by, setBy] = useState('')
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    try { await post('/pm/material-issues/' + i.id + '/receive', { receivedOn: on, receivedBy: nul(by) }); toast('تأكد الاستلام'); onSaved() } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title={'استلام الموقع لـ' + i.code} onClose={onClose}
      footer={<><button className="btn primary" onClick={save}>تأكيد</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="تاريخ الاستلام"><input className="input" type="date" value={on} onChange={(e) => setOn(e.target.value)} /></Field>
        <Field label="المستلم بالموقع"><input className="input" value={by} onChange={(e) => setBy(e.target.value)} placeholder="الاسم والصفة" /></Field>
      </div>
    </Modal>
  )
}

function Kpis({ s }: { s: Summary }) {
  return (
    <div className="pm-kpis">
      <Kpi k="بانتظار قرار المخزن" v={s.submitted} tone={s.submitted ? 'warn' : ''} />
      <Kpi k="قيد الصرف" v={s.toIssue} h={s.late ? s.late + ' فات موعدها' : 'ضمن مواعيدها'} tone={s.late ? 'bad' : ''} />
      <Kpi k="نقص في المخزن" v={s.shortage} h="الباقي أكبر من الرصيد كله" tone={s.shortage ? 'bad' : ''} />
      <Kpi k="دفعات بلا تأكيد استلام" v={s.unreceived} tone={s.unreceived ? 'warn' : ''} h={'كلفة المصروف ' + money(s.cost)} />
    </div>
  )
}

type Act = { k: 'decide' | 'issue' | 'buy'; r: Req } | { k: 'receive'; i: Issue } | { k: 'new' }

function Requests({ list, cat, withProject, onAct, onDone, onOpen }: {
  list: Req[]; cat: Catalog | null; withProject?: boolean; onAct: (a: Act) => void; onDone: () => void; onOpen?: (id: string) => void
}) {
  const reasoned = async (url: string, msg: string, ok: string) => {
    const why = await askText(msg)
    if (!why) return
    try { await post(url, { reason: why }); toast(ok); onDone() } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <div className="stack">{list.map((r) => {
      const st = state(r)
      const live = r.status === 'submitted' || r.status === 'approved'
      const issued = r.issues.some((i) => !i.voidedAt)
      return (
        <div key={r.id} className="card" style={{ opacity: live ? 1 : 0.7 }}>
          <div className="spread" style={{ alignItems: 'flex-start' }}>
            <div>
              <b>{r.code}</b>{withProject && <> · {r.projectName} <span className="hint">({r.projectCode})</span></>} <Badge tone={st.tone}>{st.label}</Badge>
              {r.shortage && <> <Badge tone="danger">نقص بالمخزن</Badge></>}
              <div className="hint">مطلوبة قبل {fmtDate(r.neededBy)}{live && r.daysLeft >= 0 ? ' (باقٍ ' + r.daysLeft + ' يوماً)' : ''} · طلبها {r.createdByName}{r.note ? ' · ' + r.note : ''}</div>
              {r.decisionNote && <div className="hint">قرار المخزن: {r.decisionNote}</div>}
              {r.closeNote && <div className="hint">{r.status === 'cancelled' ? 'سبب الإلغاء' : 'سبب الإغلاق'}: {r.closeNote}</div>}
            </div>
            <div className="row" style={{ gap: 4, flexWrap: 'wrap' }}>
              {withProject && onOpen && <button className="btn sm ghost" onClick={() => onOpen(r.projectId)}>افتح المشروع</button>}
              {r.status === 'submitted' && <button className="btn sm primary" onClick={() => onAct({ k: 'decide', r })}>قرار المخزن</button>}
              {r.status === 'approved' && r.remaining > 0 && cat && <button className="btn sm primary" onClick={() => onAct({ k: 'issue', r })}>صرف دفعة</button>}
              {r.status === 'approved' && r.shortage && cat && <button className="btn sm" onClick={() => onAct({ k: 'buy', r })}>أمر شراء للنقص</button>}
              {live && !issued && <button className="btn sm ghost" onClick={() => reasoned('/pm/materials/' + r.id + '/cancel', 'إلغاء ' + r.code + ' — السبب؟', 'أُلغي الطلب')}>إلغاء</button>}
              {r.status === 'approved' && issued && <button className="btn sm ghost" onClick={() => reasoned('/pm/materials/' + r.id + '/close', 'إغلاق ' + r.code + ' والباقي لن يُصرف — السبب؟', 'أُغلق الطلب')}>إغلاق</button>}
            </div>
          </div>
          <div className="table-wrap" style={{ marginTop: 8 }}>
            <table className="table">
              <thead><tr><th>المادة</th><th>المطلوب</th><th>الموافق عليه</th><th>المصروف</th><th>الرصيد الآن</th></tr></thead>
              <tbody>{r.lines.map((l) => (
                <tr key={l.id} style={{ opacity: l.approvedQty === 0 ? 0.55 : 1 }}>
                  <td>{l.product}{l.model && <span className="hint"> · {l.model}</span>}{l.note && <div className="hint">{l.note}</div>}</td>
                  <td>{q(l.qty)} {l.unit}</td>
                  <td>{l.approvedQty == null ? '—' : l.approvedQty === 0 ? 'لا يُصرف' : q(l.approvedQty)}</td>
                  <td>{l.issuedQty ? q(l.issuedQty) : '—'}</td>
                  <td style={r.status === 'approved' && left(l) > l.stock ? { color: 'var(--cmd-crimson)' } : undefined}>{q(l.stock)}</td>
                </tr>
              ))}</tbody>
            </table>
          </div>
          {r.issues.length > 0 && (
            <div className="stack" style={{ marginTop: 8, gap: 6 }}>{r.issues.map((i) => (
              <div key={i.id} className="spread" style={{ opacity: i.voidedAt ? 0.55 : 1 }}>
                <span>
                  <b>{i.code}</b> <span className="hint">من {i.location} · {fmtDate(i.issuedOn)} · {i.lines.map((x) => x.product + ' ' + q(x.qty)).join('، ')}{i.cost ? ' · ' + money(i.cost) : ' · بلا كلفة معروفة'}</span>
                  {i.voidedAt ? <div className="hint">ملغاة: {i.voidReason}</div>
                    : i.receivedOn ? <div className="hint">استلمها {i.receivedBy} في {fmtDate(i.receivedOn)}</div>
                      : <div><Badge tone={(i.waitDays ?? 0) > 3 ? 'danger' : 'warn'}>لم يؤكد الموقع الاستلام</Badge> <span className="hint">منذ {i.waitDays} يوماً</span></div>}
                </span>
                {!i.voidedAt && !i.receivedOn && <span className="row" style={{ gap: 4 }}>
                  <button className="btn sm" onClick={() => onAct({ k: 'receive', i })}>تأكيد الاستلام</button>
                  <button className="btn sm ghost" onClick={() => reasoned('/pm/material-issues/' + i.id + '/void', 'إلغاء ' + i.code + ' وإرجاعها للمخزن — السبب؟', 'أُلغيت الدفعة وأُرجعت للمخزن')}>إلغاء</button>
                </span>}
              </div>
            ))}</div>
          )}
        </div>
      )
    })}</div>
  )
}

function useMaterials(path: string) {
  const d = useLoad(() => api<Data>(path), [path])
  const cat = useLoad(() => api<Catalog>('/pm/materials/catalog'), [])
  const [act, setAct] = useState<Act | null>(null)
  const done = () => { setAct(null); d.reload(); cat.reload() }
  return { d, cat, act, setAct, done }
}

function Modals({ act, cat, pid, onClose, onDone }: { act: Act | null; cat: Catalog | null; pid?: string; onClose: () => void; onDone: () => void }) {
  if (!act) return null
  if (act.k === 'new' && pid && cat) return <RequestModal pid={pid} cat={cat} onClose={onClose} onSaved={onDone} />
  if (act.k === 'decide') return <DecideModal r={act.r} onClose={onClose} onSaved={onDone} />
  if (act.k === 'issue' && cat) return <IssueModal r={act.r} cat={cat} onClose={onClose} onSaved={onDone} />
  if (act.k === 'receive') return <ReceiveModal i={act.i} onClose={onClose} onSaved={onDone} />
  if (act.k === 'buy' && cat) {
    const lines = act.r.lines.map((l) => ({ productId: l.productId, qty: Math.ceil((left(l) - l.stock) * 100) / 100 })).filter((l) => l.qty > 0)
    return <PurchaseModal cat={cat} seed={{ projectId: act.r.projectId, requestId: act.r.id, title: 'نقص ' + act.r.code, lines }} onClose={onClose} onSaved={onDone} />
  }
  return null
}

/** تبويب «طلبات المواد» بالمشروع. */
export function MaterialsSheet({ x, reload }: { x: Detail; reload: () => void }) {
  const pid = x.project.id
  const { d, cat, act, setAct, done } = useMaterials('/pm/projects/' + pid + '/materials')
  const [showOld, setShowOld] = useState(false)
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const finish = () => { done(); reload() }
  const rows = d.data.requests.filter((r) => showOld || r.status === 'submitted' || r.status === 'approved')
  return (
    <div className="stack">
      <Kpis s={d.data.summary} />
      <div className="spread">
        <label className="row" style={{ gap: 6 }}><input type="checkbox" checked={showOld} onChange={(e) => setShowOld(e.target.checked)} /> أظهر المغلق والمرفوض والملغى</label>
        <button className="btn sm primary" disabled={!cat.data} onClick={() => setAct({ k: 'new' })}>＋ طلب مواد</button>
      </div>
      {rows.length === 0 ? <Empty icon="📦" title="لا طلبات مواد مفتوحة" reason="اطلب المواد من كتالوج المخزن بكمياتها وموعد الحاجة. المخزن يوافق ويصرف على دفعات، والموقع يؤكد الاستلام، وكلفة كل دفعة تُكتب على المشروع." />
        : <Requests list={rows} cat={cat.data} onAct={setAct} onDone={finish} />}
      <Modals act={act} cat={cat.data} pid={pid} onClose={() => setAct(null)} onDone={finish} />
    </div>
  )
}

/** صفحة المخزن: طلبات المواد المفتوحة من كل المواقع. */
export function MaterialsPage({ onOpen }: { onOpen: (id: string) => void }) {
  const { d, cat, act, setAct, done } = useMaterials('/pm/materials')
  const [showOld, setShowOld] = useState(false)
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const rows = d.data.requests.filter((r) => showOld || r.status === 'submitted' || r.status === 'approved')
  return (
    <div className="edx stack">
      <PageHead title="طلبات المواد" sub="طلبات كل المواقع للمخزن: بانتظار القرار والصرف أولاً بالأقرب موعداً — الطلب الجديد يُسجَّل من تبويب «طلبات المواد» داخل المشروع" />
      <Kpis s={d.data.summary} />
      <label className="row" style={{ gap: 6 }}><input type="checkbox" checked={showOld} onChange={(e) => setShowOld(e.target.checked)} /> أظهر ما أُغلق خلال 30 يوماً</label>
      {rows.length === 0 ? <Empty icon="📦" title="لا طلبات مفتوحة" reason="طلبات المواد تُسجَّل من تبويب «طلبات المواد» داخل كل مشروع." />
        : <Requests list={rows} cat={cat.data} withProject onAct={setAct} onDone={done} onOpen={onOpen} />}
      <Modals act={act} cat={cat.data} onClose={() => setAct(null)} onDone={done} />
    </div>
  )
}
