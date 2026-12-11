import { useEffect, useState } from 'react'
import { api, type StaffScoreDetail } from '../api'
import { ScoreBreakdown } from '../pages/StaffScorePage'
import { useSession, isAdminOrOwner } from '../session'
import { swallow } from '../utils/swallow'
import PctWhy from '../ui/PctWhy'
import ScoreSteps from './ScoreSteps'
import ScoreLoadError from './ScoreLoadError'

// «🏅 تقييمي هالشهر» — الموظف يشوف رقمه وليش، وشلون يرفعه. ما يشوف غيره.
export default function MyScoreCard() {
  const [d, setD] = useState<StaffScoreDetail | null>(null)
  const [open, setOpen] = useState(false)
  const { employee } = useSession()
  const [loading, setLoading] = useState(true)
  const [failed, setFailed] = useState(false)
  const [reload, setReload] = useState(0)
  useEffect(() => {
    let alive = true
    // نفس رقم ونفس شهر لوحة الإدارة — ما نخفيه إذا بعده ماكو نقاط
    api.getMyScore().then((r) => { if (alive) { setLoading(false); setD(r?.score ?? null) } })
      .catch((e) => { swallow(e); if (alive) { setLoading(false); setFailed(true) } })
    return () => { alive = false }
  }, [reload])
  // الأدمن والمالك ما ينقيّمون
  if (isAdminOrOwner(employee)) return null
  if (loading) return <p dir="rtl" className="rounded-2xl border border-slate-200 bg-white p-3 text-sm text-slate-500">جاري تحميل تقييمك…</p>
  if (failed) return <ScoreLoadError onRetry={() => { setFailed(false); setLoading(true); setReload((n) => n + 1) }} />
  if (!d) return null
  const v = d.final ?? 0
  const color = v >= 80 ? '#059669' : v >= 60 ? '#d97706' : '#dc2626'
  const tip = d.topLosses[0]
  return (
    <div dir="rtl" className="rounded-2xl border border-slate-200 bg-white p-3 shadow-sm">
      <button type="button" onClick={() => setOpen(!open)} className="flex w-full items-center justify-between gap-3 text-right">
        <span>
          <b className="text-sm text-slate-800">🏅 تقييمي النهائي — شهر {d.month}</b>
          <span className="block text-[11px] text-slate-500">{d.techParts ? 'البنود ٨٠٪ + رأي ماتركس ٢٠٪' : '٦٠٪ من عملك المسجّل + ٤٠٪ من تقييم مسؤولك'}{d.reliability != null && <> · 🛡️ الالتزام (رقم منفصل، وليس التقييم النهائي) <b><PctWhy title="الالتزام" value={Math.round(d.reliability)}
            formula={<>معدّل {d.reliabilityParts.length} جزء: ({d.reliabilityParts.map((p) => `${Math.round(p.pct)}`).join(' + ')}) ÷ {d.reliabilityParts.length} = <b>{Math.round(d.reliability)}%</b></>}
            meaning={<>إلى أي حد يمكن الاعتماد عليك في الأساسيات: الحضور، والجرد، والأوراق، والمهام، والشكاوى، والإجازات، والمشكلات مع الزملاء، والعُدّة، والـKPI. يبدأ كل جزء من ١٠٠ وينخفض بقدر ما عليك.</>}
            source={<>سجلات هذا الشهر: الحضور، جرد العدّة، أوراق الحجوزات، المهام، شكاوى الزبائن، الإجازات، والملاحظات الوظيفية.</>}>
            <ul className="space-y-0.5 text-xs">{d.reliabilityParts.map((p) => <li key={p.key}>• {p.label}: <b>{Math.round(p.pct)}%</b> — {p.detail}</li>)}</ul>
          </PctWhy></b></>}{tip && <> · أكثر ما خفّضه: <b>{tip.title}</b></>}</span>
        </span>
        <b className="text-2xl" style={{ color }}>{d.final == null ? <span className="text-sm text-slate-500">{d.lowEvidence ? 'لا توجد بيانات كافية بعد' : 'لا يوجد تقييم'}</span> : <PctWhy title="تقييمي هذا الشهر" value={Math.round(d.final)}
          formula={<ScoreSteps d={d} />}
          meaning={<>رقمك هذا الشهر. ٨٠% فما فوق أخضر، و٦٠–٧٩ برتقالي، وأقل أحمر. ترفعه حين تكسب نقاط ماتركس (عمل في وقته، أوراق كاملة…)، ويقيّمك مسؤولوك تقييماً جيداً، وتحضر في وقتك، ويُدخل عملك للشركة بقدر راتبك.{tip ? ` أكثر ما خفّضه: ${tip.title}.` : ''}{d.prevFinal != null ? ` الشهر الماضي كان ${Math.round(d.prevFinal)}%.` : ''}{d.trend != null && Math.abs(d.trend) >= 2 ? (d.trend > 0 ? ` 📈 صاعد ${Math.round(d.trend)} عن معدّلك بآخر ٣ أشهر — كمّل!` : ` 📉 نازل ${Math.round(-d.trend)} عن معدّلك بآخر ٣ أشهر.`) : ''}</>}
          source={<>نقاط ماتركس المسجّلة عليك هذا الشهر من الحجوزات والحضور والمهام، وتقييمات مسؤوليك (من ١ إلى ٥)، وسجل حضورك مقابل جدولك. وتفتح التفصيل الكامل بالضغط على البطاقة.</>} />}</b>
      </button>
      {tip?.advice && !open && <p className="mt-1 text-xs text-violet-800">💡 {tip.advice}</p>}
      {open && <div className="mt-3"><ScoreBreakdown d={d} mine /></div>}
    </div>
  )
}
