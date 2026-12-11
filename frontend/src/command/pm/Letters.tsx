import { useState } from 'react'
import { Badge, Empty, ErrorBox, Field, Kpi, Loading, Modal } from '../kit'
import { api, askText, errMsg, fmtDate, fmtDateTime, post, toast, today, useLoad } from '../kitlib'
import type { Detail } from './types'

// ═══ ✉️ سجل المراسلات (الموجة الثانية ٢٠) ═══
// الوارد والصادر برقم بنوعه. الكتاب الذي يحتاج رداً له موعد، والرد (كتاب بالاتجاه المعاكس) يغلقه.
// القواعد كلها بالخادم.

type Letter = {
  id: string; direction: 'in' | 'out'; code: string; letterDate: string; party: string; ourRef: string | null; theirRef: string | null
  subject: string; summary: string | null; category: string; needsReply: boolean; replyDue: string | null; lateDays: number
  replyToId: string | null; replyToCode: string | null; replies: string | null
  closedAt: string | null; closedByName: string | null; closeNote: string | null; createdByName: string; createdAt: string
  voidedAt: string | null; voidReason: string | null
}
type Summary = { in: number; out: number; awaitUs: number; awaitUsLate: number; awaitThem: number; themLate: number }

const CAT: Record<string, string> = {
  general: 'عام', instruction: 'تعليمات', approval: 'موافقة أو اعتماد', payment: 'مالي ودفعات', variation: 'أمر تغييري',
  delay: 'تأخير وتمديد مدة', claim: 'مطالبة', notice: 'إشعار أو إنذار', handover: 'استلام وتسليم', other: 'أخرى',
}
const DIR = { in: 'وارد', out: 'صادر' }
const nul = (s: string) => (s.trim() ? s.trim() : null)

