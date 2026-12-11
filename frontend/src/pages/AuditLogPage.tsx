import { useEffect, useState } from 'react'
import { apiRequest } from '../api'
import { num } from '../utils/format'

// (المرحلة ٢ — 12-10) سجل التدقيق الموحّد على طريقة v2: كل عملية كتابة وكل محاولة
// مرفوضة تمر على النواة تُسجَّل سطراً لا يُعدَّل ولا يُحذف. النصوص بالعربية الفصحى.

type Outcome = 'ok' | 'denied' | 'failed'
type Row = {
  id: string
  at: string
  actorId: string | null
  actor: string | null
  stealth: boolean
  action: string
  actionAr: string
  method: string
  pattern: string
  targetId: string | null
  outcome: Outcome
  status: number
  ip: string | null
}
type Filters = { who: string; action: string; outcome: '' | Outcome; from: string; to: string }

const PAGE = 100
const empty: Filters = { who: '', action: '', outcome: '', from: '', to: '' }
const outcomeText: Record<Outcome, string> = { ok: 'نجحت', denied: 'مرفوضة', failed: 'فشلت' }
const outcomeTone: Record<Outcome, string> = {
  ok: 'bg-emerald-50 text-emerald-700 ring-emerald-200',
  denied: 'bg-red-50 text-red-700 ring-red-200',
  failed: 'bg-amber-50 text-amber-800 ring-amber-200',
}
const methodText: Record<string, string> = {
  GET: 'قراءة',
  HEAD: 'قراءة',
  POST: 'إضافة',
  PUT: 'تعديل',
  PATCH: 'تعديل',
  DELETE: 'حذف',
}
const time = (at: string) =>
  new Intl.DateTimeFormat('ar-IQ', {
    timeZone: 'Asia/Baghdad',
    dateStyle: 'medium',
    timeStyle: 'medium',
  }).format(new Date(at))

function query(f: Filters, before: string) {
  const q = new URLSearchParams()
  for (const [k, v] of Object.entries(f)) if (v.trim()) q.set(k, v.trim())
  if (before) q.set('before', before)
  q.set('limit', String(PAGE))
  return `/audit-log?${q}`
}

