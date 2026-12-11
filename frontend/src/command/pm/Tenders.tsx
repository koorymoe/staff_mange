import { useState } from 'react'
import { Badge, Empty, ErrorBox, Field, Kpi, Loading, Modal, PageHead } from '../kit'
import { api, askText, errMsg, fmtDate, fmtDateTime, money, pct, post, put, toast, today, useLoad } from '../kitlib'
import { STATUS, type Detail } from './types'

// ═══ 📨 المناقصات والتسعير (الموجة الثانية ١٩) ═══
// مناقصة لكل مشروع: بياناتها ومواعيدها ← قرار الدخول ← التقديم بسعر (مع لقطة من جدول الكميات)
// ← أسعار المنافسين من محضر الفتح ← النتيجة. القواعد كلها بالخادم.

export type Tender = {
  id: string; projectId: string; projectCode: string; projectName: string; projectStatus: string; clientName: string
  reference: string | null; issuer: string; method: string; issuedDate: string | null; questionsDeadline: string | null; siteVisitDate: string | null
  submissionDeadline: string; daysLeft: number; bidBond: number; validityDays: number | null; note: string | null
  decision: 'pending' | 'go' | 'no_go'; decisionNote: string | null; decidedByName: string | null; decidedAt: string | null
  submittedAt: string | null; submittedByName: string | null; submittedPrice: number | null; boqCost: number | null; boqPrice: number | null
  outcome: 'pending' | 'won' | 'lost' | 'cancelled' | 'withdrawn'; outcomeDate: string | null; outcomeNote: string | null; winnerName: string | null; winnerPrice: number | null
  bids: number; lowestBid: number | null; rank: number | null
}
type Bid = { id: string; bidder: string; price: number; note: string | null; createdByName: string }
type TenderDetail = { tender: Tender | null; bids: Bid[]; boq: { items: number; cost: number; price: number }; bondsGiven: number; project: { status: string; contractValue: number } }
type Stats = { open: number; dueSoon: number; overdue: number; awaiting: number; won: number; lost: number; wonValue: number; avgGap: number | null }

const METHOD: Record<string, string> = { public: 'مناقصة عامة', limited: 'مناقصة محدودة', direct: 'دعوة مباشرة', private: 'عرض لجهة خاصة' }
const OUTCOME: Record<string, string> = { pending: 'بانتظار النتيجة', won: 'فوز', lost: 'خسارة', cancelled: 'ألغتها الجهة', withdrawn: 'انسحبنا' }
const num = (s: string) => Number(s.replace(/,/g, '')) || 0
const nul = (s: string) => (s.trim() ? s.trim() : null)

/** مرحلة المناقصة بكلمة ولون. */
function stage(t: Tender): { label: string; tone: 'ok' | 'danger' | 'warn' | 'info' | '' } {
  if (t.outcome === 'won') return { label: 'فزنا', tone: 'ok' }
  if (t.outcome === 'lost') return { label: 'خسرنا', tone: 'danger' }
  if (t.outcome !== 'pending') return { label: OUTCOME[t.outcome], tone: '' }
  if (t.decision === 'no_go') return { label: 'لم ندخل', tone: '' }
  if (t.submittedAt) return { label: 'مقدَّم — ننتظر النتيجة', tone: 'info' }
  if (t.daysLeft < 0) return { label: 'فات الموعد', tone: 'danger' }
  if (t.decision === 'pending') return { label: 'بانتظار قرار الدخول', tone: 'warn' }
  return { label: 'قيد التسعير', tone: 'warn' }
}

function deadline(t: Tender) {
  if (t.submittedAt || t.outcome !== 'pending' || t.decision === 'no_go') return fmtDate(t.submissionDeadline)
  const tone = t.daysLeft < 0 || t.daysLeft <= 3 ? '#e0245e' : t.daysLeft <= 7 ? '#f472b6' : undefined
  return <>{fmtDate(t.submissionDeadline)}<div style={{ fontSize: 12, color: tone }}>{t.daysLeft < 0 ? 'فات منذ ' + -t.daysLeft + ' يوم' : t.daysLeft === 0 ? 'اليوم' : 'بعد ' + t.daysLeft + ' يوم'}</div></>
}

