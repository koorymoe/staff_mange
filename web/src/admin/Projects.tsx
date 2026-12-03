import { useState } from 'react'
import { api, post, put, upload, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Field, Loading, Modal, PageHead, fmtDate, fmtDateTime, today } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

export type Project = {
  id: string; code: string; nameAr: string; customerId: string; customer: string; booking: string | null; ownerId: string; owner: string
  stage: number; stageAr: string; status: string; statusAr: string; reason: string | null; quotation: string | null; quoteStatus: string | null
  value: number | null; signed: boolean; paid: number; pending: number; lastMoveAt: string; createdAt: string; closedAt: string | null; unpaidReason?: string | null
}
type Payment = { id: string; projectId: string; project: string; amount: number; paidOn: string; note: string | null; status: string; recordedBy: string; recordedAt: string; decidedBy: string | null; reason: string | null }
type Detail = Project & {
  manage: boolean; notes: string | null; viewers: { id: string; name: string }[]
  photos: { id: string; stage: number; stageAr: string; caption: string | null; by: string; at: string }[]
  reports: { kind: string; kindAr: string; stageAr: string; body: string; by: string; at: string }[]
  payments: Payment[]; changes: { old: number; new: number; reason: string; status: string; at: string }[]
  events: { kind: string; from: string | null; to: string | null; note: string | null; by: string | null; at: string }[]
}
type Opt = { id: string; name: string }
type Inbox = { bookingId: string; code: string; customerId: string; customer: string; phone: string; reason: string | null; by: string | null; at: string; notes: string | null }

export const STAGES = ['اتصال', 'كشف', 'عرض سعر', 'عقد', 'تجهيز المنتجات', 'التنفيذ', 'التسليم والاستلام', 'مكتمل']
export const money = (n: number | null | undefined) => (n == null ? '—' : n.toLocaleString('en-US') + ' د.ع')
const BADGE: Record<string, string> = { active: '', hold: 'warn', rejected: 'danger', done: 'ok' }
export const PAY_AR: Record<string, string> = { pending: 'تنتظر التأكيد', confirmed: 'مؤكدة', cancelled: 'ملغية' }

// «المشاريع» (قواعد المشاريع ١–٤): بطاقات المراحل، الصندوق (الحجوزات المحوّلة)، والمشروع: المراحل، العرض والعقد، الدفعات، الصور والتقارير.
export default function Projects() {
  const qs = new URLSearchParams(location.search)
  const [tab, setTab] = useState(qs.get('inbox') ? 'inbox' : 'open')
  const [stage, setStage] = useState(0)
  const [q, setQ] = useState('')
  const d = useLoad(() => api<{ list: Project[]; stages: Record<string, number>; all: boolean }>('/projects?status=' + (tab === 'inbox' ? 'open' : tab) + (stage ? '&stage=' + stage : '') + '&q=' + encodeURIComponent(q)), [tab, stage, q])
  const inbox = useLoad(() => api<{ list: Inbox[] }>('/projects/inbox'), [])
  const [open, setOpen] = useState<string | null>(qs.get('id'))
  const [creating, setCreating] = useState<Inbox | 'new' | null>(null)
  return (
    <>
      <PageHead title="المشاريع" sub="ثمان مراحل وحدة وحدة. ما يكتمل بلا قيمة عقد ودفعة مؤكدة. ماكو حذف — رفض بسبب.">
        <button className="btn primary" onClick={() => setCreating('new')}>+ مشروع</button>
      </PageHead>
      <ErrorBox error={d.error ?? inbox.error} />
      {d.data && <div className="row" style={{ marginBottom: 8, flexWrap: 'wrap' }}>
        {STAGES.slice(0, 7).map((s, i) => (
          <button key={s} className={'btn sm' + (stage === i + 1 ? ' primary' : '')} onClick={() => setStage(stage === i + 1 ? 0 : i + 1)}>{s} <b>{d.data?.stages[i + 1] ?? 0}</b></button>
        ))}
      </div>}
      <div className="row" role="tablist" style={{ marginBottom: 8 }}>
        {[['open', 'المفتوحة'], ['done', 'المكتملة'], ['rejected', 'المرفوضة'], ['inbox', 'الصندوق' + (inbox.data?.list.length ? ' (' + inbox.data.list.length + ')' : '')]].map(([k, v]) => (
          <button key={k} className={'btn sm' + (tab === k ? ' primary' : '')} onClick={() => setTab(k)}>{v}</button>
        ))}
        <input className="input" style={{ maxWidth: 240 }} placeholder="بحث بالاسم أو الرقم أو الزبون" value={q} onChange={(e) => setQ(e.target.value)} aria-label="بحث" />
      </div>
      {tab === 'inbox' ? (!inbox.data ? <Loading /> : inbox.data.list.length === 0 ? <div className="card empty">ماكو حجوزات محوّلة</div> : (
        <table className="table">
          <thead><tr><th>الحجز</th><th>الزبون</th><th>ليش انحوّل</th><th>من</th><th /></tr></thead>
          <tbody>{inbox.data.list.map((b) => (
            <tr key={b.bookingId}><td><code>{b.code}</code></td><td>{b.customer}<div className="hint" dir="ltr">{b.phone}</div></td><td>{b.reason}{b.notes && <div className="hint">{b.notes}</div>}</td>
              <td>{b.by}<div className="hint">{fmtDateTime(b.at)}</div></td><td><button className="btn sm primary" onClick={() => setCreating(b)}>استلام</button></td></tr>
          ))}</tbody>
        </table>
      )) : !d.data ? <Loading /> : <ProjectTable list={d.data.list} onOpen={setOpen} />}
      {creating && <NewProject from={creating === 'new' ? null : creating} all={!!d.data?.all} onClose={() => setCreating(null)}
        onDone={(id) => { setCreating(null); d.reload(); inbox.reload(); setOpen(id) }} />}
      {open && <ProjectDetail id={open} onClose={() => setOpen(null)} onChange={d.reload} all={!!d.data?.all} />}
    </>
  )
}