function LetterModal({ pid, dir, replyTo, onClose, onSaved }: { pid: string; dir: 'in' | 'out'; replyTo?: Letter; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({
    letterDate: today(), party: replyTo?.party ?? '', ourRef: '', theirRef: '', subject: replyTo ? 'رد على: ' + replyTo.subject : '', summary: '',
    category: replyTo?.category ?? 'general', needsReply: false, replyDue: '',
  })
  const set = <K extends keyof typeof f>(k: K, v: (typeof f)[K]) => setF((o) => ({ ...o, [k]: v }))
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    setBusy(true); setErr(null)
    try {
      await post('/pm/projects/' + pid + '/letters', {
        direction: dir, letterDate: f.letterDate, party: f.party, ourRef: nul(f.ourRef), theirRef: nul(f.theirRef), subject: f.subject.slice(0, 200), summary: nul(f.summary),
        category: f.category, needsReply: f.needsReply, replyDue: f.needsReply ? nul(f.replyDue) : null, replyToId: replyTo?.id ?? null,
      })
      toast('سُجّل الكتاب'); onSaved()
    } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  return (
    <Modal title={replyTo ? 'رد ' + DIR[dir] + ' على ' + replyTo.code : 'كتاب ' + DIR[dir]} onClose={onClose}
      footer={<><button className="btn primary" disabled={busy} onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      {replyTo && <p className="hint">يُغلق {replyTo.code} «{replyTo.subject}» عند الحفظ.</p>}
      <div className="form">
        <Field label={dir === 'in' ? 'من' : 'إلى'}><input className="input" value={f.party} onChange={(e) => set('party', e.target.value)} placeholder="المهندس المقيم، الزبون، الدائرة…" /></Field>
        <Field label="تاريخ الكتاب"><input className="input" type="date" value={f.letterDate} onChange={(e) => set('letterDate', e.target.value)} /></Field>
        <Field label="الموضوع" wide><input className="input" value={f.subject} onChange={(e) => set('subject', e.target.value)} /></Field>
        <Field label="التصنيف"><select className="input" value={f.category} onChange={(e) => set('category', e.target.value)}>{Object.entries(CAT).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <Field label="رقمنا"><input className="input" value={f.ourRef} onChange={(e) => set('ourRef', e.target.value)} placeholder="رقم الصادر أو الأرشيف" /></Field>
        <Field label="رقمهم"><input className="input" value={f.theirRef} onChange={(e) => set('theirRef', e.target.value)} placeholder="رقم كتاب الجهة" /></Field>
        <Field label="الخلاصة" wide><textarea className="input" value={f.summary} onChange={(e) => set('summary', e.target.value)} placeholder="ما المطلوب أو ما الذي أُبلغ به" /></Field>
        <Field label={dir === 'in' ? 'يحتاج رداً منا' : 'ننتظر رداً عليه'}>
          <span className="row" style={{ gap: 6 }}><input type="checkbox" checked={f.needsReply} onChange={(e) => set('needsReply', e.target.checked)} /> نعم</span>
        </Field>
        {f.needsReply && <Field label="موعد الرد"><input className="input" type="date" value={f.replyDue} onChange={(e) => set('replyDue', e.target.value)} /></Field>}
      </div>
    </Modal>
  )
}

/** تبويب «المراسلات» بالمشروع. */
export function LettersSheet({ x, reload }: { x: Detail; reload: () => void }) {
  const pid = x.project.id
  const d = useLoad(() => api<{ letters: Letter[]; summary: Summary }>('/pm/projects/' + pid + '/letters'), [pid])
  const [filter, setFilter] = useState<'all' | 'in' | 'out' | 'await'>('all')
  const [q, setQ] = useState('')
  const [showVoid, setShowVoid] = useState(false)
  const [modal, setModal] = useState<{ dir: 'in' | 'out'; replyTo?: Letter } | null>(null)
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const { letters, summary: s } = d.data
  const done = () => { d.reload(); reload() }
  const waiting = (l: Letter) => l.needsReply && !l.closedAt && !l.voidedAt
  const term = q.trim()
  const rows = letters.filter((l) => (showVoid || !l.voidedAt)
    && (filter === 'all' || (filter === 'await' ? waiting(l) : l.direction === filter))
    && (!term || [l.code, l.party, l.subject, l.ourRef, l.theirRef, l.summary].some((v) => v && v.includes(term))))
  const close = async (l: Letter) => {
    const r = await askText('إغلاق ' + l.code + ' بلا رد مكتوب — لماذا؟')
    if (!r) return
    try { await post('/pm/letters/' + l.id + '/close', { reason: r }); toast('أُغلق'); done() } catch (e) { toast(errMsg(e), true) }
  }
  const voidL = async (l: Letter) => {
    const r = await askText('إلغاء ' + l.code + ' — السبب؟')
    if (!r) return
    try { await post('/pm/letters/' + l.id + '/void', { reason: r }); toast('أُلغي'); done() } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <div className="stack">
      <div className="pm-kpis">
        <Kpi k="الوارد" v={s.in} />
        <Kpi k="الصادر" v={s.out} />
        <Kpi k="ينتظر ردنا" v={s.awaitUs} h={s.awaitUsLate ? s.awaitUsLate + ' فات موعده' : undefined} tone={s.awaitUsLate ? 'bad' : s.awaitUs ? 'warn' : ''} />
        <Kpi k="ننتظر ردهم" v={s.awaitThem} h={s.themLate ? s.themLate + ' تأخر' : undefined} tone={s.themLate ? 'warn' : ''} />
      </div>
      <div className="spread">
        <div className="row" style={{ gap: 6, flexWrap: 'wrap' }}>
          {([['all', 'الكل'], ['in', 'الوارد'], ['out', 'الصادر'], ['await', 'ينتظر رداً']] as const).map(([k, v]) => (
            <button key={k} className={'btn sm' + (filter === k ? ' primary' : '')} onClick={() => setFilter(k)}>{v}</button>
          ))}
          <input className="input" style={{ maxWidth: 220 }} value={q} onChange={(e) => setQ(e.target.value)} placeholder="بحث بالرقم أو الجهة أو الموضوع" />
          <label className="row" style={{ gap: 6 }}><input type="checkbox" checked={showVoid} onChange={(e) => setShowVoid(e.target.checked)} /> أظهر الملغي</label>
        </div>
        <div className="row" style={{ gap: 6 }}>
          <button className="btn sm primary" onClick={() => setModal({ dir: 'in' })}>＋ وارد</button>
          <button className="btn sm primary" onClick={() => setModal({ dir: 'out' })}>＋ صادر</button>
        </div>
      </div>
      {rows.length === 0 ? <Empty icon="✉️" title="لا توجد مراسلات" reason="سجّل كل كتاب وارد أو صادر برقمه وتاريخه، وحدّد موعد الرد لما يحتاج رداً؛ الرد يغلقه ويبقى مربوطاً به." /> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>الرقم</th><th>التاريخ</th><th>الجهة</th><th>الموضوع</th><th>الرد</th><th /></tr></thead>
            <tbody>{rows.map((l) => (
              <tr key={l.id} style={{ opacity: l.voidedAt ? 0.5 : 1 }}>
                <td style={{ whiteSpace: 'nowrap' }}><b>{l.code}</b><div><Badge tone={l.direction === 'in' ? 'info' : ''}>{DIR[l.direction]}</Badge></div></td>
                <td>{fmtDate(l.letterDate)}</td>
                <td>{l.party}<div className="hint">{[l.ourRef && 'رقمنا ' + l.ourRef, l.theirRef && 'رقمهم ' + l.theirRef].filter(Boolean).join(' · ')}</div></td>
                <td>
                  {l.subject} <span className="hint">· {CAT[l.category]}</span>
                  {l.summary && <div className="hint" style={{ whiteSpace: 'pre-line' }}>{l.summary}</div>}
                  {l.replyToCode && <div className="hint">رد على {l.replyToCode}</div>}
                  {l.voidedAt && <div className="hint">ملغي: {l.voidReason}</div>}
                </td>
                <td>
                  {!l.needsReply ? '—' : waiting(l) ? <>
                    <Badge tone={l.lateDays > 0 ? 'danger' : 'warn'}>{l.direction === 'in' ? 'ينتظر ردنا' : 'ننتظر ردهم'}</Badge>
                    {l.replyDue && <div className="hint" style={l.lateDays > 0 ? { color: '#e0245e' } : undefined}>{l.lateDays > 0 ? 'متأخر ' + l.lateDays + ' يوم' : 'حتى ' + fmtDate(l.replyDue)}</div>}
                  </> : l.closedAt && <>
                    <Badge tone="ok">{l.replies ? 'رُدّ عليه' : 'أُغلق'}</Badge>
                    <div className="hint">{l.replies ?? l.closeNote} — {l.closedByName} {fmtDateTime(l.closedAt)}</div>
                  </>}
                  {!l.needsReply && l.replies && <div className="hint">ردّه {l.replies}</div>}
                </td>
                <td>{!l.voidedAt && <div className="row" style={{ gap: 4 }}>
                  <button className="btn sm" onClick={() => setModal({ dir: l.direction === 'in' ? 'out' : 'in', replyTo: l })}>رد</button>
                  {waiting(l) && <button className="btn sm ghost" onClick={() => close(l)}>إغلاق</button>}
                  <button className="btn sm ghost" onClick={() => voidL(l)}>إلغاء</button>
                </div>}</td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
      {modal && <LetterModal pid={pid} dir={modal.dir} replyTo={modal.replyTo} onClose={() => setModal(null)} onSaved={() => { setModal(null); done() }} />}
    </div>
  )
}
