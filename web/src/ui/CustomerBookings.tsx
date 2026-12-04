import { api } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Loading, fmtDate } from './kit'

// سجل حجوزات الزبون (CUSTOMERS ٢.٤) — بلا فلوس. open = المفتوحة بس (تنبيه قبل تسجيل حجز ثاني).
export type Hist = { id: string; code: string; kind: string; status: string; statusAr: string; appointment: string | null; services: string; leader: string | null; createdAt: string; doneAt: string | null }

const TONE: Record<string, string> = { done: 'ok', closed: 'ok', cancelled: '', new: 'warn', waiting: 'warn', confirmed: 'primary', in_progress: 'primary' }

export function CustomerBookings({ customerId }: { customerId: string }) {
  const d = useLoad(() => api<{ list: Hist[] }>('/customers/' + customerId + '/bookings'), [customerId])
  return (
    <div className="stack">
      <strong>الحجوزات {d.data && '(' + d.data.list.length + ')'}</strong>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.length === 0 ? <div className="hint">ما إله حجوزات</div> : d.data.list.map((h) => (
        <div key={h.id} className="spread hint" style={{ gap: 8, flexWrap: 'wrap' }}>
          <span><code>{h.code}</code> {h.kind} · {h.services || '—'}{h.leader && ' · ' + h.leader}</span>
          <span><span className={'badge ' + (TONE[h.status] ?? '')}>{h.statusAr}</span> {fmtDate(h.doneAt ?? h.appointment ?? h.createdAt)}</span>
        </div>
      ))}
    </div>
  )
}

export function OpenBookingsWarning({ customerId }: { customerId: string }) {
  const d = useLoad(() => api<{ list: Hist[] }>('/bookings-open/' + customerId), [customerId])
  const l = d.data?.list ?? []
  if (l.length === 0) return null
  return (
    <div className="alert warn" style={{ display: 'block' }}>
      ⚠️ هذا الزبون عنده {l.length} حجز مفتوح: {l.map((h) => h.code + ' (' + h.statusAr + (h.services ? ' — ' + h.services : '') + ')').join('، ')}. تأكد إنه مو نفس الطلب قبل ما تسجّل.
    </div>
  )
}
