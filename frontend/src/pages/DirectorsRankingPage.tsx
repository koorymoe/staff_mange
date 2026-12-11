import { Fragment, useEffect, useState } from 'react'
import { apiRequest } from '../api'
import ScoreLoadError from '../components/ScoreLoadError'
import { thisPeriod } from '../utils/format'

// 🏆 تصنيف المدراء (دازاي 11-01): مدير إدارة مقابل مدير إدارة — على الهيكل الجديد
// (دازاي 11-04): «ماريد بس ارقام، اريد اشوف على شنو اعتمد» + تصنيف النواب + تملي الشاشة.
type Evidence = { label: string; value: string; note?: string; more?: string[] }
type Criterion = {
  key: string
  label: string
  weight: number
  score: number | null
  detail: string
  formula: string
  evidence: Evidence[]
}
type Row = {
  rank: number
  divisionName: string
  employeeName: string
  acting: boolean
  people: number
  total: number | null
  criteria: Criterion[]
  divisionTotal?: number | null
  /** (11-19) مجموعة الموظف بالتقييم — تبويب «الموظفين» ينقسم بيها */
  group?: string
  groupLabel?: string
  /** (دازاي 11-19) تغيّر دوره بالشهر: الرقم على دوره الحالي، والسابق بزر */
  roleNow?: string
  roleFrom?: string
  prev?: Row

  ownTotal?: number | null
}
type Ranking = { period: string; rows: Row[]; deputies: Row[]; units?: Row[]; staff?: Row[] }

const tone = (v: number | null | undefined) =>
  v === null || v === undefined ? 'text-slate-400' : v >= 75 ? 'text-green-600' : v >= 50 ? 'text-amber-600' : 'text-red-600'
const bar = (v: number | null | undefined) =>
  v === null || v === undefined ? 'bg-slate-300' : v >= 75 ? 'bg-green-600' : v >= 50 ? 'bg-amber-500' : 'bg-red-600'
const medal = (r: number) => (r === 1 ? '🥇' : r === 2 ? '🥈' : r === 3 ? '🥉' : `#${r}`)

function CriterionTile({ c, open, onClick }: { c: Criterion; open: boolean; onClick: () => void }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={`rounded-xl border p-3 text-right transition ${open ? 'border-brand-500 bg-brand-50' : 'border-slate-200 bg-white hover:border-brand-300'}`}
    >
      <div className="flex items-center justify-between gap-2 text-sm">
        <span className="font-semibold text-slate-700">
          {c.label} <span className="text-xs font-normal text-slate-400">{c.weight}٪</span>
        </span>
        <b className={tone(c.score)}>{c.score === null ? '—' : c.score}</b>
      </div>
      <div className="mt-2 h-1.5 overflow-hidden rounded bg-slate-200">
        <div className={`h-full ${bar(c.score)}`} style={{ width: `${c.score ?? 0}%` }} />
      </div>
      <div className="mt-1 flex items-center justify-between text-xs text-slate-500">
        <span>{c.detail}</span>
        <span className="text-brand-600">{open ? 'سدّ ▲' : 'التفاصيل ▼'}</span>
      </div>
    </button>
  )
}

function EvidencePanel({ c }: { c: Criterion }) {
  // (دازاي 11-19) الضغط على السطر يفتح الشغلات الي نقّصت رقمه (منو، شنو، متى)
  const [openRow, setOpenRow] = useState<number | null>(null)
  return (
    <div className="mt-3 rounded-xl border border-brand-200 bg-brand-50/40 p-4">
      <div className="text-sm font-bold text-slate-800">علامَ اعتمد «{c.label}»</div>
      <div className="mt-1 text-xs text-slate-600">
        <b>المعادلة:</b> {c.formula}
      </div>
      {c.score === null && (
        <div className="mt-2 text-xs text-slate-500">لا توجد بيانات لهذا المعيار هذا الشهر، فلم يُحتسب عليه (حتى لا يُظلم بصفر).</div>
      )}
      {c.evidence.length === 0 ? (
        <div className="mt-3 text-sm text-slate-500">لا توجد سطور تفصيلية — {c.detail}.</div>
      ) : (
        <table className="mt-3 w-full text-sm">
          <thead>
            <tr className="border-b border-slate-200 text-right text-xs text-slate-500">
              <th className="py-1.5 font-semibold">البند</th>
              <th className="py-1.5 font-semibold">القيمة</th>
              <th className="py-1.5 font-semibold">ملاحظة</th>
            </tr>
          </thead>
          <tbody>
            {c.evidence.map((e, i) => (
              <Fragment key={i}>
                <tr className={`border-b border-slate-100 last:border-0 ${e.more?.length ? 'cursor-pointer hover:bg-slate-500/10' : ''}`}
                  onClick={() => e.more?.length && setOpenRow(openRow === i ? null : i)}>
                  <td className="py-1.5 text-slate-800">{e.label}{e.more?.length ? <span className="mr-1 text-xs text-brand-600">{openRow === i ? '▲' : '▼'}</span> : null}</td>
                  <td className="py-1.5 font-semibold text-slate-800">{e.value}</td>
                  <td className="py-1.5 text-xs text-slate-500">{e.note ?? ''}</td>
                </tr>
                {openRow === i && e.more && (
                  <tr><td colSpan={3} className="pb-2">
                    <p className="mb-1 text-[11px] font-bold text-slate-500">الأعمال التي أنقصت الرقم (آخر ٨ لكل نوع):</p>
                    <ul className="space-y-0.5 rounded-lg bg-white p-2 text-xs text-slate-600">
                      {e.more.map((m, k) => <li key={k}>• {m}</li>)}
                    </ul>
                  </td></tr>
                )}
              </Fragment>
            ))}
          </tbody>
        </table>
      )}
    </div>
  )
}

