import { useState } from 'react'
import { Badge, Empty, ErrorBox, Field, Loading, Modal } from '../kit'
import { api, askText, errMsg, fmtDate, post, toast, today, useLoad } from '../kitlib'
import { SUB_KIND, SUBM_ST, type Detail, type Discipline, type Submittal } from './types'

// التقديمات واعتماد المواد (الوحدة ١٥): مادة أو مخطط ورشي أو طريقة عمل أو نموذج يُقدَّم للاستشاري.
// كل رد غير «معتمد» يحتاج ملاحظة، وإعادة التقديم تفتح مراجعة جديدة (R1، R2…) مربوطة بالسابقة.

const TONE: Record<string, 'ok' | 'warn' | 'danger' | 'info' | ''> = { submitted: 'info', approved: 'ok', approved_noted: 'ok', rejected: 'danger', resubmit: 'warn', cancelled: '' }

export function SubmittalsSheet({ x, reload: reloadProject }: { x: Detail; reload: () => void }) {
  const d = useLoad(() => api<Submittal[]>('/pm/projects/' + x.project.id + '/submittals'), [x.project.id])
  const lib = useLoad(() => api<Discipline[]>('/pm/disciplines'), [])
  const [add, setAdd] = useState(false)
  const [reply, setReply] = useState<Submittal | null>(null)
  const [all, setAll] = useState(false)
  if (!d.data) return d.error ? <ErrorBox error={d.error} /> : <Loading />
  const discName = (k: string | null) => (k ? lib.data?.find((z) => z.key === k)?.name ?? k : '—')
  const done = () => { d.reload(); reloadProject() }
  const rows = d.data.filter((s) => all || (!s.superseded && s.status !== 'cancelled'))
  const resubmit = async (s: Submittal) => {
    try { await post('/pm/submittals/' + s.id + '/resubmit', { submittedOn: today(), dueDate: null }); toast('أُعيد التقديم بمراجعة جديدة'); done() } catch (e) { toast(errMsg(e), true) }
  }
  const cancel = async (s: Submittal) => {
    const r = await askText('إلغاء التقديم — السبب؟'); if (!r) return
    try { await post('/pm/submittals/' + s.id + '/cancel', { reason: r }); toast('أُلغي التقديم'); done() } catch (e) { toast(errMsg(e), true) }
  }
  const waiting = d.data.filter((s) => s.status === 'submitted').length
  const late = d.data.filter((s) => s.overdue).length
  return (
    <div className="stack">
      <div className="spread">
        <div className="row" style={{ gap: 12 }}>
          <span>بانتظار الرد: <b>{waiting}</b></span>{late > 0 && <Badge tone="danger">{late} تجاوز موعد الرد</Badge>}
          <label className="row" style={{ gap: 6 }}><input type="checkbox" checked={all} onChange={(e) => setAll(e.target.checked)} /> أظهر المراجعات السابقة والملغاة</label>
        </div>
        <button className="btn primary" onClick={() => setAdd(true)}>＋ تقديم جديد</button>
      </div>
      {rows.length === 0 ? <Empty icon="📨" title="لا توجد تقديمات" reason="سجّل كل مادة أو مخطط ورشي أو طريقة عمل تُقدَّم للاستشاري أو المالك، مع موعد الرد، حتى لا يتأخر الشغل بانتظار اعتماد." /> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>الرقم</th><th>النوع</th><th>الاختصاص</th><th>العنوان</th><th>الجهة</th><th>قُدّم</th><th>موعد الرد</th><th>الحالة</th><th></th></tr></thead>
            <tbody>{rows.map((s) => (
              <tr key={s.id} style={s.superseded ? { opacity: 0.55 } : undefined}>
                <td className="num">SUB-{String(s.seq).padStart(3, '0')}-R{s.revision}</td>
                <td>{SUB_KIND[s.kind]}</td><td>{discName(s.discipline)}</td>
                <td>{s.title}{s.reply && <div className="hint">{s.reply}</div>}</td>
                <td>{s.reviewer ?? '—'}</td>
                <td>{fmtDate(s.submittedOn)}</td>
                <td>{fmtDate(s.dueDate)}{s.overdue && <div><Badge tone="danger">متأخر</Badge></div>}</td>
                <td><Badge tone={TONE[s.status]}>{SUBM_ST[s.status]}</Badge>{s.repliedOn && <div className="hint">{fmtDate(s.repliedOn)}{s.decidedByName ? ' · ' + s.decidedByName : ''}</div>}</td>
                <td><div className="row" style={{ gap: 4 }}>
                  {s.status === 'submitted' && <><button className="btn sm primary" onClick={() => setReply(s)}>الرد</button><button className="btn sm ghost" onClick={() => cancel(s)}>إلغاء</button></>}
                  {(s.status === 'rejected' || s.status === 'resubmit') && !s.superseded && <button className="btn sm" onClick={() => resubmit(s)}>إعادة التقديم</button>}
                </div></td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
      {add && <AddModal x={x} lib={lib.data ?? []} onClose={() => setAdd(false)} onSaved={done} />}
      {reply && <ReplyModal s={reply} onClose={() => setReply(null)} onSaved={done} />}
    </div>
  )
}

function AddModal({ x, lib, onClose, onSaved }: { x: Detail; lib: Discipline[]; onClose: () => void; onSaved: () => void }) {
  const mine = x.project.disciplines ?? []
  const [f, setF] = useState({ kind: 'material', discipline: mine[0] ?? '', title: '', reviewer: '', submittedOn: today(), dueDate: '' })
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    try {
      await post('/pm/projects/' + x.project.id + '/submittals', { ...f, discipline: f.discipline || null, reviewer: f.reviewer || null, dueDate: f.dueDate || null })
      toast('سُجّل التقديم'); onSaved(); onClose()
    } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title="تقديم جديد للاستشاري" onClose={onClose} footer={<><button className="btn primary" onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => setF({ ...f, kind: e.target.value })}>{Object.entries(SUB_KIND).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <Field label="الاختصاص"><select className="input" value={f.discipline} onChange={(e) => setF({ ...f, discipline: e.target.value })}><option value="">—</option>{lib.map((z) => <option key={z.key} value={z.key}>{z.icon} {z.name}</option>)}</select></Field>
        <Field label="العنوان" wide><input className="input" placeholder="مثلاً: كابلات نحاسية 4×16 ملم² — المورّد والكتالوج" value={f.title} onChange={(e) => setF({ ...f, title: e.target.value })} /></Field>
        <Field label="الجهة المراجِعة"><input className="input" placeholder="الاستشاري أو المالك" value={f.reviewer} onChange={(e) => setF({ ...f, reviewer: e.target.value })} /></Field>
        <Field label="تاريخ التقديم"><input className="input" type="date" value={f.submittedOn} onChange={(e) => setF({ ...f, submittedOn: e.target.value })} /></Field>
        <Field label="موعد الرد"><input className="input" type="date" value={f.dueDate} onChange={(e) => setF({ ...f, dueDate: e.target.value })} /></Field>
      </div>
    </Modal>
  )
}

function ReplyModal({ s, onClose, onSaved }: { s: Submittal; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({ status: 'approved', reply: '', repliedOn: today() })
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    try { await post('/pm/submittals/' + s.id + '/reply', { ...f, reply: f.reply || null }); toast('سُجّل الرد'); onSaved(); onClose() } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title={'رد الاستشاري — ' + s.title} onClose={onClose} footer={<><button className="btn primary" onClick={save}>حفظ الرد</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="الرد"><select className="input" value={f.status} onChange={(e) => setF({ ...f, status: e.target.value })}>{['approved', 'approved_noted', 'rejected', 'resubmit'].map((k) => <option key={k} value={k}>{SUBM_ST[k]}</option>)}</select></Field>
        <Field label="تاريخ الرد"><input className="input" type="date" max={today()} value={f.repliedOn} onChange={(e) => setF({ ...f, repliedOn: e.target.value })} /></Field>
        <Field label="الملاحظات" hint={f.status === 'approved' ? 'اختيارية' : 'مطلوبة'} wide><textarea className="input" rows={3} value={f.reply} onChange={(e) => setF({ ...f, reply: e.target.value })} /></Field>
      </div>
    </Modal>
  )
}
