import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, PageHead, Tabs, fmtDateTime, type Tone } from '../ui/kit'
import { ApproveButton, DeleteButton, RejectButton, SaveButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

// «طلب للمدير» (rules/REQUESTS.md — مسودة ت٥٨): الموظف يرفع ملاحظة أو نقص أو طلب، والمدير يرد.

type Req = {
  id: string; number: number; requesterId: string; requester: string; title: string; details: string | null
  priority: 'normal' | 'high' | 'urgent'; status: 'open' | 'done' | 'rejected' | 'withdrawn'; reply: string | null
  handledBy: string | null; handledAt: string | null; createdAt: string; stale: boolean
}
const PRIO: Record<Req['priority'], [string, Tone | '']> = { normal: ['عادي', ''], high: ['❗ مهم', 'warn'], urgent: ['🚨 عاجل', 'danger'] }
const STATUS: Record<Req['status'], [string, Tone | '']> = { open: ['ينتظر الرد', 'warn'], done: ['✅ انعمل', 'ok'], rejected: ['❌ مرفوض', 'danger'], withdrawn: ['مسحوب', ''] }

function Card({ r, children, showWho }: { r: Req; children?: React.ReactNode; showWho?: boolean }) {
  return (
    <div className={'card is-' + (r.status === 'open' ? (r.priority === 'urgent' || r.stale ? 'danger' : 'warn') : r.status === 'done' ? 'ok' : 'muted') + ' mt-0'}>
      <div className="spread"><code>#{r.number}</code><span className="row gap-2">{r.priority !== 'normal' && <Badge tone={PRIO[r.priority][1]}>{PRIO[r.priority][0]}</Badge>}<Badge tone={STATUS[r.status][1]}>{STATUS[r.status][0]}</Badge></span></div>
      <h3 className="mt-2 mb-0">{r.title}</h3>
      {r.details && <div className="muted" style={{ whiteSpace: 'pre-wrap' }}>{r.details}</div>}
      <div className="hint mt-2">{showWho && r.requester + ' · '}{fmtDateTime(r.createdAt)}{r.stale && ' · ⏰ بلا رد من يومين'}</div>
      {r.reply && <div className="alert info mt-2" style={{ display: 'block' }}><b>رد {r.handledBy}:</b> {r.reply}</div>}
      {children && <div className="actions">{children}</div>}
    </div>
  )
}

export function MyRequests() {
  const d = useLoad(() => api<{ list: Req[] }>('/me/requests'), [])
  const [f, setF] = useState({ title: '', details: '', priority: 'normal' })
  const [busy, setBusy] = useState(false)
  const send = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      await post('/me/requests', f)
      toast('وصل للمدير')
      setF({ title: '', details: '', priority: 'normal' })
      d.reload()
    } catch (er) {
      toast(errMsg(er), true)
    } finally {
      setBusy(false)
    }
  }
  const withdraw = async (r: Req) => {
    await post('/me/requests/' + r.id + '/withdraw', {})
    toast('انسحب')
    d.reload()
  }
  return (
    <>
      <PageHead title="طلب للمدير" sub="ملاحظة، نقص، أو طلب — يوصل للمدير هنا بالنظام بدل الواتساب، وتشوف ردّه." />
      <form className="card stack" onSubmit={send}>
        <Field label="العنوان"><input className="input" maxLength={200} placeholder="مثلاً: نقص كرمبات بالمخزن من أسبوع" value={f.title} onChange={(e) => setF({ ...f, title: e.target.value })} /></Field>
        <Field label="التفاصيل (اختياري)" hint="الأرقام والتواريخ تساعد المدير يقرر أسرع"><textarea className="input" rows={3} maxLength={4000} value={f.details} onChange={(e) => setF({ ...f, details: e.target.value })} /></Field>
        <div className="seg" role="radiogroup" aria-label="الأولوية" style={{ width: '100%' }}>
          {(Object.keys(PRIO) as Req['priority'][]).map((k) => <button key={k} type="button" role="radio" aria-checked={f.priority === k} className={f.priority === k ? 'on' : ''} onClick={() => setF({ ...f, priority: k })}>{PRIO[k][0]}</button>)}
        </div>
        <div className="actions"><SaveButton className="lg block" busy={busy} disabled={f.title.trim().length < 3}>إرسال للمدير</SaveButton></div>
      </form>
      <h2 className="mt-6 mb-3">طلباتي</h2>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.length === 0 ? <Empty icon="📨" title="ما رفعت طلبات بعد" reason="اكتب طلبك بالنموذج فوگ — يوصل لمديرك وتشوف ردّه هنا." /> : (
        <div className="items">{d.data.list.map((r) => <Card key={r.id} r={r}>{r.status === 'open' && <DeleteButton label="⏹ سحب الطلب" ok="سحب" confirm={'تسحب طلب «' + r.title + '»؟'} onConfirm={() => withdraw(r)} />}</Card>)}</div>
      )}
    </>
  )
}

export function RequestsInbox() {
  const d = useLoad(() => api<{ list: Req[] }>('/requests'), [])
  const [open, setOpen] = useState(true)
  const handle = async (r: Req, status: 'done' | 'rejected') => {
    const reply = await askInput(status === 'done' ? 'انعمل — ' + r.title : 'رفض — ' + r.title, status === 'done' ? 'ردّك للموظف (اختياري — تگدر تتركه فاضي)' : 'سبب الرفض (يوصل للموظف)', status === 'done' ? 0 : 3)
    if (reply == null) return
    try {
      await post('/requests/' + r.id + '/handle', { status, reply: reply.trim() === '-' ? '' : reply })
      toast('انحسم — الموظف تبلّغ')
      d.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const list = d.data?.list.filter((r) => !open || r.status === 'open') ?? []
  return (
    <>
      <PageHead title="طلبات الموظفين" sub="العاجل فوق. اللي بلا رد يومين يتذكّر." />
      <Tabs label="الطلبات" value={open ? 'open' : 'all'} onChange={(k) => setOpen(k === 'open')} items={[{ key: 'open', label: 'المفتوحة', count: d.data ? d.data.list.filter((r) => r.status === 'open').length : null }, { key: 'all', label: 'الكل (60 يوم)' }]} />
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : list.length === 0 ? <Empty icon={open ? '✅' : undefined} title={open ? 'ماكو طلبات تنتظر' : 'ماكو طلبات'} reason={open ? 'طلب الموظف الجديد من وحداتك يوصل هنا.' : 'ما انرفع طلب آخر 60 يوم.'} /> : (
        <div className="items">{list.map((r) => (
          <Card key={r.id} r={r} showWho>
            {r.status === 'open' && <>
              <ApproveButton onClick={() => handle(r, 'done')}>✓ انعمل</ApproveButton>
              <RejectButton onClick={() => handle(r, 'rejected')} />
            </>}
          </Card>
        ))}</div>
      )}
    </>
  )
}