/** صفحة «المناقصات» تحت المشاريع: كل العطاءات بمواعيدها ونتائجها. */
export function TendersPage({ onOpen }: { onOpen: (id: string) => void }) {
  const d = useLoad(() => api<{ tenders: Tender[]; stats: Stats }>('/pm/tenders'), [])
  const [all, setAll] = useState(false)
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const { tenders, stats } = d.data
  const live = (t: Tender) => t.outcome === 'pending' && t.decision !== 'no_go'
  const rows = all ? tenders : tenders.filter(live)
  return (
    <div className="edx stack">
      <PageHead title="المناقصات" sub="كل عطاء بموعده وقراره وسعره ونتيجته — افتح المشروع لتسجيل المناقصة من تبويب «المناقصة»" />
      <div className="pm-kpis">
        <Kpi k="مفتوحة" v={stats.open} h={stats.awaiting + ' مقدَّمة تنتظر النتيجة'} />
        <Kpi k="موعدها خلال أسبوع" v={stats.dueSoon} h={stats.overdue ? stats.overdue + ' فات موعدها بلا تقديم' : 'لم تُقدَّم بعد'} tone={stats.dueSoon || stats.overdue ? 'warn' : ''} />
        <Kpi k="نسبة الفوز" v={stats.won + stats.lost ? pct(stats.won / (stats.won + stats.lost)) : '—'} h={stats.won + ' فوز · ' + stats.lost + ' خسارة'} />
        <Kpi k="قيمة ما فزنا به" v={money(stats.wonValue, false)} tone="good" />
        <Kpi k="فرقنا عن الفائز" v={stats.avgGap == null ? '—' : '+' + pct(stats.avgGap, 1)} h="متوسط الخسارات: كم كان سعرنا أعلى" />
      </div>
      <label className="row" style={{ gap: 6 }}><input type="checkbox" checked={all} onChange={(e) => setAll(e.target.checked)} /> أظهر المحسومة والتي لم ندخلها</label>
      {rows.length === 0 ? <Empty icon="📨" title={all ? 'لا توجد مناقصات' : 'لا توجد مناقصات مفتوحة'} reason="افتح مشروعاً بحالة «مناقصة» أو «فرصة» وسجّل بيانات المناقصة من تبويب «المناقصة»." /> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>المشروع</th><th>الجهة</th><th>موعد التقديم</th><th>المرحلة</th><th>سعرنا</th><th>المنافسون</th><th /></tr></thead>
            <tbody>{rows.map((t) => {
              const st = stage(t)
              return (
                <tr key={t.id}>
                  <td><b>{t.projectCode}</b> {t.projectName}<div className="hint">{t.clientName}</div></td>
                  <td>{t.issuer}<div className="hint">{METHOD[t.method]}{t.reference && ' · ' + t.reference}</div></td>
                  <td>{deadline(t)}</td>
                  <td><Badge tone={st.tone}>{st.label}</Badge>{t.outcome === 'lost' && t.winnerName && <div className="hint">الفائز {t.winnerName}</div>}</td>
                  <td>{money(t.submittedPrice)}</td>
                  <td>{t.bids ? <>{t.bids} منافس<div className="hint">ترتيبنا {t.rank} · الأقل {money(t.lowestBid, false)}</div></> : '—'}</td>
                  <td><button className="btn sm" onClick={() => onOpen(t.projectId)}>فتح</button></td>
                </tr>
              )
            })}</tbody>
          </table>
        </div>
      )}
    </div>
  )
}

