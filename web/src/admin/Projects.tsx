import { MEDIA_STATUS, type Brief } from './Media'
import { useState } from 'react'
import { api, post, put, upload, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, Tabs, fmtDate, fmtDateTime, today } from '../ui/kit'
import { AddButton, ApproveButton, CancelButton, DeleteButton, DetailsButton, EditButton, RejectButton, SaveButton } from '../ui/buttons'
import { askInput, askNumber } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { CustomerPick } from '../ui/CustomerPick'

export type Project = {
  id: string; code: string; nameAr: string; customerId: string; customer: string; booking: string | null; ownerId: string; owner: string
  stage: number; stageAr: string; status: string; statusAr: string; reason: string | null; quotation: string | null; quoteStatus: string | null
  value: number | null; signed: boolean; paid: number; pending: number; lastMoveAt: string; createdAt: string; closedAt: string | null; unpaidReason?: string | null
  workTypeId: string | null; workType: string | null
  stageSince: string; stageDays: number; stageLimit: number; overLimit: boolean; delayReason: string | null
}
type Payment = { id: string; projectId: string; project: string; amount: number; paidOn: string; note: string | null; status: string; recordedBy: string; recordedAt: string; decidedBy: string | null; reason: string | null }
type Detail = Project & {
  manage: boolean; upload: boolean; notes: string | null; viewers: { id: string; name: string }[]
  photos: { id: string; stage: number; stageAr: string; caption: string | null; by: string; at: string }[]
  reports: { kind: string; kindAr: string; stageAr: string; body: string; by: string; at: string }[]
  payments: Payment[]; changes: { old: number; new: number; reason: string; status: string; at: string }[]
  visits: Visit[]; deadline: { due: string; note: string } | null; watched: boolean
  events: { kind: string; from: string | null; to: string | null; note: string | null; by: string | null; at: string }[]
  media: Brief | null
}
type Opt = { id: string; name: string }
export type Visit = {
  id: string; projectId: string; project: string; name: string; day: string; start: string; durationMinutes: number; notes: string | null
  suggested: string[] | null; crew: string[] | null; status: string; statusAr: string; reason: string | null; requester: string
}
type Materials = {
  lines: { source: string; item: string; qty: number; unitCost: number | null; total: number; ref: string | null; at: string | null; noPrice?: boolean }[]
  cost: number; value: number | null; margin: number | null; openRequests: string[]; noPrices: number
}
type Inbox = { bookingId: string; code: string; customerId: string; customer: string; phone: string; reason: string | null; by: string | null; at: string; notes: string | null }

export const STAGES = ['اتصال', 'كشف', 'عرض سعر', 'عقد', 'تجهيز المنتجات', 'التنفيذ', 'التسليم والاستلام', 'مكتمل']
export const money = (n: number | null | undefined) => (n == null ? '—' : n.toLocaleString('en-US') + ' د.ع')
const BADGE: Record<string, string> = { active: '', hold: 'warn', rejected: 'danger', done: 'ok' }
export const PAY_AR: Record<string, string> = { pending: 'تنتظر التأكيد', confirmed: 'مؤكدة', cancelled: 'ملغية' }

// «المشاريع» (قواعد المشاريع ١–٤): بطاقات المراحل، الصندوق (الحجوزات المحوّلة)، والمشروع: المراحل، العرض والعقد، الدفعات، الصور والتقارير.
// أنواع الأعمال (القائمة بالإعدادات، 12-10)
const useWorkTypes = () => useLoad(() => api<{ id: string; nameAr: string }[]>('/settings/lists/project_work_types'), [])

const STAGE_ICON = ['📞', '🔍', '💰', '📄', '📦', '🛠️', '🤝']

