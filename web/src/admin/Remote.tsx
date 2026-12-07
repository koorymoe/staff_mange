import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead } from '../ui/kit'
import { DetailsButton, SaveButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { thisMonth, MonthNav } from '../ui/attendance'
import { RemoteSummary, Sessions, money, type RMonth, type RSession, type RSummary } from '../ui/remote'

type Row = { accountId: string; name: string; hasPlan: boolean; running: boolean; summary: RSummary }

// ساعات البيت — للمالك بس (بيها سعر الساعة). الصلاحية للموظف بمنحة مباشرة من «الاستثناءات»، مو بالمنصب.
export default function Remote() {
  const [month, setMonth] = useState(thisMonth())
  const list = useLoad(() => api<Row[]>('/remote?month=' + month), [month])
  const cfg = useLoad(() => api<{ closeDay: number; closeHour: number }>('/remote/config'), [])
  const [open, setOpen] = useState<Row | null>(null)
  const saveCfg = async () => {
    const d = await askInput('موعد سكّة الشهر', 'اليوم من الشهر الجاي (1–28) والساعة، مثلاً: 1 0', 1)
    if (!d) return
    const [day, hour] = d.trim().split(/\s+/).map(Number)
    try {
      await put('/remote/config', { closeDay: day, closeHour: hour ?? 0 })
      toast('انحفظ')
      cfg.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  return (
    <>
      <PageHead title="ساعات البيت" sub={cfg.data ? 'الشهر ينسكر يوم ' + cfg.data.closeDay + ' من الشهر اللي بعده الساعة ' + cfg.data.closeHour + ':00' : undefined}>
        <div className="row">
          <MonthNav month={month} onChange={setMonth} max={null} />
          <a className="btn sm" href={'/api/v1/remote/export?month=' + month} download>⬇ إكسل</a>
          <button className="btn sm" onClick={saveCfg}>⚙️ موعد السكّة</button>
        </div>
      </PageHead>
      <ErrorBox error={list.error} />
      {!list.data ? !list.error && <Loading /> : list.data.length === 0 ? <Empty icon="🏠" title="ماكو أحد بخطة أو جلسات بهالشهر" reason="الصلاحية تنعطى من «الاستثناءات» (منحة مباشرة) — وغيّر الشهر من فوگ للأشهر الثانية." /> : (
        <div className="table-wrap">
          <table className="table">
            <thead><tr><th>الموظف</th><th>اشتغل</th><th>المطلوب</th><th>إضافي</th><th>المستحق</th><th /></tr></thead>
            <tbody>{list.data.map((r) => (
              <tr key={r.accountId}>
                <td>{r.name} {r.running && <Badge tone="ok">شغال</Badge>}</td>
                <td>{r.summary.worked}</td><td>{r.hasPlan ? r.summary.required : '—'}</td><td>{r.summary.overtime || '—'}</td>
                <td>{r.hasPlan ? money(r.summary.pay) : '—'}</td>
                <td><DetailsButton onClick={() => setOpen(r)} /></td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
      {open && <Employee row={open} month={month} onClose={() => setOpen(null)} onChanged={list.reload} />}
    </>
  )
}

function Employee({ row, month, onClose, onChanged }: { row: Row; month: string; onClose: () => void; onChanged: () => void }) {
  const v = useLoad(() => api<RMonth>('/remote/accounts/' + row.accountId + '?month=' + month), [row.accountId, month])
  const [f, setF] = useState({ requiredHours: 100, hourlyRate: 0, from: thisMonth(), reason: '' })
  const [err, setErr] = useState('')
  const savePlan = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/remote/accounts/' + row.accountId + '/plan', f)
      toast('انحطت الخطة')
      setErr('')
      v.reload()
      onChanged()
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  const voidIt = async (s: RSession) => {
    const reason = await askInput('إلغاء الجلسة', 'السبب')
    if (!reason) return
    try {
      await post('/remote/sessions/' + s.id + '/void', { reason })
      v.reload()
      onChanged()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  return (
    <Modal title={'ساعات البيت — ' + row.name + ' — ' + month} onClose={onClose}>
      <ErrorBox error={v.error} />
      {!v.data ? !v.error && <Loading /> : (<><RemoteSummary m={v.data} /><Sessions list={v.data.sessions} onVoid={voidIt} /></>)}
      <form className="card stack mt-3" onSubmit={savePlan}>
        <strong>خطة جديدة (من شهر — اللي قبلها تتسكّر)</strong>
        <div className="grid2">
          <Field label="الساعات المطلوبة بالشهر"><input className="input" type="number" min={1} value={f.requiredHours} onChange={(e) => setF({ ...f, requiredHours: Number(e.target.value) })} /></Field>
          <Field label="سعر الساعة (دينار)"><input className="input" type="number" min={0} value={f.hourlyRate} onChange={(e) => setF({ ...f, hourlyRate: Number(e.target.value) })} /></Field>
          <Field label="من شهر"><input className="input" type="month" min={thisMonth()} value={f.from} onChange={(e) => setF({ ...f, from: e.target.value })} /></Field>
          <Field label="السبب"><input className="input" value={f.reason} onChange={(e) => setF({ ...f, reason: e.target.value })} /></Field>
        </div>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton>حفظ الخطة</SaveButton></div>
      </form>
    </Modal>
  )
}
