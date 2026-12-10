import { useEffect, useMemo, useState } from 'react'
import { api, errMsg, post } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Field, Loading } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

// معادلات التسعير (طلب المالك 12-10): «إذا كلفة الشغل ٩ آلاف نطلب ١٤ ألف، وإذا ١٩ ألف نطلب ٢٤ ألف».
// المالك يبني شرائح بجدول بسيط، أو يكتب معادلة حرة بأسلوب الإكسل (IF، MIN، ROUND...).
// الحساب والتحقق كلّه بالسيرفر — الصفحة ما تنفّذ المعادلة.

export type CustomerPrice = { price: number | null; cost: number; formula: string; target: string; expr: string; error?: string }
type Formula = { id: string; target: string; name: string; expr: string; note: string | null; createdBy: string; createdAt: string; active: boolean; deactivatedAt: string | null; reason: string | null }
type Help = { name: string; ar: string; label: string }
type List = { list: Formula[]; targets: { code: string; label: string }[]; vars: Help[]; funcs: Help[] }
type TryRow = { cost: number; price: number | null; error?: string }

const num = (v: number) => v.toLocaleString('en-US')
const when = (s: string) => new Date(s).toLocaleString('ar-IQ', { dateStyle: 'medium', timeStyle: 'short' })

// صندوق «سعر الزبون» تحت نتيجة أي حاسبة
export function CustomerBox({ c }: { c: CustomerPrice | null | undefined }) {
  if (!c) return null
  if (c.price == null) return <div className="pf-cust bad">⚠️ معادلة «{c.formula}» ما انحسبت على هالكلفة: {c.error}</div>
  const profit = c.price - c.cost
  return (
    <div className="pf-cust">
      <span>💵 السعر المطلوب من الزبون</span>
      <strong>{num(c.price)} د.ع</strong>
      <small>حسب معادلة «{c.formula}»{c.target === 'general' ? ' (العامة)' : ''} · الكلفة {num(c.cost)} · الفرق {profit >= 0 ? '+' : ''}{num(profit)}{c.cost > 0 ? ` (${Math.round((profit / c.cost) * 100)}٪)` : ''}</small>
    </div>
  )
}

// ═══ باني الشرائح: كل سطر «لحد كلفة كذا ← السعر» ويتحول لمعادلة IF متداخلة ═══
type Kind = 'fixed' | 'plus' | 'percent'
type Tier = { upTo: string; kind: Kind; value: string }
const KIND: Record<Kind, string> = { fixed: 'سعر ثابت', plus: 'الكلفة + مبلغ', percent: 'الكلفة + نسبة ٪' }

function tierExpr(t: Tier): string {
  const v = Number(t.value) || 0
  if (t.kind === 'fixed') return String(v)
  if (t.kind === 'plus') return `cost+${v}`
  return `cost*${(1 + v / 100).toFixed(4).replace(/\.?0+$/, '')}`
}

function tiersToExpr(tiers: Tier[], round: string): string {
  const last = tiers[tiers.length - 1]
  let e = tierExpr(last)
  for (let i = tiers.length - 2; i >= 0; i--) e = `IF(cost<=${Number(tiers[i].upTo) || 0}; ${tierExpr(tiers[i])}; ${e})`
  return round ? `CEILING(${e}; ${round})` : e
}

const EXAMPLE: Tier[] = [{ upTo: '9000', kind: 'fixed', value: '14000' }, { upTo: '19000', kind: 'fixed', value: '24000' }, { upTo: '', kind: 'percent', value: '25' }]
const SAMPLES = [5000, 9000, 12000, 19000, 25000, 50000, 100000]