export default function Projects() {
  const qs = new URLSearchParams(location.search)
  const [tab, setTab] = useState(qs.get('inbox') ? 'inbox' : 'open')
  const [stage, setStage] = useState(0)
  const [q, setQ] = useState('')
  const [work, setWork] = useState('')
  const wt = useWorkTypes()
  const d = useLoad(() => api<{ list: Project[]; stages: Record<string, number>; all: boolean }>('/projects?status=' + (tab === 'inbox' ? 'open' : tab) + (stage ? '&stage=' + stage : '') + (work ? '&work=' + work : '') + '&q=' + encodeURIComponent(q)), [tab, stage, q, work])
  const inbox = useLoad(() => api<{ list: Inbox[] }>('/projects/inbox'), [])
  const [open, setOpen] = useState<string | null>(qs.get('id'))
  const [creating, setCreating] = useState<Inbox | 'new' | null>(null)
  return (
    <>
      <PageHead title="المشاريع" sub="ثمان مراحل وحدة وحدة. ما يكتمل بلا قيمة عقد ودفعة مؤكدة. ماكو حذف — رفض بسبب.">
        <AddButton what="مشروع" onClick={() => setCreating('new')} />
      </PageHead>
      <ErrorBox error={d.error ?? inbox.error} />
      <Tabs label="المشاريع" value={tab} onChange={setTab} items={[
        { key: 'open', label: 'المفتوحة' }, { key: 'done', label: 'المكتملة' }, { key: 'rejected', label: 'المرفوضة' },
        { key: 'inbox', label: 'الصندوق', count: inbox.data?.list.length || null },
      ]} />
      {tab === 'open' && d.data && (() => {
        // «إدارة وأرشفة المشاريع» القديمة (12-10): بطاقات ملوّنة للمراحل، وتوزيع المشاريع عليها
        const n = (i: number) => d.data?.stages[i + 1] ?? 0
        const total = STAGES.slice(0, 7).reduce((a, _s, i) => a + n(i), 0)
        const max = Math.max(1, ...STAGES.slice(0, 7).map((_s, i) => n(i)))
        return <>
          <div className="pj-tiles" aria-label="بطاقات المراحل">
            <button type="button" className={'pj-tile pj-c0' + (stage === 0 ? ' on' : '')} onClick={() => setStage(0)}><i>🗂️</i><span>الكل</span><b>{total}</b></button>
            {STAGES.slice(0, 7).map((s, i) => (
              <button type="button" key={s} className={'pj-tile pj-c' + (i + 1) + (stage === i + 1 ? ' on' : '')} onClick={() => setStage(stage === i + 1 ? 0 : i + 1)}>
                <i>{STAGE_ICON[i]}</i><span>{s}</span><b>{n(i)}</b></button>
            ))}
          </div>
          <div className="card pj-dist"><h3>توزيع المشاريع على المراحل</h3>
            {STAGES.slice(0, 7).map((s, i) => (
              <div key={s} className="pj-bar"><span>{STAGE_ICON[i]} {s}</span><div><i className={'pj-c' + (i + 1)} style={{ width: (n(i) / max) * 100 + '%' }} /></div><b>{n(i)}</b></div>
            ))}
          </div>
        </>
      })()}
      {tab !== 'inbox' && <div className="filters">
        <label className="field search"><span>بحث</span><input className="input" placeholder="🔍 الاسم، الرقم، الزبون" value={q} onChange={(e) => setQ(e.target.value)} /></label>
        <Field label="نوع العمل">
          <select className="input" value={work} onChange={(e) => setWork(e.target.value)}>
            <option value="">كل أنواع العمل</option>{wt.data?.map((w) => <option key={w.id} value={w.id}>{w.nameAr}</option>)}
          </select>
        </Field>
        <Field label="المرحلة">
          <select className="input" value={stage} onChange={(e) => setStage(Number(e.target.value))}>
            <option value={0}>كل المراحل</option>
            {STAGES.slice(0, 7).map((s, i) => <option key={s} value={i + 1}>{s}{d.data ? ' (' + (d.data.stages[i + 1] ?? 0) + ')' : ''}</option>)}
          </select>
        </Field>
      </div>}
      {tab === 'inbox' ? (!inbox.data ? <Loading /> : inbox.data.list.length === 0 ? <Empty icon="📥" title="ماكو حجوزات محوّلة" reason="الحجز اللي ينحوّل لمشروع من صفحة الحجوزات يوصل هنا تستلمه." /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>الحجز</th><th>الزبون</th><th>ليش انحوّل</th><th>من</th><th /></tr></thead>
          <tbody>{inbox.data.list.map((b) => (
            <tr key={b.bookingId}><td><code>{b.code}</code></td><td>{b.customer}<div className="hint" dir="ltr">{b.phone}</div></td><td>{b.reason}{b.notes && <div className="hint">{b.notes}</div>}</td>
              <td>{b.by}<div className="hint">{fmtDateTime(b.at)}</div></td><td><button className="btn sm primary" onClick={() => setCreating(b)}>📥 استلام</button></td></tr>
          ))}</tbody>
        </table></div>
      )) : !d.data ? <Loading /> : <ProjectTable list={d.data.list} onOpen={setOpen} />}
      {creating && <NewProject from={creating === 'new' ? null : creating} all={!!d.data?.all} onClose={() => setCreating(null)}
        onDone={(id) => { setCreating(null); d.reload(); inbox.reload(); setOpen(id) }} />}
      {open && <ProjectDetail id={open} onClose={() => setOpen(null)} onChange={d.reload} all={!!d.data?.all} />}
    </>
  )
}

