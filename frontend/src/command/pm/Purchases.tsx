import { useMemo, useState } from 'react'
import { Badge, Empty, ErrorBox, Field, Kpi, Loading, Modal, PageHead } from '../kit'
import { api, askText, errMsg, fmtDate, money, post, toast, today, useLoad, type Tone } from '../kitlib'
import type { Catalog } from './Materials'
import type { Party } from './types'

// ═══ 🧾 أوامر الشراء من الموردين (الموجة الثانية ٣٢) ═══
// نقص طلب مواد أو حاجة المخزن ← أمر شراء لمورد بالأسعار ← استلام على دفعات بموقع مخزن بسعر الأمر، فيصير
// متوسط كلفة المخزن حقيقياً ومنه تنحسب كلفة صرف المواد على المشاريع. القواعد كلها بالخادم.

type Line = { id: string; productId: string; product: string; unit: string | null; qty: number; unitPrice: number; received: number }
type Receipt = { id: string; code: string; location: string; receivedOn: string; note: string | null; createdByName: string; voidedAt: string | null; voidReason: string | null; lines: { product: string; qty: number }[] }
type Order = {
  id: string; code: string; partyId: string; party: string; partyPhone: string | null; projectId: string | null; projectName: string | null
  requestId: string | null; requestCode: string | null; locationId: string; location: string; orderedOn: string; expectedOn: string | null
  lateDays: number | null; note: string | null; status: 'ordered' | 'closed' | 'cancelled'; closedAt: string | null; closeNote: string | null
  createdByName: string; lines: Line[]; receipts: Receipt[]; total: number; received: number
}
type Summary = { open: number; late: number; pending: number; received: number }
type Data = { orders: Order[]; summary: Summary }
export type PoSeed = { projectId?: string; requestId?: string; title?: string; lines: { productId: string; qty: number }[] }

const q = (v: number) => (Math.round(v * 100) / 100).toLocaleString('en-US')
const nul = (s: string) => (s.trim() ? s.trim() : null)

function state(o: Order): { label: string; tone: Tone | '' } {
  if (o.status === 'cancelled') return { label: 'ملغى', tone: '' }
  if (o.status === 'closed') return { label: o.closeNote ? 'أُغلق' : 'استُلم كاملاً', tone: 'ok' }
  if (o.lateDays != null) return { label: 'متأخر ' + o.lateDays + ' يوماً', tone: 'danger' }
  return { label: o.received > 0 ? 'استُلم جزئياً' : 'بانتظار المورد', tone: o.received > 0 ? 'info' : 'warn' }
}

