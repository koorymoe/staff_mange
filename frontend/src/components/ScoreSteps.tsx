import type { StaffScore } from '../apiTypes'

// ═══ خطوات التقييم النهائي بنفس ترتيب الخادم (دازاي 11-16) ═══
// «٧٨٪ بالحسبة وطالع ٤٢٪» — الحسبة چانت تعرض أول سطر بس. الخادم يحسب بهالترتيب
// (matrix_score_service.compute): ماتركس والبشر ← + الشغل الإضافي ← × تغطية الراتب ← الانضباط.
const r = (n: number) => Math.round(n)

export default function ScoreSteps({ d }: { d: StaffScore }) {
  const m = d.matrixPct, h = d.humanPct
  // (دازاي 11-18) الفني: مجموع البنود بأوزانها (tech_score.go) بدل ٦٠/٤٠
  const techBase = d.techParts?.reduce((s, p) => s + p.pct * p.weight / 100, 0)
  const base = techBase ?? (m != null && h != null ? 0.6 * m + 0.4 * h : m ?? h ?? 0)
  const afterAbsence = base + (d.absenceAdj ?? 0)
  const afterExtra = Math.min(100, afterAbsence + (d.extraBonus ?? 0))
  const afterRevenue = afterExtra + (d.revenueAdj ?? 0)
  const ds = d.discipline?.score ?? null
  // بلا نهائي ما نعرض مجموع — چان يطلع كأنه التقييم
  if (d.final == null) {
    return (
      <div className="space-y-1">
        <p>{d.lowEvidence ? 'لا توجد بيانات كافية بعد لإصدار التقييم النهائي.' : 'لا يوجد تقييم نهائي لهذا الشهر.'}</p>
        {d.techParts?.map((p) => <p key={p.key}>{p.label}: {r(p.pct)}%{p.detail ? ` (${p.detail})` : ''}</p>)}
      </div>
    )
  }
  return (
    <ol className="list-decimal space-y-1 pr-4">
      {d.techParts ? <li>
        {d.techParts.map((p) => <span key={p.key} className="block">{p.label}: {r(p.pct)}% × {r(p.weight)} = {(p.pct * p.weight / 100).toFixed(1)}{p.detail ? ` (${p.detail})` : ''}</span>)}
        {!!d.matrixNotes?.length && <span className="block text-amber-700">ماتركس: {d.matrixNotes.join(' · ')}</span>}
        المجموع = <b>{r(base)}%</b>
      </li> : <li>{m != null && h != null
        ? <>ماتركس {r(m)}% ({d.earned} من {d.max} نقطة) × ٦٠٪ + تقييم البشر {r(h)}% (معدّل {d.humanAvg?.toFixed(1)} من ٥ بـ{d.humanCount} تقييم) × ٤٠٪ = <b>{r(base)}%</b></>
        : m != null ? <>ماتركس فقط: {r(m)}% ({d.earned} من {d.max} نقطة){d.aiOnly ? ' — تقييمه من ماتركس فقط' : ' — لا يوجد تقييم بشري هذا الشهر'} = <b>{r(base)}%</b></>
        : <>تقييم البشر فقط: {r(h ?? 0)}% = <b>{r(base)}%</b></>}</li>}
      {!!d.absenceAdj && <li>− {r(Math.abs(d.absenceAdj))} بسبب الغياب الطويل = <b>{r(afterAbsence)}%</b></li>}
      {!!d.extraBonus && <li>+ {r(d.extraBonus)} نقطة عمل إضافي خارج دوره ({d.extraJobs} مهمة، نقطة لكل واحدة حتى ٥) = <b>{r(afterExtra)}%</b></li>}
      {!!d.revenueAdj && <li>{d.revenueAdj > 0
        ? <>+ {r(d.revenueAdj)} لأنه أدخل للشركة أكثر من راتبه (تغطية {r(d.salaryCoverage ?? 0)}٪)</>
        : <>× تغطية الراتب: أدخل للشركة {r(d.salaryCoverage ?? 0)}٪ من راتبه{d.revenueTarget && d.revenueTarget !== 100 ? ` والهدف ${r(d.revenueTarget)}٪` : ''}، فينخفض الرقم بنسبة النقص (حتى النصف) → − {r(Math.abs(d.revenueAdj))}</>} = <b>{r(afterRevenue)}%</b></li>}
      {d.revenueGrace && <li>تغطية الراتب {r(d.salaryCoverage ?? 0)}٪ — في أول أسبوع من الفترة لا تُنقص الرقم (لم يتسنَّ له بعد أن يعمل ويُدخل)</li>}
      {ds != null && <li>الانضباط في الدوام: {r(afterRevenue)}% × ٨٥٪ + انضباطه {r(ds)}% × ١٥٪ = <b>{r(d.final ?? 0)}%</b></li>}
    </ol>
  )
}
