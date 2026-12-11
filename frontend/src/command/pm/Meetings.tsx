import { useState } from 'react'
import { Badge, Empty, ErrorBox, Field, Kpi, Loading, Modal } from '../kit'
import { api, askText, errMsg, fmtDate, post, toast, today, useLoad } from '../kitlib'
import type { Detail } from './types'

// ═══ 🗓️ محاضر الاجتماعات ومتابعة القرارات (الموجة الثانية ٢١) ═══
// كل اجتماع برقم وقرارات بمسؤول وموعد؛ القرار المفتوح يبقى بالمتابعة حتى يُنجز أو يُسقط بسبب.

type Action = {
  id: string; meetingId: string; meetingCode: string; meetingDate: string; seq: number; text: string; owner: string
  dueDate: string | null; lateDays: number; status: 'open' | 'done' | 'dropped'; closedAt: string | null; closedByName: string | null; closeNote: string | null
}
type Meeting = {
  id: string; code: string; kind: string; meetingDate: string; title: string; location: string | null; attendees: string | null; summary: string | null
  createdByName: string; createdAt: string; voidedAt: string | null; voidReason: string | null; actions: Action[]
}

const KIND: Record<string, string> = { progress: 'متابعة التقدم', coordination: 'تنسيق', site: 'موقع', client: 'مع الزبون', safety: 'سلامة', handover: 'استلام وتسليم', other: 'أخرى' }
const ST: Record<Action['status'], string> = { open: 'مفتوح', done: 'أُنجز', dropped: 'أُسقط' }
const nul = (s: string) => (s.trim() ? s.trim() : null)
type Row = { text: string; owner: string; dueDate: string }

