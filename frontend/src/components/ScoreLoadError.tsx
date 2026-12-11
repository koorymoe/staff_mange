// التقييم ما وصل من السيرفر — «—» وحدها چانت تنفهم «ماكو تقييم»
export default function ScoreLoadError({ onRetry }: { onRetry: () => void }) {
  return (
    <div dir="rtl" role="alert" className="flex flex-wrap items-center justify-between gap-2 rounded-2xl border border-slate-200 bg-white p-3 text-sm text-slate-700">
      <span>⚠️ تعذّر تحميل التقييم. وهذا لا يعني أنه لا يوجد تقييم.</span>
      <button type="button" onClick={onRetry} className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm font-bold text-slate-700">🔄 إعادة المحاولة</button>
    </div>
  )
}
