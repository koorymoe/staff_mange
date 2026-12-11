import { useCallback, useEffect, useMemo, useState } from 'react'
import { apiRequest } from '../api'
import SolarIntake from './solar/SolarIntake'

// ═══ 📞 استفسارات الطاقة الشمسية (دازاي 11-12) ═══
// المسجّل يسجّل الزبون ← التقنيين يتواصلون ويسجّلون النتيجة ← ابو الجودة يتصل بالزبون ويتأكد:
// اتصل بيك التقني؟ چنت بس تستفسر؟ انطاك عرض سعر مناسب؟ والي التقني كاتب عليه «ما رد» هم يتأكد منه.

type Inq = {
  id: string; number: number; customerName: string; phone: string; area: string | null; note: string | null
  createdBy: string | null; createdAt: string; techId: string | null; techName: string | null
  techOutcome: string | null; techNote: string | null; techContactAt: string | null; quoteGiven: boolean | null; quoteAmount: number | null
  qualityBy: string | null; qualityAt: string | null; qCustomerReached: boolean | null; qTechCalled: string | null
  qIntent: string | null; qGotQuote: string | null; qQuoteFair: string | null; qNote: string | null
  stage: 'NEW' | 'TECH_DONE' | 'CLOSED'; overdue: boolean; mismatch: boolean
  intake: Intake | null; siteVisitAt: string | null; answeredAt: string | null
}
type Intake = { houseArea?: number; roofArea?: number; houseType?: string; roofObstacles?: boolean; obstaclesNote?: string; usage?: string; appliances?: { type: string; count: number; condition?: string }[] }
const USAGE_T: Record<string, string> = { DAY_NIGHT: 'ليلي ونهاري', NIGHT: 'ليلي فقط', DAY: 'نهاري فقط' }
const intakeLine = (i: Intake | null) => {
  if (!i) return ''
  const parts = [i.houseType, i.houseArea ? `المنزل ${i.houseArea} م²` : '', i.roofArea ? `السطح ${i.roofArea} م²` : '',
    i.roofObstacles ? `عوائق: ${i.obstaclesNote || 'نعم'}` : '', i.usage ? USAGE_T[i.usage] : '',
    (i.appliances ?? []).map((a) => `${a.type} ×${a.count}${a.condition === 'OLD' ? ' قديمة' : a.condition === 'NEW' ? ' جديدة' : ''}`).join('، ')]
  return parts.filter(Boolean).join(' · ')
}
type Access = { intake: boolean; tech: boolean; quality: boolean; admin: boolean }