export function ProjectTable({ list, onOpen, empty }: { list: Project[]; onOpen: (id: string) => void; empty?: string }) {
  if (list.length === 0) return <Empty icon="🏗️" title="ماكو مشاريع" reason={empty ?? 'ماكو مشروع بهالتبويب أو البحث — «+ إضافة مشروع» يفتح واحد جديد.'} />
  return (
    <div className="table-wrap"><table className="table">
      <thead><tr><th>المشروع</th><th>الزبون</th><th>المرحلة</th><th>صاحبه</th><th>العقد / المستلم</th><th>آخر حركة</th><th /></tr></thead>
      <tbody>{list.map((p) => (
        <tr key={p.id}>
          <td>{p.nameAr}<div className="hint"><code>{p.code}</code>{p.booking && ' · ' + p.booking}{p.workType && ' · ' + p.workType}</div></td><td>{p.customer}</td>
          <td>{p.stageAr} {p.status !== 'active' && <span className={'badge ' + BADGE[p.status]}>{p.statusAr}</span>}</td><td>{p.owner}</td>
          <td>{money(p.value)}{p.signed && ' ✍️'}<div className="hint">{money(p.paid)}{p.pending ? ' (+' + money(p.pending) + ' تنتظر)' : ''}</div></td>
          <td>{fmtDate(p.lastMoveAt)}</td><td><DetailsButton onClick={() => onOpen(p.id)} /></td>
        </tr>
      ))}</tbody>
    </table></div>
  )
}

