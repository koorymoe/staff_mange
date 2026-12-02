import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Loading, PageHead, fmtDateTime } from '../ui/kit'
import { askConfirm, askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

type Step = { stepNo: number; position: string | null; event: string; actor: string | null; note: string | null; overLimit: boolean; at: string }
type Req = {
  id: string
  flowLabel: string
  amountLabel?: string
  unitName: string
  title: string
  link: string | null
  amount: number | null
  requester: string
  status: 'pending' | 'approved' | 'rejected' | 'withdrawn'
  waitingOn: string
  createdAt: string
  limit?: number
  overLimit?: boolean
  pathName?: string
  pathStep?: number
  pathSteps?: number
  steps: Step[]
}

const STATUS: Record<Req['status'], [string, string]> = {
  pending: ['بالانتظار', 'warn'],
  approved: ['انقبل', 'ok'],
  rejected: ['انرفض', 'danger'],
  withdrawn: ['انسحب', ''],
}
const EVENT: Record<string, string> = {
  opened: 'فتح الطلب',
  assigned: 'وصل إلى',
  skipped: 'انعبر',
  raised: 'رفعه',
  approved: 'وافق',
  rejected: 'رفض',
  withdrawn: 'سحبه',
  returned: 'رجّعه للخطوة اللي قبل',
}
const num = (n: number) => n.toLocaleString('en-US')

function Steps({ steps }: { steps: Step[] }) {
  return (
    <ol className="hint" style={{ margin: '6px 0 0', paddingInlineStart: 18 }}>
      {steps.map((s, i) => (
        <li key={i}>
          {EVENT[s.event] ?? s.event}
          {s.event === 'assigned' || s.event === 'skipped' ? ' ' + (s.position ?? 'المالك') : s.actor ? ' — ' + s.actor : ''}
          {s.note && ' («' + s.note + '»)'}
          {s.overLimit && <span className="badge warn" style={{ marginInlineStart: 6 }}>فوگ الحد</span>}
          <span style={{ marginInlineStart: 6 }}>{fmtDateTime(s.at)}</span>
        </li>
      ))}
    </ol>
  )
}

function Card({ r, children }: { r: Req; children?: React.ReactNode }) {
  const [label, tone] = STATUS[r.status]
  return (
    <div className="card">
      <div className="row">
        <span className={'badge ' + tone}>{label}</span>
        <strong>{r.title}</strong>
        <span className="hint">{r.flowLabel} · {r.unitName}</span>
      </div>
      <div className="row hint">
        <span>من: {r.requester}</span>
        {r.amount !== null && <span>المبلغ: <b>{num(r.amount)}</b> {r.amountLabel}</span>}
        {r.limit !== undefined && <span>حدك: {num(r.limit)}</span>}
        {r.overLimit && <span className="badge warn">فوگ حدك — المرجع يگول ترفعه</span>}
        {r.status === 'pending' && <span>بانتظار: {r.waitingOn}</span>}
        {r.pathName && <span className="badge">{r.pathName}{r.status === 'pending' && r.pathStep && r.pathSteps && r.pathStep <= r.pathSteps ? ' · الخطوة ' + r.pathStep + ' من ' + r.pathSteps : ''}</span>}
      </div>
      <details>
        <summary className="hint">الخطوات ({r.steps.length})</summary>
        <Steps steps={r.steps} />
      </details>
      {children && <div className="row" style={{ marginTop: 8 }}>{children}</div>}
    </div>
  )
}

// موافقاتي — «بانتظار قراري» (الكرسي اللي ماسكه اليوم هو الصلاحية) و«طلباتي».
export default function Approvals() {
  const [tab, setTab] = useState<'tasks' | 'mine'>('tasks')
  const tasks = useLoad(() => api<Req[]>('/me/approvals/tasks'), [])
  const mine = useLoad(() => api<Req[]>('/me/approvals/requests'), [])
  const act = async (p: Promise<unknown>, ok: string) => {
    try {
      await p
      toast(ok)
      tasks.reload()
      mine.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const decide = async (r: Req, decision: 'approve' | 'reject' | 'raise' | 'return') => {
    let note = ''
    if (decision === 'approve') {
      const msg = r.overLimit ? 'المبلغ فوگ حدك — الموافقة تنسجل «فوگ الحد». توافق؟' : 'توافق على «' + r.title + '»؟'
      if (!(await askConfirm(msg, { ok: 'موافقة' }))) return
    } else {
      const title = { reject: 'رفض «', raise: 'رفع «', return: 'إرجاع «' }[decision] + r.title + '»'
      const got = await askInput(title, { reject: 'سبب الرفض', raise: 'ليش ترفعه', return: 'ليش ترجعه للخطوة اللي قبل' }[decision])
      if (!got) return
      note = got
    }
    act(post('/me/approvals/tasks/' + r.id + '/decide', { decision, note }), decision === 'approve' && r.pathStep && r.pathSteps && r.pathStep < r.pathSteps ? 'وافقت — الطلب كمل للخطوة الجاية' : { approve: 'انقبل', reject: 'انرفض', raise: 'انرفع', return: 'رجع للخطوة اللي قبل' }[decision])
  }
  const withdraw = async (r: Req) => {
    if (await askConfirm('تسحب طلب «' + r.title + '»؟', { danger: true, ok: 'سحب' })) act(post('/me/approvals/requests/' + r.id + '/withdraw', {}), 'انسحب')
  }
  const cur = tab === 'tasks' ? tasks : mine
  return (
    <>
      <PageHead title="موافقاتي" sub="الطلب يوصل للكرسي — اللي ماسكه اليوم (أو وكيله) يقرر أو يرفع للأعلى.">
        <div className="row">
          <button className={'btn' + (tab === 'tasks' ? ' primary' : '')} onClick={() => setTab('tasks')}>
            بانتظار قراري{tasks.data && tasks.data.length > 0 ? ' (' + tasks.data.length + ')' : ''}
          </button>
          <button className={'btn' + (tab === 'mine' ? ' primary' : '')} onClick={() => setTab('mine')}>طلباتي</button>
        </div>
      </PageHead>
      <ErrorBox error={cur.error} />
      {!cur.data ? !cur.error && <Loading /> : cur.data.length === 0 ? (
        <div className="card empty">{tab === 'tasks' ? 'ماكو شي بانتظارك' : 'ما فتحت طلبات'}</div>
      ) : (
        <div className="stack">
          {cur.data.map((r) => (
            <Card key={r.id} r={r}>
              {tab === 'tasks' ? (
                <>
                  <button className="btn sm primary" onClick={() => decide(r, 'approve')}>موافقة</button>
                  <button className="btn sm danger" onClick={() => decide(r, 'reject')}>رفض</button>
                  {r.waitingOn !== 'المالك' && <button className="btn sm" onClick={() => decide(r, 'raise')}>رفع للأعلى</button>}
                  {r.pathStep !== undefined && r.pathStep > 1 && r.pathSteps !== undefined && r.pathStep <= r.pathSteps && <button className="btn sm" onClick={() => decide(r, 'return')}>إرجاع</button>}
                </>
              ) : r.status === 'pending' ? (
                <button className="btn sm" onClick={() => withdraw(r)}>سحب الطلب</button>
              ) : null}
            </Card>
          ))}
        </div>
      )}
    </>
  )
}
