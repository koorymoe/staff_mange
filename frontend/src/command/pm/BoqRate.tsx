import { useState } from 'react'
import { ErrorBox, Field, Loading, Modal } from '../kit'
import { api, askText, errMsg, money, post, put, toast, useLoad } from '../kitlib'
import { RATE_KIND, type Boq, type BoqAnalysis } from './types'

// تحليل سعر البند: السطور (مادة، عمالة، معدة، باطن) ← المباشر ← + غير مباشر ← الكلفة ← + ربح ← السعر.
// الخادم يحسب كلشي. «طبّق» بس يكتب الكلفة والسعر على البند، واليدوي يبقى ممكن من «تعديل».

const n = (s: string) => Number(String(s).replace(/,/g, '')) || 0
const blank = { kind: 'material', description: '', unit: '', qtyPerUnit: '', rate: '', wastePct: '0' }

export function RateModal({ item, onClose, onChanged }: { item: Boq; onClose: () => void; onChanged: () => void }) {
  const d = useLoad(() => api<BoqAnalysis>('/pm/boq/' + item.id + '/analysis'), [item.id])
  const [f, setF] = useState(blank)
  const [mk, setMk] = useState<{ overheadPct: string; profitPct: string } | null>(null)
  const [err, setErr] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const run = async (fn: () => Promise<unknown>, msg: string, after?: () => void) => {
    setBusy(true); setErr(null)
    try { await fn(); toast(msg); after?.(); d.reload(); onChanged() } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  if (d.loading && !d.data) return <Modal title={'تحليل سعر ' + item.code} onClose={onClose}><Loading /></Modal>
  if (!d.data) return <Modal title={'تحليل سعر ' + item.code} onClose={onClose}><ErrorBox error={d.error} /></Modal>
  const a = d.data
  const it = a.item
  const m = mk ?? { overheadPct: String(it.overheadPct), profitPct: String(it.profitPct) }
  const add = () => run(() => post('/pm/boq/' + it.id + '/rates', { kind: f.kind, description: f.description, unit: f.unit, qtyPerUnit: n(f.qtyPerUnit), rate: n(f.rate), wastePct: n(f.wastePct) }), 'أُضيف السطر', () => setF({ ...blank, kind: f.kind }))
  const archive = async (id: string) => {
    const r = await askText('إزالة السطر — السبب؟')
    if (r) run(() => post('/pm/boq-rates/' + id + '/archive', { reason: r }), 'أُزيل')
  }
  const saveMk = () => run(() => put('/pm/boq/' + it.id + '/markup', { overheadPct: n(m.overheadPct), profitPct: n(m.profitPct) }), 'حُفظت النسب', () => setMk(null))
  const apply = () => run(() => post('/pm/boq/' + it.id + '/apply-analysis'), 'كُتبت الكلفة والسعر على البند')
  const diff = (now: number, sug: number) => (now === sug ? <span className="hint">مطابق</span> : <span style={{ color: '#fda4af' }}>{sug > now ? '+' : '−'}{money(Math.abs(sug - now), false)}</span>)
  return (
    <Modal size="xl" title={'تحليل سعر ' + it.code + ' — ' + it.description} onClose={onClose}
      footer={<><button className="btn primary" disabled={busy || a.lines.length === 0} onClick={apply}>طبّق على البند</button><button className="btn" onClick={onClose}>إغلاق</button></>}>
      <ErrorBox error={err} />
      <p className="hint">لكل وحدة من البند ({it.unit}). الكلفة = المباشر × (1 + غير المباشر)، والسعر = الكلفة × (1 + الربح). «طبّق» يكتبها على البند، ويمكنك تعديلها يدوياً لاحقاً.</p>
      <div className="card table-wrap" style={{ padding: 0 }}>
        <table className="table">
          <thead><tr><th>النوع</th><th>الوصف</th><th>الكمية لكل {it.unit}</th><th>السعر</th><th>الهدر</th><th>الكلفة لكل {it.unit}</th><th /></tr></thead>
          <tbody>
            {a.lines.length === 0 && <tr><td colSpan={7} className="hint">لا توجد سطور. أضف المواد والعمالة والمعدات التي تدخل في وحدة البند.</td></tr>}
            {a.lines.map((l) => (
              <tr key={l.id}>
                <td>{RATE_KIND[l.kind]}</td><td>{l.description}<div className="hint">ضافه {l.createdByName}</div></td>
                <td className="num">{l.qtyPerUnit} {l.unit}</td><td className="num">{money(l.rate, false)}</td><td className="num">{l.wastePct ? l.wastePct + '%' : '—'}</td>
                <td className="num"><b>{money(l.lineCost, false)}</b></td>
                <td><button className="btn sm ghost" onClick={() => archive(l.id)}>إزالة</button></td>
              </tr>
            ))}
            <tr>
              <td><select className="input" value={f.kind} onChange={(e) => setF({ ...f, kind: e.target.value })}>{Object.entries(RATE_KIND).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></td>
              <td><input className="input" placeholder="إسمنت، خلفة، خباطة…" value={f.description} onChange={(e) => setF({ ...f, description: e.target.value })} /></td>
              <td><div className="row" style={{ gap: 4 }}><input className="input num" style={{ width: 80 }} inputMode="decimal" placeholder="الكمية" value={f.qtyPerUnit} onChange={(e) => setF({ ...f, qtyPerUnit: e.target.value })} /><input className="input" style={{ width: 70 }} placeholder="الوحدة" value={f.unit} onChange={(e) => setF({ ...f, unit: e.target.value })} /></div></td>
              <td><input className="input num" style={{ width: 110 }} inputMode="numeric" placeholder="سعر الوحدة" value={f.rate} onChange={(e) => setF({ ...f, rate: e.target.value })} /></td>
              <td><input className="input num" style={{ width: 60 }} inputMode="decimal" value={f.wastePct} onChange={(e) => setF({ ...f, wastePct: e.target.value })} /></td>
              <td className="num hint">{money(n(f.qtyPerUnit) * n(f.rate) * (1 + n(f.wastePct) / 100), false)}</td>
              <td><button className="btn sm primary" disabled={busy} onClick={add}>＋</button></td>
            </tr>
          </tbody>
        </table>
      </div>
      <div className="grid2" style={{ marginTop: 12 }}>
        <div className="card">
          <h4 style={{ marginTop: 0 }}>الحساب</h4>
          <table className="ed-vals"><tbody>
            {Object.entries(RATE_KIND).filter(([k]) => a.calc.byKind[k]).map(([k, v]) => <tr key={k}><td>{v}</td><td className="num">{money(a.calc.byKind[k])}</td></tr>)}
            <tr><td><b>المباشر</b></td><td className="num"><b>{money(a.calc.direct)}</b></td></tr>
            <tr><td>+ غير مباشر ({it.overheadPct}%)</td><td className="num">{money(a.calc.cost - a.calc.direct)}</td></tr>
            <tr><td><b>الكلفة المقترحة</b></td><td className="num"><b>{money(a.calc.cost)}</b></td></tr>
            <tr><td>+ ربح ({it.profitPct}%)</td><td className="num">{money(a.calc.price - a.calc.cost)}</td></tr>
            <tr><td><b>السعر المقترح</b></td><td className="num"><b style={{ color: '#67e8f9' }}>{money(a.calc.price)}</b></td></tr>
          </tbody></table>
        </div>
        <div className="card stack">
          <h4 style={{ margin: 0 }}>النسب والمقارنة</h4>
          <div className="form">
            <Field label="غير مباشر %"><input className="input num" inputMode="decimal" value={m.overheadPct} onChange={(e) => setMk({ ...m, overheadPct: e.target.value })} /></Field>
            <Field label="ربح %"><input className="input num" inputMode="decimal" value={m.profitPct} onChange={(e) => setMk({ ...m, profitPct: e.target.value })} /></Field>
          </div>
          {mk && <button className="btn sm" disabled={busy} onClick={saveMk}>احفظ النسب</button>}
          <table className="ed-vals"><tbody>
            <tr><td>كلفة البند الآن</td><td className="num">{money(it.unitCost)}</td><td>{a.lines.length ? diff(it.unitCost, a.calc.cost) : null}</td></tr>
            <tr><td>سعر البند الآن</td><td className="num">{money(it.unitPrice)}</td><td>{a.lines.length ? diff(it.unitPrice, a.calc.price) : null}</td></tr>
            <tr><td>الكلفة الكلية بالتحليل ({it.qty} {it.unit})</td><td className="num">{money(a.calc.cost * it.qty)}</td><td /></tr>
          </tbody></table>
        </div>
      </div>
    </Modal>
  )
}
