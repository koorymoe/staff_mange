import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Field, Loading, PageHead, fmtDateTime } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

// «عندي فكرة» (rules/IDEAS.md — مسودة ت٦٢ على قرار دازاي 11-21، كايزن).

type Idea = {
  id: string; number: number; accountId: string; name: string; text: string; category: string
  status: 'new' | 'trying' | 'accepted' | 'rejected'; reply: string | null; decidedBy: string | null; decidedAt: string | null; late: boolean; createdAt: string
}
const CAT: Record<string, string> = { time: '⏱️ وقت', money: '💰 فلوس', quality: '⭐ جودة', safety: '🦺 سلامة', other: '💡 ثاني' }
const STATUS: Record<Idea['status'], [string, string]> = { new: ['تنتظر الرد', 'warn'], trying: ['🧪 نجربها', 'primary'], accepted: ['✅ نطبقها', 'ok'], rejected: ['❌ لا', 'danger'] }

function Card({ x, showWho, children }: { x: Idea; showWho?: boolean; children?: React.ReactNode }) {
  return (
    <div className={'card is-' + (x.status === 'accepted' ? 'ok' : x.status === 'rejected' ? 'muted' : x.late ? 'danger' : x.status === 'trying' ? 'info' : 'warn')} style={{ margin: 0 }}>
      <div className="spread"><span><code>#{x.number}</code> <span className="hint">{CAT[x.category] ?? x.category}</span></span><span className="row" style={{ gap: 6 }}>{x.late && <span className="badge danger">⏰ بلا رد 48 ساعة</span>}<span className={'badge ' + STATUS[x.status][1]}>{STATUS[x.status][0]}</span></span></div>
      <div style={{ margin: '8px 0 4px', whiteSpace: 'pre-wrap', fontWeight: 600 }}>{x.text}</div>
      <div className="hint">{showWho && x.name + ' · '}{fmtDateTime(x.createdAt)}</div>
      {x.decidedBy && <div className={'alert' + (x.status === 'rejected' ? '' : x.status === 'accepted' ? ' ok' : ' info')} style={{ marginTop: 8, display: 'block' }}><b>رد {x.decidedBy}:</b> {x.reply ?? STATUS[x.status][0]}</div>}
      {children && <div className="actions">{children}</div>}
    </div>
  )
}

export function MyIdeas() {
  const d = useLoad(() => api<{ list: Idea[] }>('/me/ideas'), [])
  const [f, setF] = useState({ text: '', category: 'time' })
  const [busy, setBusy] = useState(false)
  const send = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      await post('/me/ideas', f)
      toast('وصلت فكرتك لمسؤولك — يرد خلال يومين')
      setF({ text: '', category: f.category })
      d.reload()
    } catch (er) {
      toast(errMsg(er), true)
    } finally {
      setBusy(false)
    }
  }
  return (
    <>
      <PageHead title="💡 عندي فكرة" sub="شي يخلي شغلك أسرع، أرخص، أحسن، أو أأمن؟ اكتبه — مسؤولك يرد خلال 48 ساعة، والفكرة اللي تنطبق تنحسبلك شغل إضافي بتقييمك." />
      <form className="card stack" style={{ margin: 0 }} onSubmit={send}>
        <Field label="فكرتك"><textarea className="input" rows={3} maxLength={3000} placeholder="مثلاً: نجهّز عدّة الحجز من الليلة اللي قبله حتى نطلع أسرع" value={f.text} onChange={(e) => setF({ ...f, text: e.target.value })} /></Field>
        <div className="seg" role="radiogroup" aria-label="نوع الفكرة" style={{ width: '100%' }}>
          {Object.keys(CAT).map((k) => <button key={k} type="button" role="radio" aria-checked={f.category === k} className={f.category === k ? 'on' : ''} onClick={() => setF({ ...f, category: k })}>{CAT[k]}</button>)}
        </div>
        <div className="actions"><button className="btn primary lg block" disabled={busy || f.text.trim().length < 10}>إرسال الفكرة</button></div>
      </form>
      <h2 style={{ margin: '20px 0 10px' }}>أفكاري</h2>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.length === 0 ? <div className="card empty">ما كتبت أفكار بعد</div> : (
        <div className="items">{d.data.list.map((x) => <Card key={x.id} x={x} />)}</div>
      )}
    </>
  )
}

export function IdeasInbox() {
  const d = useLoad(() => api<{ list: Idea[] }>('/ideas'), [])
  const [open, setOpen] = useState(true)
  const decide = async (x: Idea, status: 'accepted' | 'trying' | 'rejected') => {
    const reply = await askInput(STATUS[status][0] + ' — فكرة #' + x.number, status === 'rejected' ? 'ليش لا؟ (يوصل للموظف)' : 'ردّك للموظف (اختياري — تگدر تتركه فاضي)', status === 'rejected' ? 3 : 0)
    if (reply == null) return
    try {
      await post('/ideas/' + x.id + '/decide', { status, reply: reply.trim() === '-' ? '' : reply })
      toast(status === 'accepted' ? 'انطبقت — انحسبتله شغل إضافي' : 'انرد — الموظف تبلّغ')
      d.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const openN = d.data?.list.filter((x) => x.status === 'new' || x.status === 'trying').length ?? 0
  const list = d.data?.list.filter((x) => (open ? x.status === 'new' || x.status === 'trying' : x.status === 'accepted' || x.status === 'rejected')) ?? []
  return (
    <>
      <PageHead title="💡 أفكار الموظفين" sub="أفكار موظفين وحداتك. ردّ خلال 48 ساعة وإلا تصعد للمالك. «نطبقها» تنحسب لصاحبها شغل إضافي." />
      <div className="row" role="tablist">
        <button role="tab" aria-selected={open} className={'btn' + (open ? ' primary' : '')} onClick={() => setOpen(true)}>تنتظر ({openN})</button>
        <button role="tab" aria-selected={!open} className={'btn' + (!open ? ' primary' : '')} onClick={() => setOpen(false)}>المحسومة (60 يوم)</button>
      </div>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : list.length === 0 ? <div className="card empty">{open ? '✅ ماكو أفكار تنتظر ردك' : 'ماكو'}</div> : (
        <div className="items">{list.map((x) => (
          <Card key={x.id} x={x} showWho>
            {(x.status === 'new' || x.status === 'trying') && <>
              <button className="btn primary" onClick={() => decide(x, 'accepted')}>✅ نطبقها</button>
              {x.status === 'new' && <button className="btn" onClick={() => decide(x, 'trying')}>🧪 نجربها</button>}
              <button className="btn danger-soft" onClick={() => decide(x, 'rejected')}>✕ لا</button>
            </>}
          </Card>
        ))}</div>
      )}
    </>
  )
}
