import ScoreLoadError from '../components/ScoreLoadError'
import { useEffect, useState } from 'react'
import { api, type StaffScore } from '../api'
import PctWhy from '../ui/PctWhy'
import RoleSplit, { SummaryCard } from '../components/RoleSplit'

// ═══ 📈 مؤشرات أداء الموظف — طلب (ع) 10-08 ═══
// ماتركس يحلل كل شي عن الموظف وينطي «نسبة اعتمادية»: الحضور والانصراف،
// الجرد والعدّة، الفواتير والتقارير، توجيهات المسؤولين، الـKPI، الشكاوى،
// المشاكل ويا الزملاء، الإجازات. والمهارات وإجازة السوق والليدرية تنعرض
// معلومات بس (ما تدخل بالنسبة حتى ما ينظلم أحد).

const tone = (v: number | null) => (v == null ? 'text-slate-400' : v >= 85 ? 'text-emerald-600' : v >= 65 ? 'text-amber-600' : 'text-red-600')
const bar = (v: number) => (v >= 85 ? 'bg-emerald-500' : v >= 65 ? 'bg-amber-500' : 'bg-red-500')

// شلون ينحسب كل مؤشر بالسيرفر (BuildReliability بـ matrix_score_groups.go)
const PART_WHY: Record<string, string> = {
  ATTENDANCE: 'نقاط ماتركس الي أخذها على تسجيل الحضور ÷ أعلى نقاط ممكنة بالشهر (كل يوم دوام إله نقاط).',
  INVENTORY: 'نقاط ماتركس الي أخذها على جرد عدّته ÷ أعلى نقاط ممكنة (كل جرد مطلوب إله نقاط).',
  PAPER: 'نقاط ماتركس على تخليص ورق الحجز (تقرير/فاتورة) بوقته ÷ أعلى نقاط ممكنة.',
  TASK_DUE: 'نقاط ماتركس على تخليص المهام والتوجيهات بوقتها ÷ أعلى نقاط ممكنة.',
  COMPLAINTS: 'تبدي ١٠٠ وتنقص ٢٥ عن كل شكوى زبون عليه بالشهر (أوطى شي صفر).',
  LEAVES: 'تبدي ١٠٠؛ أول يومين إجازة بالشهر طبيعي، وكل يوم زايد ينقص ١٠ (أوطى شي صفر).',
  PEERS: 'تبدي ١٠٠ وتنقص ٢٥ عن كل مشكلة وظيفية ويا زملائه.',
  TOOLS: 'تبدي ١٠٠ وتنقص ٢٥ عن كل عدّة ضاعت أو تلفت عليه.',
  KPI: 'تبدي ١٠٠ وتنقص ٢٠ عن كل نقطة KPI عليه.',
}

function Card({ s }: { s: StaffScore }) {
  const [open, setOpen] = useState(false)
  const r = s.reliability
  return (
    <div className="rounded-2xl border border-slate-200 bg-white p-4 shadow-sm">
      <div className="flex w-full items-center justify-between gap-3 text-right">
        <button type="button" onClick={() => setOpen((o) => !o)} className="min-w-0 flex-1 text-right">
          <p className="truncate text-base font-extrabold text-slate-800">{s.name}</p>
          <div className="mt-1 flex flex-wrap gap-1 text-[11px]">
            {s.isLeader && <span className="rounded-full bg-indigo-100 px-2 py-0.5 font-bold text-indigo-700">👑 ليدر</span>}
            <span className={`rounded-full px-2 py-0.5 font-bold ${s.hasLicense ? 'bg-emerald-50 text-emerald-700' : 'bg-slate-100 text-slate-500'}`}>{s.hasLicense ? '🚗 عنده إجازة سوق' : '🚫 بلا إجازة سوق'}</span>
            <span className="rounded-full bg-sky-50 px-2 py-0.5 font-bold text-sky-700">🧰 {s.skills ?? 0} مهارة/خدمة</span>
          </div>
        </button>
        <div className="shrink-0 text-center">
          <p className={`text-3xl font-black tabular-nums ${tone(r)}`}>
            <PctWhy title={`اعتمادية ${s.name}`} value={r == null ? null : Math.round(r)}
              formula={r == null ? <>ماكو بيانات كافية هالشهر حتى تنحسب.</> : <>معدل بسيط لـ {s.reliabilityParts.length} مؤشر: ({s.reliabilityParts.map((p) => Math.round(p.pct)).join(' + ')}) ÷ {s.reliabilityParts.length} = {Math.round(r)}%.</>}
              meaning={<>شكد تكدر تعتمد على هالموظف بالتزامه. ٨٥ وفوگ عالية (أخضر)، ٦٥–٨٥ وسط، أقل من ٦٥ تحتاج متابعة. أي مؤشر ينزل (غياب، شكوى، ورق متأخر…) يسحب المعدل وياه. المهارات وإجازة السوق والليدرية ما تدخل بيها.</>}
              source={<>نقاط ماتركس للشهر (الحضور، الجرد، الورق، المهام) + الشكاوى والإجازات والمشاكل وضياع العدّة ونقاط الـKPI المسجلة عليه بالنظام.</>}>
              <ul className="space-y-1 text-xs">{s.reliabilityParts.map((p) => <li key={p.key}>• {p.label}: <b>{Math.round(p.pct)}%</b> — {p.detail}</li>)}</ul>
            </PctWhy>
          </p>
          <p className="text-[10px] text-slate-400">الاعتمادية</p>
        </div>
      </div>
      <div className="mt-3 space-y-1.5">
        {(open ? s.reliabilityParts : s.reliabilityParts.slice().sort((a, b) => a.pct - b.pct).slice(0, 3)).map((p) => (
          <div key={p.key}>
            <div className="flex justify-between text-xs"><span className="text-slate-600">{p.label}</span><PctWhy title={p.label} value={Math.round(p.pct)} className="font-bold tabular-nums"
              formula={<>{PART_WHY[p.key] ?? 'تنحسب بالسيرفر من سجلات هالموظف.'} هسه: {p.detail} → {Math.round(p.pct)}%.</>}
              meaning={<>جزء من نسبة الاعتمادية؛ كل ما يعلى أحسن، وينزل وية كل تقصير ينحسب بهالمؤشر.</>}
              source={<>سجلات هالموظف بالشهر المختار (نقاط ماتركس أو الشكاوى/الإجازات/المشاكل/العدّة/الـKPI حسب المؤشر).</>} /></div>
            <div className="h-1.5 rounded-full bg-slate-100"><div className={`h-1.5 rounded-full ${bar(p.pct)}`} style={{ width: `${Math.max(2, p.pct)}%` }} /></div>
            {open && <p className="text-[11px] text-slate-400">{p.detail}</p>}
          </div>
        ))}
      </div>
      <button type="button" onClick={() => setOpen((o) => !o)} className="mt-2 text-xs font-bold text-sky-700">{open ? '▲ أقل' : `▼ كل المؤشرات (${s.reliabilityParts.length})`}</button>
    </div>
  )
}

