import { Fragment, useState } from 'react'
import { Badge, Empty, ErrorBox, Field, Kpi, Loading, Modal } from '../kit'
import { api, askText, errMsg, fmtDate, post, toast, today, useLoad, type Tone } from '../kitlib'
import type { Detail } from './types'

// ═══ 📐 سجل المخططات ومراجعاتها وكتب الإرسال (الموجة الثانية ٣٠) ═══
// كل مخطط تنفيذي برقمه واختصاصه، ومراجعاته (A، B، C…) والأحدث هي المعتمدة بالموقع. كتاب الإرسال
// يجمع أحدث المراجعات لجهة واحدة ويُسجَّل استلامه. القواعد كلها بالخادم.

type Rev = {
  id: string; drawingId: string; rev: string; ord: number; purpose: string; issuedOn: string; note: string | null
  createdByName: string; voidedAt: string | null; voidReason: string | null; sent: number; latest: boolean
}
type Drawing = {
  id: string; number: string; discipline: string; title: string; scale: string | null; createdByName: string
  retiredAt: string | null; retireReason: string | null; revs: Rev[]; latest: Rev | null
}
type Item = { revisionId: string; drawingId: string; number: string; title: string; rev: string; copies: number; revVoided: boolean; superseded: boolean }
type Transmittal = {
  id: string; code: string; recipient: string; purpose: string; sentOn: string; note: string | null; ackOn: string | null; ackBy: string | null
  waitDays: number | null; createdByName: string; voidedAt: string | null; voidReason: string | null; items: Item[]
}
type Summary = { drawings: number; noRev: number; construction: number; unsent: number; transmittals: number; unacked: number; stale: number }
type Data = { drawings: Drawing[]; transmittals: Transmittal[]; summary: Summary }

const DISC: Record<string, string> = {
  architectural: 'معماري', structural: 'إنشائي', electrical: 'كهربائي', mechanical: 'ميكانيك وتكييف', plumbing: 'صحي',
  fire: 'إطفاء وإنذار حريق', low_current: 'تيار خفيف', solar: 'طاقة شمسية', civil: 'مدني وطرق', landscape: 'تنسيق خارجي',
  shop: 'مخطط ورشة', other: 'أخرى',
}
const PURPOSE: Record<string, string> = { review: 'للمراجعة', construction: 'للتنفيذ', as_built: 'كما نُفّذ', info: 'للعلم', tender: 'للمناقصة' }
const purposeTone = (p: string): Tone | '' => (p === 'construction' ? 'ok' : p === 'as_built' ? 'info' : p === 'review' ? 'warn' : '')
const nul = (s: string) => (s.trim() ? s.trim() : null)
const ACK_DAYS = 14

