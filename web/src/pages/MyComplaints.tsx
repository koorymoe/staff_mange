import { useEffect, useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Field, Loading, Modal, PageHead, fmtDate } from '../ui/kit'
import { toast } from '../ui/toast'
import { StatusBadge, type Complaint } from '../ui/complaints'

type Opt = { id: string; label: string }

// ٥.١ أي موظف يسجل شكوى زبون (بوصف محايد)، ويتابع حالتها. المعالجة للجودة بس.
export default function MyComplaints() {
  const list = useLoad(() => api<Complaint[]>('/me/complaints'), [])
  const [open, setOpen] = useState(false)
  return (
    <>
      <PageHead title="الشكاوى اللي سجلتها" sub="اكتب شنو صار بدون حكم — وحدة الجودة تستلمها وتتابعها ويا الزبون.">
        <button className="btn primary" onClick={() => setOpen(true)}>+ شكوى زبون</button>
      </PageHead>
      <ErrorBox error={list.error} />
      {!list.data ? !list.error && <Loading /> : list.data.length === 0 ? <div className="card empty">ما سجلت شكاوى</div> : (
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
        <div className="actions"><button className="btn primary">تسجيل</button></div>
      </form>
    </Modal>
  )
}
