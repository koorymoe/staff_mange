import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Field, Loading, PageHead, fmtDate, fmtDateTime, today } from '../ui/kit'
import { askConfirm, askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

// تطوير الوحدة (rules/DEVPLANS.md — مسودة ت٧٠): مدير الوحدة يكتب خطة وحدته الشهرية ويرفعها، ومدير الإدارة يعتمد أو يرجّع.

type Status = 'draft' | 'submitted' | 'approved' | 'returned'
type Item = { id: string; kind: 'problem' | 'development'; title: string; solution: string | null; due: string; owner: string; progress: number; doneAt: string | null; late: boolean }
type Plan = {
  id: string; unitId: string; unit: string; month: string; status: Status; diagnosis: string | null; by: string
  submittedAt: string | null; reviewer: string | null; reviewNote: string | null; items: Item[]; progress: number
}
type UnitRow = { unitId: string; unit: string; planId: string | null; status: Status | null }

const STATUS: Record<Status, [string, string]> = { draft: ['مسودة', ''], submitted: ['مرفوعة — تنتظر الاعتماد', 'warn'], approved: ['✅ معتمدة', 'ok'], returned: ['↩️ مرجّعة', 'danger'] }
const KIND = { problem: '⚠️ مشكلة', development: '🌱 تطوير' }
const thisMonth = () => today().slice(0, 7)

function Items({ p, onProgress, onRemove }: { p: Plan; onProgress?: (x: Item) => void; onRemove?: (x: Item) => void }) {
  if (p.items.length === 0) return <div className="hint">ماكو بنود بعد</div>
  return (
    <div className="stack" style={{ gap: 8 }}>
      {p.items.map((x) => (
        <div key={x.id} className={'card is-' + (x.doneAt ? 'ok' : x.late ? 'danger' : x.kind === 'problem' ? 'warn' : 'muted')} style={{ margin: 0 }}>
          <div className="spread"><b>{KIND[x.kind]} · {x.title}</b>{p.status === 'approved' && <span className={'badge ' + (x.doneAt ? 'ok' : x.late ? 'danger' : '')}>{x.doneAt ? '✅ خلص' : x.late ? 'متأخر' : x.progress + '%'}</span>}</div>
          {x.solution && <div className="muted" style={{ whiteSpace: 'pre-wrap' }}>الحل: {x.solution}</div>}
          <div className="hint">الموعد {fmtDate(x.due)} · المسؤول {x.owner}{x.doneAt && ' · خلص ' + fmtDate(x.doneAt)}</div>
          {(onProgress || onRemove) && (
            <div className="actions">
              {onProgress && !x.doneAt && <button className="btn" onClick={() => onProgress(x)}>تحديث التقدّم</button>}
              {onRemove && <button className="btn" onClick={() => onRemove(x)}>شيل البند</button>}
            </div>
          )}
        </div>
      ))}
    </div>
  )
}

function PlanHead({ p, editing }: { p: Plan; editing?: boolean }) {
  return (
    <>
      <div className="spread"><h3 style={{ margin: 0 }}>{p.unit} · {p.month}</h3><span className={'badge ' + STATUS[p.status][1]}>{STATUS[p.status][0]}</span></div>
      <div className="hint">كتبها {p.by}{p.submittedAt && ' · انرفعت ' + fmtDateTime(p.submittedAt)}{p.status === 'approved' && p.items.length > 0 && ' · التقدّم ' + p.progress + '%'}</div>
      {p.reviewer && p.status !== 'submitted' && <div className={'alert' + (p.status === 'approved' ? ' ok' : '')} style={{ display: 'block' }}><b>{p.reviewer}:</b> {p.reviewNote ?? STATUS[p.status][0]}</div>}
      {p.diagnosis && !editing && <div style={{ whiteSpace: 'pre-wrap' }}><b>التشخيص:</b> {p.diagnosis}</div>}
    </>
  )
}

function Editor({ id, onBack }: { id: string; onBack: () => void }) {
  const d = useLoad(() => api<Plan>('/devplans/' + id), [id])
  const staff = useLoad(() => api<{ list: { id: string; label: string }[] }>('/devplans/staff'), [])
  const [diag, setDiag] = useState<string | null>(null)
  const [f, setF] = useState({ kind: 'problem' as Item['kind'], title: '', solution: '', due: '', ownerId: '' })
  const [busy, setBusy] = useState(false)
  const p = d.data
  const editable = p && (p.status === 'draft' || p.status === 'returned')
  const run = async (fn: () => Promise<unknown>, ok: string) => {
    setBusy(true)
    try { await fn(); toast(ok); d.reload(); return true } catch (e) { toast(errMsg(e), true); return false } finally { setBusy(false) }
  }
  const add = async (e: React.FormEvent) => {
    e.preventDefault()
    if (await run(() => post('/devplans/' + id + '/items', f), 'انضاف البند')) setF({ ...f, title: '', solution: '' })
  }
  const remove = async (x: Item) => {
    if (await askConfirm('تشيل «' + x.title + '» من الخطة؟', { ok: 'شيل', danger: true })) run(() => post('/devplans/items/' + x.id + '/remove'), 'انشال')
  }
  const progress = async (x: Item) => {
    const v = await askInput('تقدّم «' + x.title + '»', 'النسبة من 0 لـ100 (100 = خلص)', 1)
    if (v == null) return
    const n = Number(v)
    if (!Number.isInteger(n) || n < 0 || n > 100) { toast('رقم من 0 لـ100', true); return }
    run(() => post('/devplans/items/' + x.id + '/progress', { progress: n }), 'تسجّل')
  }
  const submit = async () => {
    if (await askConfirm('ترفع الخطة لمدير إدارتك؟ بعد الرفع ما تتعدل إلا إذا رجّعها.', { ok: 'رفع' })) run(() => post('/devplans/' + id + '/submit'), 'انرفعت — مدير الإدارة تبلّغ')
  }
  return (
    <>
      <div className="row no-print"><button className="btn" onClick={onBack}>→ رجوع للوحدات</button></div>
      <ErrorBox error={d.error} />
      {!p ? !d.error && <Loading /> : (
        <div className="stack">
          <div className="card stack" style={{ margin: 0 }}>
            <PlanHead p={p} editing={!!editable} />
            {editable && (
              <Field label="تشخيص الوحدة" hint="وين الوحدة هسه؟ شنو يأخرها؟">
                <textarea className="input" rows={3} maxLength={4000} value={diag ?? p.diagnosis ?? ''} onChange={(e) => setDiag(e.target.value)} />
              </Field>
            )}
            {editable && diag != null && diag !== (p.diagnosis ?? '') && <div className="actions"><button className="btn" disabled={busy} onClick={() => run(() => put('/devplans/' + id + '/diagnosis', { text: diag }), 'انحفظ التشخيص').then(() => setDiag(null))}>حفظ التشخيص</button></div>}
          </div>
          <h2 style={{ margin: '8px 0 0' }}>البنود</h2>
          <Items p={p} onRemove={editable ? remove : undefined} onProgress={p.status === 'approved' ? progress : undefined} />
          {editable && (
            <form className="card stack" style={{ margin: 0 }} onSubmit={add}>
              <div className="row" role="tablist">
                {(['problem', 'development'] as const).map((k) => <button type="button" key={k} role="tab" aria-selected={f.kind === k} className={'btn' + (f.kind === k ? ' primary' : '')} onClick={() => setF({ ...f, kind: k })}>{KIND[k]}</button>)}
              </div>
              <Field label={f.kind === 'problem' ? 'المشكلة' : 'شنو نطوّر'}><input className="input" maxLength={200} value={f.title} onChange={(e) => setF({ ...f, title: e.target.value })} /></Field>
              <Field label={f.kind === 'problem' ? 'خطة الحل (لازم)' : 'شلون (اختياري)'}><textarea className="input" rows={2} maxLength={2000} value={f.solution} onChange={(e) => setF({ ...f, solution: e.target.value })} /></Field>
              <div className="grid2">
                <Field label="الموعد"><input className="input" type="date" value={f.due} onChange={(e) => setF({ ...f, due: e.target.value })} /></Field>
                <Field label="المسؤول">
                  <select className="input" value={f.ownerId} onChange={(e) => setF({ ...f, ownerId: e.target.value })}>
                    <option value="">— اختار —</option>
                    {staff.data?.list.map((o) => <option key={o.id} value={o.id}>{o.label}</option>)}
                  </select>
                </Field>
              </div>
              <div className="actions"><button className="btn" disabled={busy || f.title.trim().length < 3 || !f.due || !f.ownerId || (f.kind === 'problem' && f.solution.trim().length < 5)}>+ إضافة البند</button></div>
            </form>
          )}
          {editable && <div className="actions"><button className="btn primary lg block" disabled={busy || p.items.length === 0} onClick={submit}>رفع الخطة لمدير الإدارة</button></div>}
        </div>
      )}
    </>
  )
}

export function DevPlans() {
  const [month, setMonth] = useState(thisMonth())
  const [open, setOpen] = useState<string | null>(null)
  const d = useLoad(() => api<{ list: UnitRow[] }>('/devplans/units?month=' + month), [month, open])
  const start = async (u: UnitRow) => {
    if (u.planId) { setOpen(u.planId); return }
    try { setOpen((await post<{ id: string }>('/devplans', { unitId: u.unitId, month })).id) } catch (e) { toast(errMsg(e), true) }
  }
  if (open) return <><PageHead title="🏛️ خطة تطوير الوحدة" /><Editor id={open} onBack={() => setOpen(null)} /></>
  return (
    <>
      <PageHead title="🏛️ تطوير الوحدة" sub="كل شهر: تشخيص وحدتك، ومشاكلها بخطة حل، وشنو تطوّر — كل بند بموعد ومسؤول — وترفعها لمدير إدارتك." />
      <Field label="الشهر"><input className="input" type="month" value={month} onChange={(e) => e.target.value && setMonth(e.target.value)} /></Field>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.length === 0 ? <div className="card empty">ماكو وحدات بنطاقك</div> : (
        <div className="items">{d.data.list.map((u) => (
          <div key={u.unitId} className={'card is-' + (u.status === 'approved' ? 'ok' : u.status === 'returned' ? 'danger' : u.status === 'submitted' ? 'warn' : 'muted')} style={{ margin: 0 }}>
            <div className="spread"><b>{u.unit}</b><span className={'badge ' + (u.status ? STATUS[u.status][1] : '')}>{u.status ? STATUS[u.status][0] : 'ما انكتبت'}</span></div>
            <div className="actions"><button className={'btn' + (u.planId ? '' : ' primary')} onClick={() => start(u)}>{u.planId ? 'فتح الخطة' : 'كتابة الخطة'}</button></div>
          </div>
        ))}</div>
      )}
    </>
  )
}

