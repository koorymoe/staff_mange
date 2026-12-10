import { useEffect, useRef, useState } from 'react'
import { api, errMsg, post } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Loading, PageHead } from '../ui/kit'
import { askConfirm } from '../ui/dialogs'
import { toast } from '../ui/toast'

// «محادثات الواتساب» القديمة (WhatsAppPage، نقل 12-10): القائمة يمين والمحادثة يسار.
// الموظف يستلم المحادثة، يرد داخل ٢٤ ساعة، يفلتها أو يسكّرها. الرد الآلي بالوكلاء بعدين.
type Conv = {
  id: string; waPhone: string; phone: string | null; profileName: string | null; customerId: string | null; customerName: string | null; customerCode: string | null
  status: 'new' | 'human' | 'closed'; takenBy: string | null; takenByName: string | null; mine: boolean; lastInAt: string | null; lastAt: string
  lastText: string; lastDir: string; waitingReply: boolean; canReply: boolean
}
type Msg = { id: number; direction: 'in' | 'out'; kind: string; body: string; sentBy: string | null; at: string }
type Detail = { conversation: Conv; messages: Msg[]; connected: boolean }

const STATUS: Record<Conv['status'], string> = { new: '🆕 تنتظر أحد يستلمها', human: '👤 ويا موظف', closed: '✔️ مسكّرة' }
const FILTERS: [string, string][] = [['open', 'المفتوحة'], ['new', 'تنتظر استلام'], ['mine', 'بإيدي'], ['closed', 'المسكّرة'], ['all', 'الكل']]
const title = (c: Conv) => c.customerName ?? c.profileName ?? (c.phone ?? '+' + c.waPhone)
const time = (s: string) => {
  const d = new Date(s)
  return d.toDateString() === new Date().toDateString() ? d.toLocaleTimeString('ar-IQ', { timeStyle: 'short' }) : d.toLocaleString('ar-IQ', { dateStyle: 'short', timeStyle: 'short' })
}

function usePoll(reload: () => void, ms: number) {
  useEffect(() => {
    const h = setInterval(() => { if (document.visibilityState === 'visible') reload() }, ms)
    return () => clearInterval(h)
  }, [reload, ms])
}

export default function WhatsApp() {
  const [status, setStatus] = useState('open')
  const [q, setQ] = useState('')
  const [sel, setSel] = useState('')
  const list = useLoad(() => api<{ list: Conv[]; connected: boolean }>(`/whatsapp/conversations?status=${status}&q=${encodeURIComponent(q.trim())}`), [status, q])
  usePoll(list.reload, 15000)
  return (
    <>
      <PageHead title="محادثات الواتساب" sub="رسائل الزبائن على واتساب الشركة. استلم المحادثة حتى ترد، وسكّرها من تخلص." />
      {list.data && !list.data.connected && <div className="wa-off">🔌 الواتساب مو مربوط بعد — المحادثات تنقرا بس. الربط يحتاج مفاتيح Meta بإعدادات السيرفر.</div>}
      <div className="wa-grid">
        <aside className="wa-list card">
          <input className="input" type="search" placeholder="ابحث بالاسم أو الرقم" value={q} onChange={(e) => setQ(e.target.value)} aria-label="ابحث بالمحادثات" />
          <div className="wa-filters" role="tablist" aria-label="فلتر الحالة">{FILTERS.map(([k, l]) => (
            <button key={k} type="button" role="tab" aria-selected={status === k} className={'cc-chip' + (status === k ? ' on' : '')} onClick={() => { setStatus(k); setSel('') }}>{l}</button>
          ))}</div>
          {list.error ? <ErrorBox error={list.error} /> : !list.data ? <Loading /> : list.data.list.length === 0
            ? <Empty bare icon="💬" title="ماكو محادثات بهالفلتر" reason="أول ما يراسل زبون واتساب الشركة تطلع هنا." />
            : list.data.list.map((c) => (
              <button key={c.id} type="button" className={'wa-row' + (c.id === sel ? ' on' : '') + (c.waitingReply ? ' wait' : '')} aria-pressed={c.id === sel} onClick={() => setSel(c.id)}>
                <div className="wa-row-h"><b>{title(c)}</b><small>{time(c.lastAt)}</small></div>
                <p>{c.lastDir === 'out' ? '↩️ ' : ''}{c.lastText}</p>
                <small>{c.customerCode ? `👤 ${c.customerCode} · ` : '🆕 رقم مو مسجّل · '}{c.status === 'human' ? (c.mine ? '👤 بإيدك' : `👤 ${c.takenByName}`) : STATUS[c.status]}{c.waitingReply ? ' · ⏳ ينتظر رد' : ''}</small>
              </button>
            ))}
        </aside>
        <section className="wa-chat card">
          {sel ? <Chat key={sel} id={sel} onChange={list.reload} /> : <Empty bare icon="💬" title="اختار محادثة" reason="تطلع الرسائل هنا، وتكدر تستلمها وترد." />}
        </section>
      </div>
    </>
  )
}

