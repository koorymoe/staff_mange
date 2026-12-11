import { useState } from 'react'
import { Badge, Empty, ErrorBox, Field, Kpi, Loading, Modal, PageHead } from '../kit'
import { api, askText, errMsg, fmtDate, money, post, toast, today, useLoad, type Tone } from '../kitlib'
import type { Detail } from './types'

// ═══ 📜 سجل الرخص والموافقات الرسمية (الموجة الثانية ٢٣) ═══
// قيد التحضير ← مقدَّمة ← موافَق عليها (وتاريخ انتهاء) أو مرفوضة. التجديد رخصة جديدة مربوطة بالقديمة.
// الرسوم رسوم الجهة الرسمية. القواعد كلها بالخادم.

type Permit = {
  id: string; projectId: string; projectName: string; code: string; kind: string; authority: string; title: string
  status: 'preparing' | 'submitted' | 'approved' | 'rejected'; refNo: string | null; neededBy: string | null
  submittedOn: string | null; decidedOn: string | null; expiresOn: string | null; daysLeft: number | null; waitingDays: number | null
  neededLate: boolean; fee: number | null; note: string | null; decisionNote: string | null
  renewsId: string | null; renewsCode: string | null; renewedBy: string | null; renewedApproved: boolean
  createdByName: string; voidedAt: string | null; voidReason: string | null
}
type Summary = { total: number; pending: number; valid: number; soon: number; expired: number; late: number; rejected: number; fees: number }
type Data = { permits: Permit[]; summary: Summary }

const KIND: Record<string, string> = {
  building: 'إجازة بناء', excavation: 'حفر وقطع', road: 'إشغال طريق أو رصيف', power: 'ربط وتجهيز كهرباء', solar_grid: 'ربط منظومة شمسية بالشبكة',
  water: 'ماء ومجاري', civil_defense: 'دفاع مدني', environment: 'بيئة', municipality: 'بلدية (أخرى)', safety: 'سلامة مهنية', other: 'أخرى',
}
const nul = (s: string) => (s.trim() ? s.trim() : null)
const SOON = 30

function state(p: Permit): { label: string; tone: Tone | ''; hint?: string } {
  if (p.voidedAt) return { label: 'ملغاة', tone: '', hint: p.voidReason ?? undefined }
  switch (p.status) {
    case 'preparing': return { label: 'قيد التحضير', tone: p.neededLate ? 'danger' : '', hint: p.neededLate ? 'فات موعد الحاجة إليها' : undefined }
    case 'submitted': return { label: 'مقدَّمة', tone: p.neededLate ? 'danger' : 'info', hint: (p.waitingDays ?? 0) + ' يوماً بانتظار القرار' + (p.neededLate ? ' · فات موعد الحاجة إليها' : '') }
    case 'rejected': return { label: 'مرفوضة', tone: 'danger', hint: p.decisionNote ?? undefined }
  }
  if (p.daysLeft == null) return { label: 'سارية', tone: 'ok', hint: 'بلا تاريخ انتهاء' }
  if (p.daysLeft < 0) return { label: p.renewedApproved ? 'انتهت وجُدّدت' : 'منتهية', tone: p.renewedApproved ? '' : 'danger', hint: 'انتهت منذ ' + -p.daysLeft + ' يوماً' }
  return { label: 'سارية', tone: p.daysLeft <= SOON && !p.renewedApproved ? 'warn' : 'ok', hint: 'باقٍ ' + p.daysLeft + ' يوماً' }
}

