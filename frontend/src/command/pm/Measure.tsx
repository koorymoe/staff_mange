import { useState } from 'react'
import { Badge, ErrorBox, Field, Loading, Modal } from '../kit'
import { api, askText, errMsg, fmtDate, post, toast, today, useLoad } from '../kitlib'
import { MEASURE_ST, type Boq, type MeasureSheet } from './types'

// كشف الذرعة (الوحدة ١٤): القياس = العدد × الأبعاد المكتوبة، أو الكمية مباشرة إن لم يُكتب بُعد.
// يبدأ مسودة، ويعتمده شخص غير الذي قاسه، والمعتمد يُضاف إلى منجز البند. الخادم يحسب كل شيء.

const n = (s: string) => (s.trim() === '' ? null : Number(s.replace(/,/g, '')))
const fmt = (v: number | null) => (v == null ? '—' : v.toLocaleString('en', { maximumFractionDigits: 3 }))
const TONE: Record<string, 'ok' | 'warn' | 'danger' | ''> = { draft: 'warn', approved: 'ok', rejected: 'danger', voided: '' }
const blank = { measDate: today(), location: '', count: '1', length: '', width: '', height: '', qty: '', note: '' }

export function MeasureModal({ item, onClose, onChanged }: { item: Boq; onClose: () => void; onChanged: () => void }) {
  const d = useLoad(() => api<MeasureSheet>('/pm/boq/' + item.id + '/measures'), [item.id])
  const [f, setF] = useState(blank)
  const [err, setErr] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const run = async (fn: () => Promise<unknown>, msg: string, after?: () => void) => {
    setBusy(true); setErr(null)
    try { await fn(); toast(msg); after?.(); d.reload(); onChanged() } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  const title = 'كشف ذرعة ' + item.code + ' — ' + item.description
  if (!d.data) return <Modal title={title} onClose={onClose}>{d.error ? <ErrorBox error={d.error} /> : <Loading />}</Modal>
  const sh = d.data
  const dims = [n(f.length), n(f.width), n(f.height)].filter((v) => v != null) as number[]
  const preview = (n(f.count) ?? 0) * (dims.length ? dims.reduce((a, b) => a * b, 1) : (n(f.qty) ?? 0))
  const add = () => run(() => post('/pm/boq/' + item.id + '/measures', {
    measDate: f.measDate, location: f.location, count: n(f.count) ?? 0, length: n(f.length), width: n(f.width), height: n(f.height),
    qty: dims.length ? null : n(f.qty), note: f.note.trim() || null,
  }), 'أُضيف القياس مسودةً', () => setF({ ...blank, measDate: f.measDate }))
  const approve = (id: string) => run(() => post('/pm/measures/' + id + '/decide', { approve: true }), 'اعتُمد القياس وأُضيف إلى المنجز')
  const reject = async (id: string) => { const r = await askText('رفض القياس — السبب؟'); if (r) run(() => post('/pm/measures/' + id + '/decide', { approve: false, note: r }), 'رُفض القياس') }
  const voidIt = async (id: string) => { const r = await askText('إلغاء القياس المعتمد — السبب؟'); if (r) run(() => post('/pm/measures/' + id + '/void', { reason: r }), 'أُلغي القياس ونقص المنجز') }
  const pct = sh.item.qty > 0 ? Math.round((sh.item.doneQty / sh.item.qty) * 100) : 0
  return (
    <Modal size="xl" title={title} onClose={onClose} footer={<button className="btn" onClick={onClose}>إغلاق</button>}>
      <ErrorBox error={err} />
      <p className="hint">الكمية = العدد × الأبعاد التي تكتبها (اكتب ما يناسب وحدة البند: الطول للمتر الطولي، الطول والعرض للمتر المربع، والثلاثة للمتر المكعب)، أو اكتب الكمية مباشرة. يعتمد القياسَ شخصٌ غير الذي قاسه.</p>
      <div className="row" style={{ gap: 16, flexWrap: 'wrap', margin: '8px 0 14px' }}>
        <span>كمية العقد: <b>{fmt(sh.item.qty)} {sh.item.unit}</b></span>
        <span>المنجز المعتمد: <b>{fmt(sh.item.doneQty)} {sh.item.unit}</b> ({pct}%)</span>
        <span>بانتظار الاعتماد: <b>{fmt(sh.pending)}</b></span>
        {sh.item.doneQty > sh.item.qty && <Badge tone="danger">المنجز تجاوز كمية العقد — يحتاج أمراً تغييرياً</Badge>}
      </div>
      <div className="card" style={{ padding: 12 }}>
        <div className="row" style={{ gap: 8, flexWrap: 'wrap', alignItems: 'flex-end' }}>
          <Field label="التاريخ"><input className="input" type="date" max={today()} value={f.measDate} onChange={(e) => setF({ ...f, measDate: e.target.value })} /></Field>
          <Field label="الموقع"><input className="input" style={{ minWidth: 200 }} placeholder="مثلاً: الطابق الأول — المحور B" value={f.location} onChange={(e) => setF({ ...f, location: e.target.value })} /></Field>
          <Field label="العدد"><input className="input num" inputMode="decimal" style={{ width: 70 }} value={f.count} onChange={(e) => setF({ ...f, count: e.target.value })} /></Field>
          <Field label="الطول"><input className="input num" inputMode="decimal" style={{ width: 80 }} value={f.length} onChange={(e) => setF({ ...f, length: e.target.value })} /></Field>
          <Field label="العرض"><input className="input num" inputMode="decimal" style={{ width: 80 }} value={f.width} onChange={(e) => setF({ ...f, width: e.target.value })} /></Field>
          <Field label="الارتفاع/السمك"><input className="input num" inputMode="decimal" style={{ width: 80 }} value={f.height} onChange={(e) => setF({ ...f, height: e.target.value })} /></Field>
          <Field label="أو الكمية مباشرة"><input className="input num" inputMode="decimal" style={{ width: 90 }} disabled={dims.length > 0} value={f.qty} onChange={(e) => setF({ ...f, qty: e.target.value })} /></Field>
          <Field label="ملاحظة"><input className="input" value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} /></Field>
          <div><div className="hint">الناتج</div><b>{fmt(Math.round(preview * 1000) / 1000)} {sh.item.unit}</b></div>
          <button className="btn primary" disabled={busy || preview <= 0} onClick={add}>＋ أضف القياس</button>
        </div>
      </div>
      <div className="card table-wrap" style={{ padding: 0, marginTop: 12 }}>
        <table className="table">
          <thead><tr><th>التاريخ</th><th>الموقع</th><th>العدد</th><th>الطول</th><th>العرض</th><th>الارتفاع</th><th>الكمية</th><th>الحالة</th><th>قاسه</th><th></th></tr></thead>
          <tbody>
            {sh.measures.length === 0 && <tr><td colSpan={10} className="hint">لا توجد قياسات بعد.</td></tr>}
            {sh.measures.map((m) => (
              <tr key={m.id}>
                <td>{fmtDate(m.measDate)}</td>
                <td>{m.location}{m.note && <div className="hint">{m.note}</div>}</td>
                <td className="num">{fmt(m.count)}</td><td className="num">{fmt(m.length)}</td><td className="num">{fmt(m.width)}</td><td className="num">{fmt(m.height)}</td>
                <td className="num"><b>{fmt(m.qty)}</b></td>
                <td><Badge tone={TONE[m.status]}>{MEASURE_ST[m.status]}</Badge>{m.decidedByName && <div className="hint">{m.decidedByName}{m.decisionNote ? ': ' + m.decisionNote : ''}</div>}</td>
                <td>{m.createdByName}</td>
                <td><div className="row" style={{ gap: 4 }}>
                  {m.status === 'draft' && <><button className="btn sm primary" disabled={busy} onClick={() => approve(m.id)}>اعتماد</button><button className="btn sm" disabled={busy} onClick={() => reject(m.id)}>رفض</button></>}
                  {m.status === 'approved' && <button className="btn sm ghost" disabled={busy} onClick={() => voidIt(m.id)}>إلغاء</button>}
                </div></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </Modal>
  )
}
