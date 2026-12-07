import { useState } from 'react'
import { api } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Loading, PageHead, fmtDate } from '../ui/kit'
import { LEAVE_STATUS, leaveAmount, leaveWhen, type Leave } from '../ui/leaves'

// إجازات الموظفين بنطاقك — متابعة بس. الموافقة من «موافقاتي» حسب مسار كل نوع.
export default function Leaves() {
  const [status, setStatus] = useState('pending')
  const list = useLoad(() => api<Leave[]>('/leaves' + (status ? '?status=' + status : '')), [status])
  return (
    <>
      <PageHead title="الإجازات" sub="متابعة إجازات وحداتك. الموافقة توصل للي بالمسار بـ«موافقاتي»، والتقديم بالنيابة من «الدوام» ← تفاصيل الموظف." />
      <div className="filters">
        <label className="field"><span>الحالة</span>
          <select className="input" value={status} onChange={(e) => setStatus(e.target.value)}>
            <option value="pending">بانتظار الموافقة</option><option value="approved">معتمدة</option>
            <option value="rejected">مرفوضة</option><option value="withdrawn">مسحوبة</option><option value="">الكل</option>
          </select>
        </label>
      </div>
      <ErrorBox error={list.error} />
      {!list.data ? !list.error && <Loading /> : list.data.length === 0 ? <Empty title="ماكو إجازات" reason={status === 'pending' ? 'ماكو إجازة تنتظر موافقة بوحداتك.' : 'ماكو إجازات بهالحالة — غيّر الحالة من فوگ.'} /> : (
        <div className="table-wrap">
          <table className="table">
            <thead><tr><th>الموظف</th><th>النوع</th><th>متى</th><th>المدة</th><th>الحالة</th><th>انقدّمت</th></tr></thead>
            <tbody>{list.data.map((l) => {
              const [label, tone] = LEAVE_STATUS[l.status]
              return (
                <tr key={l.id}>
                  <td>{l.name}</td><td>{l.typeName}</td><td>{leaveWhen(l)}</td><td>{leaveAmount(l)}</td>
                  <td><span className={'badge ' + tone}>{label}</span></td>
                  <td className="hint">{fmtDate(l.createdAt)}{l.byOther && ' (بالنيابة)'}</td>
                </tr>
              )
            })}</tbody>
          </table>
        </div>
      )}
    </>
  )
}
