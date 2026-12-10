import type { Booking } from '../api'

// ═══ ورق الحجز لليدره (بلاغ #69 — 12-04) ═══
//
// «ما عندي صلاحية اسوي تقرير و فاتورة»: الفني الي صار ليدر حجز (ليدر مهمته)
// چانت «مهامي» تطلعله «باقي عليك الفاتورة/التقرير» (لأنها تسأل `leaderId`
// مال الحجز)، بس شاشة الفاتورة تسأل «ليدر عام؟» (`isLeader`) فما يگدر.
// هسه السؤال واحد بكل مكان: **`leaderId` الحجز = أنا** — والخادم نفس القاعدة.

/** أنا ليدر هذا الحجز بالتعريف الموحّد (booking_leader_id بالخادم)؟ */
export function amBookingLeader(b: Pick<Booking, 'leaderId'> | undefined, employeeId: string | undefined): boolean {
  return !!b && !!employeeId && b.leaderId === employeeId
}

/**
 * يگدر يقرا قائمة «الحجوزات داخل الشركة» (`GET /bookings/internal`)؟ نفس قاعدة
 * الخادم (`bookings.get_internal`) بالضبط.
 *
 * ⚠️ ليش مهم: ٤٠٣ من مسار محروس **يسجّل مخالفة، وثلاث مخالفات تقفل الحساب** —
 * فالشاشة ما تنادي مساراً تعرف إنه راح ينرفض. الفني يجيب حجزه الداخلي من
 * «حجوزاتي» بدلها.
 */
export function canListInternalBookings(role: string | undefined, permissions: readonly string[]): boolean {
  return ['ADMIN', 'OWNER', 'FINANCE', 'MONITOR', 'HR_COORDINATOR'].includes(role ?? '')
    || ['invoice_internal', 'finance', 'finance_audit', 'monitoring', 'auditing'].some((p) => permissions.includes(p))
}

/** رابط فاتورة الحجز من «باقي عليك»: الداخلي لفاتورة «شغل داخل الشركة»، وغيره لفاتورة الحجز. */
export function invoiceLinkFor(b: Pick<Booking, 'id' | 'bookingType'>): string {
  return b.bookingType === 'INTERNAL'
    ? `/leader-invoices/new?internal=1&bookingId=${b.id}`
    : `/leader-invoices/new?mode=booking&bookingId=${b.id}`
}