/** نافذة أمر شراء جديد، وتنفتح من نقص طلب مواد بسطور جاهزة. */
export function PurchaseModal({ cat, seed, onClose, onSaved }: { cat: Catalog; seed?: PoSeed; onClose: () => void; onSaved: () => void }) {
  const parties = useLoad(() => api<Party[]>('/pm/parties'), [])
  const byName = useMemo(() => new Map(cat.products.map((p) => [p.name, p])), [cat])
  const byId = useMemo(() => new Map(cat.products.map((p) => [p.id, p])), [cat])
  const [f, setF] = useState({ partyId: '', locationId: cat.locations[0]?.id ?? '', orderedOn: today(), expectedOn: '', note: '' })
  const [rows, setRows] = useState<{ name: string; qty: string; price: string }[]>(() =>
    seed?.lines.length ? seed.lines.map((l) => ({ name: byId.get(l.productId)?.name ?? '', qty: String(l.qty), price: '' })) : [{ name: '', qty: '', price: '' }])
  const [err, setErr] = useState<string | null>(null)
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const setRow = (i: number, k: 'name' | 'qty' | 'price', v: string) => setRows((o) => o.map((r, j) => (j === i ? { ...r, [k]: v } : r)))
  const total = rows.reduce((s, r) => s + Math.round((Number(r.qty) || 0) * (Number(r.price) || 0)), 0)
  const save = async () => {
    const lines = []
    for (const r of rows) {
      if (!r.name.trim() && !r.qty.trim()) continue
      const p = byName.get(r.name.trim())
      if (!p) { setErr('اختر «' + (r.name || 'المادة') + '» من الكتالوج'); return }
      lines.push({ productId: p.id, qty: Number(r.qty), unitPrice: Number(r.price) })
    }
    try {
      await post('/pm/purchase-orders', {
        partyId: f.partyId, locationId: f.locationId, orderedOn: f.orderedOn, expectedOn: nul(f.expectedOn), note: nul(f.note),
        projectId: seed?.projectId ?? null, requestId: seed?.requestId ?? null, lines,
      })
      toast('سُجّل أمر الشراء'); onSaved()
    } catch (e) { setErr(errMsg(e)) }
  }
  const suppliers = (parties.data ?? []).slice().sort((a, b) => Number(b.trade === 'supplier') - Number(a.trade === 'supplier'))
  return (
    <Modal title={'أمر شراء' + (seed?.title ? ': ' + seed.title : '')} onClose={onClose}
      footer={<><button className="btn primary" onClick={save}>حفظ ({money(total)})</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err ?? parties.error} />
      <div className="form">
        <Field label="المورد"><select className="input" value={f.partyId} onChange={(e) => set('partyId', e.target.value)}>
          <option value="">اختر من سجل المقاولين والموردين</option>
          {suppliers.map((p) => <option key={p.id} value={p.id}>{p.name}{p.trade === 'supplier' ? '' : ' (مقاول)'}</option>)}
        </select></Field>
        <Field label="يُستلم في"><select className="input" value={f.locationId} onChange={(e) => set('locationId', e.target.value)}>{cat.locations.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}</select></Field>
        <Field label="تاريخ الأمر"><input className="input" type="date" value={f.orderedOn} onChange={(e) => set('orderedOn', e.target.value)} /></Field>
        <Field label="موعد الوصول"><input className="input" type="date" value={f.expectedOn} onChange={(e) => set('expectedOn', e.target.value)} /></Field>
        <Field label="ملاحظات" wide><input className="input" value={f.note} onChange={(e) => set('note', e.target.value)} placeholder="شروط الدفع والتوصيل" /></Field>
      </div>
      <datalist id="po-products">{cat.products.map((p) => <option key={p.id} value={p.name}>{p.model ?? ''}</option>)}</datalist>
      <div className="table-wrap">
        <table className="table">
          <thead><tr><th>المادة</th><th>الكمية</th><th>سعر الوحدة</th><th>المجموع</th></tr></thead>
          <tbody>{rows.map((r, i) => (
            <tr key={i}>
              <td><input className="input" list="po-products" aria-label="المادة" value={r.name} onChange={(e) => setRow(i, 'name', e.target.value)} placeholder="ابحث في الكتالوج" /></td>
              <td style={{ width: 100 }}><input className="input" type="number" min={0} step="any" aria-label="الكمية" value={r.qty} onChange={(e) => setRow(i, 'qty', e.target.value)} /></td>
              <td style={{ width: 130 }}><input className="input" type="number" min={0} step={1} aria-label="سعر الوحدة" value={r.price} onChange={(e) => setRow(i, 'price', e.target.value)} /></td>
              <td className="hint" style={{ whiteSpace: 'nowrap' }}>{money(Math.round((Number(r.qty) || 0) * (Number(r.price) || 0)))}</td>
            </tr>
          ))}</tbody>
        </table>
      </div>
      <button className="btn sm" onClick={() => setRows((o) => [...o, { name: '', qty: '', price: '' }])}>＋ مادة</button>
    </Modal>
  )
}