function PersonCard({ r: cur, deputy, unit, staff }: { r: Row; deputy: boolean; unit?: boolean; staff?: boolean }) {
  const [open, setOpen] = useState<string | null>(null)
  const [showPrev, setShowPrev] = useState(false)
  const r = showPrev && cur.prev ? cur.prev : cur
  const openC = r.criteria.find((c) => c.key === open)
  return (
    <div className="rounded-2xl border border-slate-200 bg-white p-4 shadow-[0_4px_20px_rgba(15,32,64,0.05)]">
      <div className="flex flex-wrap items-center gap-3">
        <span className="min-w-[40px] text-2xl">{r.rank ? medal(r.rank) : '—'}</span>
        <div className="min-w-[160px] flex-1">
          <b className="text-slate-800">{r.employeeName}</b>
          {r.acting && <span className="ms-2 text-xs text-amber-600">بالوكالة</span>}
          <div className="text-xs text-slate-500">
            {unit || staff ? r.divisionName : deputy ? `نائب ${r.divisionName}` : `مدير ${r.divisionName} · ${r.people} موظف`}
          </div>
        </div>
        {deputy && (
          <div className="text-xs text-slate-500">
            الإدارة <b className={tone(r.divisionTotal)}>{r.divisionTotal ?? '—'}</b> · شغله هو{' '}
            <b className={tone(r.ownTotal)}>{r.ownTotal ?? '—'}</b>
          </div>
        )}
        <span className={`text-3xl font-bold ${tone(r.total)}`}>{r.total === null ? 'لا توجد بيانات' : r.total}</span>
      </div>
      {cur.prev && (
        <div className="mt-2 flex flex-wrap items-center gap-2 text-xs">
          <span className="font-bold text-slate-500">🔁 تغيّر دوره بالشهر:</span>
          <button type="button" onClick={() => { setShowPrev(false); setOpen(null) }}
            className={`rounded-lg px-3 py-1 font-bold ${!showPrev ? 'bg-[#0f2040] text-white' : 'bg-slate-100 text-slate-600'}`}>
            دوره الآن: {cur.roleNow} (من {cur.roleFrom})
          </button>
          <button type="button" onClick={() => { setShowPrev(true); setOpen(null) }}
            className={`rounded-lg px-3 py-1 font-bold ${showPrev ? 'bg-[#0f2040] text-white' : 'bg-slate-100 text-slate-600'}`}>
            دوره السابق: {cur.prev.groupLabel} ({cur.prev.roleFrom}) · {cur.prev.total ?? '—'}
          </button>
        </div>
      )}
      <div className="mt-3 grid gap-2 [grid-template-columns:repeat(auto-fit,minmax(190px,1fr))]">
        {r.criteria.map((c) => (
          <CriterionTile key={c.key} c={c} open={open === c.key} onClick={() => setOpen(open === c.key ? null : c.key)} />
        ))}
      </div>
      {openC && <EvidencePanel c={openC} />}
    </div>
  )
}