export function DevPlansReview() {
  const d = useLoad(() => api<{ list: Plan[] }>('/devplans-review'), [])
  const [pending, setPending] = useState(true)
  const review = async (p: Plan, approve: boolean) => {
    let note = ''
    if (approve) {
      if (!(await askConfirm('تعتمد خطة «' + p.unit + '» لشهر ' + p.month + '؟', { ok: 'اعتماد' }))) return
    } else {
      const v = await askInput('إرجاع خطة «' + p.unit + '»', 'شنو يتعدل؟ (توصل لمدير الوحدة)', 5)
      if (v == null) return
      note = v
    }
    try { await post('/devplans-review/' + p.id, { approve, note }); toast(approve ? 'انعتمدت' : 'انرجعت — مدير الوحدة تبلّغ'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  const list = d.data?.list.filter((p) => (pending ? p.status === 'submitted' : p.status !== 'submitted')) ?? []
  return (
    <>
      <PageHead title="🏛️ اعتماد خطط الوحدات" sub="خطط تطوير وحداتك الشهرية. الإرجاع لازم بملاحظة — مدير الوحدة يعرف شنو يعدّل." />
      <div className="row" role="tablist">
        <button role="tab" aria-selected={pending} className={'btn' + (pending ? ' primary' : '')} onClick={() => setPending(true)}>تنتظر ({d.data?.list.filter((p) => p.status === 'submitted').length ?? 0})</button>
        <button role="tab" aria-selected={!pending} className={'btn' + (!pending ? ' primary' : '')} onClick={() => setPending(false)}>المحسومة (60 يوم)</button>
      </div>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : list.length === 0 ? <div className="card empty">{pending ? '✅ ماكو خطط تنتظر' : 'ماكو'}</div> : (
        <div className="stack">{list.map((p) => (
          <div key={p.id} className="card stack" style={{ margin: 0 }}>
            <PlanHead p={p} />
            <Items p={p} />
            {p.status === 'submitted' && <div className="actions"><button className="btn primary" onClick={() => review(p, true)}>✓ اعتماد</button><button className="btn danger" onClick={() => review(p, false)}>↩ إرجاع بملاحظة</button></div>}
          </div>
        ))}</div>
      )}
    </>
  )
}