function NewProject({ from, all, onClose, onDone }: { from: Inbox | null; all: boolean; onClose: () => void; onDone: (id: string) => void }) {
  const opts = useLoad(() => api<{ members: Opt[] }>('/projects/options'), [])
  const mine = useLoad(() => (from ? api<{ list: Project[] }>('/projects?status=open') : Promise.resolve({ list: [] as Project[] })), [])
  const [cust, setCust] = useState<{ id: string; name: string } | null>(from ? { id: from.customerId, name: from.customer } : null)
  const [f, setF] = useState({ nameAr: '', notes: '', ownerId: '', projectId: '', workTypeId: '' })
  const wt = useWorkTypes()
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      const r = from
        ? await post<{ id: string }>('/projects/inbox/' + from.bookingId + '/receive', { projectId: f.projectId, nameAr: f.nameAr, notes: f.notes })
        : await post<{ id: string }>('/projects', { nameAr: f.nameAr, customerId: cust?.id, notes: f.notes, ownerId: f.ownerId, workTypeId: f.workTypeId })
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
        {cust ? <div>الزبون: <b>{cust.name}</b> {!from && <button type="button" className="btn soft sm" onClick={() => setCust(null)}>تغيير</button>}</div> : <CustomerPick via="/projects/customers" onPick={setCust} />}
        {from && linkable.length > 0 && <Field label="اربطه بمشروع موجود لنفس الزبون" hint="أو اتركه فاضي ويصير مشروع جديد">
          <select className="input" value={f.projectId} onChange={(e) => setF({ ...f, projectId: e.target.value })}><option value="">— مشروع جديد —</option>{linkable.map((p) => <option key={p.id} value={p.id}>{p.code} — {p.nameAr}</option>)}</select>
        </Field>}
        {!f.projectId && <>
          <Field label="اسم المشروع"><input className="input" value={f.nameAr} onChange={(e) => setF({ ...f, nameAr: e.target.value })} /></Field>
          <Field label="ملاحظات"><textarea className="input" rows={2} value={f.notes} onChange={(e) => setF({ ...f, notes: e.target.value })} /></Field>
          {!from && <Field label="نوع العمل"><select className="input" value={f.workTypeId} onChange={(e) => setF({ ...f, workTypeId: e.target.value })}><option value="">— بلا —</option>{wt.data?.map((w) => <option key={w.id} value={w.id}>{w.nameAr}</option>)}</select></Field>}
          {all && !from && <Field label="يوجّه لـ"><select className="input" value={f.ownerId} onChange={(e) => setF({ ...f, ownerId: e.target.value })}><option value="">— إلي —</option>{opts.data?.members.map((m) => <option key={m.id} value={m.id}>{m.name}</option>)}</select></Field>}
        </>}
        <div className="actions"><SaveButton disabled={!cust || (!f.projectId && f.nameAr.trim().length < 2)}>{from ? 'استلام' : 'فتح المشروع'}</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

export function ProjectDetail({ id, onClose, onChange, all }: { id: string; onClose: () => void; onChange: () => void; all?: boolean }) {
  const d = useLoad(() => api<Detail>('/me/projects/' + id), [id])
  const p = d.data
  // C46: العروض اللي يشوفها بس (عروضه أو عروض صاحب المشروع) — بالمشروع مو بالزبون
  const opts = useLoad(() => (p?.manage ? api<{ members: Opt[]; staff: Opt[]; quotes: Opt[] }>('/projects/options?project=' + p.id) : Promise.resolve(null)), [p?.manage, p?.id])
  const wt = useWorkTypes()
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
          <div className="row" aria-label="المراحل">
            {STAGES.map((s, i) => <span key={s} className={'badge' + (i + 1 < p.stage ? ' ok' : i + 1 === p.stage ? ' warn' : '')}>{i + 1}. {s}</span>)}
          </div>
          <div>{p.customer}{p.booking && <> · الحجز <code>{p.booking}</code></>} · صاحبه <b>{p.owner}</b> {p.status !== 'active' && <span className={'badge ' + BADGE[p.status]}>{p.statusAr}{p.status === 'done' ? (p.unpaidReason ? ' — الباقي: ' + p.unpaidReason : '') : p.reason ? ': ' + p.reason : ''}</span>}</div>
          {p.manage && live ? <label className="row">نوع العمل: <select className="input" style={{ width: 'auto' }} value={p.workTypeId ?? ''} onChange={(e) => act('/work-type', 'انحفظ نوع العمل', { workTypeId: e.target.value })}>
            <option value="">— بلا —</option>{wt.data?.map((w) => <option key={w.id} value={w.id}>{w.nameAr}</option>)}</select></label> : p.workType && <div>نوع العمل: <b>{p.workType}</b></div>}
          {p.notes && <div className="hint">{p.notes}</div>}
          {p.status === 'active' && p.stage < 8 && <div className={'pj-limit' + (p.overLimit ? ' over' : '')}>
            <span>⏱️ صارله <b>{p.stageDays}</b> يوم بمرحلة «{p.stageAr}» — الحد {p.stageLimit} يوم{p.overLimit ? ' · ⚠️ متجاوز الحد' : ''}</span>
            {p.overLimit && (p.delayReason ? <small>سبب التأخير: {p.delayReason}</small> : <small>ماكو سبب مكتوب بعد — المراقب يشوف التأخير.</small>)}
            {p.overLimit && p.manage && <button className="btn soft sm" onClick={() => withReason('ليش المشروع متأخر بمرحلة «' + p.stageAr + '»؟', '/delay-reason', 'انكتب السبب — المراقب يشوفه')}>✍️ {p.delayReason ? 'حدّث سبب التأخير' : 'اكتب سبب التأخير'}</button>}
          </div>}
          {p.manage && live && <div className="row">
            {p.status === 'active' && <button className="btn primary" onClick={advance}>⮕ {STAGES[p.stage]}</button>}
            {p.status === 'active' && p.stage > 1 && <button className="btn warn-soft" onClick={() => withReason('إرجاع لـ' + STAGES[p.stage - 2], '/back', 'رجع')}>↩ إرجاع لمرحلة قبل</button>}
            {p.status === 'active' ? <button className="btn" onClick={() => withReason('بانتظار الزبون', '/hold', 'توقّف')}>⏸️ بانتظار الزبون</button>
              : <button className="btn" onClick={() => act('/resume', 'رجع يمشي')}>▶️ يرجع يمشي</button>}
            <RejectButton onClick={() => withReason('رفض المشروع (نهائي)', '/reject', 'انرفض')}>✕ رفض المشروع</RejectButton>
            {all && opts.data && <select className="input" style={{ maxWidth: 200 }} value="" onChange={(e) => e.target.value && run(put('/projects/' + id + '/owner', { accountId: e.target.value }), 'انوجّه')} aria-label="توجيه لعضو">
              <option value="">توجيه لـ…</option>{opts.data.members.filter((m) => m.id !== p.ownerId).map((m) => <option key={m.id} value={m.id}>{m.name}</option>)}
            </select>}
          </div>}

          <h3>📸 الإعلام</h3>
          <div className="card stack">
            {p.media ? <div>
              <span className={'badge ' + MEDIA_STATUS[p.media.status][1]}>{MEDIA_STATUS[p.media.status][0]}</span>
              {p.media.shootAt && <span> · التصوير {fmtDateTime(p.media.shootAt)}{p.media.media && ' ويا ' + p.media.media}</span>}
              {p.media.publishedUrl && <> · <a href={p.media.publishedUrl} target="_blank" rel="noreferrer">المنشور</a></>}
              {p.media.notes && <div className="hint">{p.media.notes}</div>}
            </div> : <div className="hint">ما تحوّل للإعلام — حوّله إذا الشغل يستاهل يتصوّر وينشر (فرع، المرحلة ما تتغير).</div>}
            {p.manage && live && <div className="row"><button className="btn soft sm" onClick={async () => {
              const notes = await askInput(p.media && ['new', 'scheduled', 'shot'].includes(p.media.status) ? 'تحديث تفاصيل التحويل' : 'تحويل للإعلام', 'التفاصيل للإعلام (متى يخلص الشغل، أحسن وقت للتصوير…) — اختياري', 0)
              if (notes != null) act('/media', 'وصل للإعلام', { notes: notes.trim() === '-' ? '' : notes })
            }}>📸 {p.media && ['new', 'scheduled', 'shot'].includes(p.media.status) ? 'تحديث التفاصيل' : 'تحويل للإعلام'}</button></div>}
          </div>

          <h3>العرض والعقد</h3>
          <div className="card stack">
            <div>العرض: {p.quotation ? <><code>{p.quotation}</code> ({p.quoteStatus})</> : '—'} · قيمة العقد: <b>{money(p.value)}</b> {p.signed ? <a href={'/api/v1/me/projects/' + id + '/contract'} target="_blank" rel="noreferrer">✍️ العقد الموقّع</a> : p.value != null && <span className="hint">(من العرض المقبول — مو موقّع)</span>}</div>
            {p.manage && live && <div className="row">
              {!p.signed && opts.data && opts.data.quotes.length > 0 && <select className="input" style={{ maxWidth: 240 }} value="" onChange={(e) => e.target.value && act('/quotation', 'انربط العرض', { quotationId: e.target.value })} aria-label="ربط عرض">
                <option value="">ربط عرض سعر…</option>{opts.data.quotes.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}
              </select>}
              {!p.signed && p.value != null && <label className="btn sm primary">✍️ عقد موقّع (صورة/PDF)<input type="file" accept="image/*,application/pdf" hidden onChange={file('/projects/' + id + '/contract', 'file', 'انحفظ العقد الموقّع')} /></label>}
              {p.signed && <EditButton onClick={async () => {
                const v = await askNumber('تعديل قيمة العقد (يرفع لمدير الهندسية)', 'القيمة الجديدة بالدينار', { min: 1 })
                if (v == null) return
                const reason = await askInput('سبب التعديل', 'ليش؟')
                if (reason) act('/contract-change', 'انرفع للموافقة', { value: v, reason })
              }}>✏️ تعديل العقد</EditButton>}
            </div>}
            {p.changes.length > 0 && <ul>{p.changes.map((c, i) => <li key={i}>{money(c.old)} ← {money(c.new)}: {c.reason} · <b>{c.status === 'pending' ? 'ينتظر' : c.status === 'approved' ? 'انوافق' : 'ما انوافق'}</b></li>)}</ul>}
          </div>

          <h3>الدفعات <span className="hint">مؤكد {money(p.paid)}{p.value != null && ' من ' + money(p.value)}</span></h3>
          {p.payments.length > 0 && <ul>{p.payments.map((x) => <li key={x.id}>{fmtDate(x.paidOn)} — {money(x.amount)} · {PAY_AR[x.status]}{x.reason ? ' (' + x.reason + ')' : ''} <span className="hint">{x.recordedBy}{x.note ? ' · ' + x.note : ''}</span></li>)}</ul>}
          {p.manage && live && <form className="row" style={{ alignItems: 'flex-end' }} onSubmit={(e) => { e.preventDefault(); run(post('/projects/' + id + '/payments', pay), 'انسجلت — تنتظر تأكيد المحاسب', () => setPay({ ...pay, amount: 0, note: '' })) }}>
            <Field label="المبلغ"><input className="input" style={{ width: 140 }} type="number" min={1} value={pay.amount || ''} onChange={(e) => setPay({ ...pay, amount: Number(e.target.value) })} /></Field>
            <Field label="تاريخ الدفعة"><input className="input" style={{ width: 160 }} type="date" value={pay.paidOn} max={today()} onChange={(e) => setPay({ ...pay, paidOn: e.target.value })} /></Field>
            <Field label="ملاحظة"><input className="input" value={pay.note} onChange={(e) => setPay({ ...pay, note: e.target.value })} /></Field>
            <AddButton type="submit" sm what="دفعة" disabled={pay.amount <= 0} />
          </form>}

          {(p.deadline || p.watched) && <div className="row">
            {p.deadline && <Badge tone="warn">⏰ مهلة لحد {fmtDate(p.deadline.due)}: {p.deadline.note}</Badge>}
            {p.watched && <Badge>👁️ المراقب متابع</Badge>}
          </div>}

          <h3>زيارات الكادر</h3>
          <Visits p={p} staff={opts.data?.staff ?? []} run={run} />

          <h3>المواد والكلفة</h3>
          <MaterialsBox id={id} value={p.value} />

          <h3>الصور والتقارير</h3>
          {live && p.upload && <div className="row">
            <label className="btn soft sm">📸 صورة ({p.stageAr})<input type="file" accept="image/*" capture="environment" hidden onChange={file('/me/projects/' + id + '/photos', 'photo', 'انرفعت')} /></label>
            <form className="row" onSubmit={(e) => { e.preventDefault(); run(post('/me/projects/' + id + '/reports', rep), 'انحفظ', () => setRep({ ...rep, body: '' })) }}>
              <select className="input" style={{ maxWidth: 140 }} value={rep.kind} onChange={(e) => setRep({ ...rep, kind: e.target.value })} aria-label="نوع التقرير"><option value="visit">تقرير زيارة</option><option value="survey">استمارة كشف</option><option value="note">ملاحظة</option></select>
              <input className="input" value={rep.body} onChange={(e) => setRep({ ...rep, body: e.target.value })} placeholder="التقرير" aria-label="التقرير" />
              <SaveButton sm disabled={rep.body.trim().length < 3} />
            </form>
          </div>}
          {p.photos.length > 0 && <div className="row">{p.photos.map((x) => (
            <figure key={x.id} style={{ margin: 0, maxWidth: 160 }}>
              <a href={'/api/v1/me/projects/' + id + '/photos/' + x.id} target="_blank" rel="noreferrer"><img src={'/api/v1/me/projects/' + id + '/photos/' + x.id} alt={x.caption ?? 'صورة ' + x.stageAr} style={{ width: 160, borderRadius: 8 }} /></a>
              <figcaption className="hint">{x.stageAr}{x.caption ? ' — ' + x.caption : ''} · {x.by}</figcaption>
            </figure>
          ))}</div>}
          {p.reports.length > 0 && <ul>{p.reports.map((r, i) => <li key={i}><b>{r.kindAr}</b> ({r.stageAr}) — {r.body} <span className="hint">{r.by}، {fmtDateTime(r.at)}</span></li>)}</ul>}

          {p.manage && <><h3>الموجّه إلهم</h3>
            {p.viewers.length > 0 && <ul className="list-rows">{p.viewers.map((v) => (
              <li key={v.id}><span>{v.name}</span>{live && <DeleteButton label="🗑️ شيل" ok="شيل" confirm={'تشيل ' + v.name + ' من الموجّه إلهم؟'} onConfirm={() => act('/viewers', 'انشال', { accountId: v.id, active: false })} />}</li>
            ))}</ul>}
            {live && opts.data && <Field label="إضافة موظف يتابع">
              <select className="input" value="" onChange={(e) => e.target.value && act('/viewers', 'انوجّه', { accountId: e.target.value, active: true })}>
                <option value="">+ موظف يتابع…</option>{opts.data.staff.filter((x) => x.id !== p.ownerId && !p.viewers.some((v) => v.id === x.id)).map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}
              </select>
            </Field>}</>}

          <details><summary>السجل ({p.events.length})</summary>
            <ul>{p.events.map((e, i) => <li key={i}>{fmtDateTime(e.at)} — {e.by ?? 'النظام'}: {e.kind === 'stage' ? 'المرحلة ' + (e.to ? STAGES[Number(e.to) - 1] : '') : e.kind}{e.note ? ' · ' + e.note : ''}</li>)}</ul>
          </details>
        </div>
      )}
    </Modal>
  )
}

