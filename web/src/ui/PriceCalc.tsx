import { post } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge } from './kit'

export type QuoteGroup = { serviceId: string; lines: { item: string; qty: number }[] }
type Quote = { total: number; lines: { item: string; total: number }[] }

const money = (n: number) => n.toLocaleString('en-US') + ' د.ع'

// مراجعة الهجوم L47: حاسبة السعر (قواعد الخدمات ٤) — السعر يبين قبل الحفظ، من السيرفر (POST /services/quote، لكل موظف)
// فنفس الحساب اللي ينحفظ بسعر اليوم. خدمة بلا سعر ساري = رسالة واضحة، مو صفر.
export function useQuote(groups: QuoteGroup[]) {
  const gs = groups
    .map((g) => ({ serviceId: g.serviceId, lines: g.lines.filter((l) => l.item && l.qty > 0) }))
    .filter((g) => g.serviceId && g.lines.length > 0)
  const q = useLoad(() => Promise.all(gs.map((g) => post<Quote>('/services/quote', g))), [gs])
  return { total: q.data?.reduce((t, x) => t + x.total, 0) ?? null, error: q.error, loading: q.loading, empty: gs.length === 0 }
}

export function QuoteTotal({ groups, extra = 0, label = 'السعر بأسعار اليوم' }: { groups: QuoteGroup[]; extra?: number; label?: string }) {
  const q = useQuote(groups)
  if (q.empty && !extra) return null
  return (
    <div className="hint" aria-live="polite">
      {q.error ? <Badge tone="warn">{q.error}</Badge>
        : q.loading && !q.empty ? 'جاري الحساب…'
        : <>{label}: <b>{money((q.total ?? 0) + extra)}</b></>}
    </div>
  )
}