function Chat({ id, onChange }: { id: string; onChange: () => void }) {
  const d = useLoad(() => api<Detail>(`/whatsapp/conversations/${id}`), [id])
  usePoll(d.reload, 10000)
  const [text, setText] = useState('')
  const [busy, setBusy] = useState(false)
  const end = useRef<HTMLDivElement>(null)
  const n = d.data?.messages.length ?? 0
  useEffect(() => { end.current?.scrollIntoView({ block: 'end' }) }, [n])
  if (d.error) return <ErrorBox error={d.error} />
  if (!d.data) return <Loading />
  const { conversation: c, messages, connected } = d.data
  const run = async (fn: () => Promise<unknown>, done?: string) => {
    setBusy(true)
    try {
      await fn()
      if (done) toast(done)
      d.reload()
      onChange()
      return true
    } catch (e) {
      toast(errMsg(e), true)
      return false
    } finally {
      setBusy(false)
    }
  }
  const act = async (op: 'takeover' | 'release' | 'close') => {
    if (op === 'close' && !(await askConfirm('تسكّر المحادثة؟ إذا الزبون راسل مرة ثانية ترجع تنفتح.', { ok: 'سكّرها' }))) return
    await run(() => post(`/whatsapp/conversations/${id}/${op}`, {}), op === 'takeover' ? 'استلمت المحادثة' : op === 'release' ? 'فلتّها — صارت لغيرك' : 'تسكّرت')
  }
  const send = async () => {
    if (!text.trim()) return
    if (await run(() => post(`/whatsapp/conversations/${id}/send`, { text: text.trim() }))) setText('')
  }
  const blocked = !c.mine ? 'استلم المحادثة حتى ترد' : !c.canReply ? 'فاتت ٢٤ ساعة على آخر رسالة من الزبون — واتساب ما يقبل رد حر' : !connected ? 'الواتساب مو مربوط بعد' : ''
  return (
    <div className="wa-chat-in">
      <header className="wa-chat-h">
        <div>
          <h2>{title(c)}</h2>
          <small dir="ltr">+{c.waPhone}</small>
          <small>{c.customerCode ? `زبون ${c.customerCode}` : 'رقم مو مسجّل بالزبائن'} · {c.status === 'human' ? (c.mine ? '👤 بإيدك' : `👤 ويا ${c.takenByName}`) : STATUS[c.status]}</small>
        </div>
        <div className="row">
          {c.status !== 'human' && <button className="btn primary sm" disabled={busy} onClick={() => act('takeover')}>✋ استلم المحادثة</button>}
          {c.mine && <button className="btn soft sm" disabled={busy} onClick={() => act('release')}>↩️ فلتها</button>}
          {c.status !== 'closed' && (c.status !== 'human' || c.mine) && <button className="btn ghost sm" disabled={busy} onClick={() => act('close')}>✔️ سكّرها</button>}
        </div>
      </header>
      <div className="wa-msgs">
        {messages.map((m) => (
          <article key={m.id} className={'wa-msg ' + (m.direction === 'in' ? 'in' : 'out') + (m.kind !== 'text' ? ' note' : '')}>
            <small>{m.direction === 'in' ? 'الزبون' : `👤 ${m.sentBy}`} · {time(m.at)}</small>
            <p>{m.body}</p>
          </article>
        ))}
        <div ref={end} />
      </div>
      <footer className="wa-send">
        {blocked && <small className="hint">⚠️ {blocked}</small>}
        <div className="row">
          <textarea className="input" rows={2} value={text} disabled={!!blocked || busy} placeholder="اكتب الرد…" aria-label="الرد"
            onChange={(e) => setText(e.target.value)} onKeyDown={(e) => { if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); void send() } }} />
          <button className="btn primary" disabled={!!blocked || busy || !text.trim()} onClick={send}>إرسال ➤</button>
        </div>
      </footer>
    </div>
  )
}
