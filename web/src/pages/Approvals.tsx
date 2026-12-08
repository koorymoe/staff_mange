import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Loading, PageHead, Tabs, fmtDateTime } from '../ui/kit'
import { ApproveButton, DeleteButton, RejectButton } from '../ui/buttons'
import { askConfirm, askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { Bidi } from '../ui/Bidi'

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
  canWithdraw?: boolean // «طلباتي»: طلب فتحه غيرك عليك (مثل تصفية صندوقك) ما يتسحب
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
          {s.overLimit && <> <Badge tone="warn">فوگ الحد</Badge></>}
          {' '}<span>{fmtDateTime(s.at)}</span>
        </li>
      ))}
    </ol>
  )
}

// بطاقة طلب: الحالة شريط ملوّن، المبلغ كبير، ومسار الموافقة خطوات واضحة.
function Card({ r, children }: { r: Req; children?: React.ReactNode }) {
  const [label, tone] = STATUS[r.status]
  const atStep = r.status === 'pending' && r.pathStep && r.pathSteps && r.pathStep <= r.pathSteps ? r.pathStep : null
  return (
    <div className={'card mt-0' + (tone ? ' is-' + tone : ' is-muted')}>
      <div className="spread">
        <span className="hint">{r.flowLabel} · {r.unitName}</span>
        <span className={'badge ' + tone}>{label}</span>
      </div>
      <h3 className="mt-2 mb-0"><Bidi text={r.title} /></h3>
      <div className="hint">من {r.requester} · {fmtDateTime(r.createdAt)}</div>
      {r.amount !== null && (
        <div className="amount">
          <b>{num(r.amount)}</b> <span>{r.amountLabel}</span>
          {r.limit !== undefined && <small className={r.overLimit ? 'over' : ''}>حدك {num(r.limit)}</small>}
        </div>
      )}
      {r.overLimit && <div className="alert warn mt-2">المبلغ فوگ حدك — المرجع يگول ترفعه للأعلى</div>}
      {r.status === 'pending' && (
        <div className="waiting">
          <span>⏳ بانتظار <b>{r.waitingOn}</b></span>
          {r.pathName && <span className="hint">{r.pathName}{atStep ? ' · الخطوة ' + atStep + ' من ' + r.pathSteps : ''}</span>}
          {atStep && r.pathSteps && <div className="pips">{Array.from({ length: r.pathSteps }, (_, i) => <i key={i} className={i + 1 < atStep ? 'done' : i + 1 === atStep ? 'now' : ''} />)}</div>}
        </div>
      )}
      <details className="more">
        <summary>شنو صار بالطلب ({r.steps.length})</summary>
        <Steps steps={r.steps} />
      </details>
      {children && <div className="actions">{children}</div>}
    </div>
  )
}

// موافقاتي — «بانتظار قراري» (الكرسي اللي ماسكه اليوم هو الصلاحية) و«طلباتي».
export default function Approvals() {
  const [tab, setTab] = useState<'tasks' | 'mine'>('tasks')
  const [opened] = useState(() => Date.now()) // وقت فتح الصفحة — «ذكّر المدير» بعد يومين من الطلب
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
  const remind = (r: Req) => act(post('/me/approvals/requests/' + r.id + '/remind', {}), 'وصل التذكير للي الطلب عنده')
  const withdraw = (r: Req) => act(post('/me/approvals/requests/' + r.id + '/withdraw', {}), 'انسحب')
  const cur = tab === 'tasks' ? tasks : mine
  return (
    <>
      <PageHead title="موافقاتي" sub="الطلب يوصل للكرسي — اللي ماسكه اليوم (أو وكيله) يقرر أو يرفع للأعلى." />
      <Tabs label="الموافقات" value={tab} onChange={setTab} items={[{ key: 'tasks', label: 'بانتظار قراري', count: tasks.data && tasks.data.length > 0 ? tasks.data.length : null }, { key: 'mine', label: 'طلباتي' }]} />
      <ErrorBox error={cur.error} />
      {!cur.data ? !cur.error && <Loading /> : cur.data.length === 0 ? (
        tab === 'tasks'
          ? <Empty icon="✅" title="ماكو شي بانتظارك — كلشي خالص" reason="الطلب اللي يوصل لكرسيك (أو لكرسي إنت وكيله) يطلع هنا." />
          : <Empty title="ما فتحت طلبات بعد" reason="الطلب اللي تفتحه (سلفة، مصروف، مواد…) يطلع هنا ويبين وين واصل." />
      ) : (
        <div className="stack">
          {cur.data.map((r) => (
            <Card key={r.id} r={r}>
              {tab === 'tasks' ? (
                <>
                  <ApproveButton onClick={() => decide(r, 'approve')} />
                  <RejectButton onClick={() => decide(r, 'reject')} />
                  {r.waitingOn !== 'المالك' && <button className="btn" onClick={() => decide(r, 'raise')}>⬆ رفع للأعلى</button>}
                  {r.pathStep !== undefined && r.pathStep > 1 && r.pathSteps !== undefined && r.pathStep <= r.pathSteps && <button className="btn" onClick={() => decide(r, 'return')}>↩ إرجاع</button>}
                </>
              ) : r.status === 'pending' ? (
                <>
                  {opened - new Date(r.createdAt).getTime() >= 48 * 3600e3 && <button className="btn" onClick={() => remind(r)}>🔔 ذكّر المدير</button>}
                  {r.canWithdraw && <DeleteButton label="⏹ سحب الطلب" ok="سحب" confirm={'تسحب طلب «' + r.title + '»؟'} onConfirm={() => withdraw(r)} />}
                </>
              ) : null}
            </Card>
          ))}
        </div>
      )}
    </>
  )
}
