import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Field, Loading, Modal, PageHead, Tabs, fmtDate, fmtDateTime } from '../ui/kit'
import { ApproveButton, DeleteButton, RejectButton, SaveButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

// الكتب الرسمية (rules/LETTERS.md — مسودة ت٦٣): الموظف يقدّم، الإدارة توافق أو ترفض بسبب، والموافق عليه ينطبع.

type Letter = {
  id: string; code: string; accountId: string; name: string; jobTitle: string | null; addressedTo: string; subject: string; body: string
  status: 'pending' | 'approved' | 'rejected' | 'withdrawn'; decisionNote: string | null; decidedBy: string | null; decidedAt: string | null; createdAt: string
}
const STATUS: Record<Letter['status'], [string, string]> = { pending: ['ينتظر الجواب', 'warn'], approved: ['✅ موافق عليه', 'ok'], rejected: ['❌ مرفوض', 'danger'], withdrawn: ['مسحوب', ''] }

function Card({ x, showWho, children }: { x: Letter; showWho?: boolean; children?: React.ReactNode }) {
  return (
    <div className={'card is-' + (x.status === 'approved' ? 'ok' : x.status === 'rejected' ? 'danger' : x.status === 'withdrawn' ? 'muted' : 'warn') + ' mt-0'}>
      <div className="spread"><code>{x.code}</code><span className={'badge ' + STATUS[x.status][1]}>{STATUS[x.status][0]}</span></div>
      <h3 className="mt-2 mb-0">{x.subject}</h3>
      <div className="hint">{showWho && x.name + (x.jobTitle ? ' (' + x.jobTitle + ')' : '') + ' · '}إلى: {x.addressedTo} · {fmtDateTime(x.createdAt)}</div>
      <div className="muted mt-2" style={{ whiteSpace: 'pre-wrap' }}>{x.body}</div>
      {x.decidedBy && x.status !== 'withdrawn' && <div className={'alert mt-2' + (x.status === 'approved' ? ' ok' : '')} style={{ display: 'block' }}><b>{x.decidedBy}:</b> {x.decisionNote ?? STATUS[x.status][0]}</div>}
      {children && <div className="actions">{children}</div>}
    </div>
  )
}

// الكتاب المطبوع: ترويسة، رقم وتاريخ، الجهة، الموضوع، النص، وتوقيع الموظف وجواب الإدارة.
function PrintLetter({ x, onClose }: { x: Letter; onClose: () => void }) {
  return (
    <Modal title={'طباعة ' + x.code} onClose={onClose}>
      <div className="row no-print mb-3"><button className="btn primary" onClick={() => window.print()}>🖨️ طباعة / PDF</button></div>
      <div className="print-area stack" style={{ lineHeight: 1.9 }}>
        <div className="spread" style={{ borderBottom: '2px solid currentColor', paddingBottom: 8 }}><b style={{ fontSize: '1.2rem' }}>شركة الأماني</b><span>العدد: {x.code}<br />التاريخ: {fmtDate(x.createdAt)}</span></div>
        <div style={{ marginTop: 16 }}><b>إلى/ {x.addressedTo}</b></div>
        <div><b>م/ {x.subject}</b></div>
        <div style={{ marginTop: 10 }}>تحية طيبة…</div>
        <div style={{ whiteSpace: 'pre-wrap' }}>{x.body}</div>
        <div style={{ marginTop: 10 }}>مع فائق الشكر والتقدير.</div>
        <div style={{ marginTop: 24, textAlign: 'left' }}>{x.name}{x.jobTitle && <><br />{x.jobTitle}</>}</div>
        {x.status === 'approved' && <div style={{ marginTop: 24, borderTop: '1px dashed currentColor', paddingTop: 8 }}>✅ موافق عليه — {x.decidedBy} · {fmtDate(x.decidedAt)}{x.decisionNote && <><br />{x.decisionNote}</>}</div>}
      </div>
    </Modal>
  )
}

export function MyLetters() {
  const d = useLoad(() => api<{ list: Letter[]; addressees: string[] }>('/me/letters'), [])
  const [f, setF] = useState({ addressedTo: '', subject: '', body: '' })
  const [busy, setBusy] = useState(false)
  const [printing, setPrinting] = useState<Letter | null>(null)
  const send = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      await post('/me/letters', { ...f, addressedTo: f.addressedTo || d.data?.addressees[0] })
      toast('وصل كتابك للإدارة')
      setF({ addressedTo: f.addressedTo, subject: '', body: '' })
      d.reload()
    } catch (er) {
      toast(errMsg(er), true)
    } finally {
      setBusy(false)
    }
  }
  const withdraw = async (x: Letter) => {
    await post('/me/letters/' + x.id + '/withdraw')
    toast('انسحب')
    d.reload()
  }
  return (
    <>
      <PageHead title="كتاب رسمي" sub="طلب رسمي للإدارة (تأييد، نقل، سلفة…). الجواب يوصلك هنا، والموافق عليه تكدر تطبعه." />
      <form className="card stack" onSubmit={send}>
        <Field label="إلى">
          <select className="input" value={f.addressedTo} onChange={(e) => setF({ ...f, addressedTo: e.target.value })}>
            {d.data?.addressees.map((a) => <option key={a} value={a}>{a}</option>)}
          </select>
        </Field>
        <Field label="الموضوع"><input className="input" maxLength={200} placeholder="مثلاً: طلب تأييد استمرار بالخدمة" value={f.subject} onChange={(e) => setF({ ...f, subject: e.target.value })} /></Field>
        <Field label="نص الكتاب"><textarea className="input" rows={5} maxLength={5000} value={f.body} onChange={(e) => setF({ ...f, body: e.target.value })} /></Field>
        <div className="actions"><SaveButton className="lg block" busy={busy} disabled={!d.data || f.subject.trim().length < 3 || f.body.trim().length < 10}>تقديم الكتاب</SaveButton></div>
      </form>
      <h2 className="mt-6">كتبي</h2>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.length === 0 ? <Empty icon="📄" title="ما قدّمت كتب بعد" reason="اكتب الكتاب بالنموذج فوگ — الجواب يوصلك هنا." /> : (
        <div className="items">{d.data.list.map((x) => (
          <Card key={x.id} x={x}>
            {x.status === 'pending' && <DeleteButton label="⏹ سحب" ok="سحب" confirm={'تسحب كتاب «' + x.subject + '»؟'} onConfirm={() => withdraw(x)} />}
            {x.status === 'approved' && <button className="btn" onClick={() => setPrinting(x)}>🖨️ طباعة</button>}
          </Card>
        ))}</div>
      )}
      {printing && <PrintLetter x={printing} onClose={() => setPrinting(null)} />}
    </>
  )
}

