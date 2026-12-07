import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Loading, PageHead, Tabs, fmtDate, fmtDateTime } from '../ui/kit'
import { ApproveButton, RejectButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { PAY_AR, money } from './Projects'

type Payment = { id: string; project: string; amount: number; paidOn: string; note: string | null; status: string; recordedBy: string; recordedAt: string; decidedBy: string | null; reason: string | null }

// «دفعات المشاريع» (قواعد المشاريع ٤.٤): صاحب المشروع يسجّل، والمحاسب يأكد أو يلغي بسبب. اللي سجّلها ما يأكدها.
export default function ProjectPayments() {
  const [all, setAll] = useState(false)
  const d = useLoad(() => api<{ list: Payment[] }>('/projects/payments' + (all ? '?all=1' : '')), [all])
  const run = async (p: Promise<unknown>, ok: string) => {
    try {
      await p
      toast(ok)
      d.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  return (
    <>
      <PageHead title="دفعات المشاريع" sub="الدفعة المؤكدة بس تنحسب للإكمال. اللي سجّل الدفعة ما يأكدها." />
      <Tabs label="الدفعات" value={all ? 'all' : 'pending'} onChange={(k) => setAll(k === 'all')} items={[{ key: 'pending', label: 'تنتظر التأكيد' }, { key: 'all', label: 'الكل' }]} />
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.list.length === 0 ? <Empty icon="💵" title={all ? 'ماكو دفعات' : 'ماكو دفعات تنتظر التأكيد'} reason={all ? 'صاحب المشروع يسجّل الدفعة من صفحة المشروع.' : 'كل الدفعات المسجلة انأكدت أو انلغت.'} /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>المشروع</th><th>المبلغ</th><th>تاريخها</th><th>سجّلها</th><th>الحالة</th><th /></tr></thead>
          <tbody>{d.data.list.map((x) => (
            <tr key={x.id}>
              <td><code>{x.project}</code>{x.note && <div className="hint">{x.note}</div>}</td><td>{money(x.amount)}</td><td>{fmtDate(x.paidOn)}</td>
              <td>{x.recordedBy}<div className="hint">{fmtDateTime(x.recordedAt)}</div></td>
              <td>{PAY_AR[x.status]}{x.decidedBy && <div className="hint">{x.decidedBy}{x.reason ? ' — ' + x.reason : ''}</div>}</td>
              <td><div className="row">
                {x.status === 'pending' && <ApproveButton sm onClick={() => run(post('/projects/payments/' + x.id + '/confirm'), 'انأكدت')}>✓ تأكيد</ApproveButton>}
                {x.status !== 'cancelled' && <RejectButton sm onClick={async () => {
                  const reason = await askInput('إلغاء الدفعة', 'السبب')
                  if (reason) run(post('/projects/payments/' + x.id + '/cancel', { reason }), 'انلغت')
                }}>✕ إلغاء الدفعة</RejectButton>}
              </div></td>
            </tr>
          ))}</tbody>
        </table></div>
      )}
    </>
  )
}
