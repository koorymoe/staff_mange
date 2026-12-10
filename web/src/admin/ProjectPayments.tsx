import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Loading, Modal, PageHead, fmtDate, fmtDateTime } from '../ui/kit'
import { ApproveButton, RejectButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { PAY_AR, money } from './Projects'

type Payment = { id: string; project: string; amount: number; paidOn: string; note: string | null; status: string; recordedBy: string; recordedAt: string; decidedBy: string | null; reason: string | null }
type Money = { projectId: string; code: string; name: string; stage: number; stageAr: string; owner: string; contractValue: number | null; paid: number; unverified: number; payments: number }

const fmt = (n: number) => n.toLocaleString('en-US')

// ═══ «💰 فلوس المشاريع» — نقل ProjectPaymentsPage القديم بشكله (12-10) ═══
// كل مشروع: قيمة العقد، المؤكد، واللي ينتظر تأكيد المحاسب. «تنتظر تأكيد» تنفتح أول (قرار ع 10-10)، و«بلا دفعات» = بالتنفيذ أو بعده وماكو ولا دفعة.
// الدفعة نفسها (قواعد المشاريع ٤.٤): صاحب المشروع يسجّل، والمحاسب يأكد أو يلغي بسبب. اللي سجّلها ما يأكدها.
export default function ProjectPayments() {
  const d = useLoad(() => api<{ list: Money[] }>('/projects/money'), [])
  const [only, setOnly] = useState<'all' | 'missing' | 'pending' | null>(null)
  const [open, setOpen] = useState<Money | null>(null)
  if (d.error) return <ErrorBox error={d.error} />
  if (!d.data) return <Loading />
  const live = d.data.list
  const missing = live.filter((r) => r.stage >= 6 && r.payments === 0)
  const pending = live.filter((r) => r.unverified > 0).sort((a, b) => b.unverified - a.unverified)
  const pendingSum = pending.reduce((a, r) => a + r.unverified, 0)
  const tab = only ?? (pending.length ? 'pending' : 'missing')
  const shown = tab === 'pending' ? pending : tab === 'missing' ? missing : live
  const paid = live.reduce((a, r) => a + r.paid, 0)
  const value = live.reduce((a, r) => a + (r.contractValue ?? 0), 0)
  return (
    <div className="pm-page">
      <PageHead icon={false} title="💰 فلوس المشاريع" sub="كل دفعة تنسجّل هنا تدخل بالإيرادات بعد ما المحاسب يأكدها." />
      <p className="pm-note"><b>🤖 ماتركس:</b> المسجّل المؤكد {fmt(paid)} د.ع من قيم عقود {fmt(value)} د.ع.{missing.length ? ` ⚠️ ${missing.length} مشروع بالتنفيذ أو بعده وماكو عليه ولا دفعة.` : ''}</p>
      {pending.length > 0 && (
        <button type="button" className="pm-pending" onClick={() => setOnly('pending')}>
          <b>⏳ تنتظر تأكيد المحاسب: {fmt(pendingSum)} د.ع بـ{pending.length} مشروع</b>
          <span>افتح المشروع، وجنب كل دفعة اضغط «✓ تأكيد» إذا الفلوس وصلت فعلاً، أو ألغها بسبب إذا غلط.</span>
        </button>
      )}
      <div className="vc-chips">
        <button type="button" className={'vc-chip pm-amber' + (tab === 'pending' ? ' on' : '')} aria-pressed={tab === 'pending'} onClick={() => setOnly('pending')}>⏳ تنتظر تأكيد ({pending.length})</button>
        <button type="button" className={'vc-chip pm-red' + (tab === 'missing' ? ' on' : '')} aria-pressed={tab === 'missing'} onClick={() => setOnly('missing')}>بلا دفعات ({missing.length})</button>
        <button type="button" className={'vc-chip' + (tab === 'all' ? ' on' : '')} aria-pressed={tab === 'all'} onClick={() => setOnly('all')}>كل المشاريع ({live.length})</button>
      </div>
      <div className="pm-list">
        {shown.map((r) => {
          const pct = r.contractValue ? Math.min(100, Math.round((r.paid / r.contractValue) * 100)) : null
          return (
            <button key={r.projectId} type="button" className="pm-row" onClick={() => setOpen(r)}>
              <div className="pm-top">
                <span><b>{r.name}</b> <small>{r.code} · {r.stageAr} · {r.owner}</small></span>
                <span className="pm-amt"><b>{fmt(r.paid)}</b> / {r.contractValue != null ? fmt(r.contractValue) : '—'} د.ع{r.unverified > 0 && <em> · {fmt(r.unverified)} تنتظر تأكيد</em>}</span>
              </div>
              {pct != null && <div className="pm-bar"><i style={{ width: pct + '%' }} /></div>}
            </button>
          )
        })}
        {shown.length === 0 && <Empty bare icon="✅" title="ماكو شي هنا" reason={tab === 'pending' ? 'كل الدفعات المسجلة انأكدت أو انلغت.' : tab === 'missing' ? 'كل مشروع بالتنفيذ أو بعده عليه دفعة.' : 'ماكو مشاريع بعد.'} />}
      </div>
      {open && <PaymentsOf project={open} onClose={() => { setOpen(null); d.reload() }} />}
    </div>
  )
}

function PaymentsOf({ project, onClose }: { project: Money; onClose: () => void }) {
  const d = useLoad(() => api<{ list: Payment[] }>('/projects/payments?all=1&project=' + project.projectId), [project.projectId])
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
    <Modal title={'💰 ' + project.name} onClose={onClose} size="lg">
      <p className="hint">{project.code} · العقد {money(project.contractValue)} · المؤكد {money(project.paid)}</p>
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.list.length === 0 ? <Empty icon="💵" title="ماكو دفعات على هالمشروع" reason="صاحب المشروع يسجّل الدفعة من صفحة المشروع." /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>المبلغ</th><th>تاريخها</th><th>سجّلها</th><th>الحالة</th><th /></tr></thead>
          <tbody>{d.data.list.map((x) => (
            <tr key={x.id}>
              <td><b>{money(x.amount)}</b>{x.note && <div className="hint">{x.note}</div>}</td><td>{fmtDate(x.paidOn)}</td>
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
    </Modal>
  )
}
