import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { formulasApi, COLOR_CLASS, type FormulaResult, type RecordResults } from '../formulas'
import { useSession, isAdminOrOwner } from '../session'

// ═══ 🧮 بطاقة نتائج المعادلات على سجل (دازاي 12-13) ═══
// تنحط بأي صفحة سجل: <FormulaResultsCard module="bookings" id={booking.id} />
// تحسب كل معادلات القسم المفعّلة على السجل. للمالك والمدير بس (نفس قاعدة المسار) —
// غيرهم ما تنادي الخادم أصلاً (403 ينحسب مخالفة). وإذا ماكو معادلات بالقسم ما تبين.

function storedAdmin() {
  try { return isAdminOrOwner(JSON.parse(localStorage.getItem('currentEmployee') || 'null')) } catch { return false }
}

export function FormulaValue({ r }: { r: FormulaResult }) {
  if (r.error) return <span className="text-amber-700" title={r.error}>⚠️ {r.error}</span>
  if (r.resultType === 'color' && typeof r.value === 'string') {
    return <span className="inline-flex items-center gap-1.5"><span className={`inline-block h-3 w-3 rounded-full ${COLOR_CLASS[r.value] ?? 'bg-slate-300'}`} />{r.display}</span>
  }
  if (r.resultType === 'yesno' && typeof r.value === 'boolean') {
    return <span className={r.value ? 'font-bold text-emerald-700' : 'text-slate-500'}>{r.value ? '✔ صح' : '✘ غلط'}</span>
  }
  return <span className="font-bold tabular-nums">{r.display}</span>
}

export default function FormulaResultsCard({ module, id, className = '', variant = 'blue', stamp }: {
  module: string; id: string | null | undefined; className?: string
  // cmd: بشكل مركز القيادة (ألوانه منفصلة عن نظام الشركة) · stamp: يتغيّر = يعيد الحساب
  variant?: 'blue' | 'cmd'; stamp?: unknown
}) {
  const { employee } = useSession()
  // مركز القيادة ينرسم برّا SessionContext — نقرا الموظف المخزّن بالدخول (للعرض بس؛ الحارس بالخادم)
  const allowed = variant === 'cmd' ? storedAdmin() : isAdminOrOwner(employee)
  const [data, setData] = useState<RecordResults | null>(null)
  useEffect(() => {
    if (!allowed || !id) return
    let alive = true
    const load = variant === 'cmd' ? formulasApi.commandResults : formulasApi.results
    load(module, id).then((d) => { if (alive) setData(d) }).catch(() => { if (alive) setData(null) })
    return () => { alive = false }
  }, [allowed, module, id, stamp, variant])
  if (!allowed || !id || !data || data.results.length === 0 || data.record?.id !== id) return null
  if (variant === 'cmd') {
    return (
      <div className={`card ${className}`} dir="rtl">
        <div className="row" style={{ justifyContent: 'space-between', marginBottom: 10 }}>
          <h3>🧮 المعادلات</h3>
          <span className="muted" style={{ fontSize: 12 }}>تتعدّل من نظام الشركة ← 🧮 المعادلات</span>
        </div>
        <div className="grid2">
          {data.results.map((r) => (
            <div key={r.formulaId} className="row" style={{ justifyContent: 'space-between', gap: 8 }}>
              <span className="muted">{r.name}</span>
              <FormulaValue r={r} />
            </div>
          ))}
        </div>
      </div>
    )
  }
  return (
    <section className={`rounded-xl border border-violet-200 bg-violet-50/60 p-3 text-sm ${className}`} dir="rtl">
      <div className="mb-2 flex items-center justify-between">
        <h3 className="font-bold text-violet-900">🧮 المعادلات</h3>
        <Link to={`/formulas?module=${module}`} className="text-xs text-violet-700 underline">تعديل المعادلات</Link>
      </div>
      <ul className="grid gap-1.5 sm:grid-cols-2">
        {data.results.map((r) => (
          <li key={r.formulaId} className="flex items-center justify-between gap-2 rounded-lg bg-white px-2.5 py-1.5 shadow-sm">
            <span className="text-slate-700">{r.name}</span>
            <FormulaValue r={r} />
          </li>
        ))}
      </ul>
    </section>
  )
}