export function ProjectTable({ list, onOpen }: { list: Project[]; onOpen: (id: string) => void }) {
  if (list.length === 0) return <div className="card empty">ماكو مشاريع</div>
  return (
    <table className="table">
      <thead><tr><th>المشروع</th><th>الزبون</th><th>المرحلة</th><th>صاحبه</th><th>العقد / المستلم</th><th>آخر حركة</th><th /></tr></thead>
      <tbody>{list.map((p) => (
        <tr key={p.id}>
          <td>{p.nameAr}<div className="hint"><code>{p.code}</code>{p.booking && ' · ' + p.booking}</div></td><td>{p.customer}</td>
          <td>{p.stageAr} {p.status !== 'active' && <span className={'badge ' + BADGE[p.status]}>{p.statusAr}</span>}</td><td>{p.owner}</td>
          <td>{money(p.value)}{p.signed && ' ✍️'}<div className="hint">{money(p.paid)}{p.pending ? ' (+' + money(p.pending) + ' تنتظر)' : ''}</div></td>
          <td>{fmtDate(p.lastMoveAt)}</td><td><button className="btn sm" onClick={() => onOpen(p.id)}>فتح</button></td>
        </tr>
      ))}</tbody>
    </table>
  )
}

function NewProject({ from, all, onClose, onDone }: { from: Inbox | null; all: boolean; onClose: () => void; onDone: (id: string) => void }) {
  const [cq, setCq] = useState('')
  const found = useLoad(() => (cq.trim().length >= 2 ? api<{ list: { id: string; code: string; name: string; phone: string }[] }>('/customers?q=' + encodeURIComponent(cq)) : Promise.resolve({ list: [] })), [cq])
  const opts = useLoad(() => api<{ members: Opt[] }>('/projects/options'), [])
  const mine = useLoad(() => (from ? api<{ list: Project[] }>('/projects?status=open') : Promise.resolve({ list: [] as Project[] })), [])
  const [cust, setCust] = useState<{ id: string; name: string } | null>(from ? { id: from.customerId, name: from.customer } : null)
  const [f, setF] = useState({ nameAr: '', notes: '', ownerId: '', projectId: '' })
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      const r = from
        ? await post<{ id: string }>('/projects/inbox/' + from.bookingId + '/receive', { projectId: f.projectId, nameAr: f.nameAr, notes: f.notes })
        : await post<{ id: string }>('/projects', { nameAr: f.nameAr, customerId: cust?.id, notes: f.notes, ownerId: f.ownerId })
      toast(from ? 'استلمت الحجز' : 'انفتح المشروع')
      onDone(r.id)
    } catch (err) {
      toast(errMsg(err), true)
    }
  }
  const linkable = mine.data?.list.filter((p) => p.customerId === from?.customerId && !p.booking) ?? []
  return (
    <Modal title={from ? 'استلام الحجز ' + from.code : 'مشروع جديد'} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        {cust ? <div>الزبون: <b>{cust.name}</b> {!from && <button type="button" className="btn ghost sm" onClick={() => setCust(null)}>تغيير</button>}</div> : (
          <Field label="الزبون" hint="بحث بالاسم أو الهاتف أو الكود">
            <input className="input" value={cq} onChange={(e) => setCq(e.target.value)} autoFocus />
            <div className="stack">{found.data?.list.slice(0, 8).map((c) => <button type="button" key={c.id} className="btn ghost sm" style={{ justifyContent: 'flex-start' }} onClick={() => setCust(c)}>{c.code} — {c.name}</button>)}</div>
          </Field>
        )}
        {from && linkable.length > 0 && <Field label="اربطه بمشروع موجود لنفس الزبون" hint="أو اتركه فاضي ويصير مشروع جديد">
          <select className="input" value={f.projectId} onChange={(e) => setF({ ...f, projectId: e.target.value })}><option value="">— مشروع جديد —</option>{linkable.map((p) => <option key={p.id} value={p.id}>{p.code} — {p.nameAr}</option>)}</select>
        </Field>}
        {!f.projectId && <>
          <Field label="اسم المشروع"><input className="input" value={f.nameAr} onChange={(e) => setF({ ...f, nameAr: e.target.value })} /></Field>
          <Field label="ملاحظات"><textarea className="input" rows={2} value={f.notes} onChange={(e) => setF({ ...f, notes: e.target.value })} /></Field>
          {all && !from && <Field label="يوجّه لـ"><select className="input" value={f.ownerId} onChange={(e) => setF({ ...f, ownerId: e.target.value })}><option value="">— إلي —</option>{opts.data?.members.map((m) => <option key={m.id} value={m.id}>{m.name}</option>)}</select></Field>}
        </>}
        <div className="actions"><button className="btn primary" disabled={!cust || (!f.projectId && f.nameAr.trim().length < 2)}>{from ? 'استلام' : 'فتح المشروع'}</button></div>
      </form>
    </Modal>
  )
}