function Visits({ p, staff, run }: { p: Detail; staff: Opt[]; run: (x: Promise<unknown>, ok: string, after?: () => void) => void }) {
  const [f, setF] = useState({ date: today(), start: '09:00', durationMinutes: 120, suggested: [] as string[], notes: '' })
  const live = p.status === 'active' || p.status === 'hold'
  return (
    <div className="stack">
      {p.visits.length > 0 && <ul>{p.visits.map((v) => (
        <li key={v.id} className="spread">
          <span>{fmtDate(v.day)} {v.start} ({v.durationMinutes} د) · <b>{v.statusAr}</b>{v.crew?.length ? ' · ' + v.crew.join('، ') : v.suggested?.length ? ' · مقترح: ' + v.suggested.join('، ') : ''}{v.reason ? ' — ' + v.reason : ''}</span>
          {p.manage && <span className="row">
            {v.status === 'approved' && <ApproveButton sm onClick={() => run(post('/projects/visits/' + v.id + '/done', {}), 'تمت التلبية')}>✓ تمت التلبية</ApproveButton>}
            {(v.status === 'pending' || v.status === 'approved') && <RejectButton sm onClick={async () => {
              const reason = await askInput('إلغاء الزيارة', 'السبب')
              if (reason) run(post('/projects/visits/' + v.id + '/cancel', { reason }), 'انلغت')
            }}>✕ إلغاء الزيارة</RejectButton>}
          </span>}
        </li>
      ))}</ul>}
      {p.manage && live && <form className="row" style={{ alignItems: 'flex-end' }} onSubmit={(e) => { e.preventDefault(); run(post('/projects/' + p.id + '/visits', f), 'انرفع لإدارة الكوادر', () => setF({ ...f, notes: '', suggested: [] })) }}>
        <Field label="اليوم"><input className="input" type="date" min={today()} value={f.date} onChange={(e) => setF({ ...f, date: e.target.value })} /></Field>
        <Field label="من الساعة"><input className="input" type="time" value={f.start} onChange={(e) => setF({ ...f, start: e.target.value })} /></Field>
        <Field label="المدة (دقيقة)"><input className="input" style={{ width: 90 }} type="number" min={15} max={720} step={15} value={f.durationMinutes} onChange={(e) => setF({ ...f, durationMinutes: Number(e.target.value) })} /></Field>
        <Field label="فنيين مقترحين"><select className="input" multiple size={3} value={f.suggested} onChange={(e) => setF({ ...f, suggested: Array.from(e.target.selectedOptions, (o) => o.value) })}>
          {staff.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}
        </select></Field>
        <Field label="ملاحظات"><input className="input" value={f.notes} onChange={(e) => setF({ ...f, notes: e.target.value })} /></Field>
        <AddButton type="submit">+ طلب كادر</AddButton>
      </form>}
    </div>
  )
}

