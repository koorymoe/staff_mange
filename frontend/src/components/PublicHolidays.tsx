import { useEffect, useState } from 'react'
import { api, type PublicHoliday } from '../api'
import { useSession } from '../session'

// ═══ العطل الرسمية (المرحلة ٦ب — 12-11) ═══
// قاعدة البناء الجديد (ATTENDANCE.md ١.٥): المالك يحدد العطلة (يوم + اسم). في يومها لا يُحسب
// أحد غائباً، ومن يداوم يُحسب حضوره عادياً بلا تأخير. لا حذف ولا تعديل: الإيقاف بسبب.
// العرض للجميع، والإضافة والإيقاف للمالك فقط (نفس حارس الخادم) — فلا يظهر الزر لغيره.

const fmtDay = (d: string) =>
  new Date(d + 'T12:00:00').toLocaleDateString('ar-IQ', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' })

export default function PublicHolidays() {
  const { employee } = useSession()
  const isOwner = employee?.actualRole === 'OWNER'
  const [year, setYear] = useState(() => new Date().getFullYear())
  const [rows, setRows] = useState<PublicHoliday[] | null>(null)
  const [reload, setReload] = useState(0)
  const [day, setDay] = useState('')
  const [name, setName] = useState('')
  const [busy, setBusy] = useState(false)
  const [msg, setMsg] = useState('')
  const [stopping, setStopping] = useState<string | null>(null)
  const [reason, setReason] = useState('')

  useEffect(() => {
    let alive = true
    api.publicHolidays(year)
      .then((r) => { if (alive) setRows(r) })
      .catch(() => { if (alive) { setRows([]); setMsg('تعذّر جلب العطل') } })
    return () => { alive = false }
  }, [year, reload])

  const add = async () => {
    if (busy || !day || name.trim().length < 2) return
    setBusy(true)
    try {
      await api.addPublicHoliday(day, name.trim())
      setMsg(`أُضيفت العطلة «${name.trim()}»`)
      setDay(''); setName('')
      setReload((n) => n + 1)
    } catch (e) { setMsg(e instanceof Error ? e.message : 'تعذّر الحفظ') } finally { setBusy(false) }
  }
  const stop = async (h: PublicHoliday) => {
    if (busy || reason.trim().length < 3) return
    setBusy(true)
    try {
      await api.stopPublicHoliday(h.id, reason.trim())
      setMsg(`أُوقفت العطلة «${h.name}»`)
      setStopping(null); setReason('')
      setReload((n) => n + 1)
    } catch (e) { setMsg(e instanceof Error ? e.message : 'تعذّر الإيقاف') } finally { setBusy(false) }
  }

  return (
    <div className="space-y-4">
      <div className="rounded-2xl bg-white p-4 shadow-sm">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="text-lg font-black text-[#0f2040]">🎌 العطل الرسمية</h2>
          <div className="flex items-center gap-2 text-sm">
            <button onClick={() => setYear((y) => y - 1)} className="rounded-lg border border-slate-300 px-2 py-1" aria-label="السنة السابقة">→</button>
            <b className="tabular-nums">{year}</b>
            <button onClick={() => setYear((y) => y + 1)} className="rounded-lg border border-slate-300 px-2 py-1" aria-label="السنة التالية">←</button>
          </div>
        </div>
        <p className="mt-1 text-sm text-slate-500">في يوم العطلة لا يُحسب أحد غائباً، ومن يداوم يُحسب حضوره عادياً بلا تأخير. العطلة لا تُحذف ولا تُعدَّل، بل تُوقف بسبب وتبقى في السجل.</p>
        {isOwner && (
          <div className="mt-3 flex flex-wrap items-end gap-2">
            <label className="text-xs font-bold text-slate-600">اليوم
              <input type="date" value={day} onChange={(e) => setDay(e.target.value)} className="mt-1 block rounded-lg border border-slate-300 px-2 py-1.5 text-sm" />
            </label>
            <label className="flex-1 text-xs font-bold text-slate-600">الاسم
              <input value={name} onChange={(e) => setName(e.target.value)} maxLength={80} placeholder="مثلاً: عيد الفطر" className="mt-1 block w-full rounded-lg border border-slate-300 px-2 py-1.5 text-sm" />
            </label>
            <button onClick={() => void add()} disabled={busy || !day || name.trim().length < 2}
              className="rounded-lg bg-[#0f2040] px-4 py-2 text-sm font-bold text-white disabled:opacity-40">➕ إضافة عطلة</button>
          </div>
        )}
        {msg && <p className="mt-2 text-sm font-bold text-[#2c5aad]" role="status">{msg}</p>}
      </div>

      <div className="overflow-hidden rounded-2xl bg-white shadow-sm">
        {rows === null ? <p className="p-6 text-center text-slate-400">جاري التحميل…</p>
          : rows.length === 0 ? <p className="p-6 text-center text-slate-400">لا توجد عطل رسمية مسجّلة لهذه السنة.</p>
          : (
            <ul className="divide-y divide-slate-100">
              {rows.map((h) => (
                <li key={h.id} className="flex flex-wrap items-center justify-between gap-2 px-4 py-3">
                  <div>
                    <p className={`font-bold ${h.stoppedAt ? 'text-slate-400 line-through' : 'text-[#0f2040]'}`}>{h.name}</p>
                    <p className="text-xs text-slate-500">{fmtDay(h.day)}{h.stoppedAt ? ` · أُوقفت: ${h.stopReason ?? ''}` : ''}</p>
                  </div>
                  {isOwner && !h.stoppedAt && (stopping === h.id ? (
                    <div className="flex items-center gap-2">
                      <input value={reason} onChange={(e) => setReason(e.target.value)} placeholder="سبب الإيقاف" className="rounded-lg border border-slate-300 px-2 py-1 text-sm" />
                      <button onClick={() => void stop(h)} disabled={busy || reason.trim().length < 3} className="rounded-lg bg-red-600 px-3 py-1 text-xs font-bold text-white disabled:opacity-40">تأكيد الإيقاف</button>
                      <button onClick={() => { setStopping(null); setReason('') }} className="text-xs text-slate-500">إلغاء</button>
                    </div>
                  ) : (
                    <button onClick={() => { setStopping(h.id); setReason('') }} className="rounded-lg border border-red-300 px-3 py-1 text-xs font-bold text-red-700">إيقاف</button>
                  ))}
                </li>
              ))}
            </ul>
          )}
      </div>
    </div>
  )
}