export function ProjectDetail({ id, onClose, onChange, all }: { id: string; onClose: () => void; onChange: () => void; all?: boolean }) {
  const d = useLoad(() => api<Detail>('/me/projects/' + id), [id])
  const p = d.data
  const opts = useLoad(() => (p?.manage ? api<{ members: Opt[]; staff: Opt[]; quotes: Opt[] }>('/projects/options?customer=' + p.customerId) : Promise.resolve(null)), [p?.manage, p?.customerId])
  const [pay, setPay] = useState({ amount: 0, paidOn: today(), note: '' })
  const [rep, setRep] = useState({ kind: 'visit', body: '' })
  const run = async (x: Promise<unknown>, ok: string, after?: () => void) => {
    try {
      await x
      toast(ok)
      d.reload()
      onChange()
      after?.()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const act = (path: string, ok: string, body: object = {}) => run(post('/projects/' + id + path, body), ok)
  const withReason = async (title: string, path: string, ok: string) => {
    const reason = await askInput(title, 'السبب')
    if (reason) act(path, ok, { reason })
  }
  const file = (path: string, field: string, ok: string, extra: Record<string, string> = {}) => (e: React.ChangeEvent<HTMLInputElement>) => {
    const f = e.target.files?.[0]
    if (!f) return
    const fd = new FormData()
    fd.append(field, f)
    Object.entries(extra).forEach(([k, v]) => fd.append(k, v))
    run(upload(path, fd), ok)
    e.target.value = ''
  }
  const live = p && (p.status === 'active' || p.status === 'hold')
  const advance = async () => {
    if (!p) return
    if (p.stage === 7 && p.value != null && p.paid < p.value) {
      const reason = await askInput('إكمال المشروع', 'الباقي ' + money(p.value - p.paid) + ' غير مدفوع — ليش؟')
      if (reason) act('/advance', 'اكتمل', { reason })
    } else act('/advance', 'تقدّم')
  }
  return (
    <Modal title={p ? p.code + ' — ' + p.nameAr : 'مشروع'} onClose={onClose}>
      <ErrorBox error={d.error} />
      {!p ? <Loading /> : (
        <div className="stack">
          <div className="row" style={{ flexWrap: 'wrap' }} aria-label="المراحل">
            {STAGES.map((s, i) => <span key={s} className={'badge' + (i + 1 < p.stage ? ' ok' : i + 1 === p.stage ? ' warn' : '')}>{i + 1}. {s}</span>)}
          </div>
          <div>{p.customer}{p.booking && <> · الحجز <code>{p.booking}</code></>} · صاحبه <b>{p.owner}</b> {p.status !== 'active' && <span className={'badge ' + BADGE[p.status]}>{p.statusAr}{p.reason ? ': ' + p.reason : ''}</span>}</div>
          {p.notes && <div className="hint">{p.notes}</div>}
          {p.manage && live && <div className="row" style={{ flexWrap: 'wrap' }}>
            {p.status === 'active' && <button className="btn primary" onClick={advance}>⮕ {STAGES[p.stage]}</button>}
            {p.status === 'active' && p.stage > 1 && <button className="btn" onClick={() => withReason('رجوع لـ' + STAGES[p.stage - 2], '/back', 'رجع')}>↩ رجوع</button>}
            {p.status === 'active' ? <button className="btn" onClick={() => withReason('بانتظار الزبون', '/hold', 'توقّف')}>⏸️ بانتظار الزبون</button>
              : <button className="btn" onClick={() => act('/resume', 'رجع يمشي')}>▶️ يرجع يمشي</button>}
            <button className="btn danger" onClick={() => withReason('رفض المشروع (نهائي)', '/reject', 'انرفض')}>رفض</button>
            {all && opts.data && <select className="input" style={{ maxWidth: 200 }} value="" onChange={(e) => e.target.value && run(put('/projects/' + id + '/owner', { accountId: e.target.value }), 'انوجّه')} aria-label="توجيه لعضو">
              <option value="">توجيه لـ…</option>{opts.data.members.filter((m) => m.id !== p.ownerId).map((m) => <option key={m.id} value={m.id}>{m.name}</option>)}
            </select>}
          </div>}

          <h3>العرض والعقد</h3>
          <div className="card stack" style={{ margin: 0 }}>
            <div>العرض: {p.quotation ? <><code>{p.quotation}</code> ({p.quoteStatus})</> : '—'} · قيمة العقد: <b>{money(p.value)}</b> {p.signed ? <a href={'/api/v1/me/projects/' + id + '/contract'} target="_blank" rel="noreferrer">✍️ العقد الموقّع</a> : p.value != null && <span className="hint">(من العرض المقبول — مو موقّع)</span>}</div>
            {p.manage && live && <div className="row" style={{ flexWrap: 'wrap' }}>
              {!p.signed && opts.data && opts.data.quotes.length > 0 && <select className="input" style={{ maxWidth: 240 }} value="" onChange={(e) => e.target.value && act('/quotation', 'انربط العرض', { quotationId: e.target.value })} aria-label="ربط عرض">
                <option value="">ربط عرض سعر…</option>{opts.data.quotes.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}
              </select>}
              {!p.signed && p.value != null && <label className="btn sm primary">✍️ عقد موقّع (صورة/PDF)<input type="file" accept="image/*,application/pdf" hidden onChange={file('/projects/' + id + '/contract', 'file', 'انحفظ العقد الموقّع')} /></label>}
              {p.signed && <button className="btn sm" onClick={async () => {
                const v = await askInput('تعديل قيمة العقد (يرفع لمدير الهندسية)', 'القيمة الجديدة', 1)
                if (!v) return
                const reason = await askInput('سبب التعديل', 'ليش؟')
                if (reason) act('/contract-change', 'انرفع للموافقة', { value: Number(v), reason })
              }}>تعديل العقد</button>}
            </div>}
            {p.changes.length > 0 && <ul>{p.changes.map((c, i) => <li key={i}>{money(c.old)} ← {money(c.new)}: {c.reason} · <b>{c.status === 'pending' ? 'ينتظر' : c.status === 'approved' ? 'انوافق' : 'ما انوافق'}</b></li>)}</ul>}
          </div>

          <h3>الدفعات <span className="hint">مؤكد {money(p.paid)}{p.value != null && ' من ' + money(p.value)}</span></h3>
          {p.payments.length > 0 && <ul>{p.payments.map((x) => <li key={x.id}>{fmtDate(x.paidOn)} — {money(x.amount)} · {PAY_AR[x.status]}{x.reason ? ' (' + x.reason + ')' : ''} <span className="hint">{x.recordedBy}{x.note ? ' · ' + x.note : ''}</span></li>)}</ul>}
          {p.manage && live && <form className="row" onSubmit={(e) => { e.preventDefault(); run(post('/projects/' + id + '/payments', pay), 'انسجلت — تنتظر تأكيد المحاسب', () => setPay({ ...pay, amount: 0, note: '' })) }}>
            <input className="input" style={{ width: 140 }} type="number" min={1} value={pay.amount || ''} placeholder="المبلغ" onChange={(e) => setPay({ ...pay, amount: Number(e.target.value) })} aria-label="المبلغ" />
            <input className="input" style={{ width: 160 }} type="date" value={pay.paidOn} max={today()} onChange={(e) => setPay({ ...pay, paidOn: e.target.value })} aria-label="تاريخ الدفعة" />
            <input className="input" placeholder="ملاحظة" value={pay.note} onChange={(e) => setPay({ ...pay, note: e.target.value })} aria-label="ملاحظة" />
            <button className="btn" disabled={pay.amount <= 0}>+ دفعة</button>
          </form>}

          <h3>الصور والتقارير</h3>
          {live && <div className="row" style={{ flexWrap: 'wrap' }}>
            <label className="btn sm">📸 صورة ({p.stageAr})<input type="file" accept="image/*" capture="environment" hidden onChange={file('/me/projects/' + id + '/photos', 'photo', 'انرفعت')} /></label>
            <form className="row" onSubmit={(e) => { e.preventDefault(); run(post('/me/projects/' + id + '/reports', rep), 'انحفظ', () => setRep({ ...rep, body: '' })) }}>
              <select className="input" style={{ maxWidth: 140 }} value={rep.kind} onChange={(e) => setRep({ ...rep, kind: e.target.value })} aria-label="نوع التقرير"><option value="visit">تقرير زيارة</option><option value="survey">استمارة كشف</option><option value="note">ملاحظة</option></select>
              <input className="input" value={rep.body} onChange={(e) => setRep({ ...rep, body: e.target.value })} placeholder="التقرير" aria-label="التقرير" />
              <button className="btn sm" disabled={rep.body.trim().length < 3}>حفظ</button>
            </form>
          </div>}
          {p.photos.length > 0 && <div className="row" style={{ flexWrap: 'wrap' }}>{p.photos.map((x) => (
            <figure key={x.id} style={{ margin: 0, maxWidth: 160 }}>
              <a href={'/api/v1/me/projects/' + id + '/photos/' + x.id} target="_blank" rel="noreferrer"><img src={'/api/v1/me/projects/' + id + '/photos/' + x.id} alt={x.caption ?? 'صورة ' + x.stageAr} style={{ width: 160, borderRadius: 8 }} /></a>
              <figcaption className="hint">{x.stageAr}{x.caption ? ' — ' + x.caption : ''} · {x.by}</figcaption>
            </figure>
          ))}</div>}
          {p.reports.length > 0 && <ul>{p.reports.map((r, i) => <li key={i}><b>{r.kindAr}</b> ({r.stageAr}) — {r.body} <span className="hint">{r.by}، {fmtDateTime(r.at)}</span></li>)}</ul>}

          {p.manage && <><h3>الموجّه إلهم</h3>
            <div className="row" style={{ flexWrap: 'wrap' }}>
              {p.viewers.map((v) => <span key={v.id} className="badge">{v.name} {live && <button className="btn ghost sm" aria-label={'شيل ' + v.name} onClick={() => act('/viewers', 'انشال', { accountId: v.id, active: false })}>✕</button>}</span>)}
              {live && opts.data && <select className="input" style={{ maxWidth: 200 }} value="" onChange={(e) => e.target.value && act('/viewers', 'انوجّه', { accountId: e.target.value, active: true })} aria-label="إضافة موجّه إله">
                <option value="">+ موظف يتابع…</option>{opts.data.staff.filter((x) => x.id !== p.ownerId && !p.viewers.some((v) => v.id === x.id)).map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}
              </select>}
            </div></>}

          <details><summary>السجل ({p.events.length})</summary>
            <ul>{p.events.map((e, i) => <li key={i}>{fmtDateTime(e.at)} — {e.by ?? 'النظام'}: {e.kind === 'stage' ? 'المرحلة ' + (e.to ? STAGES[Number(e.to) - 1] : '') : e.kind}{e.note ? ' · ' + e.note : ''}</li>)}</ul>
          </details>
        </div>
      )}
    </Modal>
  )
}
