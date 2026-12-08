import { useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { api, post, put, errMsg } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, fmtDate, fmtDateTime } from '../ui/kit'
import { AddButton, CancelButton, DetailsButton, SaveButton } from '../ui/buttons'
import { AddressPicker, type Address } from '../ui/AddressPicker'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { CustomerBookings } from '../ui/CustomerBookings'

type Customer = {
  id: string; code: string; kind: 'person' | 'org'; name: string; contactName: string | null; phone: string; phone2: string | null
  address: Address; notes: string | null; vip: boolean; vipTitle: string | null; mergedInto: string | null; active: boolean; reason?: string | null; createdAt: string
}
type Merge = { id: string; sourceId: string; sourceName: string; targetId: string; targetName: string; reason: string; status: string; createdAt: string; undoneAt: string | null; undoReason: string | null }
type VipReq = { id: string; action: 'add' | 'remove'; title: string | null; reason: string; status: string; createdAt: string }
type Change = { action: string; changes: Record<string, unknown>; reason: string | null; by: string | null; at: string }
type Detail = Customer & { mergedFrom: Customer[]; target: Customer | null; merges: Merge[]; vipRequests: VipReq[]; history: Change[] }

// ٢.٥ «منو عدّل شنو» بملف الزبون: كل حقل تغيّر بقديمه وجديده (من السجل نفسه اللي بشاشة التدقيق)
const FIELD: Record<string, string> = { name: 'الاسم', contactName: 'المسؤول', phone: 'الهاتف', phone2: 'الهاتف الثاني', address: 'العنوان', notes: 'الملاحظات' }
const shown = (v: unknown) => {
  const t = v && typeof v === 'object' ? String((v as { text?: string }).text ?? '') : String(v ?? '')
  return t.trim() || '—'
}
function changeText(c: Change): string {
  const ch = c.changes
  if ('created' in ch) return 'انضاف ' + String(ch.created)
  if ('active' in ch) return ch.active ? 'رجع فعال' : 'انوقف'
  const parts = Object.entries(ch).filter(([k, v]) => FIELD[k] && Array.isArray(v)).map(([k, v]) => {
    const [o, n] = v as unknown[]
    return FIELD[k] + ': ' + shown(o) + ' ← ' + shown(n)
  })
  return parts.length ? parts.join(' · ') : 'تعديل'
}

const STATUS: Record<string, string> = { pending: 'بانتظار الموافقة', approved: 'انقبل', rejected: 'انرفض', withdrawn: 'انسحب' }
const emptyAddr: Address = { governorateCode: '', districtCode: '', subdistrictCode: '', localityId: '', text: '' }

// الزبائن (قواعد الزبائن — معتمدة 12-03): بلا تكرار، والدمج وVIP بموافقة.
export default function Customers() {
  const s = useSession()
  const [params, setParams] = useSearchParams()
  const [q, setQ] = useState('')
  const [text, setText] = useState('')
  const [offset, setOffset] = useState(0)
  const list = useLoad(() => api<{ list: Customer[]; total: number; open: Record<string, number>; gps?: Record<string, number> }>('/customers?q=' + encodeURIComponent(q) + '&offset=' + offset), [q, offset])
  const [edit, setEdit] = useState<Customer | 'new' | null>(null)
  const open = params.get('open')
  useEffect(() => {
    const t = setTimeout(() => { setQ(text); setOffset(0) }, 300)
    return () => clearTimeout(t)
  }, [text])
  return (
    <>
      <PageHead title="الزبائن" sub="ابحث بالاسم أو الهاتف أو الكود قبل ما تضيف — الرقم ما يتكرر بين زبونين.">
        {s.can('customers.manage') && <AddButton what="زبون" onClick={() => setEdit('new')} />}
      </PageHead>
      <div className="filters">
        <label className="field search"><span>بحث</span><input className="input" placeholder="🔍 اسم، هاتف، كود…" value={text} onChange={(e) => setText(e.target.value)} /></label>
      </div>
      <ErrorBox error={list.error} />
      {!list.data ? !list.error && <Loading /> : list.data.list.length === 0 ? <Empty title={q ? 'ماكو نتائج' : 'ماكو زبائن بعد'} reason={q ? 'ماكو زبون بهالاسم أو الرقم أو الكود — تأكد من الكتابة، أو ضيفه إذا جديد.' : 'أول زبون ينضاف يطلع هنا.'} /> : (
        <>
          <div className="table-wrap">
            <table className="table">
              <thead><tr><th>الكود</th><th>الاسم</th><th>الهاتف</th><th>العنوان</th><th /></tr></thead>
              <tbody>{list.data.list.map((c) => (
                <tr key={c.id} className={c.active ? '' : 'inactive'}>
                  <td><code>{c.code}</code></td>
                  <td>{c.vip && <span title={c.vipTitle ?? ''}>👑 </span>}{list.data!.open[c.id] ? <><Badge tone="danger">{list.data!.open[c.id]} مفتوحة</Badge> </> : null}{list.data!.gps?.[c.id] ? <><Badge tone="primary" title="أجهزة GPS مسلّمة">📡 {list.data!.gps[c.id]}</Badge> </> : null}{c.name}{c.contactName && <span className="hint"> ({c.contactName})</span>}</td>
                  <td dir="ltr">{c.phone}</td>
                  <td className="hint">{c.address.text || '—'}</td>
                  <td><DetailsButton open={open === c.id} onClick={() => setParams({ open: c.id })} /></td>
                </tr>
              ))}</tbody>
            </table>
          </div>
          <div className="row mt-2">
            <span className="hint">{list.data.total} زبون</span>
            <button className="btn sm" disabled={offset === 0} onClick={() => setOffset(Math.max(0, offset - 50))}>السابق</button>
            <button className="btn sm" disabled={offset + 50 >= list.data.total} onClick={() => setOffset(offset + 50)}>اللي بعده</button>
          </div>
        </>
      )}
      {edit && <Editor c={edit === 'new' ? null : edit} onClose={() => setEdit(null)} onDone={(c) => { list.reload(); setParams({ open: c.id }) }} />}
      {open && <Profile id={open} onClose={() => setParams({})} onEdit={(c) => setEdit(c)} onChanged={list.reload} />}
    </>
  )
}