export default function EmployeeIndicatorsPage() {
  const [rows, setRows] = useState<StaffScore[] | null>(null)
  const [month, setMonth] = useState('')
  const [err, setErr] = useState('')
  const [shownMonth, setShownMonth] = useState('')
  const [reload, setReload] = useState(0)
  useEffect(() => {
    let alive = true
    // (دازاي 11-19) الديكور معزولين بخيار وحدهم — مو ويا فنيين الشعبة الهندسية
    api.getStaffScoreBoard(month).then((b) => { if (!alive) return; setShownMonth(b.month); setRows(b.staff.filter((s) => s.role !== 'ADMIN' && s.role !== 'OWNER')
      .map((s) => (s.group === 'DECOR' ? { ...s, role: 'DECOR' } : s))) })
      .catch((e) => { if (alive) setErr(e instanceof Error ? e.message : 'تعذر') })
    return () => { alive = false }
  }, [month, reload])
  const rated = (rows ?? []).filter((s) => s.reliability != null)
  const avg = rated.length ? rated.reduce((a, s) => a + (s.reliability ?? 0), 0) / rated.length : null

  return (
    <div dir="rtl" className="space-y-4">
      <div className="rounded-2xl bg-gradient-to-l from-[#0f2040] to-indigo-800 p-5 text-white shadow">
        <h2 className="text-2xl font-extrabold">📈 مؤشرات أداء الموظف</h2>
        <p className="mt-1 text-sm text-indigo-100">ماتركس يحلل التزام كل موظف ويطلع نسبة اعتمادية. اضغط على البطاقة حتى تشوف كل مؤشر ومنين جاي. الاعتمادية رقم منفصل، مو التقييم النهائي.</p>
        <input type="month" value={month || shownMonth} onChange={(e) => { if (!e.target.value) return; setRows(null); setErr(''); setMonth(e.target.value) }} className="mt-3 rounded-lg px-2 py-1 text-sm text-slate-800" />
      </div>
      {err && <ScoreLoadError onRetry={() => { setErr(''); setReload((n) => n + 1) }} />}
      {err ? null : rows === null ? <p className="text-slate-400">جاري التحميل…</p> : (
        <>
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
            <SummaryCard label="موظفين" value={rows?.length ?? 0} />
            <SummaryCard label="معدل الاعتمادية" value={<PctWhy title="معدل الاعتمادية" value={avg == null ? null : Math.round(avg)}
              formula={<>مجموع اعتمادية {rated.length} موظف عنده نسبة ÷ {rated.length} = {avg == null ? '—' : Math.round(avg)}%. الموظف الي ماعنده بيانات كافية ما يدخل.</>}
              meaning={<>معدل التزام الكادر كله بالشهر. ٨٥ وفوگ زين، أقل من ٦٥ يحتاج وقفة.</>}
              source={<>نسب الاعتمادية الي بالبطاقات جوة (بلا المدراء والمالك).</>} />} tone={avg == null ? undefined : avg >= 85 ? 'good' : avg >= 65 ? 'mid' : 'bad'} />
            <SummaryCard label="اعتمادية عالية (٨٥+)" value={rated.filter((s) => (s.reliability ?? 0) >= 85).length} tone="good" />
            <SummaryCard label="تحتاج متابعة (<٦٥)" value={rated.filter((s) => (s.reliability ?? 0) < 65).length} tone="bad" />
          </div>
          <RoleSplit items={rows ?? []}>
            {(list) => (
              <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-3">
                {list.slice().sort((a, b) => (a.reliability ?? 101) - (b.reliability ?? 101)).map((s) => <Card key={s.id} s={s} />)}
              </div>
            )}
          </RoleSplit>
        </>
      )}
    </div>
  )
}