function TenderModal({ pid, t, onClose, onSaved }: { pid: string; t: Tender | null; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({
    reference: t?.reference ?? '', issuer: t?.issuer ?? '', method: t?.method ?? 'public', issuedDate: t?.issuedDate ?? '', questionsDeadline: t?.questionsDeadline ?? '',
    siteVisitDate: t?.siteVisitDate ?? '', submissionDeadline: t?.submissionDeadline ?? '', bidBond: t ? String(t.bidBond) : '', validityDays: t?.validityDays ? String(t.validityDays) : '', note: t?.note ?? '',
  })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    setBusy(true); setErr(null)
    try {
      await put('/pm/projects/' + pid + '/tender', {
        reference: nul(f.reference), issuer: f.issuer, method: f.method, issuedDate: nul(f.issuedDate), questionsDeadline: nul(f.questionsDeadline), siteVisitDate: nul(f.siteVisitDate),
        submissionDeadline: f.submissionDeadline, bidBond: num(f.bidBond), validityDays: f.validityDays ? num(f.validityDays) : null, note: nul(f.note),
      })
      toast('حُفظت المناقصة'); onSaved()
    } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  return (
    <Modal title={t ? 'تعديل بيانات المناقصة' : 'تسجيل مناقصة'} onClose={onClose}
      footer={<><button className="btn primary" disabled={busy} onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="الجهة صاحبة المناقصة"><input className="input" value={f.issuer} onChange={(e) => set('issuer', e.target.value)} placeholder="مديرية، دائرة، شركة…" /></Field>
        <Field label="طريقة التعاقد"><select className="input" value={f.method} onChange={(e) => set('method', e.target.value)}>{Object.entries(METHOD).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <Field label="رقم المناقصة"><input className="input" value={f.reference} onChange={(e) => set('reference', e.target.value)} /></Field>
        <Field label="تاريخ الإعلان"><input className="input" type="date" value={f.issuedDate} onChange={(e) => set('issuedDate', e.target.value)} /></Field>
        <Field label="آخر موعد للاستفسارات"><input className="input" type="date" value={f.questionsDeadline} onChange={(e) => set('questionsDeadline', e.target.value)} /></Field>
        <Field label="زيارة الموقع"><input className="input" type="date" value={f.siteVisitDate} onChange={(e) => set('siteVisitDate', e.target.value)} /></Field>
        <Field label="موعد التقديم"><input className="input" type="date" value={f.submissionDeadline} onChange={(e) => set('submissionDeadline', e.target.value)} /></Field>
        <Field label="التأمينات الأولية المطلوبة (د.ع)"><input className="input" inputMode="numeric" value={f.bidBond} onChange={(e) => set('bidBond', e.target.value)} /></Field>
        <Field label="نفاذية العطاء (يوم)"><input className="input" inputMode="numeric" value={f.validityDays} onChange={(e) => set('validityDays', e.target.value)} /></Field>
        <Field label="ملاحظة" wide><textarea className="input" value={f.note} onChange={(e) => set('note', e.target.value)} /></Field>
      </div>
    </Modal>
  )
}

function OutcomeModal({ pid, t, lowest, onClose, onSaved }: { pid: string; t: Tender; lowest: Bid | null; onClose: () => void; onSaved: () => void }) {
  const submitted = !!t.submittedAt
  const [f, setF] = useState({ outcome: submitted ? 'won' : 'withdrawn', date: today(), note: '', winnerName: '', winnerPrice: '' })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const pickLost = () => setF((o) => ({ ...o, outcome: 'lost', winnerName: o.winnerName || lowest?.bidder || '', winnerPrice: o.winnerPrice || (lowest ? String(lowest.price) : '') }))
  const save = async () => {
    setBusy(true); setErr(null)
    const lost = f.outcome === 'lost'
    try {
      await post('/pm/projects/' + pid + '/tender/outcome', {
        outcome: f.outcome, date: f.date, note: nul(f.note), winnerName: lost ? nul(f.winnerName) : null, winnerPrice: lost && f.winnerPrice.trim() ? num(f.winnerPrice) : null,
      })
      toast('سُجّلت النتيجة'); onSaved()
    } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  const opts = (submitted ? ['won', 'lost', 'cancelled', 'withdrawn'] : ['cancelled', 'withdrawn'])
  return (
    <Modal title="نتيجة المناقصة" onClose={onClose}
      footer={<><button className="btn primary" disabled={busy} onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="row" style={{ gap: 6, flexWrap: 'wrap', marginBottom: 10 }}>
        {opts.map((o) => <button key={o} className={'btn' + (f.outcome === o ? (o === 'lost' ? ' danger-soft' : ' primary') : '')} onClick={() => (o === 'lost' ? pickLost() : set('outcome', o))}>{OUTCOME[o]}</button>)}
      </div>
      {f.outcome === 'won' && <p className="hint">إذا كانت قيمة العقد بالمشروع فارغة تُكتب بسعر عطائنا. بعدها حوّل حالة المشروع إلى «متعاقد» من «تعديل» وحدّد تاريخي البدء والانتهاء.</p>}
      <div className="form">
        <Field label="تاريخ النتيجة"><input className="input" type="date" value={f.date} onChange={(e) => set('date', e.target.value)} /></Field>
        {f.outcome === 'lost' && <>
          <Field label="الفائز"><input className="input" value={f.winnerName} onChange={(e) => set('winnerName', e.target.value)} /></Field>
          <Field label="سعر الفائز (د.ع)"><input className="input" inputMode="numeric" value={f.winnerPrice} onChange={(e) => set('winnerPrice', e.target.value)} /></Field>
        </>}
        <Field label={f.outcome === 'cancelled' || f.outcome === 'withdrawn' ? 'السبب' : 'ملاحظة أو درس مستفاد'} wide><textarea className="input" value={f.note} onChange={(e) => set('note', e.target.value)} /></Field>
      </div>
    </Modal>
  )
}

/** تبويب «المناقصة» بالمشروع. */
export function TenderSheet({ x, reload }: { x: Detail; reload: () => void }) {
  const pid = x.project.id
  const d = useLoad(() => api<TenderDetail>('/pm/projects/' + pid + '/tender'), [pid])
  const [edit, setEdit] = useState(false)
  const [outcome, setOutcome] = useState(false)
  const [price, setPrice] = useState('')
  const [bid, setBid] = useState({ bidder: '', price: '', note: '' })
  const [busy, setBusy] = useState(false)
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const { tender: t, bids, boq, bondsGiven } = d.data
  const done = () => { d.reload(); reload() }
  const call = async (fn: () => Promise<unknown>, ok: string) => {
    setBusy(true)
    try { await fn(); toast(ok); done() } catch (e) { toast(errMsg(e), true) } finally { setBusy(false) }
  }
  const margin = boq.cost > 0 && boq.price > 0 ? boq.price / boq.cost - 1 : null

  if (!t) return (
    <div className="stack">
      <Empty icon="📨" title="لا توجد مناقصة مسجّلة لهذا المشروع" reason="سجّل الجهة وموعد التقديم والتأمينات، ثم قرّر الدخول، وسعّر من جدول الكميات، وقدّم." />
      <button className="btn primary" style={{ alignSelf: 'flex-start' }} onClick={() => setEdit(true)}>＋ تسجيل مناقصة</button>
      {edit && <TenderModal pid={pid} t={null} onClose={() => setEdit(false)} onSaved={() => { setEdit(false); done() }} />}
    </div>
  )

  const st = stage(t)
  const open = t.outcome === 'pending' && t.decision !== 'no_go'
  const lowest = bids[0] ?? null
  const decide = async (go: boolean) => {
    if (go) return call(() => post('/pm/projects/' + pid + '/tender/decide', { decision: 'go', note: null }), 'القرار: ندخل')
    const r = await askText('لماذا لا ندخل هذه المناقصة؟')
    if (r) await call(() => post('/pm/projects/' + pid + '/tender/decide', { decision: 'no_go', note: r }), 'القرار: لا ندخل')
  }
  const voidBid = async (b: Bid) => {
    const r = await askText('إلغاء سعر ' + b.bidder + ' — السبب؟')
    if (r) await call(() => post('/pm/tender-bids/' + b.id + '/void', { reason: r }), 'أُلغي')
  }
  const our = t.submittedPrice
  return (
    <div className="stack">
      <div className="card stack">
        <div className="spread">
          <div>
            <b>{t.issuer}</b> <span className="hint">{METHOD[t.method]}{t.reference && ' · رقم ' + t.reference}</span>
            <div className="hint">{[t.issuedDate && 'أُعلنت ' + fmtDate(t.issuedDate), t.questionsDeadline && 'الاستفسارات حتى ' + fmtDate(t.questionsDeadline), t.siteVisitDate && 'زيارة الموقع ' + fmtDate(t.siteVisitDate), t.validityDays && 'النفاذية ' + t.validityDays + ' يوم'].filter(Boolean).join(' · ')}</div>
            {t.note && <div className="hint">{t.note}</div>}
          </div>
          <div className="row" style={{ gap: 6 }}>
            <Badge tone={st.tone}>{st.label}</Badge>
            {t.outcome === 'pending' && <button className="btn sm ghost" onClick={() => setEdit(true)}>تعديل</button>}
          </div>
        </div>
        <div className="pm-kpis" style={{ marginBottom: 0 }}>
          <Kpi k="موعد التقديم" v={fmtDate(t.submissionDeadline)} h={open && !t.submittedAt ? (t.daysLeft < 0 ? 'فات منذ ' + -t.daysLeft + ' يوم' : t.daysLeft === 0 ? 'اليوم' : 'بعد ' + t.daysLeft + ' يوم') : undefined} tone={open && !t.submittedAt && t.daysLeft <= 3 ? 'bad' : ''} />
          <Kpi k="التأمينات الأولية" v={money(t.bidBond, false)} h={t.bidBond > 0 ? (bondsGiven >= t.bidBond ? 'خطاب الضمان مسجّل' : 'مسجّل ' + money(bondsGiven, false) + ' — من تبويب الضمانات') : 'غير مطلوبة'} tone={t.bidBond > 0 && bondsGiven < t.bidBond && open ? 'warn' : ''} />
          <Kpi k="كلفة جدول الكميات" v={money(t.boqCost ?? boq.cost, false)} h={t.submittedAt ? 'لقطة وقت التقديم' : boq.items + ' بند الآن'} />
          <Kpi k="سعر جدول الكميات" v={money(t.boqPrice ?? boq.price, false)} h={margin != null && !t.submittedAt ? 'هامش ' + pct(margin, 1) : undefined} />
        </div>
      </div>

      {t.outcome === 'pending' && !t.submittedAt && (
        <div className="card stack">
          <b>١. قرار الدخول</b>
          {t.decision !== 'pending' && <p className="hint" style={{ margin: 0 }}>{t.decision === 'go' ? 'ندخل' : 'لا ندخل: ' + t.decisionNote} — {t.decidedByName} {t.decidedAt && fmtDateTime(t.decidedAt)}</p>}
          <div className="row" style={{ gap: 6 }}>
            <button className={'btn' + (t.decision === 'go' ? ' primary' : '')} disabled={busy} onClick={() => decide(true)}>ندخل</button>
            <button className={'btn' + (t.decision === 'no_go' ? ' danger-soft' : '')} disabled={busy} onClick={() => decide(false)}>لا ندخل</button>
          </div>
          {t.decision === 'go' && <>
            <b>٢. التقديم</b>
            <p className="hint" style={{ margin: 0 }}>سعر جدول الكميات الآن {money(boq.price)} — اكتب السعر النهائي بعد أي خصم. تُحفظ كلفة الجدول وسعره وقت التقديم للمقارنة لاحقاً.</p>
            <div className="row" style={{ gap: 6 }}>
              <input className="input" style={{ maxWidth: 220 }} inputMode="numeric" value={price} onChange={(e) => setPrice(e.target.value)} placeholder={boq.price ? String(boq.price) : 'سعر العطاء'} />
              <button className="btn primary" disabled={busy} onClick={() => call(() => post('/pm/projects/' + pid + '/tender/submit', { price: num(price || String(boq.price)) }), 'سُجّل التقديم')}>سجّل التقديم</button>
            </div>
          </>}
        </div>
      )}

      {t.submittedAt && (
        <div className="card stack">
          <div className="spread">
            <b>عطاؤنا {money(our)}</b>
            <span className="hint">قُدّم {fmtDateTime(t.submittedAt)} — {t.submittedByName}{t.boqCost ? ' · هامش على الكلفة ' + pct((our ?? 0) / t.boqCost - 1, 1) : ''}</span>
          </div>
          <b>محضر فتح العطاءات</b>
          {bids.length === 0 ? <p className="hint" style={{ margin: 0 }}>سجّل أسعار المنافسين عند فتح العطاءات لمعرفة ترتيبنا.</p> : (
            <table className="table">
              <thead><tr><th>#</th><th>المتقدم</th><th>السعر</th><th>الفرق عن عطائنا</th><th /></tr></thead>
              <tbody>
                {[...bids.map((b) => ({ ...b, us: false })), { id: 'us', bidder: 'عطاؤنا', price: our ?? 0, note: null, createdByName: '', us: true }]
                  .sort((a, b) => a.price - b.price).map((b, i) => (
                    <tr key={b.id} style={b.us ? { background: 'rgba(224, 36, 94, 0.12)' } : undefined}>
                      <td>{i + 1}</td>
                      <td>{b.us ? <b>{b.bidder}</b> : b.bidder}{b.note && <div className="hint">{b.note}</div>}</td>
                      <td>{money(b.price)}</td>
                      <td>{b.us || !our ? '—' : <span dir="ltr">{(b.price > our ? '+' : '') + pct(b.price / our - 1, 1)}</span>}</td>
                      <td>{!b.us && <button className="btn sm ghost" onClick={() => voidBid(b as Bid)}>إلغاء</button>}</td>
                    </tr>
                  ))}
              </tbody>
            </table>
          )}
          <div className="row" style={{ gap: 6, flexWrap: 'wrap' }}>
            <input className="input" style={{ maxWidth: 220 }} value={bid.bidder} onChange={(e) => setBid({ ...bid, bidder: e.target.value })} placeholder="اسم المنافس" />
            <input className="input" style={{ maxWidth: 180 }} inputMode="numeric" value={bid.price} onChange={(e) => setBid({ ...bid, price: e.target.value })} placeholder="سعره" />
            <input className="input" style={{ maxWidth: 220 }} value={bid.note} onChange={(e) => setBid({ ...bid, note: e.target.value })} placeholder="ملاحظة" />
            <button className="btn" disabled={busy} onClick={() => call(async () => {
              await post('/pm/projects/' + pid + '/tender/bids', { bidder: bid.bidder, price: num(bid.price), note: nul(bid.note) }); setBid({ bidder: '', price: '', note: '' })
            }, 'سُجّل السعر')}>＋ سعر منافس</button>
          </div>
        </div>
      )}

      {t.outcome !== 'pending' ? (
        <div className="card">
          <b>النتيجة: {OUTCOME[t.outcome]}</b> <span className="hint">{fmtDate(t.outcomeDate)}</span>
          {t.winnerName && <div>الفائز {t.winnerName}{t.winnerPrice ? ' بسعر ' + money(t.winnerPrice) + (our ? ' (عطاؤنا أعلى بـ ' + pct(our / t.winnerPrice - 1, 1) + ')' : '') : ''}</div>}
          {t.outcomeNote && <div className="hint">{t.outcomeNote}</div>}
          {t.outcome === 'won' && x.project.status !== 'contracted' && x.project.status !== 'active' && <p className="hint">حالة المشروع الآن «{STATUS[x.project.status]}» — حوّلها إلى «متعاقد» من «تعديل».</p>}
        </div>
      ) : t.decision !== 'no_go' && (
        <button className="btn" style={{ alignSelf: 'flex-start' }} onClick={() => setOutcome(true)}>تسجيل النتيجة</button>
      )}
      {edit && <TenderModal pid={pid} t={t} onClose={() => setEdit(false)} onSaved={() => { setEdit(false); done() }} />}
      {outcome && <OutcomeModal pid={pid} t={t} lowest={lowest} onClose={() => setOutcome(false)} onSaved={() => { setOutcome(false); done() }} />}
    </div>
  )
}
