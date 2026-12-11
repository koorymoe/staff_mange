import { useEffect, useMemo, useState } from 'react'
import { api, type Employee, type QualityFollowUp } from '../api'
import { askJustification } from '../utils/justify'
import BookingCodeChip from './BookingCodeChip'
import { swallow } from '../utils/swallow'
import { fmtDateTime } from '../utils/date'

// ═══ «شنو سوّى مهندس الجودة» — (ع) 10-13 ═══
// بمكتب المراقب: مو شاشة شغل الجودة (أزرار التقرير)، تدقيق بس — منو تواصل
// ويا الزبون ووكتيش، وشنو التقرير الي أخذه منه، والكشف إذا صار.
const REPORT: Record<string, { t: string; c: string }> = {
  POSITIVE: { t: '✅ تقرير إيجابي', c: 'bg-emerald-100 text-emerald-800' },
  NEGATIVE: { t: '⛔ تقرير سلبي', c: 'bg-red-100 text-red-800' },
  STUBBORN: { t: '🗿 الزبون غير متعاون', c: 'bg-amber-50 text-amber-800 ring-1 ring-amber-200' },
}
const STATUS: Record<string, string> = {
  PENDING: '⏳ ينتظر التواصل', CONTACTED_OK: 'تواصل — لا مشكلة', CONTACTED_ISSUE: 'تواصل — توجد مشكلة',
  CONVERTED: 'حُوّلت إلى صيانة', RECONTACT: 'يعيد التواصل', CLOSED: 'مغلقة',
}
// (ع) 10-16: شكد بين ما خلص الحجز وتواصل مهندس الجودة
const gap = (from?: string | null, to?: string | null) => {
  if (!from || !to) return null
  const h = (new Date(to).getTime() - new Date(from).getTime()) / 3600000
  if (h < 0) return null
  return h < 24 ? `${Math.round(h)} ساعة` : `${Math.round(h / 24)} يوم`
}
const VERDICT: Record<string, { t: string; c: string }> = {
  OK: { t: '👍 المراقب: تمام', c: 'bg-emerald-100 text-emerald-800' },
  NOT_OK: { t: '👎 المراقب: غير سليم', c: 'bg-red-100 text-red-800' },
  SHORTCOMING: { t: '⚠️ تقصير مسجّل', c: 'bg-red-100 text-red-800' },
}
const dt = (s: string | null) => fmtDateTime(s, { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' }) // (دازاي 11-15) من utils

export default function QualityAuditView() {
  const [items, setItems] = useState<QualityFollowUp[] | null>(null)
  const [err, setErr] = useState('')
  const [tab, setTab] = useState<'review' | 'reviewed' | 'pending'>('review')
  const [q, setQ] = useState('')
  useEffect(() => { api.getQualityFollowUps().then(setItems).catch((e) => { setErr(e instanceof Error ? e.message : 'تعذر'); setItems([]) }) }, [])
  // مهندسين الجودة — للحالات الي محد تواصل بيها (التفسير/التقصير على منو؟)
  const [qes, setQes] = useState<Employee[]>([])
  useEffect(() => { api.getEmployees().then((es) => setQes(es.filter((e) => e.role === 'QUALITY_ENGINEER'))).catch(swallow) }, [])
  const replace = (x: QualityFollowUp) => setItems((cur) => (cur ?? []).map((i) => (i.id === x.id ? x : i)))

  const done = useMemo(() => (items ?? []).filter((i) => i.status !== 'PENDING')
    .sort((a, b) => new Date(b.contactedAt || b.createdAt).getTime() - new Date(a.contactedAt || a.createdAt).getTime()), [items])
  const pending = useMemo(() => (items ?? []).filter((i) => i.status === 'PENDING'), [items])
  // (دازاي 11-15) «جاي يطلعلي كلهن ماضاغط عليهن تمام»: المدقّقة (عليها حكم المراقب) تنفصل
  // عن الي تنتظر تدقيق، وتنتقل فوراً من يضغط — والعدّاد ينقص قدامه.
  const toReview = useMemo(() => done.filter((i) => !i.monitorVerdict), [done])
  const reviewed = useMemo(() => done.filter((i) => i.monitorVerdict), [done])
  const list = (tab === 'review' ? toReview : tab === 'reviewed' ? reviewed : pending).filter((i) => !q || `${i.customer?.name} ${i.customer?.phone} ${i.booking?.code} ${i.contactedByEmployee?.name}`.includes(q))
  const byQe = useMemo(() => {
    const m = new Map<string, number>()
    for (const i of done) { const n = i.contactedByEmployee?.name || '—'; m.set(n, (m.get(n) ?? 0) + 1) }
    return [...m.entries()]
  }, [done])

  if (!items) return <p className="py-6 text-center text-slate-400">جاري التحميل…</p>
  return (
    <section className="space-y-3 rounded-2xl border border-slate-200 bg-white p-4" dir="rtl">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-lg font-extrabold text-[#0f2040]">⭐ متابعة الجودة — ما الذي أنجزه مهندس الجودة</h3>
        <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="ابحث بالزبون، الهاتف، الحجز، المهندس…" className="w-64 rounded-lg border border-slate-300 px-3 py-1.5 text-sm" />
      </div>
      {err && <p className="text-sm text-red-600">{err}</p>}
      <div className="flex flex-wrap items-center gap-2">
        <button onClick={() => setTab('review')} className={`rounded-lg px-4 py-2 text-sm font-bold ${tab === 'review' ? 'bg-[#0f2040] text-white' : 'border border-slate-300 text-slate-600'}`}>🔎 تواصل وتنتظر تدقيقك ({toReview.length})</button>
        <button onClick={() => setTab('reviewed')} className={`rounded-lg px-4 py-2 text-sm font-bold ${tab === 'reviewed' ? 'bg-emerald-600 text-white' : 'border border-slate-300 text-slate-600'}`}>✅ دقّقتها ({reviewed.length})</button>
        <button onClick={() => setTab('pending')} className={`rounded-lg px-4 py-2 text-sm font-bold ${tab === 'pending' ? 'bg-amber-600 text-white' : 'border border-slate-300 text-slate-600'}`}>⏳ لم يُتواصل بعد ({pending.length})</button>
        {byQe.length > 0 && <span className="text-xs text-slate-500">· {byQe.map(([n, c]) => `${n}: ${c}`).join(' · ')}</span>}
      </div>
      {list.length === 0 ? <p className="py-6 text-center text-sm text-slate-500">لا يوجد شيء هنا.</p> : (
        <div className="space-y-2">
          {list.map((i) => (
            <div key={i.id} className="rounded-xl border border-slate-200 p-3 text-sm">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <p className="font-extrabold text-[#0f2040]">{i.customer?.name || '—'} <span className="text-xs font-normal text-slate-500">· {i.customer?.phone}</span></p>
                <div className="flex items-center gap-2">
                  {i.booking?.code && <BookingCodeChip code={i.booking.code} />}
                  <span className="rounded-full bg-slate-100 px-2.5 py-0.5 text-[11px] font-bold text-slate-600">{STATUS[i.status] || i.status}</span>
                  {i.reportType && <span className={`rounded-full px-2.5 py-0.5 text-[11px] font-bold ${REPORT[i.reportType]?.c}`}>{REPORT[i.reportType]?.t}</span>}
                </div>
              </div>
              {i.status === 'PENDING' ? (
                <p className="mt-1 text-xs text-amber-700">⏳ ينتظر من {dt(i.createdAt)} — محد تواصل بعد</p>
              ) : (
                <>
                  <p className="mt-1 text-xs text-slate-600">👷 مهندس الجودة: <b>{i.contactedByEmployee?.name || '—'}</b> · تواصل: <b>{dt(i.contactedAt)}</b></p>
                  <p className="mt-1.5 rounded-lg bg-sky-50 px-3 py-2 text-slate-800">💬 تقرير الزبون: {i.contactNotes?.trim() ? `«${i.contactNotes}»` : <span className="text-slate-400">ما كتب ملاحظات</span>}</p>
                </>
              )}
              {i.inspectionStatus !== 'NONE' && (
                <p className="mt-1.5 text-xs text-slate-600">🔍 الكشف: {i.inspectionStatus === 'PENDING' ? 'ينتظر' : i.inspectionResult === 'CUSTOMER_RIGHT' ? 'الزبون على حق' : 'الزبون ليس على حق'}
                  {i.inspectedBy ? ` · ${i.inspectedBy.name}` : ''}{i.inspectionNotes ? ` — «${i.inspectionNotes}»` : ''}</p>
              )}
              {i.penalizedEmployee && <p className="mt-1 text-xs font-bold text-red-700">📉 خُصمت نقطة من: {i.penalizedEmployee.name}</p>}
              <MonitorActions item={i} qes={qes} onDone={replace} />
            </div>
          ))}
        </div>
      )}
    </section>
  )
}

// ═══ إجراء المراقب — (ع) 10-16 ═══
// المتواصل بيها: «تمام / مو تمام» على شغل المهندس، ويشوف الوقت بين خلص الحجز والتواصل.
// الي محد تواصل بيها: «اطلب تفسير» و«سجّل تقصير» على مهندس الجودة.
function MonitorActions({ item: i, qes, onDone }: { item: QualityFollowUp; qes: Employee[]; onDone: (x: QualityFollowUp) => void }) {
  const [mode, setMode] = useState<null | 'NOT_OK' | 'SHORTCOMING'>(null)
  const [note, setNote] = useState('')
  const [target, setTarget] = useState(i.contactedByEmployee?.id ?? (qes.length === 1 ? qes[0].id : ''))
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const pending = i.status === 'PENDING'
  const [change, setChange] = useState(false)
  const decided = !!i.monitorVerdict && !change
  const who = target || i.contactedByEmployee?.id || (qes.length === 1 ? qes[0].id : '')
  const send = async (verdict: 'OK' | 'NOT_OK' | 'SHORTCOMING') => {
    if (verdict !== 'OK' && !note.trim()) { setErr('اكتب السبب'); return }
    if (pending && !who) { setErr('اختار مهندس الجودة'); return }
    setBusy(true); setErr('')
    try {
      onDone(await api.setQualityMonitorVerdict(i.id, { verdict, note: note.trim() || undefined, targetEmployeeId: who || undefined }))
      setChange(false)
      setMode(null); setNote('')
    } catch (e) { setErr(e instanceof Error ? e.message : 'تعذر') } finally { setBusy(false) }
  }
  const ask = async () => {
    if (!who) { setErr('اختار مهندس الجودة'); return }
    const code = i.booking?.code ? ` ${i.booking.code}` : ''
    try {
      await askJustification(who, pending
        ? `متابعة الجودة للحجز${code} (${i.customer?.name ?? ''}) — لماذا لم يتواصل أحد مع الزبون حتى الآن؟`
        : `متابعة الجودة للحجز${code} (${i.customer?.name ?? ''}) — وضّح عملك في هذه المتابعة`)
    } catch (e) { setErr(e instanceof Error ? e.message : 'تعذر') }
  }
  const took = gap(i.booking?.completedAt, i.contactedAt)
  return (
    <div className="mt-2 rounded-lg border border-dashed border-slate-300 bg-slate-50 px-3 py-2 text-xs">
      <div className="flex flex-wrap items-center gap-2">
        {!pending && (
          <span className="text-slate-600">⏱️ خلص الحجز: <b>{dt(i.booking?.completedAt ?? null)}</b> · تواصل: <b>{dt(i.contactedAt)}</b>
            {took && <> · بعد <b className={took.includes('يوم') ? 'text-red-700' : 'text-emerald-700'}>{took}</b></>}</span>
        )}
        {pending && i.booking?.completedAt && <span className="text-amber-700">⏱️ الحجز خالص من {dt(i.booking.completedAt)}</span>}
        {i.monitorVerdict && (
          <span className={`rounded-full px-2 py-0.5 font-bold ${VERDICT[i.monitorVerdict]?.c}`}>
            {VERDICT[i.monitorVerdict]?.t}{i.monitorTarget ? ` — ${i.monitorTarget.name}` : ''}{i.monitorNote ? `: ${i.monitorNote}` : ''}
          </span>
        )}
        <span className="ms-auto flex flex-wrap gap-1.5">
          {(pending || !i.contactedByEmployee) && qes.length > 1 && (
            <select value={target} onChange={(e) => setTarget(e.target.value)} className="rounded border border-slate-300 bg-white px-1.5 py-1">
              <option value="">مهندس الجودة…</option>
              {qes.map((e) => <option key={e.id} value={e.id}>{e.name}</option>)}
            </select>
          )}
          {decided && <button onClick={() => setChange(true)} className="rounded border border-slate-300 bg-white px-2.5 py-1 font-bold text-slate-600">✏️ غيّر الحكم</button>}
          {!decided && !pending && <button disabled={busy} onClick={() => send('OK')} className="rounded bg-emerald-600 px-2.5 py-1 font-bold text-white disabled:opacity-50">👍 تمام</button>}
          {!decided && !pending && <button disabled={busy} onClick={() => setMode('NOT_OK')} className="rounded bg-red-600 px-2.5 py-1 font-bold text-white disabled:opacity-50">👎 غير سليم</button>}
          {!decided && <button disabled={busy} onClick={ask} className="rounded bg-sky-600 px-2.5 py-1 font-bold text-white disabled:opacity-50">📝 اطلب تفسير</button>}
          {!decided && <button disabled={busy} onClick={() => setMode('SHORTCOMING')} className="rounded border border-red-300 bg-white px-2.5 py-1 font-bold text-red-700 disabled:opacity-50">⚠️ سجّل تقصير</button>}
        </span>
      </div>
      {mode && (
        <div className="mt-2 flex gap-2">
          <input value={note} onChange={(e) => setNote(e.target.value)} placeholder={mode === 'SHORTCOMING' ? 'ما التقصير؟' : 'لماذا هو غير سليم؟'}
            className="flex-1 rounded border border-slate-300 bg-white px-2 py-1" />
          <button disabled={busy} onClick={() => send(mode)} className="rounded bg-red-600 px-3 py-1 font-bold text-white disabled:opacity-50">تأكيد</button>
          <button onClick={() => { setMode(null); setErr('') }} className="rounded border border-slate-300 bg-white px-3 py-1">إلغاء</button>
        </div>
      )}
      {err && <p className="mt-1 font-bold text-red-600">{err}</p>}
    </div>
  )
}
