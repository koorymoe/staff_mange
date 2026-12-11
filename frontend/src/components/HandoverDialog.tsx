import Modal from '../ui/Modal'
import { useEffect, useState } from 'react'
import { api, type Booking } from '../api'
import BookingCodeChip from './BookingCodeChip'
import { swallow } from '../utils/swallow'

import { notify } from '../ui/notify'
// ═══ ترحيل الحجز للتقني (قرار (ع) 10-07) ═══
// الإداري تواصل ويا الزبون والمشكلة ما يعرفون الفنيين يحلّوها: يرحّله لتقني
// أو مسؤول خدمة. من هنا الحجز برقبة التقني — يتواصل، يكشف، ويعالج.

export default function HandoverDialog({ booking, onClose, onDone }: { booking: Booking; onClose: () => void; onDone: (b: Booking) => void }) {
  const [to, setTo] = useState('')
  const [why, setWhy] = useState('')
  const [busy, setBusy] = useState(false)
  const [people, setPeople] = useState<{ id: string; name: string; position: string }[]>([])
  useEffect(() => { void api.getHandoverCandidates().then(setPeople).catch(swallow) }, [])
  const go = async () => {
    if (!to || !why.trim()) return
    setBusy(true)
    try {
      const b = await api.handoverBooking(booking.id, to, why.trim())
      notify(`الحجز ${booking.code} انرحّل — صار برقبة التقني`, 'success')
      onDone(b)
    } catch (e) {
      notify(e instanceof Error ? e.message : 'تعذر الترحيل')
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal title={<>🛠️ رحّل للتقني — حجز <BookingCodeChip code={booking.code} /></>} onClose={() => onClose()} size="md" busy={busy}>
        <p className="mt-1 text-xs text-slate-500">
          يخرج الحجز من مسؤوليتك ويصبح من مسؤولية التقني: يتواصل مع الزبون، ويكتب الكشف، ويعالج.
          وتُحسب أنت على سرعة تواصلك وسرعة الترحيل. {booking.confirmationContactedAt ? '' : '⚠️ لازم تضغط «تواصلت مع الزبون» أول.'}
        </p>
        <label className="mt-4 block text-sm font-bold text-slate-700">ما مشكلة الزبون؟</label>
        <textarea value={why} onChange={(e) => setWhy(e.target.value)} rows={3} className="mt-1 w-full rounded-lg border border-slate-300 p-2 text-sm" placeholder="مثلاً: الكاميرات تنطفئ ليلاً ولم يجد الفنيون السبب" />
        <label className="mt-3 block text-sm font-bold text-slate-700">التقني</label>
        <select value={to} onChange={(e) => setTo(e.target.value)} className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm">
          <option value="">— اختار تقني أو مسؤول خدمة —</option>
          {people.map((p) => <option key={p.id} value={p.id}>{p.name} ({p.position})</option>)}
        </select>
        <div className="mt-4 flex gap-2">
          <button onClick={() => void go()} disabled={!to || !why.trim() || busy} className="flex-1 rounded-lg bg-orange-600 px-4 py-2.5 text-sm font-bold text-white disabled:opacity-50">
            {busy ? 'جاري الترحيل…' : '🛠️ رحّل'}
          </button>
          <button onClick={onClose} disabled={busy} className="rounded-lg border border-slate-300 px-4 py-2.5 text-sm font-bold text-slate-600">إلغاء</button>
        </div>
    </Modal>
  )
}

/** شارة «عند فلان» للحجز المرحّل. */
export function HandoverBadge({ booking }: { booking: Booking }) {
  if (!booking.handoverTo) return null
  return (
    <span className="rounded-full bg-orange-100 px-3 py-1 text-xs font-bold text-orange-800" title={booking.handoverReason ?? ''}>
      🛠️ عند {booking.handoverTo.name}{handoverStage(booking)}
    </span>
  )
}

// handoverStage وين واصل التقني — حتى الإداري والمراقب يفتهمون بنظرة.
function handoverStage(b: Booking): string {
  if (b.techDiagnosedAt) return ' · انكشف'
  if (b.techVisitedAt) return ' · وصل للزبون'
  if (b.techDecision === 'VISIT' && b.techVisitAt) {
    return ' · زيارة ' + new Date(b.techVisitAt).toLocaleString('en-GB', { timeZone: 'Asia/Baghdad', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit' })
  }
  if (b.techContactedAt) return ' · تواصل'
  return ' · ما تواصل بعد'
}