function MeetingModal({ pid, onClose, onSaved }: { pid: string; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({ kind: 'progress', meetingDate: today(), title: '', location: '', attendees: '', summary: '' })
  const [rows, setRows] = useState<Row[]>([{ text: '', owner: '', dueDate: '' }])
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const setRow = (i: number, r: Partial<Row>) => setRows((o) => o.map((x, j) => (j === i ? { ...x, ...r } : x)))
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    setBusy(true); setErr(null)
    try {
      await post('/pm/projects/' + pid + '/meetings', {
        kind: f.kind, meetingDate: f.meetingDate, title: f.title, location: nul(f.location), attendees: nul(f.attendees), summary: nul(f.summary),
        actions: rows.filter((r) => r.text.trim()).map((r) => ({ text: r.text, owner: r.owner, dueDate: nul(r.dueDate) })),
      })
      toast('سُجّل المحضر'); onSaved()
    } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  return (
    <Modal title="محضر اجتماع" size="xl" onClose={onClose}
      footer={<><button className="btn primary" disabled={busy} onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="العنوان"><input className="input" value={f.title} onChange={(e) => set('title', e.target.value)} placeholder="اجتماع التقدم الأسبوعي…" /></Field>
        <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => set('kind', e.target.value)}>{Object.entries(KIND).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <Field label="التاريخ"><input className="input" type="date" value={f.meetingDate} onChange={(e) => set('meetingDate', e.target.value)} /></Field>
        <Field label="المكان"><input className="input" value={f.location} onChange={(e) => set('location', e.target.value)} /></Field>
        <Field label="الحضور" wide><input className="input" value={f.attendees} onChange={(e) => set('attendees', e.target.value)} placeholder="الجهات أو الصفات، مفصولة بفواصل" /></Field>
        <Field label="ما نوقش" wide><textarea className="input" value={f.summary} onChange={(e) => set('summary', e.target.value)} /></Field>
      </div>
      <div className="stack" style={{ gap: 6, marginTop: 10 }}>
        <b>القرارات</b>
        {rows.map((r, i) => (
          <div key={i} className="row" style={{ gap: 8 }}>
            <span className="hint" style={{ width: 22 }}>{i + 1}</span>
            <input className="input" style={{ flex: 2 }} value={r.text} onChange={(e) => setRow(i, { text: e.target.value })} placeholder="القرار أو الإجراء المطلوب" />
            <input className="input" style={{ flex: 1 }} value={r.owner} onChange={(e) => setRow(i, { owner: e.target.value })} placeholder="المسؤول" />
            <input className="input" style={{ width: 160 }} type="date" value={r.dueDate} onChange={(e) => setRow(i, { dueDate: e.target.value })} title="الموعد" />
          </div>
        ))}
        <button className="btn sm" style={{ alignSelf: 'flex-start' }} onClick={() => setRows((o) => [...o, { text: '', owner: '', dueDate: '' }])}>＋ قرار</button>
      </div>
    </Modal>
  )
}

/** نص المحضر للنسخ (رسالة أو بريد). */
function minutesText(m: Meeting, project: string) {
  const lines = [`محضر ${m.code} — ${m.title}`, `${project} · ${KIND[m.kind]} · ${fmtDate(m.meetingDate)}${m.location ? ' · ' + m.location : ''}`]
  if (m.attendees) lines.push('الحضور: ' + m.attendees)
  if (m.summary) lines.push('', m.summary)
  if (m.actions.length) {
    lines.push('', 'القرارات:')
    for (const a of m.actions) lines.push(`${a.seq}. ${a.text} — ${a.owner}${a.dueDate ? ' — حتى ' + fmtDate(a.dueDate) : ''}${a.status !== 'open' ? ' (' + ST[a.status] + ')' : ''}`)
  }
  return lines.join('\n')
}

/** تبويب «الاجتماعات» بالمشروع. */
export function MeetingsSheet({ x, reload }: { x: Detail; reload: () => void }) {
  const pid = x.project.id
  const d = useLoad(() => api<{ meetings: Meeting[]; open: Action[]; overdue: number }>('/pm/projects/' + pid + '/meetings'), [pid])
  const [adding, setAdding] = useState(false)
  const [showVoid, setShowVoid] = useState(false)
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const { meetings, open, overdue } = d.data
  const done = () => { d.reload(); reload() }
  const closeAction = async (a: Action, status: 'done' | 'dropped') => {
    const note = await askText(status === 'done' ? 'أُنجز ' + a.meetingCode + '/' + a.seq + ' — ملاحظة (اختيارية)؟' : 'إسقاط القرار — السبب؟')
    if (note === null || (status === 'dropped' && !note.trim())) return
    try { await post('/pm/meeting-actions/' + a.id + '/close', { status, note: nul(note) }); toast(ST[status]); done() } catch (e) { toast(errMsg(e), true) }
  }
  const addAction = async (m: Meeting) => {
    const text = await askText('قرار جديد لـ' + m.code + ' — النص؟')
    if (!text) return
    const owner = await askText('المسؤول عنه؟')
    if (!owner) return
    try { await post('/pm/meetings/' + m.id + '/actions', { text, owner, dueDate: null }); toast('أُضيف القرار'); done() } catch (e) { toast(errMsg(e), true) }
  }
  const voidM = async (m: Meeting) => {
    const r = await askText('إلغاء ' + m.code + ' — السبب؟')
    if (!r) return
    try { await post('/pm/meetings/' + m.id + '/void', { reason: r }); toast('أُلغي المحضر'); done() } catch (e) { toast(errMsg(e), true) }
  }
  const copy = async (m: Meeting) => {
    try { await navigator.clipboard.writeText(minutesText(m, x.project.code + ' ' + x.project.name)); toast('نُسخ نص المحضر') } catch { toast('تعذّر النسخ', true) }
  }
  const live = meetings.filter((m) => !m.voidedAt)
  const rows = showVoid ? meetings : live
  return (
    <div className="stack">
      <div className="pm-kpis">
        <Kpi k="محاضر" v={live.length} h={live[0] ? 'آخرها ' + fmtDate(live[0].meetingDate) : undefined} />
        <Kpi k="قرارات مفتوحة" v={open.length} tone={open.length ? 'warn' : ''} />
        <Kpi k="فات موعدها" v={overdue} tone={overdue ? 'bad' : ''} />
      </div>
      <div className="spread">
        <label className="row" style={{ gap: 6 }}><input type="checkbox" checked={showVoid} onChange={(e) => setShowVoid(e.target.checked)} /> أظهر الملغي</label>
        <button className="btn sm primary" onClick={() => setAdding(true)}>＋ محضر اجتماع</button>
      </div>
      {open.length > 0 && (
        <div className="card stack">
          <b>متابعة القرارات</b>
          <table className="table">
            <thead><tr><th>القرار</th><th>المسؤول</th><th>الموعد</th><th>من</th><th /></tr></thead>
            <tbody>{open.map((a) => (
              <tr key={a.id}>
                <td>{a.text}</td>
                <td>{a.owner}</td>
                <td>{a.dueDate ? <>{fmtDate(a.dueDate)}{a.lateDays > 0 && <div style={{ color: '#e0245e', fontSize: 12 }}>متأخر {a.lateDays} يوم</div>}</> : '—'}</td>
                <td className="hint">{a.meetingCode} · {fmtDate(a.meetingDate)}</td>
                <td><div className="row" style={{ gap: 4 }}>
                  <button className="btn sm primary" onClick={() => closeAction(a, 'done')}>أُنجز</button>
                  <button className="btn sm ghost" onClick={() => closeAction(a, 'dropped')}>إسقاط</button>
                </div></td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
      {rows.length === 0 ? <Empty icon="🗓️" title="لا توجد محاضر" reason="سجّل كل اجتماع بقراراته، ولكل قرار مسؤول وموعد؛ تبقى القرارات المفتوحة هنا حتى تُنجز." /> : (
        <div className="stack">
          {rows.map((m) => (
            <div key={m.id} className="card stack" style={{ opacity: m.voidedAt ? 0.55 : 1 }}>
              <div className="spread">
                <div>
                  <b>{m.code}</b> {m.title} <Badge tone="info">{KIND[m.kind]}</Badge>
                  <div className="hint">{fmtDate(m.meetingDate)}{m.location && ' · ' + m.location}{m.attendees && ' · الحضور: ' + m.attendees} · سجّله {m.createdByName}</div>
                  {m.voidedAt && <div className="hint">ملغي: {m.voidReason}</div>}
                </div>
                {!m.voidedAt && <div className="row" style={{ gap: 4 }}>
                  <button className="btn sm" onClick={() => copy(m)}>نسخ النص</button>
                  <button className="btn sm ghost" onClick={() => addAction(m)}>＋ قرار</button>
                  <button className="btn sm ghost" onClick={() => voidM(m)}>إلغاء</button>
                </div>}
              </div>
              {m.summary && <p style={{ margin: 0, whiteSpace: 'pre-line' }}>{m.summary}</p>}
              {m.actions.length > 0 && (
                <ol style={{ margin: 0, paddingInlineStart: 20, display: 'flex', flexDirection: 'column', gap: 4 }}>
                  {m.actions.map((a) => (
                    <li key={a.id}>
                      {a.text} <span className="hint">— {a.owner}{a.dueDate && ' — حتى ' + fmtDate(a.dueDate)}</span>{' '}
                      <Badge tone={a.status === 'done' ? 'ok' : a.status === 'dropped' ? '' : a.lateDays > 0 ? 'danger' : 'warn'}>{ST[a.status]}</Badge>
                      {a.closeNote && <span className="hint"> {a.closeNote}</span>}
                    </li>
                  ))}
                </ol>
              )}
            </div>
          ))}
        </div>
      )}
      {adding && <MeetingModal pid={pid} onClose={() => setAdding(false)} onSaved={() => { setAdding(false); done() }} />}
    </div>
  )
}