function PermitModal({ pid, renews, onClose, onSaved }: { pid: string; renews?: Permit; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({
    kind: renews?.kind ?? 'building', authority: renews?.authority ?? '', title: renews ? 'تجديد: ' + renews.title : '', refNo: '', neededBy: renews?.expiresOn ?? '', fee: '', note: '',
  })
  const set = <K extends keyof typeof f>(k: K, v: (typeof f)[K]) => setF((o) => ({ ...o, [k]: v }))
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    setBusy(true); setErr(null)
    try {
      await post('/pm/projects/' + pid + '/permits', {
        kind: renews ? '' : f.kind, authority: f.authority, title: f.title.slice(0, 200), refNo: nul(f.refNo), neededBy: nul(f.neededBy),
        fee: f.fee.trim() ? Number(f.fee) : null, note: nul(f.note), renewsId: renews?.id ?? null,
      })
      toast('سُجّلت الرخصة'); onSaved()
    } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  return (
    <Modal title={renews ? 'تجديد ' + renews.code : 'رخصة أو موافقة رسمية'} onClose={onClose}
      footer={<><button className="btn primary" disabled={busy} onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      {renews && <p className="hint">تبقى {renews.code} بتاريخها، والإنذار بانتهائها يتوقف عند الموافقة على التجديد.</p>}
      <div className="form">
        {!renews && <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => set('kind', e.target.value)}>{Object.entries(KIND).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>}
        <Field label="الجهة الرسمية"><input className="input" value={f.authority} onChange={(e) => set('authority', e.target.value)} placeholder="مديرية البلدية، دائرة التوزيع، الدفاع المدني…" /></Field>
        <Field label="الوصف" wide><input className="input" value={f.title} onChange={(e) => set('title', e.target.value)} placeholder="ما الذي تجيزه الرخصة" /></Field>
        <Field label="مطلوبة قبل"><input className="input" type="date" value={f.neededBy} onChange={(e) => set('neededBy', e.target.value)} /></Field>
        <Field label="رقم المعاملة"><input className="input" value={f.refNo} onChange={(e) => set('refNo', e.target.value)} /></Field>
        <Field label="الرسوم (دينار)"><input className="input" inputMode="numeric" value={f.fee} onChange={(e) => set('fee', e.target.value.replace(/[^\d]/g, ''))} placeholder="رسوم الجهة إن وُجدت" /></Field>
        <Field label="ملاحظات" wide><textarea className="input" value={f.note} onChange={(e) => set('note', e.target.value)} placeholder="المستمسكات المطلوبة، من يتابعها…" /></Field>
      </div>
    </Modal>
  )
}

function SubmitModal({ p, onClose, onSaved }: { p: Permit; onClose: () => void; onSaved: () => void }) {
  const [d, setD] = useState(today())
  const [ref, setRef] = useState(p.refNo ?? '')
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    try { await post('/pm/permits/' + p.id + '/submit', { submittedOn: d, refNo: nul(ref) }); toast('سُجّل التقديم'); onSaved() } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title={'تقديم ' + p.code + ' إلى ' + p.authority} onClose={onClose}
      footer={<><button className="btn primary" onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="تاريخ التقديم"><input className="input" type="date" value={d} onChange={(e) => setD(e.target.value)} /></Field>
        <Field label="رقم المعاملة"><input className="input" value={ref} onChange={(e) => setRef(e.target.value)} /></Field>
      </div>
    </Modal>
  )
}

function DecideModal({ p, onClose, onSaved }: { p: Permit; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({ decision: 'approved' as 'approved' | 'rejected', decidedOn: today(), expiresOn: '', refNo: p.refNo ?? '', note: '' })
  const set = <K extends keyof typeof f>(k: K, v: (typeof f)[K]) => setF((o) => ({ ...o, [k]: v }))
  const [err, setErr] = useState<string | null>(null)
  const ok = f.decision === 'approved'
  const save = async () => {
    try {
      await post('/pm/permits/' + p.id + '/decide', { decision: f.decision, decidedOn: f.decidedOn, expiresOn: ok ? nul(f.expiresOn) : null, refNo: nul(f.refNo), note: nul(f.note) })
      toast('سُجّل القرار'); onSaved()
    } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title={'قرار ' + p.authority + ' على ' + p.code} onClose={onClose}
      footer={<><button className="btn primary" onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="row" style={{ gap: 6 }}>
        <button className={'btn sm' + (ok ? ' primary' : '')} onClick={() => set('decision', 'approved')}>موافقة</button>
        <button className={'btn sm' + (!ok ? ' primary' : '')} onClick={() => set('decision', 'rejected')}>رفض</button>
      </div>
      <div className="form">
        <Field label="تاريخ القرار"><input className="input" type="date" value={f.decidedOn} onChange={(e) => set('decidedOn', e.target.value)} /></Field>
        {ok && <Field label="تنتهي في"><input className="input" type="date" value={f.expiresOn} onChange={(e) => set('expiresOn', e.target.value)} /></Field>}
        {ok && <Field label="رقم الرخصة"><input className="input" value={f.refNo} onChange={(e) => set('refNo', e.target.value)} /></Field>}
        <Field label={ok ? 'ملاحظات وشروط' : 'سبب الرفض'} wide><textarea className="input" value={f.note} onChange={(e) => set('note', e.target.value)} placeholder={ok ? 'شروط الموافقة إن وُجدت' : 'كما ورد من الجهة'} /></Field>
      </div>
    </Modal>
  )
}

function Kpis({ s }: { s: Summary }) {
  return (
    <div className="pm-kpis">
      <Kpi k="سارية" v={s.valid} tone="good" />
      <Kpi k="قيد الإنجاز" v={s.pending} h={s.late ? s.late + ' فات موعد الحاجة إليها' : 'تحضير أو بانتظار القرار'} tone={s.late ? 'bad' : ''} />
      <Kpi k="تنتهي قريباً" v={s.soon} h={'خلال ' + SOON + ' يوماً بلا تجديد'} tone={s.soon ? 'warn' : ''} />
      <Kpi k="منتهية بلا تجديد" v={s.expired} tone={s.expired ? 'bad' : ''} />
      <Kpi k="الرسوم" v={money(s.fees, false)} h={s.rejected ? s.rejected + ' مرفوضة' : undefined} />
    </div>
  )
}

function Rows({ list, withProject, act }: { list: Permit[]; withProject?: boolean; act?: (p: Permit, k: 'submit' | 'decide' | 'renew' | 'void') => void }) {
  return (
    <div className="card table-wrap" style={{ padding: 0 }}>
      <table className="table">
        <thead><tr><th>الرقم</th>{withProject && <th>المشروع</th>}<th>الرخصة</th><th>الجهة</th><th>الحالة</th><th>التواريخ</th><th>الرسوم</th>{act && <th />}</tr></thead>
        <tbody>{list.map((p) => {
          const st = state(p)
          return (
            <tr key={p.id} style={{ opacity: p.voidedAt ? 0.5 : 1 }}>
              <td style={{ whiteSpace: 'nowrap' }}><b>{p.code}</b>{p.refNo && <div className="hint">{p.refNo}</div>}</td>
              {withProject && <td>{p.projectName}</td>}
              <td>
                {p.title} <span className="hint">· {KIND[p.kind]}</span>
                {p.renewsCode && <div className="hint">تجديد لـ {p.renewsCode}</div>}
                {p.renewedBy && <div className="hint">جُدّدت بـ {p.renewedBy}</div>}
                {p.note && <div className="hint" style={{ whiteSpace: 'pre-line' }}>{p.note}</div>}
              </td>
              <td>{p.authority}</td>
              <td><Badge tone={st.tone}>{st.label}</Badge>{st.hint && <div className="hint">{st.hint}</div>}</td>
              <td className="hint" style={{ whiteSpace: 'nowrap' }}>
                {p.neededBy && <div>مطلوبة قبل {fmtDate(p.neededBy)}</div>}
                {p.submittedOn && <div>قُدّمت {fmtDate(p.submittedOn)}</div>}
                {p.decidedOn && <div>القرار {fmtDate(p.decidedOn)}</div>}
                {p.expiresOn && <div>تنتهي {fmtDate(p.expiresOn)}</div>}
              </td>
              <td>{p.fee == null ? '—' : money(p.fee, false)}</td>
              {act && <td>{!p.voidedAt && <div className="row" style={{ gap: 4 }}>
                {p.status === 'preparing' && <button className="btn sm" onClick={() => act(p, 'submit')}>تقديم</button>}
                {p.status === 'submitted' && <button className="btn sm" onClick={() => act(p, 'decide')}>القرار</button>}
                {p.status === 'approved' && !p.renewedBy && <button className="btn sm" onClick={() => act(p, 'renew')}>تجديد</button>}
                <button className="btn sm ghost" onClick={() => act(p, 'void')}>إلغاء</button>
              </div>}</td>}
            </tr>
          )
        })}</tbody>
      </table>
    </div>
  )
}

/** تبويب «الرخص» بالمشروع. */
export function PermitsSheet({ x, reload }: { x: Detail; reload: () => void }) {
  const pid = x.project.id
  const d = useLoad(() => api<Data>('/pm/projects/' + pid + '/permits'), [pid])
  const [showVoid, setShowVoid] = useState(false)
  const [modal, setModal] = useState<{ k: 'new' | 'submit' | 'decide' | 'renew'; p?: Permit } | null>(null)
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const { permits, summary } = d.data
  const done = () => { setModal(null); d.reload(); reload() }
  const rows = permits.filter((p) => showVoid || !p.voidedAt)
  const act = async (p: Permit, k: 'submit' | 'decide' | 'renew' | 'void') => {
    if (k !== 'void') { setModal({ k, p }); return }
    const r = await askText('إلغاء ' + p.code + ' — السبب؟')
    if (!r) return
    try { await post('/pm/permits/' + p.id + '/void', { reason: r }); toast('أُلغيت'); done() } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <div className="stack">
      <Kpis s={summary} />
      <div className="spread">
        <label className="row" style={{ gap: 6 }}><input type="checkbox" checked={showVoid} onChange={(e) => setShowVoid(e.target.checked)} /> أظهر الملغاة</label>
        <button className="btn sm primary" onClick={() => setModal({ k: 'new' })}>＋ رخصة أو موافقة</button>
      </div>
      {rows.length === 0 ? <Empty icon="📜" title="لا توجد رخص مسجلة" reason="سجّل كل رخصة أو موافقة يحتاجها المشروع من الجهات الرسمية، وموعد الحاجة إليها، ثم تقديمها وقرار الجهة وتاريخ انتهائها." />
        : <Rows list={rows} act={act} />}
      {modal?.k === 'new' && <PermitModal pid={pid} onClose={() => setModal(null)} onSaved={done} />}
      {modal?.k === 'renew' && modal.p && <PermitModal pid={pid} renews={modal.p} onClose={() => setModal(null)} onSaved={done} />}
      {modal?.k === 'submit' && modal.p && <SubmitModal p={modal.p} onClose={() => setModal(null)} onSaved={done} />}
      {modal?.k === 'decide' && modal.p && <DecideModal p={modal.p} onClose={() => setModal(null)} onSaved={done} />}
    </div>
  )
}

/** صفحة «الرخص» لكل المشاريع: ما يحتاج متابعة أولاً. */
export function PermitsPage({ onOpen }: { onOpen: (id: string) => void }) {
  const d = useLoad(() => api<Data>('/pm/permits'), [])
  const [all, setAll] = useState(false)
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const { permits, summary } = d.data
  const attention = (p: Permit) => p.neededLate || p.status === 'preparing' || p.status === 'submitted'
    || (p.status === 'approved' && p.daysLeft != null && p.daysLeft <= SOON && !p.renewedApproved)
  const rows = all ? permits : permits.filter(attention)
  return (
    <div className="edx stack">
      <PageHead title="الرخص والموافقات الرسمية" sub="رخص كل المشاريع: ما فات موعده أولاً ثم الأقرب انتهاءً — افتح المشروع لتسجيل رخصة من تبويب «الرخص»" />
      <Kpis s={summary} />
      <label className="row" style={{ gap: 6 }}><input type="checkbox" checked={all} onChange={(e) => setAll(e.target.checked)} /> أظهر كل الرخص، وليس ما يحتاج متابعة فقط</label>
      {rows.length === 0 ? <Empty icon="📜" title={all ? 'لا توجد رخص مسجلة' : 'لا شيء يحتاج متابعة'} reason="الرخص تُسجَّل من تبويب «الرخص» داخل كل مشروع." /> : (
        <>
          <Rows list={rows} withProject />
          <div className="row" style={{ gap: 6, flexWrap: 'wrap' }}>
            {[...new Map(rows.map((p) => [p.projectId, p.projectName])).entries()].map(([id, name]) => (
              <button key={id} className="btn sm" onClick={() => onOpen(id)}>افتح {name}</button>
            ))}
          </div>
        </>
      )}
    </div>
  )
}
