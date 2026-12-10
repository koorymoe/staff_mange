import Modal from '../ui/Modal'
import { useState } from 'react'
import { bookingDone } from '../bookingDone'
import { api, type Booking, type BookingProgressReport } from '../api'
import BookingCodeChip from './BookingCodeChip'
import { ExecutionSheetForm } from './ExecutionSheet'
import { emptySheet, sheetMissing, PROJECT_STATUS, type ExecutionSheetData } from '../utils/executionSheet'
import { parseAmount } from '../utils/money'

// ═══ الإنجاز الجزئي — «خلصنا جزء والباقي باچر» ═══
//
// قبل هاي الشاشة، الليدر آخر اليوم عنده خيارين وكلاهما غلط: يأشّر «تم
// الإنجاز» على شغل ناقص (فتطلع فاتورة على شي ما انخلص)، أو «توقف
// العمل» (فيبين وكأن الشغل فشل).
//
// والمعلومة الأهم كانت تضيع بالحالتين: **وين وصلوا؟** فالكادر الي
// يطلع باچر يبدي من الصفر ويسأل الزبون «شنو سووا أمس؟».
//
// لهذا «شنو انخلص» و«شنو باقي» إلزاميين — بدونهم التقرير ما ينفع أحد،
// وهو كل سبب وجود هاي الميزة.
export default function PartialCompleteDialog({
  booking,
  onDone,
  onClose,
}: {
  booking: Booking
  onDone: (report: BookingProgressReport) => void
  onClose: () => void
}) {
  const [workDone, setWorkDone] = useState('')
  const [remaining, setRemaining] = useState('')
  const [percent, setPercent] = useState(50)
  const [blockers, setBlockers] = useState('')
  const [materials, setMaterials] = useState('')
  const [amount, setAmount] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)
  // (ع 10-16) تقرير المشروع اليومي بنفس نموذج المشرف الأصلي
  const [sheet, setSheet] = useState<ExecutionSheetData>(() => {
    const s = emptySheet(booking)
    return { ...s, data: { ...s.data, projectStatus: PROJECT_STATUS[1] } }
  })

  const submit = async () => {
    if (workDone.trim().length < 3) return setError('اكتب ما أُنجز اليوم')
    if (remaining.trim().length < 3) return setError('اكتب ما تبقّى — يعتمد عليه الكادر التالي')
    const miss = sheetMissing(sheet)
    if (miss) return setError(miss)
    setBusy(true); setError(null)
    try {
      const report = await api.partialCompleteBooking(booking.id, {
        workDone: workDone.trim(),
        remainingWork: remaining.trim(),
        percentDone: percent,
        blockers: blockers.trim() || undefined,
        materialsUsed: materials.trim() || undefined,
        amountCollected: amount.trim() ? parseAmount(amount) : undefined,
        sheet: { ...sheet, amountReceived: sheet.amountReceived || amount.trim() },
      })
      onDone(report)
      bookingDone()
    } catch (e) {
      setError(e instanceof Error ? e.message : 'تعذر تسجيل الإنجاز الجزئي')
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal title={<>🔄 إنجاز جزئي — حجز <BookingCodeChip code={booking.code} /></>} onClose={onClose} size="xl" busy={busy} closeOnBackdrop={false}>
        <p className="mt-1 text-xs text-slate-500">
          سيعود الحجز إلى إداري الحجوزات لتنسيق يوم جديد، ويصل تقريرك هذا إلى الكادر الذي سيُكمل.
        </p>

        <label className="mt-4 block text-sm font-bold text-slate-700">
          ما الذي أُنجز اليوم؟ <span className="text-red-500">*</span>
        </label>
        <textarea
          value={workDone}
          onChange={(e) => setWorkDone(e.target.value)}
          rows={3}
          placeholder="مثال: انسلكت ٦ كاميرات بالطابق الأول، وانركّب الراك والـDVR"
          className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-brand-500"
        />

        <label className="mt-3 block text-sm font-bold text-slate-700">
          ما الذي تبقّى؟ <span className="text-red-500">*</span>
        </label>
        <textarea
          value={remaining}
          onChange={(e) => setRemaining(e.target.value)}
          rows={3}
          placeholder="مثال: باقي ٤ كاميرات بالطابق الثاني + البرمجة والتسليم للزبون"
          className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-brand-500"
        />

        <label className="mt-3 block text-sm font-bold text-slate-700">
          ما النسبة المنجزة؟ <span className="text-brand-700">{percent}٪</span>
        </label>
        <input
          type="range"
          min={1}
          max={99}
          value={percent}
          onChange={(e) => setPercent(Number(e.target.value))}
          className="mt-1 w-full"
        />
        <p className="text-[11px] text-slate-400">
          ١٠٠٪ يعني الاكتمال — وفي هذه الحالة استخدم «تم الإنجاز» لا الإنجاز الجزئي.
        </p>

        <label className="mt-3 block text-sm font-bold text-slate-700">هل عرقل شيءٌ العمل؟</label>
        <input
          value={blockers}
          onChange={(e) => setBlockers(e.target.value)}
          placeholder="مثال: الكهرباء مقطوعة، أو الزبون ما فتح غرفة السيرفر"
          className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-brand-500"
        />

        <label className="mt-3 block text-sm font-bold text-slate-700">المواد المستهلكة</label>
        <input
          value={materials}
          onChange={(e) => setMaterials(e.target.value)}
          placeholder="مثال: ٨٠ متر كيبل، ٦ قواعد"
          className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-brand-500"
        />

        <label className="mt-3 block text-sm font-bold text-slate-700">مبلغ مستلم اليوم (إن وجد)</label>
        <input
          inputMode="numeric"
          value={amount}
          onChange={(e) => setAmount(e.target.value)}
          className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-brand-500"
        />

        <div className="mt-5 border-t border-slate-200 pt-4">
          <ExecutionSheetForm value={sheet} onChange={setSheet} />
        </div>

        {error && <p className="mt-3 rounded-lg bg-red-50 p-2 text-sm font-bold text-red-700">{error}</p>}

        <div className="mt-4 flex gap-2">
          <button
            onClick={submit}
            disabled={busy}
            className="flex-1 rounded-lg bg-gradient-to-l from-amber-500 to-amber-700 px-4 py-2.5 text-sm font-bold text-white disabled:opacity-50"
          >
            {busy ? 'جاري التسجيل...' : '🔄 سجّل الإنجاز الجزئي'}
          </button>
          <button onClick={onClose} className="rounded-lg border border-slate-300 px-4 py-2.5 text-sm font-bold text-slate-600">
            إلغاء
          </button>
        </div>
    </Modal>
  )
}
