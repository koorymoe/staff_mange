import { useState } from 'react'
import { Link } from 'react-router-dom'
import { api, errMsg, post } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Field, Loading, Modal, fmtDateTime } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { useSession } from '../lib/session'

// التوجيهات (نقل من القديم 12-10): المدير يصدر توجيه لإدارته أو وحدة تحتها (أو الشركة كلها لو نطاقه الشركة)،
// وكل واحد معني يقرّ إنه قراه. ماكو حذف: التوجيه يتأرشف بسبب.
export type Directive = {
  id: string; unitId: string | null; place: string; title: string; body: string; clause: string | null
  issuedBy: string; issuedAt: string; archivedAt: string | null; ackAt: string | null; acks: number; audience: number
}
type Unit = { id: string; name: string }
type Clause = { id: string; article: number; no: number; title: string }

function Card({ d, children }: { d: Directive; children?: React.ReactNode }) {
  return (
    <article className={'card od-card' + (d.ackAt || d.archivedAt ? ' muted' : '')}>
      <header className="spread">
        <span className="badge">{d.place}</span>
        {d.archivedAt ? <span className="badge">مؤرشف {fmtDateTime(d.archivedAt)}</span> : d.ackAt && <span className="badge ok">قريته</span>}
      </header>
      <h3>{d.title}</h3>
      <p className="od-body">{d.body}</p>
      {d.clause && <p className="hint">📘 الفقرة {d.clause}</p>}
      <footer className="spread"><small className="hint">{d.issuedBy} · {fmtDateTime(d.issuedAt)}</small>{children}</footer>
    </article>
  )
}

// MyDirectives «مكاني»: التوجيهات الموجهة إلي (الشركة وإدارتي ووحدتي)، والإقرار.
export function MyDirectives() {
  const can = useSession().can
  const d = useLoad(() => api<{ list: Directive[] }>('/me/directives'), [])
  const ack = async (x: Directive) => {
    try {
      await post('/me/directives/' + x.id + '/ack', {})
      toast('انسجل إقرارك')
      d.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const open = d.data?.list.filter((x) => !x.ackAt).length ?? 0
  return (
    <section className="org-panel stack">
      <div className="spread"><h2>📌 التوجيهات الي وصلتني {open > 0 && <span className="badge warn">{open} تنتظر إقرارك</span>}</h2>
        {can('org.my_positions') && <Link className="btn soft sm" to="/me/positions">🪪 منصبي بالهيكل</Link>}</div>
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.list.length === 0 ? <Empty bare icon="📭" title="ماكو توجيهات إلك" reason="التوجيه اللي يصدره مديرك لإدارتك أو وحدتك، أو للشركة كلها، يطلع هنا تقراه وتقرّ بيه." /> : (
        <div className="od-list">{[...d.data.list].sort((a, b) => Number(!!a.ackAt) - Number(!!b.ackAt)).map((x) => (
          <Card key={x.id} d={x}>{!x.ackAt && <button className="btn sm primary" onClick={() => ack(x)}>✓ قريته وألتزم</button>}</Card>
        ))}</div>
      )}
    </section>
  )
}

// DirectiveManager تبويب «التوجيهات» بمكتب الإدارة: إصدار وأرشفة ومتابعة الإقرار.
export function DirectiveManager({ unit, children, clauses }: { unit: Unit; children: Unit[]; clauses: Clause[] }) {
  const d = useLoad(() => api<{ list: Directive[]; company: boolean }>('/orgdesk/directives'), [])
  const [issuing, setIssuing] = useState(false)
  const mine = new Set([unit.id, ...children.map((c) => c.id)])
  const list = d.data?.list.filter((x) => (x.unitId ? mine.has(x.unitId) : true)) ?? []
  const archive = async (x: Directive) => {
    const reason = await askInput('أرشفة «' + x.title + '»', 'ليش تتأرشف؟')
    if (!reason) return
    try {
      await post('/orgdesk/directives/' + x.id + '/archive', { reason })
      toast('تأرشف')
      d.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  return (
    <section className="org-panel stack">
      <div className="spread"><h2>التوجيهات · {list.filter((x) => !x.archivedAt).length}</h2>
        <button className="org-primary" onClick={() => setIssuing(true)}>+ توجيه جديد</button></div>
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : list.length === 0 ? <Empty bare icon="📌" title="ما صدر توجيه بعد" reason="«+ توجيه جديد» يوصل لكل اللي بالإدارة أو الوحدة اللي تختارها، وتشوف منو قراه." /> : (
        <div className="od-list">{list.map((x) => (
          <Card key={x.id} d={x}>
            <span className="row"><span className="badge">{x.acks} من {x.audience} قروه</span>
              {!x.archivedAt && <button className="btn soft sm" onClick={() => archive(x)}>🗄️ أرشفة</button>}</span>
          </Card>
        ))}</div>
      )}
      {issuing && <IssueForm targets={[...(d.data?.company ? [{ id: '', name: 'الشركة كلها' }] : []), unit, ...children]} clauses={clauses}
        onClose={() => setIssuing(false)} onDone={() => { setIssuing(false); d.reload() }} />}
    </section>
  )
}

function IssueForm({ targets, clauses, onClose, onDone }: { targets: Unit[]; clauses: Clause[]; onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ unitId: targets.find((t) => t.id)?.id ?? '', title: '', body: '', clauseId: '' })
  const [busy, setBusy] = useState(false)
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      await post('/orgdesk/directives', f)
      toast('صدر التوجيه')
      onDone()
    } catch (er) {
      toast(errMsg(er), true)
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal title="توجيه جديد" onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="لمنو"><select className="input" value={f.unitId} onChange={(e) => setF({ ...f, unitId: e.target.value })}>
          {targets.map((t) => <option key={t.id || 'company'} value={t.id}>{t.name}</option>)}</select></Field>
        <Field label="العنوان"><input className="input" value={f.title} maxLength={200} onChange={(e) => setF({ ...f, title: e.target.value })} /></Field>
        <Field label="نص التوجيه"><textarea className="input" rows={5} value={f.body} maxLength={4000} onChange={(e) => setF({ ...f, body: e.target.value })} /></Field>
        <Field label="فقرة النظام الداخلي (اختياري)"><select className="input" value={f.clauseId} onChange={(e) => setF({ ...f, clauseId: e.target.value })}>
          <option value="">بلا فقرة</option>{clauses.map((c) => <option key={c.id} value={c.id}>{c.article}.{c.no} {c.title}</option>)}</select></Field>
        <div className="row"><button className="btn primary" disabled={busy || f.title.trim().length < 3 || f.body.trim().length < 5}>📌 أصدر التوجيه</button>
          <button type="button" className="btn" onClick={onClose}>إلغاء</button></div>
      </form>
    </Modal>
  )
}

