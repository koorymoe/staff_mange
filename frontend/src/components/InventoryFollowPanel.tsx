import { useEffect, useMemo, useState } from 'react'
import { api, apiRequest } from '../api'
import { useSession, hasRole, isAdminOrOwner } from '../session'
import { fmtDateTime } from '../utils/date'
import { ageDays, byShortageAge } from '../utils/shortageAge'

// ═══ متابعة الجرد الحقيقي — (ع) 10-16 ═══
// الجرد الي يسوّيه الموظف من «جردي» أو قبل الطلعة من «مهامي». كل بطاقة
// تفلتر القائمة تحتها — الرقم = القائمة.
interface Check {
  id: string; employeeId: string; employeeName: string; complete: boolean; missingItems: string | null
  checkedAt: string; bookingId: string | null; bookingCode: string | null; today: boolean
  /** (بلاغ #45 — 11-16) النقص انحل: باليد أو جرد أحدث سكّره */
  resolved?: boolean
}
interface NotChecked { employeeId: string; name: string; bookings: string }
interface Data { days: number; checks: Check[]; notCheckedToday: NotChecked[] }
type F = 'today' | 'missing' | 'incomplete' | 'all'

// (دازاي 11-15) التاريخ من utils/date.ts (عربي، توقيت بغداد)
const fmt = (s: string) => fmtDateTime(s, { naiveUtc: true, dateStyle: 'short', timeStyle: 'short' })