function ReceiveModal({ o, cat, onClose, onSaved }: { o: Order; cat: Catalog; onClose: () => void; onSaved: () => void }) {
  const open = o.lines.filter((l) => l.qty > l.received)
  const [loc, setLoc] = useState(o.locationId)
  const [on, setOn] = useState(today())
  const [note, setNote] = useState('')
  const [qty, setQty] = useState<Record<string, string>>(() => Object.fromEntries(open.map((l) => [l.id, String(Math.round((l.qty - l.received) * 100) / 100)])))
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    try {
      await post('/pm/purchase-orders/' + o.id + '/receive', { receivedOn: on, locationId: loc, note: nul(note), lines: open.map((l) => ({ lineId: l.id, qty: Number(qty[l.id] || 0) })) })
      toast('سُجّل الاستلام بالمخزن'); onSaved()
    } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title={'استلام ' + o.code + ' من ' + o.party} onClose={onClose}
      footer={<><button className="btn primary" onClick={save}>استلام</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="موقع المخزن"><select className="input" value={loc} onChange={(e) => setLoc(e.target.value)}>{cat.locations.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}</select></Field>
        <Field label="تاريخ الاستلام"><input className="input" type="date" value={on} onChange={(e) => setOn(e.target.value)} /></Field>
        <Field label="ملاحظات" wide><input className="input" value={note} onChange={(e) => setNote(e.target.value)} placeholder="رقم فاتورة المورد، حالة الشحنة" /></Field>
      </div>
      <div className="table-wrap">
        <table className="table">
          <thead><tr><th>المادة</th><th>الباقي</th><th>المستلم الآن</th></tr></thead>
          <tbody>{open.map((l) => (
            <tr key={l.id}>
              <td>{l.product} <span className="hint">· {money(l.unitPrice)}</span></td>
              <td>{q(l.qty - l.received)} {l.unit}</td>
              <td style={{ width: 120 }}><input className="input" type="number" min={0} step="any" aria-label={'المستلم ' + l.product} value={qty[l.id]} onChange={(e) => setQty((x) => ({ ...x, [l.id]: e.target.value }))} /></td>
            </tr>
          ))}</tbody>
        </table>
      </div>
      <p className="hint">كل سطر يُسجَّل حركة استلام بالمخزن بسعر الأمر، ومنه تُحسب كلفة صرف المادة للمشاريع.</p>
    </Modal>
  )
}