export function Formulas() {
  const d = useLoad(() => api<List>('/costcalc/formulas'), [])
  const [target, setTarget] = useState('general')
  const [name, setName] = useState('')
  const [note, setNote] = useState('')
  const [mode, setMode] = useState<'tiers' | 'free'>('tiers')
  const [tiers, setTiers] = useState<Tier[]>(EXAMPLE)
  const [round, setRound] = useState('')
  const [free, setFree] = useState('')
  const [testCost, setTestCost] = useState('')
  const [count, setCount] = useState('1')
  const [rows, setRows] = useState<TryRow[] | null>(null)
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const expr = mode === 'tiers' ? tiersToExpr(tiers, round) : free
  const costs = useMemo(() => {
    const t = Number(testCost)
    return [...(t > 0 ? [t] : []), ...SAMPLES.filter((s) => s !== t)]
  }, [testCost])

  // المعاينة الحيّة: السيرفر يحسب (بعد ما يوقف الكتابة شوية)
  useEffect(() => {
    const h = setTimeout(() => {
      if (!expr.trim()) { setRows(null); setErr(''); return }
      post<{ rows: TryRow[] }>('/costcalc/formulas/try', { expr, costs, count: Number(count) || 0 })
        .then((r) => { setRows(r.rows); setErr('') })
        .catch((e) => { setRows(null); setErr(errMsg(e)) })
    }, 350)
    return () => clearTimeout(h)
  }, [expr, costs, count])

  if (d.error) return <ErrorBox error={d.error} />
  if (!d.data) return <Loading />
  const { list, targets, vars, funcs } = d.data
  const tl = (c: string) => targets.find((t) => t.code === c)?.label ?? c
  const active = list.filter((f) => f.active)
  const old = list.filter((f) => !f.active)
  const setTier = (i: number, p: Partial<Tier>) => setTiers(tiers.map((t, j) => (j === i ? { ...t, ...p } : t)))
  const insert = (s: string) => { setMode('free'); setFree((f) => (f || expr) + s) }

  const save = async () => {
    setBusy(true)
    try {
      await post('/costcalc/formulas', { target, name: name.trim(), expr, note: note.trim() })
      toast('انحفظت المعادلة وصارت هي الفعّالة لـ' + tl(target))
      setName(''); setNote('')
      d.reload()
    } catch (e) {
      toast(errMsg(e), true)
    } finally {
      setBusy(false)
    }
  }
  const off = async (f: Formula) => {
    const reason = await askInput('إطفاء المعادلة «' + f.name + '»', 'السبب — بعد الإطفاء الحاسبة ما تطلّع سعر زبون (أو تستعمل العامة)')
    if (!reason) return
    try {
      await post(`/costcalc/formulas/${f.id}/off`, { reason })
      toast('انطفت')
      d.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const edit = (f: Formula) => { setTarget(f.target); setName(f.name); setNote(f.note ?? ''); setFree(f.expr); setMode('free'); window.scrollTo({ top: 0, behavior: 'smooth' }) }

  return (
    <div className="stack">
      <div className="card stack">
        <h3>🧾 المعادلات الفعّالة</h3>
        <p className="hint">كل حاسبة تطلّع «كلفة الشغل»، والمعادلة تحوّلها لـ«السعر المطلوب من الزبون». الحاسبة اللي ما عدها معادلة خاصة تستعمل العامة.</p>
        {active.length === 0 ? <Empty bare icon="🧾" title="ماكو معادلة فعّالة" reason="اكتب أول معادلة من الاستمارة الجاية — مثال الشرائح جاهز بيها." /> : (
          <div className="pf-active">{active.map((f) => (
            <div key={f.id} className="pf-f">
              <div className="pf-f-h"><b>{f.name}</b><span className="badge">{tl(f.target)}</span></div>
              <code dir="ltr">{f.expr}</code>
              {f.note && <small>{f.note}</small>}
              <small className="hint">{f.createdBy} · {when(f.createdAt)}</small>
              <div className="row"><button className="btn soft sm" onClick={() => edit(f)}>✏️ نسخة جديدة منها</button><button className="btn ghost sm" onClick={() => off(f)}>⏸ إطفاء</button></div>
            </div>
          ))}</div>
        )}
      </div>

      <div className="card stack">
        <h3>✍️ معادلة جديدة</h3>
        <div className="pf-grid">
          <Field label="الحاسبة"><select className="input" value={target} onChange={(e) => setTarget(e.target.value)}>{targets.map((t) => <option key={t.code} value={t.code}>{t.label}</option>)}</select></Field>
          <Field label="اسم المعادلة"><input className="input" value={name} onChange={(e) => setName(e.target.value)} placeholder="مثلاً: شرائح ٢٠٢٧" /></Field>
        </div>
        <div className="pf-mode" role="radiogroup" aria-label="طريقة الكتابة">
          <button type="button" className={'cc-chip' + (mode === 'tiers' ? ' on' : '')} aria-pressed={mode === 'tiers'} onClick={() => setMode('tiers')}>📊 شرائح (جدول بسيط)</button>
          <button type="button" className={'cc-chip' + (mode === 'free' ? ' on' : '')} aria-pressed={mode === 'free'} onClick={() => { if (!free) setFree(expr); setMode('free') }}>🧮 معادلة حرة (مثل الإكسل)</button>
        </div>

        {mode === 'tiers' ? <div className="stack">
          <div className="table-wrap"><table className="table pf-tiers">
            <thead><tr><th>إذا الكلفة</th><th>السعر يصير</th><th>القيمة</th><th /></tr></thead>
            <tbody>{tiers.map((t, i) => {
              const last = i === tiers.length - 1
              return (
                <tr key={i}>
                  <td>{last ? <span className="hint">{tiers.length > 1 ? `أكثر من ${num(Number(tiers[i - 1].upTo) || 0)}` : 'أي كلفة'}</span>
                    : <label className="row">لحد <input className="input" type="number" min={0} value={t.upTo} onChange={(e) => setTier(i, { upTo: e.target.value })} aria-label="لحد كلفة" /></label>}</td>
                  <td><select className="input" value={t.kind} onChange={(e) => setTier(i, { kind: e.target.value as Kind })}>{(Object.keys(KIND) as Kind[]).map((k) => <option key={k} value={k}>{KIND[k]}</option>)}</select></td>
                  <td><input className="input" type="number" value={t.value} onChange={(e) => setTier(i, { value: e.target.value })} aria-label="القيمة" /></td>
                  <td>{tiers.length > 1 && <button className="btn ghost sm" onClick={() => setTiers(tiers.filter((_, j) => j !== i))} aria-label="شيل الشريحة">✕</button>}</td>
                </tr>
              )
            })}</tbody>
          </table></div>
          <div className="row">
            <button className="btn soft sm" onClick={() => { const c = [...tiers]; c.splice(c.length - 1, 0, { upTo: '', kind: 'fixed', value: '' }); setTiers(c) }}>+ شريحة</button>
            <label className="row hint">تقريب النتيجة لفوك لأقرب <select className="input" value={round} onChange={(e) => setRound(e.target.value)}>
              <option value="">بلا تقريب</option><option value="250">250</option><option value="500">500</option><option value="1000">1,000</option><option value="5000">5,000</option></select></label>
          </div>
          <p className="hint">المعادلة اللي تطلع: <code dir="ltr">{expr}</code></p>
        </div> : <div className="stack">
          <textarea className="input pf-expr" dir="ltr" rows={4} value={free} onChange={(e) => setFree(e.target.value)} placeholder="IF(cost<=9000; 14000; IF(cost<=19000; 24000; cost*1.25))" aria-label="المعادلة" />
          <div className="pf-help">
            <b>المتغيرات:</b>{vars.map((v) => <button key={v.name} type="button" className="pf-tok" title={v.label} onClick={() => insert(v.name)}>{v.ar} · {v.name}</button>)}
            <b>الدوال:</b>{funcs.map((f) => <button key={f.name} type="button" className="pf-tok" title={f.label} onClick={() => insert(f.name + '(')}>{f.name}</button>)}
          </div>
          <p className="hint">نفس الإكسل: الفاصل ; أو , — المقارنة &lt; &lt;= &gt; &gt;= = &lt;&gt; — والنسبة 25% = 0.25. حط الماوس على أي دالة يطلعلك شرحها.</p>
        </div>}

        <Field label="ملاحظة (اختياري)"><input className="input" value={note} onChange={(e) => setNote(e.target.value)} /></Field>

        <div className="pf-preview">
          <div className="row"><b>🔎 المعاينة</b>
            <label className="row hint">جرّب كلفة <input className="input" type="number" min={0} value={testCost} onChange={(e) => setTestCost(e.target.value)} aria-label="كلفة للتجربة" /></label>
            <label className="row hint">العدد <input className="input pf-n" type="number" min={0} value={count} onChange={(e) => setCount(e.target.value)} aria-label="العدد" /></label>
          </div>
          {err ? <div className="pf-cust bad">⚠️ {err}</div> : rows && <div className="table-wrap"><table className="table">
            <thead><tr><th>كلفة الشغل</th><th>سعر الزبون</th><th>الفرق</th></tr></thead>
            <tbody>{rows.map((r) => <tr key={r.cost} className={r.cost === Number(testCost) ? 'pf-hi' : ''}>
              <td>{num(r.cost)}</td><td>{r.price == null ? <span className="danger-text">⚠️ {r.error}</span> : <b>{num(r.price)}</b>}</td>
              <td>{r.price == null ? '—' : `${r.price - r.cost >= 0 ? '+' : ''}${num(r.price - r.cost)}`}</td></tr>)}</tbody>
          </table></div>}
        </div>
        <div><button className="btn primary" onClick={save} disabled={busy || !!err || !expr.trim() || name.trim().length < 2}>💾 احفظ وخليها الفعّالة</button>
          <span className="hint"> النسخة القديمة لنفس الحاسبة تنطفي وتبقى بالتاريخ.</span></div>
      </div>

      {old.length > 0 && <details className="card">
        <summary><b>📜 التاريخ ({old.length})</b></summary>
        <div className="table-wrap"><table className="table">
          <thead><tr><th>الاسم</th><th>الحاسبة</th><th>المعادلة</th><th>من</th><th>انطفت</th><th /></tr></thead>
          <tbody>{old.map((f) => <tr key={f.id}><td>{f.name}</td><td>{tl(f.target)}</td><td><code dir="ltr">{f.expr}</code></td><td className="hint">{f.createdBy} · {when(f.createdAt)}</td>
            <td className="hint">{f.deactivatedAt ? when(f.deactivatedAt) : ''} — {f.reason}</td><td><button className="btn soft sm" onClick={() => edit(f)}>↩️ رجّعها</button></td></tr>)}</tbody>
        </table></div>
      </details>}
    </div>
  )
}