// ═══ المخرجات (12-10): لكل شخص بالإدارة/الوحدة وتحتها — درجة الشهر والمهام والمشاكل والشكاوي ═══
type OutRow = { accountId: string; name: string; unit: string; position: string; final: number | null; tasksOnTime: number; tasksLate: number; tasksOverdue: number; problems: number; complaints: number }
type Out = { unit: Unit; month: string; rows: OutRow[]; avg: number | null }

export function OfficeOutputs({ unit, children, month }: { unit: Unit; children: Unit[]; month: string }) {
  const [target, setTarget] = useState(unit.id)
  const d = useLoad(() => api<Out>('/orgdesk/units/' + target + '/outputs?month=' + month), [target, month])
  const tone = (f: number | null) => (f == null ? '' : f >= 80 ? ' ok' : f >= 50 ? ' warn' : ' danger')
  return (
    <section className="org-panel stack">
      <div className="spread"><h2>🎯 المخرجات · {month}</h2>
        {children.length > 0 && <select className="input" style={{ width: 'auto' }} value={target} onChange={(e) => setTarget(e.target.value)} aria-label="وحدة المخرجات">
          <option value={unit.id}>مخرجات الإدارة كلها</option>{children.map((c) => <option key={c.id} value={c.id}>{c.name}</option>)}</select>}</div>
      <p className="hint">من البيانات المسجلة بالنظام: درجة التقييم الشهرية، والمهام بالشهر (بوقتها، متأخرة، فاتت)، والمشاكل اللي ثبت غلطه بيها، والشكاوي عليه.</p>
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.rows.length === 0 ? <Empty bare icon="🎯" title="ماكو ناس بهالوحدة" reason="المخرجات تنحسب للي عندهم منصب فعّال بالوحدة أو تحتها." /> : <>
        <div className="pj-tiles">
          <div className="pj-tile pj-c1"><span>الأشخاص</span><b>{d.data.rows.length}</b></div>
          <div className="pj-tile pj-c2"><span>معدّل الدرجة</span><b>{d.data.avg ?? '—'}</b></div>
          <div className="pj-tile pj-c7"><span>مهام بوقتها</span><b>{d.data.rows.reduce((a, r) => a + r.tasksOnTime, 0)}</b></div>
          <div className="pj-tile pj-c3"><span>مهام متأخرة</span><b>{d.data.rows.reduce((a, r) => a + r.tasksLate, 0)}</b></div>
          <div className="pj-tile pj-c6"><span>مهام فاتت</span><b>{d.data.rows.reduce((a, r) => a + r.tasksOverdue, 0)}</b></div>
          <div className="pj-tile pj-c0"><span>شكاوي</span><b>{d.data.rows.reduce((a, r) => a + r.complaints, 0)}</b></div>
        </div>
        <div className="table-wrap"><table className="table">
          <thead><tr><th>الشخص</th><th>الوحدة</th><th>درجة الشهر</th><th>بوقتها</th><th>متأخرة</th><th>فاتت</th><th>مشاكل</th><th>شكاوي</th></tr></thead>
          <tbody>{d.data.rows.map((r) => <tr key={r.accountId}><td>{r.name}<div className="hint">{r.position}</div></td><td>{r.unit}</td>
            <td>{r.final == null ? <span className="hint">ما انحسبت</span> : <span className={'badge' + tone(r.final)}>{r.final}</span>}</td>
            <td>{r.tasksOnTime}</td><td>{r.tasksLate}</td><td>{r.tasksOverdue}</td><td>{r.problems}</td><td>{r.complaints}</td></tr>)}</tbody>
        </table></div>
      </>}
    </section>
  )
}