export default function InventoryFollowPanel() {
  const [d, setD] = useState<Data | null>(null)
  const [err, setErr] = useState('')
  const [f, setF] = useState<F>('today')
  const [q, setQ] = useState('')
  const [reload, setReload] = useState(0)
  const [busy, setBusy] = useState<string | null>(null)
  // (طلب ماتركس 0ef76f3b-3 — 11-18) فلتر النواقص حسب عمرها، الأقدم أول
  const [minAge, setMinAge] = useState(0)
  const [now] = useState(() => Date.now())
  // (بلاغ #45 — 11-16) «تم الحل» هنا هم — نفس حارس الخادم (inventory.post_checks_by_id_resolve)
  const { employee, permissions } = useSession()
  const canResolve = isAdminOrOwner(employee) || hasRole(employee, 'HR_COORDINATOR', 'PROCUREMENT_ADMIN') || permissions.includes('inventory')
  useEffect(() => { apiRequest<Data>('/inventory/checks/follow?days=30').then(setD).catch((e) => setErr(e instanceof Error ? e.message : 'تعذر الجلب')) }, [reload])
  const resolve = async (id: string) => {
    if (busy) return
    setBusy(id)
    try { await api.resolveInventoryCheck(id); setReload((n) => n + 1) }
    catch (e) { setErr(e instanceof Error ? e.message : 'تعذر') }
    finally { setBusy(null) }
  }

  const lists = useMemo(() => {
    const c = d?.checks ?? []
    // «جرود ناقصة» = النقص بعده مفتوح بس — الي انحل (باليد أو بجرد أحدث) يطلع بـ«كل الجرود»
    return { today: c.filter((x) => x.today), incomplete: c.filter((x) => !x.complete && !x.resolved), all: c }
  }, [d])
  if (err) return <p className="rounded-xl bg-red-50 p-3 text-sm text-red-700">{err}</p>
  if (!d) return <p className="py-8 text-center text-slate-400">جاري الجلب…</p>

  const tile = (k: F, label: string, n: number, tone: string, hint: string) => (
    <button onClick={() => setF(k)} className={`rounded-2xl border p-4 text-right transition ${tone} ${f === k ? 'ring-2 ring-brand-500' : 'hover:shadow'}`}>
      <p className="text-[12px] font-extrabold">{label}</p>
      <p className="mt-1 text-3xl font-black tabular-nums text-[#0f2040]">{n}</p>
      <p className="text-[11px] text-slate-500">{hint}</p>
    </button>
  )
  const match = (s: string) => !q.trim() || s.includes(q.trim())
  const base = f === 'incomplete' ? byShortageAge(lists.incomplete, minAge, now) : f === 'missing' ? [] : lists[f]
  const rows = base.filter((c) => match(`${c.employeeName} ${c.missingItems ?? ''} ${c.bookingCode ?? ''}`))
  const missing = d.notCheckedToday.filter((m) => match(`${m.name} ${m.bookings}`))

  return (
    <div className="space-y-3" dir="rtl">
      <p className="rounded-xl bg-sky-50 px-4 py-2 text-[12.5px] text-sky-900">
        الجرد الذي يجريه الموظف من «جردي» أو قبل الخروج من «مهامي». «لم يجردوا اليوم» = فني أو ليدر لديه حجز موعده اليوم ولم يسجّل جرد اليوم.
      </p>
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        {tile('today', 'جرود اليوم', lists.today.length, 'border-sky-200 bg-sky-50/60', 'سجّلوا جرد اليوم')}
        {tile('missing', 'لم يجردوا اليوم', d.notCheckedToday.length, d.notCheckedToday.length ? 'border-red-200 bg-red-50/60' : 'border-emerald-200 bg-emerald-50/50', 'عندهم شغل اليوم وما جردوا')}
        {tile('incomplete', 'جرود ناقصة', lists.incomplete.length, lists.incomplete.length ? 'border-amber-200 bg-amber-50/60' : 'border-slate-200 bg-white', `آخر ${d.days} يوماً — نقص لم يُحل بعد`)}
        {tile('all', 'كل الجرود', lists.all.length, 'border-slate-200 bg-white', `آخر ${d.days} يوم`)}
      </div>
      <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="بحث بالاسم أو الأداة أو الحجز…" className="w-full rounded-xl border border-slate-200 px-3 py-2 text-sm" />
      {f === 'incomplete' && (
        <div className="flex flex-wrap items-center gap-2 text-xs">
          <span className="font-bold text-slate-600">عمر النقص:</span>
          {[[0, 'الكل'], [2, 'أكثر من يومين'], [7, 'أكثر من أسبوع'], [14, 'أكثر من أسبوعين']].map(([v, l]) => (
            <button key={v} type="button" onClick={() => setMinAge(Number(v))}
              className={`rounded-full border px-3 py-1 font-bold ${minAge === v ? 'border-amber-400 bg-amber-100 text-amber-900' : 'border-slate-200 bg-white text-slate-600'}`}>{l}</button>
          ))}
          <span className="text-slate-400">· الأقدم أول</span>
        </div>
      )}
      <div className="rounded-2xl border border-slate-200 bg-white">
        {f === 'missing' ? (
          missing.length === 0 ? <p className="p-6 text-center text-emerald-700">كل من لديه عمل اليوم أجرى الجرد ✓</p> : (
            <ul className="divide-y divide-slate-100">
              {missing.map((m) => (
                <li key={m.employeeId} className="flex flex-wrap items-center justify-between gap-2 p-3">
                  <b className="text-red-700">❌ {m.name}</b>
                  <span className="text-xs text-slate-500">حجوزات اليوم: {m.bookings}</span>
                </li>
              ))}
            </ul>
          )
        ) : rows.length === 0 ? <p className="p-6 text-center text-slate-400">لا توجد عمليات جرد</p> : (
          <ul className="divide-y divide-slate-100">
            {rows.map((c) => (
              <li key={c.id} className="flex flex-wrap items-start justify-between gap-2 p-3">
                <span>
                  <b className="text-slate-800">{c.employeeName}</b>
                  <span className="block text-xs text-slate-400">{fmt(c.checkedAt)}{c.bookingCode ? ` · قبل حجز ${c.bookingCode}` : ' · جرد عام'}</span>
                  {!c.complete && c.missingItems && <span className="mt-1 block text-xs text-amber-800">ناقص: {c.missingItems}</span>}
                  {!c.complete && !c.resolved && <span className="mt-0.5 block text-[11px] font-bold text-red-700">مفتوح من {ageDays(c.checkedAt, now)} يوم</span>}
                </span>
                <span className="flex flex-col items-end gap-1.5">
                  <span className={`rounded-full px-3 py-1 text-xs font-bold ${c.complete ? 'bg-emerald-50 text-emerald-700' : c.resolved ? 'bg-sky-50 text-sky-700' : 'bg-amber-100 text-amber-800'}`}>{c.complete ? '✓ مكتمل' : c.resolved ? '✓ حُلّ' : '⚠ ناقص'}</span>
                  {!c.complete && !c.resolved && canResolve && (
                    <button type="button" onClick={() => void resolve(c.id)} disabled={busy === c.id}
                      className="rounded-lg bg-emerald-600 px-3 py-1 text-xs font-bold text-white hover:bg-emerald-700 disabled:opacity-50">
                      {busy === c.id ? 'جاري…' : 'تم الحل ✓'}
                    </button>
                  )}
                </span>
              </li>
            ))}
          </ul>
        )}
      </div>
    </div>
  )
}