export function LettersInbox() {
  const d = useLoad(() => api<{ list: Letter[] }>('/letters'), [])
  const [pending, setPending] = useState(true)
  const [printing, setPrinting] = useState<Letter | null>(null)
  const decide = async (x: Letter, approve: boolean) => {
    const note = await askInput((approve ? 'موافقة — ' : 'رفض — ') + x.subject, approve ? 'ملاحظة للموظف (اختياري — تگدر تتركه فاضي)' : 'سبب الرفض (يوصل للموظف)', approve ? 0 : 5)
    if (note == null) return
    try {
      await post('/letters/' + x.id + '/decide', { approve, note: note.trim() === '-' ? '' : note })
      toast('انحسم — الموظف تبلّغ')
      d.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const list = d.data?.list.filter((x) => (pending ? x.status === 'pending' : x.status !== 'pending')) ?? []
  return (
    <>
      <PageHead title="الكتب الرسمية" sub="كتب الموظفين للإدارة. الرفض لازم بسبب — الموظف يعرف ليش." />
      <Tabs label="الكتب" value={pending ? 'pending' : 'done'} onChange={(k) => setPending(k === 'pending')} items={[{ key: 'pending', label: 'تنتظر', count: d.data?.list.filter((x) => x.status === 'pending').length ?? 0 }, { key: 'done', label: 'المحسومة (90 يوم)' }]} />
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : list.length === 0 ? <Empty icon={pending ? '✅' : undefined} title={pending ? 'ماكو كتب تنتظر' : 'ماكو كتب محسومة'} reason={pending ? 'كتاب الموظف الجديد يوصل هنا.' : 'ما انحسم كتاب آخر 90 يوم.'} /> : (
        <div className="items">{list.map((x) => (
          <Card key={x.id} x={x} showWho>
            {x.status === 'pending' && <><ApproveButton onClick={() => decide(x, true)} /><RejectButton onClick={() => decide(x, false)} /></>}
            {x.status === 'approved' && <button className="btn" onClick={() => setPrinting(x)}>🖨️ طباعة</button>}
          </Card>
        ))}</div>
      )}
      {printing && <PrintLetter x={printing} onClose={() => setPrinting(null)} />}
    </>
  )
}
