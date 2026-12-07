import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Field, Loading, Modal, PageHead, fmtDate, fmtDateTime } from '../ui/kit'
import { AddButton, CancelButton, EditButton, SaveButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

type Supplier = {
  id: string; kind: string; nameAr: string; phone: string | null; contact: string | null; address: string | null; notes: string | null
  status: string; reason: string | null; rating: number | null; ratings: number; lastPurchase: string | null; lastContact: string | null; createdAt: string
}
const STATUS: Record<string, [string, string]> = { pending: ['بانتظار الموافقة', 'warn'], active: ['فعال', 'ok'], rejected: ['مرفوض', 'danger'], stopped: ['موقوف', ''] }
const ago = (s: string | null) => (s ? Math.max(0, Math.floor((Date.now() - new Date(s).getTime()) / 86400000)) + ' يوم' : '—')

// «الموردين» (المشتريات ٣.٣، ٣.١٢، ٣.١٣): نوعين، كل نوع بصفحته وصلاحيته، الجديد معلّق لحد الموافقة، و«العلاقات» سجل تواصل.
export default function Suppliers() {
  return <SupplierList kind="company" title="موردين الشركة" />
}

export function TechSuppliers() {
  return <SupplierList kind="technician" title="موردين التقنيين" />
}

function SupplierList({ kind, title }: { kind: string; title: string }) {
  const d = useLoad(() => api<{ list: Supplier[] }>('/purchasing/suppliers/' + kind), [kind])
  const [edit, setEdit] = useState<Supplier | 'new' | null>(null)
  const [contacts, setContacts] = useState<Supplier | null>(null)
  const base = '/purchasing/suppliers/' + kind
  const run = async (p: Promise<unknown>, ok: string, after?: () => void) => {
    try {
      await p
      toast(ok)
      d.reload()
      after?.()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  return (
    <>
      <PageHead title={title} sub="المورد الجديد ما ينشرى منه لحد ما ينوافق عليه. التقييم ينسجل ويا كل «تم». ماكو حذف — إيقاف بسبب.">
        <AddButton what="مورد" onClick={() => setEdit('new')} />
      </PageHead>
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.list.length === 0 ? <Empty icon="🏪" title="ماكو موردين" reason="«+ إضافة مورد» يسجّل مورد — وينتظر الموافقة قبل ما ينشرى منه." /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>المورد</th><th>الحالة</th><th>التقييم</th><th>آخر شراء</th><th>آخر تواصل</th><th /></tr></thead>
          <tbody>{d.data.list.map((x) => (
            <tr key={x.id} className={x.status === 'active' ? '' : 'inactive'}>
              <td>{x.nameAr}{x.phone && <div className="hint" dir="ltr">{x.phone}</div>}</td>
              <td><span className={'badge ' + STATUS[x.status][1]}>{STATUS[x.status][0]}</span>{x.reason && <div className="hint">{x.reason}</div>}</td>
              <td>{x.rating != null ? '★ ' + x.rating + ' (' + x.ratings + ')' : '—'}</td>
              <td title={fmtDate(x.lastPurchase)}>{ago(x.lastPurchase)}</td><td title={fmtDate(x.lastContact)}>{ago(x.lastContact)}</td>
              <td><div className="row">
                <button className="btn soft sm" onClick={() => setContacts(x)}>📞 التواصل</button>
                <EditButton onClick={() => setEdit(x)} />
                {(x.status === 'active' || x.status === 'stopped') && <button className={x.status === 'active' ? 'btn del' : 'btn sm soft'} onClick={async () => {
                  if (x.status === 'stopped') return run(post(base + '/' + x.id + '/active', { active: true }), 'رجع')
                  const reason = await askInput('إيقاف «' + x.nameAr + '»', 'السبب')
                  if (reason) run(post(base + '/' + x.id + '/active', { active: false, reason }), 'انوقف')
                }}>{x.status === 'active' ? '⏹ إيقاف' : '▶ إرجاع'}</button>}
              </div></td>
            </tr>
          ))}</tbody>
        </table></div>
      )}
      {edit && <SupplierForm s={edit === 'new' ? null : edit} onClose={() => setEdit(null)}
        onSave={(b) => run(edit === 'new' ? post(base, b) : put(base + '/' + edit.id, b), edit === 'new' ? 'انضاف — ينتظر الموافقة' : 'انحفظ', () => setEdit(null))} />}
      {contacts && <Contacts base={base} s={contacts} onClose={() => { setContacts(null); d.reload() }} />}
    </>
  )
}

function SupplierForm({ s, onClose, onSave }: { s: Supplier | null; onClose: () => void; onSave: (b: object) => void }) {
  const [f, setF] = useState({ nameAr: s?.nameAr ?? '', phone: s?.phone ?? '', contact: s?.contact ?? '', address: s?.address ?? '', notes: s?.notes ?? '' })
  return (
    <Modal title={s ? 'تعديل ' + s.nameAr : 'مورد جديد'} onClose={onClose}>
      <form className="stack" onSubmit={(e) => { e.preventDefault(); onSave(f) }}>
        <div className="grid2">
          <Field label="الاسم"><input className="input" value={f.nameAr} onChange={(e) => setF({ ...f, nameAr: e.target.value })} /></Field>
          <Field label="الهاتف"><input className="input" dir="ltr" value={f.phone} onChange={(e) => setF({ ...f, phone: e.target.value })} /></Field>
          <Field label="الشخص المسؤول"><input className="input" value={f.contact} onChange={(e) => setF({ ...f, contact: e.target.value })} /></Field>
          <Field label="العنوان"><input className="input" value={f.address} onChange={(e) => setF({ ...f, address: e.target.value })} /></Field>
        </div>
        <Field label="ملاحظات"><textarea className="input" rows={3} value={f.notes} onChange={(e) => setF({ ...f, notes: e.target.value })} /></Field>
        <div className="actions"><SaveButton disabled={f.nameAr.trim().length < 2} /><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function Contacts({ base, s, onClose }: { base: string; s: Supplier; onClose: () => void }) {
  const d = useLoad(() => api<{ list: { note: string; by: string; at: string }[] }>(base + '/' + s.id + '/contacts'), [s.id])
  const [note, setNote] = useState('')
  return (
    <Modal title={'التواصل ويا ' + s.nameAr} onClose={onClose}>
      <form className="row" style={{ alignItems: 'flex-end' }} onSubmit={async (e) => {
        e.preventDefault()
        try {
          await post(base + '/' + s.id + '/contacts', { note })
          setNote('')
          d.reload()
        } catch (err) {
          toast(errMsg(err), true)
        }
      }}>
        <Field label="شنو صار بالتواصل؟"><input className="input" value={note} onChange={(e) => setNote(e.target.value)} /></Field>
        <SaveButton disabled={note.trim().length < 2}>سجّل</SaveButton>
      </form>
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.list.length === 0 ? <Empty bare icon="📞" title="ماكو تواصل مسجل" reason="سجّل كل اتصال أو زيارة ويا المورد من فوگ." /> : (
        <ul className="stack">{d.data.list.map((c, i) => <li key={i}>{c.note} <span className="hint">— {c.by}، {fmtDateTime(c.at)}</span></li>)}</ul>
      )}
    </Modal>
  )
}
