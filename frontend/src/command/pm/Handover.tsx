import { useState } from 'react'
import { Badge, Empty, ErrorBox, Field, Kpi, Loading, Modal } from '../kit'
import { api, askText, errMsg, fmtDate, post, toast, today, useLoad, type Tone } from '../kitlib'
import type { Detail } from './types'

// ═══ 📦 ملف التسليم والضمانات (الموجة الثانية ٢٤) ═══
// كل ما يُسلَّم للزبون مع المشروع: بالانتظار ← استُلم من المورد أو المقاول ← سُلّم للزبون، أو أُعفي باتفاق.
// ضمانات المصنّع بأرقامها التسلسلية وفترتها. القواعد كلها بالخادم.

type Doc = {
  id: string; code: string; kind: string; title: string; required: boolean; source: string | null
  status: 'pending' | 'received' | 'delivered' | 'waived'; receivedOn: string | null; deliveredOn: string | null; deliveredTo: string | null
  waiveNote: string | null; serials: string | null; warrantyFrom: string | null; warrantyUntil: string | null; warrantyLeft: number | null
  note: string | null; createdByName: string; voidedAt: string | null; voidReason: string | null
}
type Summary = { required: number; delivered: number; received: number; pending: number; waived: number; warranties: number; warrantySoon: number }
type Data = { docs: Doc[]; summary: Summary; handoverDate: string | null }

const KIND: Record<string, string> = {
  as_built: 'مخططات كما نُفذت', om_manual: 'دليل تشغيل وصيانة', test_report: 'تقرير فحص', warranty: 'ضمان مصنّع', certificate: 'شهادة',
  training: 'تدريب', keys: 'مفاتيح', spares: 'مواد احتياطية', other: 'أخرى',
}
const nul = (s: string) => (s.trim() ? s.trim() : null)
const SOON = 60

function state(d: Doc): { label: string; tone: Tone | '' } {
  if (d.voidedAt) return { label: 'ملغى', tone: '' }
  return {
    pending: { label: 'بالانتظار', tone: 'warn' as const },
    received: { label: 'عندنا، لم يُسلَّم', tone: 'info' as const },
    delivered: { label: 'سُلّم للزبون', tone: 'ok' as const },
    waived: { label: 'معفى', tone: '' as const },
  }[d.status]
}

function warrantyHint(d: Doc) {
  if (d.warrantyLeft == null) return null
  if (d.warrantyLeft < 0) return <span className="hint">الضمان انتهى {fmtDate(d.warrantyUntil)}</span>
  return <span className="hint" style={d.warrantyLeft <= SOON ? { color: '#e0245e' } : undefined}>الضمان حتى {fmtDate(d.warrantyUntil)} · باقٍ {d.warrantyLeft} يوماً</span>
}