const OUTCOME: Record<string, string> = { JUST_ASKING: 'يستفسر فقط', WANTS_INSTALL: 'يريد تركيب منظومة', NO_ANSWER: 'لم يرد', NOT_INTERESTED: 'غير مهتم' }
const YNU: Record<string, string> = { YES: 'نعم', NO: 'لا', UNSURE: 'لا يدري' }
const STAGE: Record<string, { t: string; cls: string }> = {
  NEW: { t: 'ينتظر التقني', cls: 'bg-amber-100 text-amber-800' },
  TECH_DONE: { t: 'ينتظر أبا الجودة', cls: 'bg-sky-100 text-sky-800' },
  CLOSED: { t: 'مغلق', cls: 'bg-emerald-100 text-emerald-700' },
}
const input = 'w-full rounded-lg border border-slate-300 bg-white px-2 py-1.5 text-sm'
const when = (s: string | null) => (s ? new Date(s).toLocaleString('en-GB', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' }) : '')

function Choice({ id, label, value, onChange, opts }: { id: string; label: string; value: string; onChange: (v: string) => void; opts: Record<string, string> }) {
  return (
    <fieldset className="text-sm">
      <legend className="mb-1 font-bold text-slate-700">{label}</legend>
      <div className="flex flex-wrap gap-1">
        {Object.entries(opts).map(([k, t]) => (
          <button key={k} id={`${id}-${k}`} type="button" onClick={() => onChange(k)}
            className={`rounded-full px-3 py-1 text-xs font-bold ${value === k ? 'bg-[#0f2040] text-white' : 'bg-slate-100 text-slate-700'}`}>{t}</button>
        ))}
      </div>
    </fieldset>
  )
}

export default function SolarInquiriesPage() {
  const [rows, setRows] = useState<Inq[] | null>(null)
  const [acc, setAcc] = useState<Access | null>(null)
  const [tab, setTab] = useState<'NEW' | 'TECH_DONE' | 'CLOSED' | 'ALL'>('NEW')
  const [msg, setMsg] = useState<{ ok: boolean; t: string } | null>(null)
  const [busy, setBusy] = useState(false)
  const [open, setOpen] = useState<string | null>(null)
  const [tc, setTc] = useState({ outcome: '', note: '', quoteGiven: '', quoteAmount: '' })
  const [qc, setQc] = useState({ reached: '', techCalled: '', intent: '', gotQuote: '', quoteFair: '', note: '' })

  const load = useCallback(() => {
    apiRequest<{ items: Inq[]; access: Access }>('/solar-inquiries')
      .then((r) => { setRows(r.items); setAcc(r.access) })
      .catch((e: Error) => setMsg({ ok: false, t: e.message }))
  }, [])
  useEffect(() => { load() }, [load])

  const run = async (f: () => Promise<unknown>, ok: string) => {
    setBusy(true); setMsg(null)
    try { await f(); setMsg({ ok: true, t: ok }); setOpen(null); load() } catch (e) { setMsg({ ok: false, t: (e as Error).message }) } finally { setBusy(false) }
  }
  const claim = (id: string) => run(() => apiRequest(`/solar-inquiries/${id}/claim`, { method: 'POST' }), 'أصبح من مسؤوليتك — اتصل بالزبون وسجّل النتيجة')
  const contact = (id: string) => run(() => apiRequest(`/solar-inquiries/${id}/contact`, {
    method: 'POST',
    body: JSON.stringify({ outcome: tc.outcome, note: tc.note, quoteGiven: tc.quoteGiven === '' ? null : tc.quoteGiven === 'YES', quoteAmount: tc.quoteAmount ? Number(tc.quoteAmount) : null }),
  }), 'سُجّل اتصالك وأُحيل إلى أبي الجودة للتحقق')
  const quality = (id: string) => run(() => apiRequest(`/solar-inquiries/${id}/quality`, {
    method: 'POST',
    body: JSON.stringify({ customerReached: qc.reached === 'YES', techCalled: qc.techCalled, intent: qc.intent, gotQuote: qc.gotQuote, quoteFair: qc.quoteFair, note: qc.note }),
  }), 'سُجّلت المتابعة ✅')

  const shown = useMemo(() => (rows ?? []).filter((r) => tab === 'ALL' || r.stage === tab), [rows, tab])
  const count = (s: string) => (rows ?? []).filter((r) => r.stage === s).length
  const mismatches = (rows ?? []).filter((r) => r.mismatch).length

  return (
    <div dir="rtl" className="space-y-4 p-4">
      {(acc?.intake || acc?.admin) ? (
        <div className="-mx-4 -mt-4"><SolarIntake onSaved={(t) => { setMsg({ ok: true, t }); load() }} /></div>
      ) : (
        <div>
          <h1 className="text-2xl font-black text-[#0f2040]">📞 استفسارات الطاقة الشمسية</h1>
          <p className="text-xs text-slate-500">يُسجَّل الزبون ← يتواصل معه التقني ← يتحقق أبو الجودة من أن التقني اتصل وقدّم عرضاً مناسباً</p>
        </div>
      )}
      {msg && <p role={msg.ok ? 'status' : 'alert'} className={`rounded-xl p-2 text-sm ${msg.ok ? 'bg-emerald-50 text-emerald-800' : 'bg-red-50 text-red-700'}`}>{msg.t}</p>}
      {mismatches > 0 && (acc?.admin || acc?.quality) && (
        <p className="rounded-xl bg-red-50 p-2 text-sm font-bold text-red-800">🚩 {mismatches} استفسار: كتب التقني «اتصلت» والزبون يقول إن أحداً لم يتصل به</p>
      )}

      {(acc?.tech || acc?.quality || acc?.admin || (rows?.length ?? 0) > 0) && (
        <section className="space-y-3 rounded-2xl bg-white p-4 shadow-sm">
          <div className="flex flex-wrap gap-2">
            {([['NEW', `ينتظر التقني (${count('NEW')})`], ['TECH_DONE', `ينتظر أبا الجودة (${count('TECH_DONE')})`], ['CLOSED', `مغلقة (${count('CLOSED')})`], ['ALL', 'الكل']] as const).map(([k, t]) => (
              <button key={k} type="button" onClick={() => setTab(k)} className={`rounded-full px-3 py-1 text-xs font-bold ${tab === k ? 'bg-[#0f2040] text-white' : 'bg-slate-100 text-slate-700'}`}>{t}</button>
            ))}
          </div>
          {rows === null && <p className="text-sm text-slate-400">جاري التحميل…</p>}
          {rows && shown.length === 0 && <p className="rounded-xl bg-slate-50 p-6 text-center text-sm text-slate-400">لا يوجد شيء هنا 👌</p>}
          {shown.map((r) => (
            <div key={r.id} className={`rounded-xl border p-3 ${r.mismatch ? 'border-red-300 bg-red-50/40' : r.overdue ? 'border-amber-300' : 'border-slate-200'}`}>
              <div className="flex flex-wrap items-center gap-2 text-sm">
                <b>#{r.number} {r.customerName}</b>
                <a href={`tel:${r.phone}`} dir="ltr" className="text-brand-700 underline">{r.phone}</a>
                {r.area && <span className="text-slate-500">· {r.area}</span>}
                <span className={`rounded-full px-2 py-0.5 text-xs font-bold ${STAGE[r.stage].cls}`}>{r.stage === 'NEW' && r.siteVisitAt && r.answeredAt ? 'ينتظر الكشف في الموقع' : STAGE[r.stage].t}</span>
                {r.answeredAt && <span className="rounded-full bg-emerald-100 px-2 py-0.5 text-xs font-bold text-emerald-800">☎️ أجابه {r.createdBy ?? 'موظف'} في المكالمة</span>}
                {r.overdue && <span className="rounded-full bg-amber-200 px-2 py-0.5 text-xs font-bold text-amber-900">⏰ أكثر من ٢٤ ساعة دون تواصل</span>}
                {r.mismatch && <span className="rounded-full bg-red-200 px-2 py-0.5 text-xs font-bold text-red-900">🚩 الزبون يقول إن التقني لم يتصل</span>}
              </div>
              {r.note && <p className="mt-1 text-sm text-slate-700">سأل: {r.note}</p>}
              {intakeLine(r.intake) && <p className="mt-1 text-sm text-slate-700">🏠 {intakeLine(r.intake)}</p>}
              {r.siteVisitAt && <p className="mt-1 text-sm font-bold text-violet-700">📅 كشف موقعي: {when(r.siteVisitAt)}</p>}
              <p className="text-xs text-slate-500">سجّله {r.createdBy ?? '—'} · {when(r.createdAt)}{r.techName ? ` · التقني: ${r.techName}` : ''}</p>
              {r.techOutcome && (
                <p className="mt-1 rounded-lg bg-sky-50 p-2 text-sm">📱 التقني ({when(r.techContactAt)}): <b>{OUTCOME[r.techOutcome]}</b>{r.techNote ? ` — ${r.techNote}` : ''}
                  {r.quoteGiven != null && <> · عرض سعر: <b>{r.quoteGiven ? `نعم${r.quoteAmount ? ` (${r.quoteAmount.toLocaleString('en-US')} د.ع)` : ''}` : 'لا'}</b></>}</p>
              )}
              {r.qualityAt && (
                <p className="mt-1 rounded-lg bg-emerald-50 p-2 text-sm">⭐ أبو الجودة {r.qualityBy} ({when(r.qualityAt)}): {r.qCustomerReached
                  ? <>هل اتصل به التقني؟ <b>{YNU[r.qTechCalled ?? ''] ?? '—'}</b> · نيته: <b>{OUTCOME[r.qIntent ?? ''] ?? '—'}</b> · هل قُدّم له عرض؟ <b>{YNU[r.qGotQuote ?? ''] ?? '—'}</b> · العرض مناسب للسوق؟ <b>{YNU[r.qQuoteFair ?? ''] ?? '—'}</b></>
                  : <b>لم يصل إلى الزبون</b>}{r.qNote ? ` — ${r.qNote}` : ''}</p>
              )}

              <div className="mt-2 flex flex-wrap gap-2">
                {(acc?.tech || acc?.admin) && r.stage === 'NEW' && !r.techId && <button type="button" disabled={busy} onClick={() => void claim(r.id)} className="rounded-lg bg-orange-500 px-3 py-1 text-xs font-bold text-white">{r.answeredAt ? '📅 آخذ الكشف أنا' : '📞 آخذه أنا'}</button>}
                {(acc?.tech || acc?.admin) && r.stage === 'NEW' && <button type="button" onClick={() => { setOpen(open === r.id + 't' ? null : r.id + 't'); setTc({ outcome: '', note: '', quoteGiven: '', quoteAmount: '' }) }} className="rounded-lg bg-[#0f2040] px-3 py-1 text-xs font-bold text-white">{r.answeredAt ? 'سجّل نتيجة الكشف' : 'سجّل نتيجة الاتصال'}</button>}
                {(acc?.quality || acc?.admin) && r.stage !== 'CLOSED' && <button type="button" onClick={() => { setOpen(open === r.id + 'q' ? null : r.id + 'q'); setQc({ reached: '', techCalled: '', intent: '', gotQuote: '', quoteFair: '', note: '' }) }} className="rounded-lg bg-emerald-700 px-3 py-1 text-xs font-bold text-white">⭐ اتصلت بالزبون (أبو الجودة)</button>}
              </div>

              {open === r.id + 't' && (
                <div className="mt-2 space-y-2 rounded-lg bg-slate-50 p-3">
                  <Choice id={`tc-out-${r.number}`} label="ماذا حدث؟" value={tc.outcome} onChange={(v) => setTc({ ...tc, outcome: v })} opts={OUTCOME} />
                  {tc.outcome && tc.outcome !== 'NO_ANSWER' && (
                    <>
                      <Choice id={`tc-q-${r.number}`} label="هل قدّمت له عرض سعر؟" value={tc.quoteGiven} onChange={(v) => setTc({ ...tc, quoteGiven: v })} opts={{ YES: 'نعم', NO: 'لا' }} />
                      {tc.quoteGiven === 'YES' && <label className="block text-xs">مبلغ العرض (د.ع)<input type="number" className={input} value={tc.quoteAmount} onChange={(e) => setTc({ ...tc, quoteAmount: e.target.value })} /></label>}
                    </>
                  )}
                  <label className="block text-xs">عمّ تحدثتما؟<input id={`tc-note-${r.number}`} className={input} value={tc.note} onChange={(e) => setTc({ ...tc, note: e.target.value })} /></label>
                  <button type="button" disabled={busy || !tc.outcome} onClick={() => void contact(r.id)} className="rounded-xl bg-[#0f2040] px-4 py-1.5 text-sm font-bold text-white disabled:opacity-50">احفظ</button>
                </div>
              )}
              {open === r.id + 'q' && (
                <div className="mt-2 space-y-2 rounded-lg bg-emerald-50/60 p-3">
                  {r.techOutcome === 'NO_ANSWER' && <p className="rounded-lg bg-amber-50 text-amber-800 ring-1 ring-amber-200 px-2 py-1 text-xs font-bold">كتب التقني «لم يرد» — اسأل الزبون: هل اتصل بك التقني؟</p>}
                  {!r.techOutcome && !r.answeredAt && <p className="text-xs font-bold text-amber-800">لم يسجّل التقني اتصالاً بعد — اسأل الزبون إن كان أحد قد تواصل معه</p>}
                  {r.answeredAt && <p className="text-xs font-bold text-emerald-800">أجاب الموظف الزبون في المكالمة — اسأله إن كان قد أُعطي التقدير والسعر التقريبي وكان الجواب واضحاً</p>}
                  <Choice id={`qc-r-${r.number}`} label="هل ردّ عليك الزبون؟" value={qc.reached} onChange={(v) => setQc({ ...qc, reached: v })} opts={{ YES: 'نعم', NO: 'لا' }} />
                  {qc.reached === 'YES' && (
                    <>
                      <Choice id={`qc-tc-${r.number}`} label="هل اتصل بك التقني؟" value={qc.techCalled} onChange={(v) => setQc({ ...qc, techCalled: v })} opts={YNU} />
                      <Choice id={`qc-in-${r.number}`} label="ماذا كان يريد؟" value={qc.intent} onChange={(v) => setQc({ ...qc, intent: v })} opts={{ JUST_ASKING: 'يستفسر فقط', WANTS_INSTALL: 'يريد تركيب منظومة', NOT_INTERESTED: 'غير مهتم' }} />
                      <Choice id={`qc-gq-${r.number}`} label="هل قُدّم لك عرض سعر؟" value={qc.gotQuote} onChange={(v) => setQc({ ...qc, gotQuote: v })} opts={YNU} />
                      <Choice id={`qc-qf-${r.number}`} label="العرض مناسب ومنافس للسوق؟" value={qc.quoteFair} onChange={(v) => setQc({ ...qc, quoteFair: v })} opts={YNU} />
                    </>
                  )}
                  <label className="block text-xs">ملاحظة<input id={`qc-note-${r.number}`} className={input} value={qc.note} onChange={(e) => setQc({ ...qc, note: e.target.value })} /></label>
                  <button type="button" disabled={busy || !qc.reached || (qc.reached === 'YES' && (!qc.techCalled || !qc.intent || !qc.gotQuote || !qc.quoteFair))}
                    onClick={() => void quality(r.id)} className="rounded-xl bg-emerald-700 px-4 py-1.5 text-sm font-bold text-white disabled:opacity-50">احفظ المتابعة</button>
                </div>
              )}
            </div>
          ))}
        </section>
      )}
    </div>
  )
}