/** صفحة «أوامر الشراء». */
export function PurchasesPage({ onOpen }: { onOpen: (id: string) => void }) {
  const d = useLoad(() => api<Data>('/pm/purchase-orders'), [])
  const cat = useLoad(() => api<Catalog>('/pm/materials/catalog'), [])
  const [showOld, setShowOld] = useState(false)
  const [act, setAct] = useState<{ k: 'new' } | { k: 'receive'; o: Order } | null>(null)
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const done = () => { setAct(null); d.reload(); cat.reload() }
  const reasoned = async (url: string, msg: string, ok: string) => {
    const why = await askText(msg)
    if (!why) return
    try { await post(url, { reason: why }); toast(ok); done() } catch (e) { toast(errMsg(e), true) }
  }
  const { orders, summary: s } = d.data
  const rows = orders.filter((o) => showOld || o.status === 'ordered')
  return (
    <div className="edx stack">
      <PageHead title="أوامر الشراء" sub="أوامر الشراء من الموردين: المتأخر أولاً ثم الأقرب موعداً — الاستلام يدخل المخزن بسعر الأمر" />
      <div className="pm-kpis">
        <Kpi k="أوامر قائمة" v={s.open} />
        <Kpi k="متأخرة عن موعدها" v={s.late} tone={s.late ? 'bad' : ''} />
        <Kpi k="قيمة الباقي عند الموردين" v={money(s.pending)} />
        <Kpi k="قيمة المستلم" v={money(s.received)} h="بالأوامر المعروضة" />
      </div>
      <div className="spread">
        <label className="row" style={{ gap: 6 }}><input type="checkbox" checked={showOld} onChange={(e) => setShowOld(e.target.checked)} /> أظهر ما أُغلق أو أُلغي خلال 60 يوماً</label>
        <button className="btn sm primary" disabled={!cat.data} onClick={() => setAct({ k: 'new' })}>＋ أمر شراء</button>
      </div>
      {rows.length === 0 ? <Empty icon="🧾" title="لا أوامر شراء قائمة" reason="سجّل أمر شراء لمورد من هنا، أو من نقص طلب مواد في تبويب «طلبات المواد» داخل المشروع." /> : (
        <div className="stack">{rows.map((o) => {
          const st = state(o)
          const got = o.receipts.some((r) => !r.voidedAt)
          return (
            <div key={o.id} className="card" style={{ opacity: o.status === 'ordered' ? 1 : 0.7 }}>
              <div className="spread" style={{ alignItems: 'flex-start' }}>
                <div>
                  <b>{o.code}</b> · {o.party}{o.partyPhone && <span className="hint"> ({o.partyPhone})</span>} <Badge tone={st.tone}>{st.label}</Badge>
                  <div className="hint">
                    {fmtDate(o.orderedOn)}{o.expectedOn ? ' · يصل ' + fmtDate(o.expectedOn) : ''} · يُستلم في {o.location}
                    {o.projectName ? ' · لمشروع ' + o.projectName : ' · للمخزن'}{o.requestCode ? ' (نقص ' + o.requestCode + ')' : ''} · {o.createdByName}
                  </div>
                  {o.note && <div className="hint">{o.note}</div>}
                  {o.closeNote && <div className="hint">{o.status === 'cancelled' ? 'سبب الإلغاء' : 'سبب الإغلاق'}: {o.closeNote}</div>}
                </div>
                <div className="row" style={{ gap: 4, flexWrap: 'wrap' }}>
                  {o.projectId && <button className="btn sm ghost" onClick={() => onOpen(o.projectId!)}>افتح المشروع</button>}
                  {o.status === 'ordered' && cat.data && <button className="btn sm primary" onClick={() => setAct({ k: 'receive', o })}>استلام</button>}
                  {o.status === 'ordered' && !got && <button className="btn sm ghost" onClick={() => reasoned('/pm/purchase-orders/' + o.id + '/cancel', 'إلغاء ' + o.code + ' — السبب؟', 'أُلغي الأمر')}>إلغاء</button>}
                  {o.status === 'ordered' && got && <button className="btn sm ghost" onClick={() => reasoned('/pm/purchase-orders/' + o.id + '/close', 'إغلاق ' + o.code + ' والباقي لن يصل — السبب؟', 'أُغلق الأمر')}>إغلاق</button>}
                </div>
              </div>
              <div className="table-wrap" style={{ marginTop: 8 }}>
                <table className="table">
                  <thead><tr><th>المادة</th><th>الكمية</th><th>سعر الوحدة</th><th>المستلم</th><th>المجموع</th></tr></thead>
                  <tbody>{o.lines.map((l) => (
                    <tr key={l.id}>
                      <td>{l.product}</td><td>{q(l.qty)} {l.unit}</td><td>{money(l.unitPrice)}</td>
                      <td>{l.received ? q(l.received) : '—'}</td><td>{money(Math.round(l.qty * l.unitPrice))}</td>
                    </tr>
                  ))}</tbody>
                  <tfoot><tr><td colSpan={4}><b>قيمة الأمر</b> <span className="hint">· المستلم {money(o.received)}</span></td><td><b>{money(o.total)}</b></td></tr></tfoot>
                </table>
              </div>
              {o.receipts.length > 0 && (
                <div className="stack" style={{ marginTop: 8, gap: 6 }}>{o.receipts.map((r) => (
                  <div key={r.id} className="spread" style={{ opacity: r.voidedAt ? 0.55 : 1 }}>
                    <span><b>{r.code}</b> <span className="hint">في {r.location} · {fmtDate(r.receivedOn)} · {r.lines.map((x) => x.product + ' ' + q(x.qty)).join('، ')}{r.note ? ' · ' + r.note : ''}</span>
                      {r.voidedAt && <div className="hint">ملغى: {r.voidReason}</div>}</span>
                    {!r.voidedAt && <button className="btn sm ghost" onClick={() => reasoned('/pm/purchase-receipts/' + r.id + '/void', 'إلغاء ' + r.code + ' وإخراجه من المخزن — السبب؟', 'أُلغي الاستلام')}>إلغاء</button>}
                  </div>
                ))}</div>
              )}
            </div>
          )
        })}</div>
      )}
      {act?.k === 'new' && cat.data && <PurchaseModal cat={cat.data} onClose={() => setAct(null)} onSaved={done} />}
      {act?.k === 'receive' && cat.data && <ReceiveModal o={act.o} cat={cat.data} onClose={() => setAct(null)} onSaved={done} />}
    </div>
  )
}
