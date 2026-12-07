import { useEffect, useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, fmtDate, fmtDateTime } from '../ui/kit'
import { AddButton, CancelButton, SaveButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { OBJ, StatusBadge, type Complaint, type Objection } from '../ui/complaints'

type Opt = { id: string; label: string }
type OnMe = { id: string; code: string; category: string | null; description: string; bookingRef: string | null; status: Complaint['status']; createdAt: string; evidence: string | null; linkedAt: string; objection: Objection | null }

// ٥.٥ الشكاوى اللي انربطت بيّه كسبب مؤكَّد: دليل للتقييم بس (ما تخصم شي) — يشوف الدليل ويعترض مرة وحدة.
function OnMeList() {
  const d = useLoad(() => api<OnMe[]>('/me/complaints/on-me'), [])
  const object = async (x: OnMe) => {
    const reason = await askInput('اعتراض على ' + x.code, 'ليش مو بسببك؟ (مرة وحدة — توصل لرئيس الجودة)', 5)
    if (reason == null) return
    try { await post('/me/complaints/' + x.id + '/object', { reason }); toast('وصل اعتراضك'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  if (!d.data?.length) return <ErrorBox error={d.error} />
  return (
    <>
      <h2 className="mb-2">شكاوى انربطت بيك</h2>
      <div className="hint mb-2">الربط دليل للتقييم بس — ما يخصم شي لحاله. إذا مو بسببك، اعترض.</div>
      <div className="items mb-4">{d.data.map((x) => (
        <div key={x.id} className={'card mt-0 is-' + (x.objection ? OBJ[x.objection.status][1] : 'warn')}>
          <div className="spread"><code>{x.code}</code>{x.category && <Badge>{x.category}</Badge>}</div>
          <div style={{ whiteSpace: 'pre-wrap' }}>{x.description}</div>
          {x.evidence && <div className="hint">الدليل: {x.evidence}</div>}
          <div className="hint">{x.bookingRef && 'حجز ' + x.bookingRef + ' · '}انربطت {fmtDateTime(x.linkedAt)}</div>
          {x.objection ? (
            <div className={'alert ' + OBJ[x.objection.status][1]} style={{ display: 'block' }}>
              <b>{OBJ[x.objection.status][0]}</b> — اعتراضك: {x.objection.reason}{x.objection.note && <><br />{x.objection.decidedBy}: {x.objection.note}</>}
            </div>
          ) : <div className="actions"><button className="btn" onClick={() => object(x)}>⚖️ اعتراض</button></div>}
        </div>
      ))}</div>
    </>
  )
}

// ٥.١ أي موظف يسجل شكوى زبون (بوصف محايد)، ويتابع حالتها. المعالجة للجودة بس.
export default function MyComplaints() {
  const list = useLoad(() => api<Complaint[]>('/me/complaints'), [])
  const [open, setOpen] = useState(false)
  return (
    <>
      <PageHead title="الشكاوى اللي سجلتها" sub="اكتب شنو صار بدون حكم — وحدة الجودة تستلمها وتتابعها ويا الزبون.">
        <AddButton what="شكوى زبون" onClick={() => setOpen(true)} />
      </PageHead>
      <OnMeList />
      <ErrorBox error={list.error} />
      {!list.data ? !list.error && <Loading /> : list.data.length === 0 ? <Empty icon="📣" title="ما سجلت شكاوى" reason="إذا زبون اشتكى عندك، سجّلها من «+ إضافة شكوى زبون» — توصل لوحدة الجودة." /> : (
        <div className="table-wrap">
          <table className="table">
            <thead><tr><th>الرقم</th><th>الزبون</th><th>الوصف</th><th>الحالة</th><th>انسجلت</th></tr></thead>
            <tbody>{list.data.map((c) => (
              <tr key={c.id}><td><code>{c.code}</code></td><td>{c.customerName}</td><td className="hint">{c.description}</td><td><StatusBadge c={c} /></td><td>{fmtDate(c.createdAt)}</td></tr>
            ))}</tbody>
          </table>
        </div>
      )}
      {open && <ReportForm onClose={() => setOpen(false)} onDone={list.reload} />}
    </>
  )
}

function ReportForm({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const [q, setQ] = useState('')
  const [found, setFound] = useState<Opt[]>([])
  const [cust, setCust] = useState<Opt | null>(null)
  const types = useLoad(() => api<{ id: string; nameAr: string }[]>('/settings/lists/complaint_types'), [])
  const [f, setF] = useState({ categoryId: '', bookingRef: '', description: '' })
  const [err, setErr] = useState('')
  useEffect(() => {
    if (q.trim().length < 3) return
    const t = setTimeout(() => api<Opt[]>('/me/complaints/customers?q=' + encodeURIComponent(q)).then(setFound).catch(() => setFound([])), 300)
    return () => clearTimeout(t)
  }, [q])
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!cust) return setErr('اختار الزبون')
    try {
      await post('/me/complaints', { customerId: cust.id, ...f })
      toast('انسجلت — وصلت لوحدة الجودة')
      onDone()
      onClose()
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  return (
    <Modal title="شكوى زبون" onClose={onClose}>
      <form className="stack" onSubmit={save}>
        {cust ? (
          <div className="row"><b>{cust.label}</b><button type="button" className="btn sm" onClick={() => setCust(null)}>تغيير</button></div>
        ) : (
          <Field label="الزبون" hint="ابحث بالاسم أو الكود أو الهاتف">
            <input className="input" value={q} onChange={(e) => setQ(e.target.value)} autoFocus />
            {q.trim().length >= 3 && found.map((o) => <button key={o.id} type="button" className="btn ghost sm" onClick={() => setCust(o)}>{o.label}</button>)}
          </Field>
        )}
        <div className="grid2">
          <Field label="نوع المشكلة (اختياري)"><select className="input" value={f.categoryId} onChange={(e) => setF({ ...f, categoryId: e.target.value })}>
            <option value="">—</option>
            {types.data?.map((t) => <option key={t.id} value={t.id}>{t.nameAr}</option>)}
          </select></Field>
          <Field label="رقم الحجز (اختياري)"><input className="input" dir="ltr" value={f.bookingRef} onChange={(e) => setF({ ...f, bookingRef: e.target.value })} /></Field>
        </div>
        <Field label="شنو صار" hint="وصف محايد — بدون حكم على أحد"><textarea className="input" rows={4} value={f.description} onChange={(e) => setF({ ...f, description: e.target.value })} /></Field>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton>تسجيل</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}