function MaterialsBox({ id, value }: { id: string; value: number | null }) {
  const m = useLoad(() => api<Materials>('/me/projects/' + id + '/materials'), [id, value])
  if (m.error) return <ErrorBox error={m.error} />
  if (!m.data) return <Loading />
  const d = m.data
  return (
    <div className="stack">
      <div>كلفة المواد: <b>{money(d.cost)}</b>{d.value != null && <> من عقد {money(d.value)} · الباقي <b style={{ color: (d.margin ?? 0) < 0 ? 'var(--danger)' : undefined }}>{money(d.margin)}</b></>}
        {d.noPrices > 0 && <span className="hint"> ({d.noPrices} مادة بلا كلفة مسجلة)</span>}</div>
      {d.openRequests.length > 0 && <div className="hint">طلبات مواد مفتوحة: {d.openRequests.join('، ')}</div>}
      {d.lines.length > 0 && <div className="table-wrap"><table className="table">
        <thead><tr><th>المادة</th><th>المصدر</th><th>الكمية</th><th>الكلفة</th></tr></thead>
        <tbody>{d.lines.map((l, i) => <tr key={i}><td>{l.item}</td><td>{l.source === 'stock' ? 'المخزن' : 'شراء'}{l.ref ? ' · ' + l.ref : ''}</td><td>{l.qty}</td><td>{l.noPrice ? '—' : money(l.total)}</td></tr>)}</tbody>
      </table></div>}
      <div className="hint">الصرف من «المخزن» برقم المشروع، والناقص «طلب مواد» نوع «للمشروع».</div>
    </div>
  )
}
