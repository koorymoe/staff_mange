import { useState } from 'react'
import { Badge, Empty, ErrorBox, Field, Kpi, Loading, Modal, PageHead } from '../kit'
import { api, askText, errMsg, fmtDate, post, toast, today, useLoad, type Tone } from '../kitlib'
import type { Detail } from './types'

// ═══ 🦺 سجل السلامة بالموقع (الموجة الثانية ٣٣) ═══
// الحوادث والملاحظات بإجراءاتها التصحيحية، وأحاديث التوعية قبل الشغل. الغاية الوقاية والتعلّم — لا غرامات.
// شروط الإغلاق والتواريخ كلها بالخادم.

type Action = { id: string; action: string; owner: string; dueOn: string; lateDays: number | null; doneOn: string | null; doneByName: string | null; doneNote: string | null; voidedAt: string | null; voidReason: string | null }
type Ev = {
  id: string; projectId: string; projectName: string; code: string; kind: string; severity: 'low' | 'medium' | 'high'; occurredOn: string
  place: string | null; description: string; immediateAction: string | null; personName: string | null; lostDays: number | null
  status: 'open' | 'closed'; rootCause: string | null; closedOn: string | null; closedByName: string | null; closeNote: string | null
  createdByName: string; voidedAt: string | null; voidReason: string | null; actions: Action[]
}
type Talk = { id: string; projectId: string; projectName: string; heldOn: string; topic: string; attendees: number; leader: string; note: string | null; createdByName: string; voidedAt: string | null; voidReason: string | null }
type Summary = {
  open: number; openInjury: number; actionsOpen: number; actionsLate: number; nearMiss30: number; injuries30: number; talks30: number; attendance30: number
  lostDays: number; daysSinceLti: number | null; lastLti: string | null; lastTalk: string | null; daysSinceTalk: number | null; recordedEvents: number
}
type Data = { events: Ev[]; talks: Talk[]; summary: Summary; today: string }

const KINDS: [string, string][] = [
  ['near_miss', 'كاد أن يقع'], ['unsafe_act', 'تصرف غير آمن'], ['unsafe_condition', 'وضع غير آمن'], ['first_aid', 'إسعاف أولي'],
  ['medical', 'علاج طبي'], ['lost_time', 'إصابة مع انقطاع عن العمل'], ['property_damage', 'ضرر بالممتلكات'], ['fire', 'حريق'],
  ['electrical', 'حادث كهربائي'], ['environment', 'حادث بيئي'],
]
const KIND = Object.fromEntries(KINDS)
const OBSERVATION = ['near_miss', 'unsafe_act', 'unsafe_condition']
const SEVERITY: Record<string, [string, Tone | '']> = { low: ['منخفضة', ''], medium: ['متوسطة', 'warn'], high: ['عالية', 'danger'] }
const nul = (s: string) => (s.trim() ? s.trim() : null)

function Kpis({ s }: { s: Summary }) {
  return (
    <div className="pm-kpis">
      <Kpi k="أيام بلا إصابة مع انقطاع" v={s.daysSinceLti ?? '—'} h={s.lastLti ? 'آخرها ' + fmtDate(s.lastLti) : 'لم تُسجّل إصابة مع انقطاع'} tone={s.daysSinceLti != null && s.daysSinceLti < 30 ? 'bad' : 'good'} />
      <Kpi k="حوادث وملاحظات مفتوحة" v={s.open} h={s.openInjury ? s.openInjury + ' منها بإصابة أو خطر' : undefined} tone={s.openInjury ? 'bad' : s.open ? 'warn' : ''} />
      <Kpi k="إجراءات تصحيحية مفتوحة" v={s.actionsOpen} h={s.actionsLate ? s.actionsLate + ' فات موعدها' : undefined} tone={s.actionsLate ? 'bad' : ''} />
      <Kpi k="ملاحظات بلا إصابة (30 يوماً)" v={s.nearMiss30} h="الإبلاغ عنها يمنع الحوادث" tone={s.nearMiss30 ? 'good' : ''} />
      <Kpi k="أحاديث التوعية (30 يوماً)" v={s.talks30} h={s.attendance30 ? s.attendance30 + ' حضور' : s.lastTalk ? 'آخرها ' + fmtDate(s.lastTalk) : 'لم يُسجّل حديث'} />
    </div>
  )
}

