import { useEffect, useState } from 'react'
import { api, type CrewRecommendation, type CrewSuggestion } from '../api'
import MatrixNote from './MatrixNote'
import PctWhy from '../ui/PctWhy'

// ═══ ماتركس — «مقترح ماتركس» للكادر ═══
// ⚠️ الأب يرسمه بس لمن يعبر حارس التكليف (ADMIN/OWNER أو coordinator
// أو crew_management) — نفس حارس GET /api/ai/crew-recommendation.
// الضغط على الاقتراح ما يكلّف: بس يجهّز الاختيار والمنسّق يثبّت.

export default function CrewSuggestionChips({ bookingId, onPick }: { bookingId: string; onPick: (s: CrewSuggestion) => void }) {
  const [data, setData] = useState<CrewRecommendation | null | undefined>(undefined)

  useEffect(() => {
    let alive = true
    api.getCrewRecommendation(bookingId)
      .then((r) => { if (alive) setData(r) })
      .catch(() => { if (alive) setData(null) })
    return () => { alive = false }
  }, [bookingId])

  if (data === undefined || data === null) return null
  if (data.insufficient) {
    return <MatrixNote className="mt-2 !text-[11px]">مقترحي: {data.note || 'لا توجد بيانات كافية'}</MatrixNote>
  }

  const row = (label: string, list: CrewSuggestion[]) => list.length > 0 && (
    <div className="flex flex-wrap items-center gap-1.5">
      <span className="text-[11px] font-bold text-slate-500">{label}</span>
      {list.map((s) => (
        <button key={s.employeeId} type="button" onClick={() => onPick(s)}
          title={s.reasons.join(' · ')}
          className="rounded-full bg-violet-50 px-2.5 py-1 text-[11px] font-bold text-violet-700 ring-1 ring-violet-200 hover:bg-violet-100">
          {s.name}
          <span className="mr-1 font-normal text-violet-500">
            {s.doneCount > 0 ? `${s.doneCount} منجز` : 'بلا خبرة مسجّلة'}
            {s.problemRatePct != null && <> · مشاكل <PctWhy title={`نسبة مشاكل ${s.name}`} value={s.problemRatePct} suffix="٪"
              formula={<>من أصل {s.doneCount} حجز منجز من الخدمة نفسها في آخر سنة (وهو ضمن كادرها)، ما عليه إشارة توقف عمل أو شكوى ÷ {s.doneCount} = <b>{s.problemRatePct}٪</b>. التفصيل: {s.reasons.find((x) => x.startsWith('توقف/شكوى')) ?? '—'}</>}
              meaning={<>كلما قلّت كان أفضل — أي إن عمله نادراً ما يتوقف أو يُشتكى منه. وهذه النسبة تخفض نقاطه في الاقتراح. ولا تُحسب إلا إذا كان لديه ٥ حجوزات منجزة أو أكثر من هذه الخدمة.</>}
              source={<>الحجوزات المنجزة من جدول الحجوزات للخدمة نفسها في آخر ٣٦٥ يوماً التي هو ضمن كادرها، وما عليه منها توقف عمل أو شكوى زبون.</>} /></>}
            {` · ${s.dayLoad ? `${s.dayLoad} حجز باليوم` : 'متفرّغ'}`}
          </span>
        </button>
      ))}
    </div>
  )

  return (
    <div className="mt-2 space-y-1.5 rounded-xl border border-violet-100 bg-violet-50/40 px-3 py-2">
      <p className="text-[11px] font-extrabold text-violet-800">🧠 مقترح ماتركس{data.serviceName ? ` لـ«${data.serviceName}»` : ''} — اضغط حتى تجهّزه، والتثبيت إلك</p>
      {row('ليدر:', data.leaders)}
      {row('فني:', data.technicians)}
    </div>
  )
}