export default function DirectorsRankingPage() {
  const [period, setPeriod] = useState(thisPeriod())
  const [tab, setTab] = useState<'directors' | 'deputies' | 'units' | 'staff'>('directors')
  const [data, setData] = useState<Ranking | null>(null)
  const [error, setError] = useState('')
  const [reload, setReload] = useState(0)
  useEffect(() => {
    let alive = true
    apiRequest<Ranking>(`/org/directors-ranking?period=${period}`)
      .then((d) => alive && setData(d))
      .catch((e: Error) => alive && setError(e.message))
    return () => {
      alive = false
    }
  }, [period, reload])
  // (دازاي 11-19) «كل فئة تنقسم وحدها»: الموظفين بمجاميعهم — المبيعات، الفنيين، الليدرية، الديكور…
  const [group, setGroup] = useState('')
  const staffGroups = (() => {
    const m = new Map<string, { label: string; n: number }>()
    for (const r of data?.staff ?? []) {
      const k = r.group ?? 'OTHERS'
      m.set(k, { label: r.groupLabel ?? k, n: (m.get(k)?.n ?? 0) + 1 })
    }
    return [...m.entries()].sort((a, b) => b[1].n - a[1].n)
  })()
  const pickedGroup = staffGroups.some(([k]) => k === group) ? group : (staffGroups[0]?.[0] ?? '')
  const all = (tab === 'directors' ? data?.rows : tab === 'deputies' ? data?.deputies : tab === 'staff' ? data?.staff : data?.units) ?? []
  const rows = tab === 'staff' ? all.filter((r) => (r.group ?? 'OTHERS') === pickedGroup) : all
  return (
    <div className="w-full px-4 py-4 md:px-6">
      <div className="flex flex-wrap items-center gap-3">
        <h1 className="m-0 text-xl font-bold text-slate-800">🏆 تصنيف القيادة</h1>
        <input
          type="month"
          value={period}
          className="rounded-lg border border-slate-300 px-2 py-1 text-sm"
          onChange={(e) => {
            if (!e.target.value) return
            setData(null)
            setError('')
            setPeriod(e.target.value)
          }}
        />
        <div className="flex gap-1 rounded-xl bg-slate-100 p-1">
          {(
            [
              ['directors', `المدراء (${data?.rows.length ?? 0})`],
              ['deputies', `النواب (${data?.deputies?.length ?? 0})`],
              ['units', `مدراء ونواب الوحدات (${data?.units?.length ?? 0})`],
              ['staff', `الموظفين (${data?.staff?.length ?? 0})`],
            ] as const
          ).map(([k, l]) => (
            <button
              key={k}
              type="button"
              onClick={() => setTab(k)}
              className={`rounded-lg px-4 py-1.5 text-sm font-semibold ${tab === k ? 'bg-[#0f2040] text-white shadow' : 'text-slate-600'}`}
            >
              {l}
            </button>
          ))}
        </div>
      </div>
      <p className="mt-2 text-sm font-semibold text-slate-700">هذا رقم «تصنيف القيادة» لشهر {period}، وهو غير التقييم الشهري النهائي.</p>
      <p className="mt-2 text-sm text-slate-500">
        {tab === 'directors'
          ? 'مدير كل إدارة مقارنة بالبقية، حسب: المخرجات ٣٠٪ · إنجاز الخطة ٢٠٪ · السرعة ١٥٪ · نسبة ما حُلّ منها ١٥٪ · المشكلات والأعمال الفائتة ١٠٪ · الشكاوى والتأخير ١٠٪ · انضباط الكادر ١٠٪. المجموع ١١٠، ويُقسم الرقم على أوزان المعايير التي لها بيانات.'
          : tab === 'deputies'
            ? 'النائب: نصف الرقم من إدارته (٥٠٪)، ونصفه من عمله هو: تقييمه الشهري ٣٠٪ وبنود الخطة المسندة إليه ٢٠٪.'
            : tab === 'staff'
              ? 'كل موظف بطريقة المدراء نفسها، على عمله هو: المخرجات (تقييمه الشهري) ٣٠٪ · اتباع الخطة والتعليمات (بنوده في الخطة + المهام التي أسندها إليه مديره) ٢٠٪ · السرعة ١٥٪ · نسبة ما حُلّ منها ١٥٪ · المشكلات والأعمال الفائتة ١٠٪ · الشكاوى والتأخير ١٠٪ · الانضباط ١٠٪. المجموع ١١٠، ويُقسم الرقم على أوزان المعايير التي لها بيانات.'
              : 'مدير ونائب كل وحدة على خطة تحسين وحدتهم: بنوده بالخطة ٥٠٪ (خلص بموعده = ١٠٠، متأخر = −١٠ لكل يوم) · الخطة كاملة ٢٠٪ · تقييمه الشهري ٣٠٪.'}{' '}
        المعيار الذي لا بيانات له لا يُحتسب عليه. ولا يُقيَّم مدير النظام ولا المالك. <b>اضغط على أي معيار لترى علامَ اعتمد.</b>
      </p>
      {tab === 'staff' && staffGroups.length > 1 && (
        <div className="mt-3 flex flex-wrap gap-2">
          {staffGroups.map(([k, g]) => (
            <button key={k} type="button" onClick={() => setGroup(k)}
              className={`rounded-xl px-3 py-1.5 text-sm font-bold ${k === pickedGroup ? 'bg-[#0f2040] text-white shadow' : 'bg-slate-100 text-slate-600'}`}>
              {g.label} ({g.n})
            </button>
          ))}
        </div>
      )}
      {error && <div className="mt-4"><ScoreLoadError onRetry={() => { setError(''); setReload((n) => n + 1) }} /></div>}
      {!data && !error && <div className="mt-4 text-slate-400">جاري التحميل…</div>}
      {data && rows.length === 0 && (
        <div className="mt-4 text-slate-500">{tab === 'directors' ? 'لا يوجد مدراء إدارات معيّنون في الهيكل بعد.' : tab === 'deputies' ? 'لا يوجد نواب إدارات معيّنون في الهيكل بعد.' : tab === 'staff' ? 'لا يوجد موظفون.' : 'لا يوجد مدراء أو نواب وحدات معيّنون في الهيكل بعد.'}</div>
      )}
      <div className="mt-4 grid gap-3">
        {rows.map((r) => (
          <PersonCard key={`${tab}-${r.divisionName}-${r.employeeName}`} r={r} deputy={tab === 'deputies'} unit={tab === 'units'} staff={tab === 'staff'} />
        ))}
      </div>
    </div>
  )
}