type Row = { action: string; owner: string; dueOn: string }
const blankRow = (): Row => ({ action: '', owner: '', dueOn: '' })

function EventModal({ pid, onClose, onSaved }: { pid: string; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({ kind: 'near_miss', severity: 'low', occurredOn: today(), place: '', description: '', immediateAction: '', personName: '', lostDays: '' })
  const [rows, setRows] = useState<Row[]>([])
  const [err, setErr] = useState<string | null>(null)
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const save = async () => {
    try {
      await post('/pm/projects/' + pid + '/safety', {
        kind: f.kind, severity: f.severity, occurredOn: f.occurredOn, place: nul(f.place), description: f.description,
        immediateAction: nul(f.immediateAction), personName: OBSERVATION.includes(f.kind) ? null : nul(f.personName),
        lostDays: f.kind === 'lost_time' && f.lostDays.trim() ? Number(f.lostDays) : null,
        actions: rows.filter((r) => r.action.trim() || r.owner.trim()),
      })
      toast('سُجّل في سجل السلامة'); onSaved()
    } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title="تسجيل حادث أو ملاحظة سلامة" onClose={onClose} footer={<><button className="btn primary" onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => set('kind', e.target.value)}>{KINDS.map(([k, l]) => <option key={k} value={k}>{l}</option>)}</select></Field>
        <Field label="الخطورة"><select className="input" value={f.severity} onChange={(e) => set('severity', e.target.value)}>{Object.entries(SEVERITY).map(([k, [l]]) => <option key={k} value={k}>{l}</option>)}</select></Field>
        <Field label="تاريخ الحدوث"><input className="input" type="date" value={f.occurredOn} max={today()} onChange={(e) => set('occurredOn', e.target.value)} /></Field>
        <Field label="المكان"><input className="input" value={f.place} onChange={(e) => set('place', e.target.value)} placeholder="السطح، غرفة البطاريات، السقالة" /></Field>
        <Field label="ماذا حدث" wide><textarea className="input" rows={3} value={f.description} onChange={(e) => set('description', e.target.value)} /></Field>
        <Field label="الإجراء الفوري" wide><input className="input" value={f.immediateAction} onChange={(e) => set('immediateAction', e.target.value)} placeholder="إسعاف، إيقاف العمل، عزل المنطقة" /></Field>
        {!OBSERVATION.includes(f.kind) && <Field label="المصاب أو المعني" hint="لا يظهر في سجل المشروع"><input className="input" value={f.personName} onChange={(e) => set('personName', e.target.value)} /></Field>}
        {f.kind === 'lost_time' && <Field label="أيام الانقطاع عن العمل"><input className="input" type="number" min={0} max={365} value={f.lostDays} onChange={(e) => set('lostDays', e.target.value)} /></Field>}
      </div>
      <div className="stack" style={{ gap: 6 }}>
        <b>الإجراءات التصحيحية</b>
        {rows.map((r, i) => (
          <div key={i} className="row" style={{ gap: 6 }}>
            <input className="input" aria-label="الإجراء" placeholder="الإجراء حتى لا يتكرر" value={r.action} onChange={(e) => setRows((o) => o.map((x, j) => (j === i ? { ...x, action: e.target.value } : x)))} />
            <input className="input" aria-label="المسؤول" placeholder="المسؤول" style={{ maxWidth: 170 }} value={r.owner} onChange={(e) => setRows((o) => o.map((x, j) => (j === i ? { ...x, owner: e.target.value } : x)))} />
            <input className="input" aria-label="الموعد" type="date" style={{ maxWidth: 160 }} value={r.dueOn} onChange={(e) => setRows((o) => o.map((x, j) => (j === i ? { ...x, dueOn: e.target.value } : x)))} />
          </div>
        ))}
        <div><button className="btn sm" onClick={() => setRows((o) => [...o, blankRow()])}>＋ إجراء</button></div>
      </div>
    </Modal>
  )
}

function ActionModal({ ev, onClose, onSaved }: { ev: Ev; onClose: () => void; onSaved: () => void }) {
  const [r, setR] = useState<Row>(blankRow())
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    try { await post('/pm/safety/' + ev.id + '/actions', r); toast('أُضيف الإجراء'); onSaved() } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title={'إجراء تصحيحي لـ' + ev.code} onClose={onClose} footer={<><button className="btn primary" onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="الإجراء" wide><input className="input" value={r.action} onChange={(e) => setR({ ...r, action: e.target.value })} /></Field>
        <Field label="المسؤول"><input className="input" value={r.owner} onChange={(e) => setR({ ...r, owner: e.target.value })} placeholder="موظف أو مقاول باطن" /></Field>
        <Field label="الموعد"><input className="input" type="date" value={r.dueOn} onChange={(e) => setR({ ...r, dueOn: e.target.value })} /></Field>
      </div>
    </Modal>
  )
}

function DoneModal({ a, onClose, onSaved }: { a: Action; onClose: () => void; onSaved: () => void }) {
  const [on, setOn] = useState(today())
  const [note, setNote] = useState('')
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    try { await post('/pm/safety-actions/' + a.id + '/done', { doneOn: on, note: nul(note) }); toast('سُجّل التنفيذ'); onSaved() } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title={'تنفيذ: ' + a.action} onClose={onClose} footer={<><button className="btn primary" onClick={save}>تم التنفيذ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="تاريخ التنفيذ"><input className="input" type="date" value={on} max={today()} onChange={(e) => setOn(e.target.value)} /></Field>
        <Field label="ملاحظة" wide><input className="input" value={note} onChange={(e) => setNote(e.target.value)} placeholder="كيف تم التحقق" /></Field>
      </div>
    </Modal>
  )
}

function CloseModal({ ev, onClose, onSaved }: { ev: Ev; onClose: () => void; onSaved: () => void }) {
  const [on, setOn] = useState(today())
  const [root, setRoot] = useState(ev.rootCause ?? '')
  const [note, setNote] = useState('')
  const [err, setErr] = useState<string | null>(null)
  const obs = OBSERVATION.includes(ev.kind)
  const save = async () => {
    try { await post('/pm/safety/' + ev.id + '/close', { closedOn: on, rootCause: nul(root), note: nul(note) }); toast('أُغلق ' + ev.code); onSaved() } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title={'إغلاق ' + ev.code} onClose={onClose} footer={<><button className="btn primary" onClick={save}>إغلاق</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="تاريخ الإغلاق"><input className="input" type="date" value={on} max={today()} onChange={(e) => setOn(e.target.value)} /></Field>
        <Field label={obs ? 'السبب الجذري (اختياري)' : 'السبب الجذري'} wide><textarea className="input" rows={2} value={root} onChange={(e) => setRoot(e.target.value)} placeholder="لماذا حدث؟ وليس من أخطأ" /></Field>
        <Field label="ملاحظة الإغلاق" wide><input className="input" value={note} onChange={(e) => setNote(e.target.value)} /></Field>
      </div>
      {!obs && <p className="hint">الإصابة أو الضرر تُغلق بعد تنفيذ إجراء تصحيحي واحد على الأقل.</p>}
    </Modal>
  )
}

function TalkModal({ pid, onClose, onSaved }: { pid: string; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({ heldOn: today(), topic: '', attendees: '', leader: '', note: '' })
  const [err, setErr] = useState<string | null>(null)
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const save = async () => {
    try {
      await post('/pm/projects/' + pid + '/safety-talks', { heldOn: f.heldOn, topic: f.topic, attendees: Number(f.attendees) || 0, leader: f.leader, note: nul(f.note) })
      toast('سُجّل حديث التوعية'); onSaved()
    } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title="حديث توعية سلامة" onClose={onClose} footer={<><button className="btn primary" onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="الموضوع" wide><input className="input" value={f.topic} onChange={(e) => set('topic', e.target.value)} placeholder="العمل على المرتفعات، السلامة الكهربائية للمصفوفات" /></Field>
        <Field label="التاريخ"><input className="input" type="date" value={f.heldOn} max={today()} onChange={(e) => set('heldOn', e.target.value)} /></Field>
        <Field label="عدد الحاضرين"><input className="input" type="number" min={1} max={500} value={f.attendees} onChange={(e) => set('attendees', e.target.value)} /></Field>
        <Field label="قدّمه"><input className="input" value={f.leader} onChange={(e) => set('leader', e.target.value)} /></Field>
        <Field label="ملاحظات" wide><input className="input" value={f.note} onChange={(e) => set('note', e.target.value)} /></Field>
      </div>
    </Modal>
  )
}

type Act = { k: 'event' | 'talk' } | { k: 'action' | 'close'; ev: Ev } | { k: 'done'; a: Action }

function Board({ url, pid, onOpen, reload }: { url: string; pid?: string; onOpen?: (id: string) => void; reload?: () => void }) {
  const d = useLoad(() => api<Data>(url), [url])
  const [act, setAct] = useState<Act | null>(null)
  const [showOld, setShowOld] = useState(false)
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const done = () => { setAct(null); d.reload(); reload?.() }
  const reasoned = async (path: string, msg: string, ok: string) => {
    const why = await askText(msg)
    if (!why) return
    try { await post(path, { reason: why }); toast(ok); done() } catch (e) { toast(errMsg(e), true) }
  }
  const { events, talks, summary } = d.data
  const rows = events.filter((e) => showOld || (e.status === 'open' && !e.voidedAt))
  return (
    <div className="stack">
      <Kpis s={summary} />
      <div className="spread">
        <label className="row" style={{ gap: 6 }}><input type="checkbox" checked={showOld} onChange={(e) => setShowOld(e.target.checked)} /> {pid ? 'أظهر المغلق والملغى' : 'أظهر ما أُغلق خلال 30 يوماً'}</label>
        {pid && <div className="row" style={{ gap: 6 }}>
          <button className="btn sm" onClick={() => setAct({ k: 'talk' })}>＋ حديث توعية</button>
          <button className="btn sm primary" onClick={() => setAct({ k: 'event' })}>＋ حادث أو ملاحظة</button>
        </div>}
      </div>
      {rows.length === 0 ? <Empty icon="🦺" title="لا حوادث ولا ملاحظات مفتوحة" reason={pid ? 'سجّل كل ما كاد أن يقع أيضاً: الإبلاغ المبكر يمنع الإصابة.' : 'تُسجَّل الحوادث من تبويب «السلامة» داخل المشروع.'} /> : (
        <div className="stack">{rows.map((e) => {
          const [sl, st] = SEVERITY[e.severity]
          const injury = !OBSERVATION.includes(e.kind)
          return (
            <div key={e.id} className="card" style={{ opacity: e.voidedAt ? 0.55 : e.status === 'closed' ? 0.8 : 1, borderInlineStart: e.status === 'open' && !e.voidedAt && (injury || e.severity === 'high') ? '3px solid var(--cmd-crimson)' : undefined }}>
              <div className="spread" style={{ alignItems: 'flex-start' }}>
                <div>
                  <b>{e.code}</b> · {KIND[e.kind] ?? e.kind} <Badge tone={st}>خطورة {sl}</Badge>{' '}
                  {e.voidedAt ? <Badge>ملغى</Badge> : e.status === 'closed' ? <Badge tone="ok">مغلق {e.closedOn ? fmtDate(e.closedOn) : ''}</Badge> : <Badge tone={injury ? 'danger' : 'warn'}>مفتوح</Badge>}
                  <div className="hint">
                    {fmtDate(e.occurredOn)}{e.place ? ' · ' + e.place : ''}{!pid ? ' · ' + e.projectName : ''}{e.personName ? ' · ' + e.personName : ''}
                    {e.lostDays != null ? ' · انقطاع ' + e.lostDays + ' يوماً' : ''} · سجّله {e.createdByName}
                  </div>
                </div>
                <div className="row" style={{ gap: 4, flexWrap: 'wrap' }}>
                  {!pid && onOpen && <button className="btn sm ghost" onClick={() => onOpen(e.projectId)}>افتح المشروع</button>}
                  {e.status === 'open' && !e.voidedAt && <>
                    <button className="btn sm" onClick={() => setAct({ k: 'action', ev: e })}>＋ إجراء</button>
                    <button className="btn sm primary" onClick={() => setAct({ k: 'close', ev: e })}>إغلاق</button>
                    <button className="btn sm ghost" onClick={() => reasoned('/pm/safety/' + e.id + '/void', 'إلغاء ' + e.code + ' — السبب؟', 'أُلغي')}>إلغاء</button>
                  </>}
                </div>
              </div>
              <p style={{ margin: '8px 0 4px' }}>{e.description}</p>
              {e.immediateAction && <div className="hint">الإجراء الفوري: {e.immediateAction}</div>}
              {e.rootCause && <div className="hint">السبب الجذري: {e.rootCause}</div>}
              {e.closeNote && <div className="hint">ملاحظة الإغلاق: {e.closeNote}</div>}
              {e.voidReason && <div className="hint">سبب الإلغاء: {e.voidReason}</div>}
              {e.actions.length > 0 && (
                <div className="stack" style={{ marginTop: 8, gap: 6 }}>{e.actions.map((a) => (
                  <div key={a.id} className="spread" style={{ opacity: a.voidedAt ? 0.5 : 1 }}>
                    <span>
                      {a.doneOn ? '✓ ' : '○ '}{a.action} <span className="hint">· {a.owner} · موعده {fmtDate(a.dueOn)}</span>{' '}
                      {a.lateDays != null && <Badge tone={a.lateDays > 7 ? 'danger' : 'warn'}>متأخر {a.lateDays} يوماً</Badge>}
                      {a.doneOn && <span className="hint">· نُفّذ {fmtDate(a.doneOn)}{a.doneByName ? ' (' + a.doneByName + ')' : ''}{a.doneNote ? ' · ' + a.doneNote : ''}</span>}
                      {a.voidedAt && <span className="hint">· ملغى: {a.voidReason}</span>}
                    </span>
                    {!a.doneOn && !a.voidedAt && e.status === 'open' && !e.voidedAt && <span className="row" style={{ gap: 4 }}>
                      <button className="btn sm primary" onClick={() => setAct({ k: 'done', a })}>تم</button>
                      <button className="btn sm ghost" onClick={() => reasoned('/pm/safety-actions/' + a.id + '/void', 'إلغاء الإجراء — السبب؟', 'أُلغي الإجراء')}>إلغاء</button>
                    </span>}
                  </div>
                ))}</div>
              )}
            </div>
          )
        })}</div>
      )}
      <div className="card">
        <b>أحاديث التوعية{pid ? '' : ' (آخر 30 يوماً)'}</b>
        {talks.length === 0 ? <p className="hint">لم يُسجّل حديث توعية بعد.</p> : (
          <div className="table-wrap" style={{ marginTop: 8 }}>
            <table className="table">
              <thead><tr><th>التاريخ</th><th>الموضوع</th>{!pid && <th>المشروع</th>}<th>الحاضرون</th><th>قدّمه</th><th /></tr></thead>
              <tbody>{talks.filter((t) => showOld || !t.voidedAt).map((t) => (
                <tr key={t.id} style={{ opacity: t.voidedAt ? 0.5 : 1 }}>
                  <td>{fmtDate(t.heldOn)}</td><td>{t.topic}{t.note && <div className="hint">{t.note}</div>}{t.voidedAt && <div className="hint">ملغى: {t.voidReason}</div>}</td>
                  {!pid && <td>{t.projectName}</td>}<td>{t.attendees}</td><td>{t.leader}</td>
                  <td>{pid && !t.voidedAt && <button className="btn sm ghost" onClick={() => reasoned('/pm/safety-talks/' + t.id + '/void', 'إلغاء الحديث — السبب؟', 'أُلغي الحديث')}>إلغاء</button>}</td>
                </tr>
              ))}</tbody>
            </table>
          </div>
        )}
      </div>
      {act?.k === 'event' && pid && <EventModal pid={pid} onClose={() => setAct(null)} onSaved={done} />}
      {act?.k === 'talk' && pid && <TalkModal pid={pid} onClose={() => setAct(null)} onSaved={done} />}
      {act?.k === 'action' && <ActionModal ev={act.ev} onClose={() => setAct(null)} onSaved={done} />}
      {act?.k === 'close' && <CloseModal ev={act.ev} onClose={() => setAct(null)} onSaved={done} />}
      {act?.k === 'done' && <DoneModal a={act.a} onClose={() => setAct(null)} onSaved={done} />}
    </div>
  )
}

/** تبويب «السلامة» داخل المشروع. */
export function SafetySheet({ x, reload }: { x: Detail; reload: () => void }) {
  return <Board url={'/pm/projects/' + x.project.id + '/safety'} pid={x.project.id} reload={reload} />
}

/** صفحة «السلامة» لكل المشاريع. */
export function SafetyPage({ onOpen }: { onOpen: (id: string) => void }) {
  return (
    <div className="edx stack">
      <PageHead title="السلامة بالمواقع" sub="الحوادث والملاحظات المفتوحة بكل المشاريع، وإجراءاتها التصحيحية، وأحاديث التوعية — للوقاية والتعلّم، بلا غرامات" />
      <Board url="/pm/safety" onOpen={onOpen} />
    </div>
  )
}