function Editor({ c, onClose, onDone }: { c: Customer | null; onClose: () => void; onDone: (c: Customer) => void }) {
  const [f, setF] = useState({ kind: c?.kind ?? 'person', name: c?.name ?? '', contactName: c?.contactName ?? '', phone: c?.phone ?? '', phone2: c?.phone2 ?? '', notes: c?.notes ?? '' })
  const [addr, setAddr] = useState<Address>(c?.address ?? emptyAddr)
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      const body = { ...f, address: addr }
      const r = c ? await put<Customer>('/customers/' + c.id, body) : await post<Customer>('/customers', body)
      toast(c ? 'انحفظ' : 'انضاف ' + r.code)
      onDone(r)
      onClose()
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  return (
    <Modal title={c ? 'تعديل ' + c.code : 'زبون جديد'} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        {!c && (
          <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => setF({ ...f, kind: e.target.value as 'person' | 'org' })}>
            <option value="person">شخص</option><option value="org">شركة / جهة</option>
          </select></Field>
        )}
        <div className="grid2">
          <Field label={f.kind === 'org' ? 'اسم الشركة/الجهة' : 'الاسم الرباعي'} hint={f.kind === 'person' ? 'رباعي إجباري — الثنائي يسبب تكرار' : undefined}>
            <input className="input" value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} />
          </Field>
          {f.kind === 'org' && <Field label="الشخص المسؤول"><input className="input" value={f.contactName} onChange={(e) => setF({ ...f, contactName: e.target.value })} /></Field>}
          <Field label="الموبايل"><input className="input" dir="ltr" value={f.phone} onChange={(e) => setF({ ...f, phone: e.target.value })} placeholder="07701234567" /></Field>
          <Field label="موبايل ثاني (اختياري)"><input className="input" dir="ltr" value={f.phone2} onChange={(e) => setF({ ...f, phone2: e.target.value })} /></Field>
        </div>
        <AddressPicker value={addr} onChange={setAddr} />
        <Field label="ملاحظات"><input className="input" value={f.notes} onChange={(e) => setF({ ...f, notes: e.target.value })} /></Field>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton /><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function Profile({ id, onClose, onEdit, onChanged }: { id: string; onClose: () => void; onEdit: (c: Customer) => void; onChanged: () => void }) {
  const s = useSession()
  const d = useLoad(() => api<Detail>('/customers/' + id), [id])
  const run = async (p: Promise<unknown>, ok: string) => {
    try {
      await p
      toast(ok)
      d.reload()
      onChanged()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const merge = async () => {
    const target = await askInput('دمج هالزبون (المكرر) بالأصلي', 'كود الأصلي أو رقمه (مثلاً CUST-00012)', 4)
    if (!target) return
    const found = await api<{ list: Customer[] }>('/customers?q=' + encodeURIComponent(target)).catch(() => ({ list: [] as Customer[] }))
    const t = found.list.filter((c) => c.id !== id)
    if (t.length !== 1) return toast(t.length === 0 ? 'ما لگيت الأصلي' : 'أكثر من زبون — اكتب الكود بالضبط', true)
    const reason = await askInput('دمج بـ' + t[0].code + ' (' + t[0].name + ')', 'السبب')
    if (reason) run(post('/customers/' + id + '/merge', { into: t[0].id, reason }), 'انقدّم الطلب — ينتظر موافقة رئيس الوحدة')
  }
  const undo = async (m: Merge) => {
    const reason = await askInput('فك دمج ' + m.sourceName, 'السبب')
    if (reason) run(post('/customers/merges/' + m.id + '/undo', { reason }), 'انفك الدمج')
  }
  const vip = async (c: Detail) => {
    if (c.vip) {
      const reason = await askInput('شيل VIP عن ' + c.name, 'السبب')
      if (reason) run(post('/customers/' + c.id + '/vip', { add: false, reason }), 'انقدّم الطلب')
      return
    }
    const title = await askInput('اقتراح VIP: ' + c.name, 'الصفة أو المنصب', 2)
    if (!title) return
    const reason = await askInput('اقتراح VIP: ' + c.name, 'السبب')
    if (reason) run(post('/customers/' + c.id + '/vip', { add: true, title, reason }), 'انقدّم الاقتراح — ينتظر موافقة رئيس الإعلام')
  }
  const toggle = async (c: Detail) => {
    if (c.active) {
      const reason = await askInput('إيقاف ' + c.name, 'السبب')
      if (reason) run(post('/customers/' + c.id + '/active', { active: false, reason }), 'انوقف')
    } else run(post('/customers/' + c.id + '/active', { active: true }), 'رجع فعال')
  }
  const c = d.data
  return (
    <Modal title={c ? c.code + ' — ' + c.name : 'الزبون'} onClose={onClose}>
      <ErrorBox error={d.error} />
      {!c ? !d.error && <Loading /> : (
        <div className="stack">
          {c.target && <div className="card is-warn"><Badge tone="warn">مدموج</Badge> بـ <b>{c.target.code} — {c.target.name}</b>. سجلاته تنعرض هناك.</div>}
          <div className="grid2">
            <div><div className="hint">النوع</div>{c.kind === 'org' ? 'شركة/جهة — المسؤول: ' + c.contactName : 'شخص'}</div>
            <div><div className="hint">الهاتف</div><span dir="ltr">{c.phone}{c.phone2 && ' · ' + c.phone2}</span></div>
            <div><div className="hint">العنوان</div>{c.address.text || '—'}</div>
            <div><div className="hint">VIP</div>{c.vip ? '👑 ' + c.vipTitle : '—'}</div>
            <div><div className="hint">ملاحظات</div>{c.notes || '—'}</div>
            <div><div className="hint">من</div>{fmtDate(c.createdAt)}{!c.active && <> <Badge tone="danger">موقوف: {c.reason}</Badge></>}</div>
          </div>
          {!c.target && (
            <div className="row">
              {s.can('customers.manage') && <button className="btn sm soft" onClick={() => onEdit(c)}>✏️ تعديل</button>}
              {s.can('customers.request_merge') && <button className="btn sm" onClick={merge}>هذا مكرر — ادمجه</button>}
              {s.can('customers.request_vip') && <button className="btn sm" onClick={() => vip(c)}>{c.vip ? 'شيل VIP' : 'اقتراح VIP'}</button>}
              {s.can('customers.manage') && <button className={c.active ? 'btn del' : 'btn sm soft'} onClick={() => toggle(c)}>{c.active ? '⏹ إيقاف' : '▶ تشغيل'}</button>}
            </div>
          )}
          {c.mergedFrom.length > 0 && <div className="hint">مدموج بيه: {c.mergedFrom.map((m) => m.code + ' (' + m.name + ')').join('، ')}</div>}
          {c.merges.length > 0 && (
            <div className="stack">
              <strong>الدمج</strong>
              {c.merges.map((m) => (
                <div key={m.id} className="row hint">
                  {m.sourceName} ← {m.targetName} · {m.undoneAt ? 'انفك: ' + m.undoReason : STATUS[m.status]} · {m.reason}
                  {m.status === 'approved' && !m.undoneAt && s.can('customers.undo_merge') && <button className="btn sm" onClick={() => undo(m)}>فك الدمج</button>}
                </div>
              ))}
            </div>
          )}
          {!c.target && <CustomerBookings customerId={c.id} />}
          {!c.target && s.can('quality.view') && <Link className="btn sm" to={'/admin/complaints?customer=' + c.id}>📣 شكاوى الزبون</Link>}
          {c.history.length > 0 && (
            <details>
              <summary><strong>سجل التعديلات ({c.history.length})</strong></summary>
              <div className="stack mt-2">
                {c.history.map((h, i) => (
                  <div key={i} className="hint">{fmtDateTime(h.at)} · {h.by ?? '—'} — {changeText(h)}{h.reason && ' · السبب: ' + h.reason}</div>
                ))}
              </div>
            </details>
          )}
          {c.vipRequests.length > 0 && (
            <div className="stack">
              <strong>طلبات VIP</strong>
              {c.vipRequests.map((v) => <div key={v.id} className="hint">{v.action === 'add' ? 'إضافة: ' + v.title : 'شيل'} · {STATUS[v.status]} · {v.reason}</div>)}
            </div>
          )}
        </div>
      )}
    </Modal>
  )
}