function RevFields({ f, set }: { f: { rev: string; purpose: string; issuedOn: string; note: string }; set: (k: 'rev' | 'purpose' | 'issuedOn' | 'note', v: string) => void }) {
  return (
    <>
      <Field label="رمز المراجعة"><input className="input" value={f.rev} onChange={(e) => set('rev', e.target.value)} placeholder="A أو 0" /></Field>
      <Field label="الغرض"><select className="input" value={f.purpose} onChange={(e) => set('purpose', e.target.value)}>{Object.entries(PURPOSE).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
      <Field label="تاريخ الإصدار"><input className="input" type="date" value={f.issuedOn} onChange={(e) => set('issuedOn', e.target.value)} /></Field>
      <Field label="وصف التغيير" wide><input className="input" value={f.note} onChange={(e) => set('note', e.target.value)} placeholder="ما الذي تغيّر في هذه المراجعة" /></Field>
    </>
  )
}

function DrawingModal({ pid, onClose, onSaved }: { pid: string; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({ number: '', discipline: 'architectural', title: '', scale: '', withRev: true, rev: 'A', purpose: 'construction', issuedOn: today(), note: '' })
  const set = (k: keyof typeof f, v: string | boolean) => setF((o) => ({ ...o, [k]: v }))
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    try {
      await post('/pm/projects/' + pid + '/drawings', {
        number: f.number, discipline: f.discipline, title: f.title, scale: nul(f.scale),
        first: f.withRev ? { rev: f.rev, purpose: f.purpose, issuedOn: f.issuedOn, note: nul(f.note) } : null,
      })
      toast('سُجّل المخطط'); onSaved()
    } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title="مخطط جديد" onClose={onClose}
      footer={<><button className="btn primary" onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="رقم المخطط"><input className="input" value={f.number} onChange={(e) => set('number', e.target.value)} placeholder="A-101" /></Field>
        <Field label="الاختصاص"><select className="input" value={f.discipline} onChange={(e) => set('discipline', e.target.value)}>{Object.entries(DISC).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <Field label="العنوان" wide><input className="input" value={f.title} onChange={(e) => set('title', e.target.value)} placeholder="المسقط الأرضي للطابق الأول" /></Field>
        <Field label="المقياس"><input className="input" value={f.scale} onChange={(e) => set('scale', e.target.value)} placeholder="1:100" /></Field>
        <Field label="المراجعة الأولى">
          <span className="row" style={{ gap: 6 }}><input type="checkbox" checked={f.withRev} onChange={(e) => set('withRev', e.target.checked)} /> صدرت</span>
        </Field>
        {f.withRev && <RevFields f={f} set={set} />}
      </div>
    </Modal>
  )
}

function RevModal({ d, onClose, onSaved }: { d: Drawing; onClose: () => void; onSaved: () => void }) {
  const next = d.latest ? (/^\d+$/.test(d.latest.rev) ? String(Number(d.latest.rev) + 1) : /^[A-Y]$/.test(d.latest.rev) ? String.fromCharCode(d.latest.rev.charCodeAt(0) + 1) : '') : 'A'
  const [f, setF] = useState({ rev: next, purpose: d.latest?.purpose ?? 'construction', issuedOn: today(), note: '' })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    try { await post('/pm/drawings/' + d.id + '/revisions', { ...f, note: nul(f.note) }); toast('صدرت المراجعة ' + f.rev.toUpperCase()); onSaved() } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title={'مراجعة جديدة: ' + d.number} onClose={onClose}
      footer={<><button className="btn primary" onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      {d.latest && <p className="hint">المراجعة الحالية {d.latest.rev} ({PURPOSE[d.latest.purpose]}) بتاريخ {fmtDate(d.latest.issuedOn)}.</p>}
      <div className="form"><RevFields f={f} set={set} /></div>
    </Modal>
  )
}

function TransmittalModal({ pid, drawings, onClose, onSaved }: { pid: string; drawings: Drawing[]; onClose: () => void; onSaved: () => void }) {
  const ready = drawings.filter((d) => !d.retiredAt && d.latest)
  const [f, setF] = useState({ recipient: '', purpose: 'construction', sentOn: today(), note: '' })
  const [pick, setPick] = useState<Record<string, number>>(() => Object.fromEntries(ready.filter((d) => d.latest && d.latest.sent === 0).map((d) => [d.latest!.id, 1])))
  const [err, setErr] = useState<string | null>(null)
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const toggle = (id: string) => setPick((p) => { const n = { ...p }; if (id in n) delete n[id]; else n[id] = 1; return n })
  const save = async () => {
    try {
      await post('/pm/projects/' + pid + '/transmittals', {
        ...f, note: nul(f.note), items: Object.entries(pick).map(([revisionId, copies]) => ({ revisionId, copies })),
      })
      toast('سُجّل كتاب الإرسال'); onSaved()
    } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title="كتاب إرسال مخططات" onClose={onClose}
      footer={<><button className="btn primary" onClick={save}>حفظ ({Object.keys(pick).length} مخطط)</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="إلى"><input className="input" value={f.recipient} onChange={(e) => set('recipient', e.target.value)} placeholder="المكتب الاستشاري، مهندس الموقع، مقاول الباطن…" /></Field>
        <Field label="الغرض"><select className="input" value={f.purpose} onChange={(e) => set('purpose', e.target.value)}>{Object.entries(PURPOSE).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <Field label="تاريخ الإرسال"><input className="input" type="date" value={f.sentOn} onChange={(e) => set('sentOn', e.target.value)} /></Field>
        <Field label="ملاحظات" wide><input className="input" value={f.note} onChange={(e) => set('note', e.target.value)} /></Field>
      </div>
      <p className="hint">تُرسل أحدث مراجعة لكل مخطط. المحدد مسبقاً هو ما لم يُرسل بعد.</p>
      {ready.length === 0 ? <Empty icon="📐" title="لا مراجعات صادرة" reason="سجّل مراجعة لمخطط أولاً." /> : (
        <div className="table-wrap" style={{ maxHeight: 320 }}>
          <table className="table">
            <thead><tr><th /><th>المخطط</th><th>المراجعة</th><th>النسخ</th></tr></thead>
            <tbody>{ready.map((d) => {
              const r = d.latest!
              const on = r.id in pick
              return (
                <tr key={d.id}>
                  <td><input type="checkbox" checked={on} onChange={() => toggle(r.id)} /></td>
                  <td><b>{d.number}</b> {d.title}{r.sent > 0 && <div className="hint">أُرسلت {r.sent} مرة</div>}</td>
                  <td>{r.rev} <span className="hint">· {PURPOSE[r.purpose]}</span></td>
                  <td>{on && <input className="input" type="number" min={1} max={100} style={{ width: 70 }} value={pick[r.id]} onChange={(e) => setPick((p) => ({ ...p, [r.id]: Number(e.target.value) || 1 }))} />}</td>
                </tr>
              )
            })}</tbody>
          </table>
        </div>
      )}
    </Modal>
  )
}

function AckModal({ t, onClose, onSaved }: { t: Transmittal; onClose: () => void; onSaved: () => void }) {
  const [on, setOn] = useState(today())
  const [by, setBy] = useState('')
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    try { await post('/pm/transmittals/' + t.id + '/ack', { ackOn: on, ackBy: nul(by) }); toast('سُجّل الاستلام'); onSaved() } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title={'استلام ' + t.code + ' من ' + t.recipient} onClose={onClose}
      footer={<><button className="btn primary" onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="تاريخ الاستلام"><input className="input" type="date" value={on} onChange={(e) => setOn(e.target.value)} /></Field>
        <Field label="المستلم"><input className="input" value={by} onChange={(e) => setBy(e.target.value)} placeholder="الاسم كما في التوقيع" /></Field>
      </div>
    </Modal>
  )
}

/** تبويب «المخططات» بالمشروع: السجل ومراجعاته وكتب الإرسال. */
export function DrawingsSheet({ x, reload }: { x: Detail; reload: () => void }) {
  const pid = x.project.id
  const d = useLoad(() => api<Data>('/pm/projects/' + pid + '/drawings'), [pid])
  const [showOld, setShowOld] = useState(false)
  const [open, setOpen] = useState<string | null>(null)
  const [disc, setDisc] = useState('')
  const [modal, setModal] = useState<{ k: 'new' | 'rev' | 'tr' | 'ack'; d?: Drawing; t?: Transmittal } | null>(null)
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const { drawings, transmittals, summary: s } = d.data
  const done = () => { setModal(null); d.reload(); reload() }
  const reasoned = async (url: string, q: string, ok: string) => {
    const why = await askText(q)
    if (!why) return
    try { await post(url, { reason: why }); toast(ok); done() } catch (e) { toast(errMsg(e), true) }
  }
  const discs = Array.from(new Set(drawings.filter((r) => !r.retiredAt).map((r) => r.discipline)))
  const rows = drawings.filter((r) => (showOld || !r.retiredAt) && (!disc || r.discipline === disc))
  const trs = transmittals.filter((t) => showOld || !t.voidedAt)
  return (
    <div className="stack">
      <div className="pm-kpis">
        <Kpi k="المخططات" v={s.drawings} h={s.noRev ? s.noRev + ' بلا مراجعة صادرة' : 'كلها لها مراجعة'} tone={s.noRev ? 'warn' : ''} />
        <Kpi k="معتمدة للتنفيذ" v={s.construction + ' من ' + s.drawings} tone={s.drawings && s.construction === s.drawings ? 'good' : ''} h="أحدث مراجعة للتنفيذ أو كما نُفّذ" />
        <Kpi k="أحدث مراجعة لم تُرسل" v={s.unsent} tone={s.unsent ? 'warn' : ''} />
        <Kpi k="كتب الإرسال" v={s.transmittals} h={s.unacked ? s.unacked + ' بلا استلام' : 'كلها مستلمة'} tone={s.unacked ? 'warn' : ''} />
      </div>
      {s.stale > 0 && <div className="pm-alert warn"><span>⚠</span><span>{s.stale} كتاب إرسال فيه مراجعة صدر بعدها ما هو أحدث. تأكد أن الجهة تعمل على المراجعة الأخيرة.</span></div>}

      <div className="spread">
        <div className="row" style={{ gap: 10 }}>
          <select className="input" style={{ width: 'auto' }} value={disc} onChange={(e) => setDisc(e.target.value)}>
            <option value="">كل الاختصاصات</option>
            {discs.map((k) => <option key={k} value={k}>{DISC[k]}</option>)}
          </select>
          <label className="row" style={{ gap: 6 }}><input type="checkbox" checked={showOld} onChange={(e) => setShowOld(e.target.checked)} /> أظهر المسحوب والملغى</label>
        </div>
        <div className="row" style={{ gap: 6 }}>
          <button className="btn sm" onClick={() => setModal({ k: 'tr' })}>كتاب إرسال</button>
          <button className="btn sm primary" onClick={() => setModal({ k: 'new' })}>＋ مخطط</button>
        </div>
      </div>

      {rows.length === 0 ? <Empty icon="📐" title="سجل المخططات فارغ" reason="سجّل كل مخطط تنفيذي برقمه ومراجعته، ثم أرسل أحدث المراجعات بكتاب إرسال وسجّل استلامها." /> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>الرقم</th><th>المخطط</th><th>المراجعة المعتمدة</th><th>الإرسال</th><th /></tr></thead>
            <tbody>{rows.map((r) => {
              const l = r.latest
              const isOpen = open === r.id
              return (
                <Fragment key={r.id}>
                  <tr style={{ opacity: r.retiredAt ? 0.55 : 1, cursor: 'pointer' }} onClick={() => setOpen(isOpen ? null : r.id)}>
                    <td style={{ whiteSpace: 'nowrap' }}><b>{r.number}</b><div className="hint">{DISC[r.discipline]}</div></td>
                    <td>{r.title}{r.scale && <span className="hint"> · {r.scale}</span>}{r.retiredAt && <div className="hint">مسحوب: {r.retireReason}</div>}</td>
                    <td style={{ whiteSpace: 'nowrap' }}>{l ? <><b>{l.rev}</b> <Badge tone={purposeTone(l.purpose)}>{PURPOSE[l.purpose]}</Badge><div className="hint">{fmtDate(l.issuedOn)} · {r.revs.filter((v) => !v.voidedAt).length} مراجعة</div></> : <Badge tone="warn">لم تصدر</Badge>}</td>
                    <td>{l && (l.sent ? <Badge tone="ok">أُرسلت</Badge> : <Badge tone="warn">لم تُرسل</Badge>)}</td>
                    <td onClick={(e) => e.stopPropagation()}>{!r.retiredAt && <div className="row" style={{ gap: 4 }}>
                      <button className="btn sm" onClick={() => setModal({ k: 'rev', d: r })}>مراجعة جديدة</button>
                      <button className="btn sm ghost" onClick={() => reasoned('/pm/drawings/' + r.id + '/retire', 'سحب ' + r.number + ' من السجل — السبب؟', 'سُحب المخطط')}>سحب</button>
                    </div>}</td>
                  </tr>
                  {isOpen && (
                    <tr><td colSpan={5} style={{ background: 'var(--cmd-surface)' }}>
                      {r.revs.length === 0 ? <span className="hint">لا مراجعات.</span> : (
                        <table className="table">
                          <tbody>{r.revs.filter((v) => showOld || !v.voidedAt).map((v) => (
                            <tr key={v.id} style={{ opacity: v.voidedAt ? 0.55 : 1 }}>
                              <td style={{ whiteSpace: 'nowrap' }}><b>{v.rev}</b>{v.latest && <> <Badge tone="ok">الأحدث</Badge></>}</td>
                              <td>{PURPOSE[v.purpose]} · {fmtDate(v.issuedOn)}{v.note && <div className="hint">{v.note}</div>}{v.voidedAt && <div className="hint">ملغاة: {v.voidReason}</div>}</td>
                              <td className="hint">{v.sent ? 'أُرسلت ' + v.sent + ' مرة' : 'لم تُرسل'} · {v.createdByName}</td>
                              <td>{!v.voidedAt && !v.sent && <button className="btn sm ghost" onClick={() => reasoned('/pm/drawing-revisions/' + v.id + '/void', 'إلغاء المراجعة ' + v.rev + ' من ' + r.number + ' — السبب؟', 'أُلغيت المراجعة')}>إلغاء</button>}</td>
                            </tr>
                          ))}</tbody>
                        </table>
                      )}
                    </td></tr>
                  )}
                </Fragment>
              )
            })}</tbody>
          </table>
        </div>
      )}

      <h3 style={{ margin: '8px 0 0' }}>كتب الإرسال</h3>
      {trs.length === 0 ? <p className="hint">لم يُرسل أي كتاب بعد.</p> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>الرقم</th><th>إلى</th><th>المخططات</th><th>الاستلام</th><th /></tr></thead>
            <tbody>{trs.map((t) => (
              <tr key={t.id} style={{ opacity: t.voidedAt ? 0.55 : 1 }}>
                <td style={{ whiteSpace: 'nowrap' }}><b>{t.code}</b><div className="hint">{fmtDate(t.sentOn)}</div></td>
                <td>{t.recipient} <span className="hint">· {PURPOSE[t.purpose]}</span>{t.note && <div className="hint">{t.note}</div>}{t.voidedAt && <div className="hint">ملغى: {t.voidReason}</div>}</td>
                <td>{t.items.map((it) => (
                  <div key={it.revisionId} className="hint" style={it.superseded ? { color: 'var(--cmd-crimson)' } : undefined}>
                    {it.number}/{it.rev}{it.copies > 1 ? ' × ' + it.copies : ''}{it.superseded ? ' (صدرت أحدث)' : ''}{it.revVoided ? ' (ملغاة)' : ''}
                  </div>
                ))}</td>
                <td style={{ whiteSpace: 'nowrap' }}>{t.voidedAt ? null : t.ackOn
                  ? <><Badge tone="ok">استُلم</Badge><div className="hint">{fmtDate(t.ackOn)}{t.ackBy ? ' · ' + t.ackBy : ''}</div></>
                  : <><Badge tone={(t.waitDays ?? 0) > ACK_DAYS ? 'danger' : 'warn'}>بانتظار الاستلام</Badge><div className="hint">منذ {t.waitDays} يوماً</div></>}</td>
                <td>{!t.voidedAt && <div className="row" style={{ gap: 4 }}>
                  {!t.ackOn && <button className="btn sm" onClick={() => setModal({ k: 'ack', t })}>استلام</button>}
                  <button className="btn sm ghost" onClick={() => reasoned('/pm/transmittals/' + t.id + '/void', 'إلغاء ' + t.code + ' — السبب؟', 'أُلغي الكتاب')}>إلغاء</button>
                </div>}</td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}

      {modal?.k === 'new' && <DrawingModal pid={pid} onClose={() => setModal(null)} onSaved={done} />}
      {modal?.k === 'rev' && modal.d && <RevModal d={modal.d} onClose={() => setModal(null)} onSaved={done} />}
      {modal?.k === 'tr' && <TransmittalModal pid={pid} drawings={drawings} onClose={() => setModal(null)} onSaved={done} />}
      {modal?.k === 'ack' && modal.t && <AckModal t={modal.t} onClose={() => setModal(null)} onSaved={done} />}
    </div>
  )
}