function DocModal({ pid, onClose, onSaved }: { pid: string; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({ kind: 'as_built', title: '', required: true, source: '', serials: '', warrantyFrom: '', warrantyUntil: '', note: '' })
  const set = <K extends keyof typeof f>(k: K, v: (typeof f)[K]) => setF((o) => ({ ...o, [k]: v }))
  const [err, setErr] = useState<string | null>(null)
  const w = f.kind === 'warranty'
  const save = async () => {
    try {
      await post('/pm/projects/' + pid + '/handover-docs', {
        kind: f.kind, title: f.title, required: f.required, source: nul(f.source), serials: w ? nul(f.serials) : null,
        warrantyFrom: w ? nul(f.warrantyFrom) : null, warrantyUntil: w ? nul(f.warrantyUntil) : null, note: nul(f.note),
      })
      toast('أُضيف البند'); onSaved()
    } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title="بند بملف التسليم" onClose={onClose}
      footer={<><button className="btn primary" onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => set('kind', e.target.value)}>{Object.entries(KIND).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <Field label="الوصف" wide><input className="input" value={f.title} onChange={(e) => set('title', e.target.value)} placeholder="ما الذي يُسلَّم" /></Field>
        <Field label="من يسلّمه لنا"><input className="input" value={f.source} onChange={(e) => set('source', e.target.value)} placeholder="المورد أو المقاول، أو فريقنا" /></Field>
        <Field label="مطلوب للتسليم">
          <span className="row" style={{ gap: 6 }}><input type="checkbox" checked={f.required} onChange={(e) => set('required', e.target.checked)} /> نعم</span>
        </Field>
        {w && <Field label="الأرقام التسلسلية" wide><textarea className="input" value={f.serials} onChange={(e) => set('serials', e.target.value)} placeholder="رقم لكل قطعة" /></Field>}
        {w && <Field label="بداية الضمان"><input className="input" type="date" value={f.warrantyFrom} onChange={(e) => set('warrantyFrom', e.target.value)} /></Field>}
        {w && <Field label="نهاية الضمان"><input className="input" type="date" value={f.warrantyUntil} onChange={(e) => set('warrantyUntil', e.target.value)} /></Field>}
        <Field label="ملاحظات" wide><textarea className="input" value={f.note} onChange={(e) => set('note', e.target.value)} /></Field>
      </div>
    </Modal>
  )
}

function ReceiveModal({ d, onClose, onSaved }: { d: Doc; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({ receivedOn: today(), source: d.source ?? '', serials: d.serials ?? '', warrantyFrom: d.warrantyFrom ?? '', warrantyUntil: d.warrantyUntil ?? '' })
  const set = <K extends keyof typeof f>(k: K, v: (typeof f)[K]) => setF((o) => ({ ...o, [k]: v }))
  const [err, setErr] = useState<string | null>(null)
  const w = d.kind === 'warranty'
  const save = async () => {
    try {
      await post('/pm/handover-docs/' + d.id + '/receive', {
        receivedOn: f.receivedOn, source: nul(f.source), serials: w ? nul(f.serials) : null,
        warrantyFrom: w ? nul(f.warrantyFrom) : null, warrantyUntil: w ? nul(f.warrantyUntil) : null,
      })
      toast('سُجّل الاستلام'); onSaved()
    } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title={'استلام ' + d.code + ': ' + d.title} onClose={onClose}
      footer={<><button className="btn primary" onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="تاريخ الاستلام"><input className="input" type="date" value={f.receivedOn} onChange={(e) => set('receivedOn', e.target.value)} /></Field>
        <Field label="من سلّمه لنا"><input className="input" value={f.source} onChange={(e) => set('source', e.target.value)} /></Field>
        {w && <Field label="الأرقام التسلسلية" wide><textarea className="input" value={f.serials} onChange={(e) => set('serials', e.target.value)} placeholder="رقم لكل قطعة" /></Field>}
        {w && <Field label="بداية الضمان"><input className="input" type="date" value={f.warrantyFrom} onChange={(e) => set('warrantyFrom', e.target.value)} /></Field>}
        {w && <Field label="نهاية الضمان"><input className="input" type="date" value={f.warrantyUntil} onChange={(e) => set('warrantyUntil', e.target.value)} /></Field>}
      </div>
    </Modal>
  )
}

function DeliverModal({ d, onClose, onSaved }: { d: Doc; onClose: () => void; onSaved: () => void }) {
  const [on, setOn] = useState(today())
  const [to, setTo] = useState('')
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    try { await post('/pm/handover-docs/' + d.id + '/deliver', { deliveredOn: on, deliveredTo: to }); toast('سُجّل التسليم'); onSaved() } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title={'تسليم ' + d.code + ' للزبون'} onClose={onClose}
      footer={<><button className="btn primary" onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="تاريخ التسليم"><input className="input" type="date" value={on} onChange={(e) => setOn(e.target.value)} /></Field>
        <Field label="المستلم من جهة الزبون"><input className="input" value={to} onChange={(e) => setTo(e.target.value)} placeholder="الاسم والصفة" /></Field>
      </div>
    </Modal>
  )
}

/** تبويب «ملف التسليم» بالمشروع. */
export function HandoverSheet({ x, reload }: { x: Detail; reload: () => void }) {
  const pid = x.project.id
  const d = useLoad(() => api<Data>('/pm/projects/' + pid + '/handover-docs'), [pid])
  const [showVoid, setShowVoid] = useState(false)
  const [modal, setModal] = useState<{ k: 'new' | 'receive' | 'deliver'; d?: Doc } | null>(null)
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const { docs, summary: s, handoverDate } = d.data
  const done = () => { setModal(null); d.reload(); reload() }
  const rows = docs.filter((r) => showVoid || !r.voidedAt)
  const starter = async () => {
    try { const r = await post<{ added: number }>('/pm/projects/' + pid + '/handover-docs/starter', {}); toast('أُضيف ' + r.added + ' بنداً'); done() } catch (e) { toast(errMsg(e), true) }
  }
  const reasoned = async (r: Doc, what: 'waive' | 'void') => {
    const why = await askText((what === 'waive' ? 'إعفاء ' : 'إلغاء ') + r.code + ' — السبب؟')
    if (!why) return
    try { await post('/pm/handover-docs/' + r.id + '/' + what, { reason: why }); toast(what === 'waive' ? 'أُعفي' : 'أُلغي'); done() } catch (e) { toast(errMsg(e), true) }
  }
  const left = s.required - s.delivered
  return (
    <div className="stack">
      <div className="pm-kpis">
        <Kpi k="سُلّم للزبون" v={s.delivered + ' من ' + s.required} tone={s.required && !left ? 'good' : ''} h={s.waived ? s.waived + ' معفى باتفاق' : 'البنود المطلوبة'} />
        <Kpi k="عندنا ولم يُسلَّم" v={s.received} />
        <Kpi k="بانتظار المورد أو المقاول" v={s.pending} tone={handoverDate && s.pending ? 'bad' : s.pending ? 'warn' : ''} />
        <Kpi k="ضمانات مصنّع سارية" v={s.warranties} h={s.warrantySoon ? s.warrantySoon + ' تنتهي خلال ' + SOON + ' يوماً' : undefined} tone={s.warrantySoon ? 'warn' : ''} />
      </div>
      {handoverDate && left > 0 && <div className="pm-alert warn"><span>⚠</span><span>المشروع سُلّم في {fmtDate(handoverDate)} و{left} من البنود المطلوبة لم تصل الزبون بعد.</span></div>}
      <div className="spread">
        <label className="row" style={{ gap: 6 }}><input type="checkbox" checked={showVoid} onChange={(e) => setShowVoid(e.target.checked)} /> أظهر الملغى</label>
        <div className="row" style={{ gap: 6 }}>
          <button className="btn sm" onClick={starter}>أضف القائمة المعتادة</button>
          <button className="btn sm primary" onClick={() => setModal({ k: 'new' })}>＋ بند</button>
        </div>
      </div>
      {rows.length === 0 ? <Empty icon="📦" title="ملف التسليم فارغ" reason="أضف القائمة المعتادة لنوع المشروع (المخططات كما نُفذت، أدلة التشغيل، تقارير الفحص، ضمانات المصنّع…) ثم سجّل استلام كل بند وتسليمه للزبون." /> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>الرقم</th><th>البند</th><th>الحالة</th><th>الاستلام والتسليم</th><th /></tr></thead>
            <tbody>{rows.map((r) => {
              const st = state(r)
              const open = !r.voidedAt && (r.status === 'pending' || r.status === 'received')
              return (
                <tr key={r.id} style={{ opacity: r.voidedAt || r.status === 'waived' ? 0.55 : 1 }}>
                  <td style={{ whiteSpace: 'nowrap' }}><b>{r.code}</b>{!r.required && <div className="hint">اختياري</div>}</td>
                  <td>
                    {r.title} <span className="hint">· {KIND[r.kind]}</span>
                    {r.source && <div className="hint">من {r.source}</div>}
                    {r.serials && <div className="hint" style={{ whiteSpace: 'pre-line' }}>الأرقام: {r.serials}</div>}
                    {warrantyHint(r) && <div>{warrantyHint(r)}</div>}
                    {r.note && <div className="hint">{r.note}</div>}
                    {r.voidedAt && <div className="hint">ملغى: {r.voidReason}</div>}
                  </td>
                  <td style={{ minWidth: 120 }}><Badge tone={st.tone}>{st.label}</Badge>{r.waiveNote && <div className="hint">{r.waiveNote}</div>}</td>
                  <td className="hint" style={{ whiteSpace: 'nowrap' }}>
                    {r.receivedOn && <div>استُلم {fmtDate(r.receivedOn)}</div>}
                    {r.deliveredOn && <div>سُلّم {fmtDate(r.deliveredOn)} إلى {r.deliveredTo}</div>}
                  </td>
                  <td>{!r.voidedAt && <div className="row" style={{ gap: 4 }}>
                    {r.status === 'pending' && <button className="btn sm" onClick={() => setModal({ k: 'receive', d: r })}>استلام</button>}
                    {open && <button className="btn sm" onClick={() => setModal({ k: 'deliver', d: r })}>تسليم</button>}
                    {open && <button className="btn sm ghost" onClick={() => reasoned(r, 'waive')}>إعفاء</button>}
                    <button className="btn sm ghost" onClick={() => reasoned(r, 'void')}>إلغاء</button>
                  </div>}</td>
                </tr>
              )
            })}</tbody>
          </table>
        </div>
      )}
      {modal?.k === 'new' && <DocModal pid={pid} onClose={() => setModal(null)} onSaved={done} />}
      {modal?.k === 'receive' && modal.d && <ReceiveModal d={modal.d} onClose={() => setModal(null)} onSaved={done} />}
      {modal?.k === 'deliver' && modal.d && <DeliverModal d={modal.d} onClose={() => setModal(null)} onSaved={done} />}
    </div>
  )
}