export default function AuditLogPage() {
  const [draft, setDraft] = useState<Filters>(empty)
  const [applied, setApplied] = useState<Filters>(empty)
  const [before, setBefore] = useState('')
  const [reload, setReload] = useState(0)
  const [rows, setRows] = useState<Row[] | null>(null)
  const [more, setMore] = useState(false)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')

  useEffect(() => {
    let alive = true
    apiRequest<{ rows: Row[] }>(query(applied, before))
      .then((res) => {
        if (!alive) return
        setRows((old) => (before && old ? [...old, ...res.rows] : res.rows))
        setMore(res.rows.length === PAGE)
        setError('')
      })
      .catch((e) => {
        if (alive) setError(e instanceof Error ? e.message : 'تعذّر تحميل السجل.')
      })
      .finally(() => {
        if (alive) setLoading(false)
      })
    return () => {
      alive = false
    }
  }, [applied, before, reload])

  const apply = (f: Filters) => {
    if (f.from && f.to && f.from > f.to) {
      setError('تاريخ البداية يجب أن يسبق تاريخ النهاية.')
      return
    }
    setLoading(true)
    setRows(null)
    setBefore('')
    setApplied({ ...f })
    setReload((n) => n + 1)
  }
  const input = 'w-full rounded-xl border border-slate-300 bg-white px-3 py-2 text-sm'

  return (
    <div className="space-y-4 p-4" dir="rtl">
      <header className="space-y-1">
        <h1 className="text-xl font-extrabold text-slate-900">🧾 سجل التدقيق</h1>
        <p className="text-sm text-slate-600">
          كل عملية تعديل أو إضافة، وكل محاولة دخول مرفوضة، تُسجَّل هنا سطراً لا يُعدَّل ولا يُحذف:
          من قام بها، ومتى، وعلى أي سجل، وما نتيجتها. التوقيت بتوقيت بغداد.
        </p>
      </header>

      <form
        className="grid grid-cols-1 gap-2 rounded-xl bg-white p-3 ring-1 ring-slate-200 sm:grid-cols-6"
        onSubmit={(e) => {
          e.preventDefault()
          apply(draft)
        }}
      >
        <label className="text-xs font-bold text-slate-600 sm:col-span-2">
          الموظف
          <input className={input} value={draft.who} placeholder="الاسم…"
            onChange={(e) => setDraft({ ...draft, who: e.target.value })} />
        </label>
        <label className="text-xs font-bold text-slate-600 sm:col-span-2">
          العملية
          <input className={input} value={draft.action} placeholder="مثال: bookings"
            onChange={(e) => setDraft({ ...draft, action: e.target.value })} />
        </label>
        <label className="text-xs font-bold text-slate-600 sm:col-span-2">
          النتيجة
          <select className={input} value={draft.outcome}
            onChange={(e) => setDraft({ ...draft, outcome: e.target.value as Filters['outcome'] })}>
            <option value="">الكل</option>
            <option value="ok">نجحت</option>
            <option value="denied">مرفوضة</option>
            <option value="failed">فشلت</option>
          </select>
        </label>
        <label className="text-xs font-bold text-slate-600 sm:col-span-2">
          من تاريخ
          <input type="date" className={input} value={draft.from}
            onChange={(e) => setDraft({ ...draft, from: e.target.value })} />
        </label>
        <label className="text-xs font-bold text-slate-600 sm:col-span-2">
          إلى تاريخ
          <input type="date" className={input} value={draft.to}
            onChange={(e) => setDraft({ ...draft, to: e.target.value })} />
        </label>
        <div className="flex items-end gap-2 sm:col-span-2">
          <button type="submit" disabled={loading}
            className="flex-1 rounded-xl bg-[#0f2040] px-3 py-2 text-sm font-bold text-white disabled:opacity-60">
            تطبيق
          </button>
          <button type="button" disabled={loading}
            className="flex-1 rounded-xl bg-slate-100 px-3 py-2 text-sm font-bold text-slate-700 ring-1 ring-slate-200"
            onClick={() => {
              setDraft(empty)
              apply(empty)
            }}>
            مسح
          </button>
        </div>
      </form>

      {error && (
        <div role="alert" className="rounded-xl bg-red-50 p-3 text-sm font-bold text-red-700">
          {error}{' '}
          <button className="underline" onClick={() => {
            setLoading(true)
            setReload((n) => n + 1)
          }}>أعد المحاولة</button>
        </div>
      )}
      {!rows && !error && <p role="status" className="text-sm text-slate-500">جارٍ تحميل السجل…</p>}
      {rows && (
        <>
          <p className="text-xs text-slate-500">
            {rows.length ? `المعروض ${num(rows.length)} سطراً، الأحدث أولاً.` : 'لا توجد سطور ضمن هذه الفلاتر.'}
          </p>
          <ul className="space-y-2">
            {rows.map((r) => (
              <li key={r.id} className="rounded-xl bg-white p-3 ring-1 ring-slate-200">
                <div className="flex flex-wrap items-center gap-2">
                  <span className={`rounded-full px-2 py-0.5 text-xs font-bold ring-1 ${outcomeTone[r.outcome]}`}>
                    {outcomeText[r.outcome]}
                  </span>
                  <strong className="text-sm text-slate-900">{r.actor ?? (r.actorId ? 'موظف محذوف' : 'زائر غير مسجَّل')}</strong>
                  {r.stealth && <span className="text-xs text-slate-500">(دخول المالك بحساب موظف)</span>}
                  <span className="text-xs text-slate-500">{time(r.at)}</span>
                </div>
                <p className="mt-1 text-sm text-slate-800">{r.actionAr || r.action}</p>
                <p className="mt-1 text-xs text-slate-500" dir="rtl">
                  {methodText[r.method] ?? r.method}
                  {r.targetId && <> · السجل <bdi className="font-mono">{r.targetId}</bdi></>}
                  {' · '}الرمز <bdi className="tabular-nums">{r.status}</bdi>
                  {r.ip && <> · العنوان <bdi className="font-mono">{r.ip}</bdi></>}
                  {' · '}<bdi className="font-mono">{r.action}</bdi>
                </p>
              </li>
            ))}
          </ul>
          {more && (
            <button disabled={loading}
              className="w-full rounded-xl bg-slate-100 px-3 py-2 text-sm font-bold text-slate-700 ring-1 ring-slate-200 disabled:opacity-60"
              onClick={() => {
                setLoading(true)
                setBefore(rows[rows.length - 1].at)
              }}>
              {loading ? 'جارٍ التحميل…' : 'عرض الأقدم'}
            </button>
          )}
        </>
      )}
    </div>
  )
}
