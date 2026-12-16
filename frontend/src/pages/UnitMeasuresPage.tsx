import { useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { useSession } from '../session'
import { FormulaValue } from '../components/FormulaResultsCard'
import { formulasApi, DIRECTION_LABELS, type UnitCard, type UnitMeasure, type UnitMeasures } from '../formulas'

// ═══ 📏 مقاس الوحدات (دازاي 12-14) ═══
// «تسويلي بمكتب المدير فدشي اسمه مقاس الوحدات يعني نتيجة هاي المعادلات وتطلع بنسب مئويه».
// كل وحدة: معادلاتها المعتمدة محسوبة على الشهر الحالي (لحد اليوم) والشهر الفات، ونسبة عامة =
// معدل النسب الي إلها اتجاه (الي «الأقل أفضل» تنقلب). البند الي ينتظر اعتماد أو بيانات يبين بسببه.
// للمالك والمدير بس (نفس قاعدة المسار) — والي يعتمد ويعدّل المالك من شاشة المعادلات.

const errMsg = (e: unknown, f: string) => (e instanceof Error ? e.message : f)

function tone(score: number | null) {
  if (score === null) return { bar: 'bg-slate-300', text: 'text-slate-500', ring: 'border-slate-200' }
  if (score >= 80) return { bar: 'bg-emerald-500', text: 'text-emerald-700', ring: 'border-emerald-200' }
  if (score >= 60) return { bar: 'bg-amber-400', text: 'text-amber-700', ring: 'border-amber-200' }
  return { bar: 'bg-red-500', text: 'text-red-700', ring: 'border-red-200' }
}

const pct = (v: number | null) => (v === null ? '—' : `${Math.round(v * 10) / 10}٪`)

function Trend({ m }: { m: UnitMeasure }) {
  if (m.trend === 'better') return <span className="text-emerald-700" title="أفضل من الشهر الماضي">▲</span>
  if (m.trend === 'worse') return <span className="text-red-700" title="أسوأ من الشهر الماضي">▼</span>
  if (m.trend === 'same') return <span className="text-slate-400" title="مثل الشهر الماضي">＝</span>
  return null
}

function MeasureRow({ m }: { m: UnitMeasure }) {
  const [open, setOpen] = useState(false)
  const t = tone(m.score)
  return (
    <li className="rounded-lg border border-slate-100 bg-white">
      <button type="button" onClick={() => setOpen((o) => !o)} className="flex w-full items-center gap-2 px-3 py-2 text-right">
        <span className="flex-1 text-slate-700">{m.name}</span>
        <Trend m={m} />
        <FormulaValue r={m.now} />
      </button>
      {m.score !== null && (
        <div className="mx-3 mb-2 h-1.5 overflow-hidden rounded-full bg-slate-100"><div className={`h-full ${t.bar}`} style={{ width: `${m.score}%` }} /></div>
      )}
      {open && (
        <div className="space-y-1 border-t border-slate-100 px-3 py-2 text-xs text-slate-600">
          {m.description && <p>{m.description}</p>}
          <p>الشهر الماضي: <FormulaValue r={m.prev} /></p>
          {m.direction && <p>{DIRECTION_LABELS[m.direction]}{m.direction === 'down' && m.resultType === 'percent' ? ' — تُحسب في النسبة العامة كـ (١٠٠ − النسبة)' : ''}</p>}
        </div>
      )}
    </li>
  )
}

function Unit({ u, canApprove, canWrite }: { u: UnitCard; canApprove: boolean; canWrite: boolean }) {
  const t = tone(u.score)
  const waiting = u.pending.filter((p) => p.draftId)
  const missing = u.pending.filter((p) => !p.draftId)
  const [showMissing, setShowMissing] = useState(false)
  const delta = u.score !== null && u.prevScore !== null ? Math.round((u.score - u.prevScore) * 10) / 10 : null
  return (
    <section className={`flex flex-col gap-3 rounded-2xl border-2 ${t.ring} bg-white p-4 shadow-sm`} dir="rtl">
      <header className="flex items-start justify-between gap-3">
        <div>
          <h2 className="text-lg font-bold text-slate-800">{u.icon} {u.label}</h2>
          <p className="text-xs text-slate-500">{u.desc}</p>
        </div>
        <div className="text-left">
          <div className={`text-3xl font-black tabular-nums ${t.text}`}>{pct(u.score)}</div>
          {delta !== null && (
            <div className={`text-xs ${delta > 0 ? 'text-emerald-700' : delta < 0 ? 'text-red-700' : 'text-slate-500'}`}>
              {delta > 0 ? '▲' : delta < 0 ? '▼' : '＝'} {Math.abs(delta)} عن الشهر الماضي ({pct(u.prevScore)})
            </div>
          )}
        </div>
      </header>
      {u.score !== null && <div className="h-2 overflow-hidden rounded-full bg-slate-100"><div className={`h-full ${t.bar}`} style={{ width: `${u.score}%` }} /></div>}

      {u.measures.length > 0 ? (
        <ul className="space-y-1.5 text-sm">{u.measures.map((m) => <MeasureRow key={m.formulaId} m={m} />)}</ul>
      ) : (
        <p className="rounded-lg bg-slate-50 px-3 py-2 text-sm text-slate-500">لا توجد معادلات معتمدة لهذه الوحدة بعد.</p>
      )}

      {waiting.length > 0 && (
        <div className="rounded-lg bg-sky-50 px-3 py-2 text-sm text-sky-900">
          <b>🕓 بانتظار الاعتماد ({waiting.length})</b>
          <ul className="mt-1 space-y-0.5">
            {waiting.map((p) => (
              <li key={p.no}>
                {canApprove
                  ? <Link className="underline" to={`/formulas?draft=${p.draftId}`}>بند {p.no}: {p.name}</Link>
                  : <span>بند {p.no}: {p.name}</span>}
              </li>
            ))}
          </ul>
        </div>
      )}
      {missing.length > 0 && (
        <div className="rounded-lg bg-slate-50 px-3 py-2 text-sm text-slate-600">
          <button type="button" className="font-bold" onClick={() => setShowMissing((s) => !s)}>
            📭 بانتظار بيانات غير مسجلة في النظام ({missing.length}) {showMissing ? '▴' : '▾'}
          </button>
          {showMissing && (
            <ul className="mt-1 space-y-1 text-xs">
              {missing.map((p) => <li key={p.no}><b>بند {p.no}: {p.name}</b> — {p.missing}</li>)}
            </ul>
          )}
        </div>
      )}
      {(canWrite || canApprove) && <Link to={`/formulas?module=${u.key}`} className="mt-auto text-xs text-brand-700 underline">🧮 معادلات الوحدة: إضافة أو تعديل</Link>}
    </section>
  )
}

export default function UnitMeasuresPage() {
  const { employee, permissions } = useSession()
  const isOwner = employee?.actualRole === 'OWNER'
  // (دازاي 12-16) صلاحيتا المعادلات يمنحهما المالك للشخص — نفس قاعدة الخادم
  const canWrite = isOwner || permissions.includes('formulas_write')
  const canApprove = isOwner || permissions.includes('formulas_approve')
  const [data, setData] = useState<UnitMeasures | null>(null)
  const [err, setErr] = useState<string | null>(null)
  const [reload, setReload] = useState(0)
  useEffect(() => {
    let alive = true
    formulasApi.units()
      .then((d) => { if (alive) { setData(d); setErr(null) } })
      .catch((e) => { if (alive) setErr(errMsg(e, 'تعذر الجلب')) })
    return () => { alive = false }
  }, [reload])

  const waiting = data?.units.reduce((n, u) => n + u.pending.filter((p) => p.draftId).length, 0) ?? 0
  return (
    <div className="mx-auto max-w-7xl space-y-4 p-4" dir="rtl">
      <header className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-2xl font-bold text-slate-800">📏 مقاس الوحدات</h1>
          <p className="text-sm text-slate-500">
            نتائج معادلات كل وحدة لهذا الشهر{data ? ` (${data.month}، حتى اليوم)` : ''} مقارنة بالشهر الماضي. النسبة العامة = معدل النسب ذات الاتجاه،
            والنسبة التي «الأقل فيها أفضل» تُقلب. اضغط على أي معادلة لتعرف كيف حُسبت.
          </p>
        </div>
        <button type="button" onClick={() => setReload((n) => n + 1)} className="rounded-lg bg-slate-100 px-3 py-1.5 text-sm font-bold text-slate-700 hover:bg-slate-200">🔄 تحديث</button>
      </header>
      {err && <p className="rounded-lg bg-red-50 px-3 py-2 text-red-700">{err}</p>}
      {!data && !err && <p className="text-slate-500">⏳</p>}
      {data && waiting > 0 && (
        <div className="rounded-xl border border-sky-200 bg-sky-50 px-4 py-3 text-sm text-sky-900">
          📑 {waiting} معادلة من «السجل الموحد» بانتظار {canApprove ? 'اعتمادك' : 'الاعتماد'}. لا تدخل أي معادلة في الحساب قبل اعتمادها.
        </div>
      )}
      {data && (
        <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
          {data.units.map((u) => <Unit key={u.key} u={u} canApprove={canApprove} canWrite={canWrite} />)}
        </div>
      )}
      <p className="text-xs text-slate-400">الألوان: أخضر ٨٠٪ فأكثر · أصفر ٦٠–٨٠٪ · أحمر أقل من ٦٠٪.</p>
    </div>
  )
}
