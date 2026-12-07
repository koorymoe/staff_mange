import { Badge, type Tone } from './kit'

// مشترك: الشكوى وحالاتها (قواعد الزبائن ٥).
export type Complaint = {
  id: string; code: string; customerId: string; customerCode: string; customerName: string; bookingRef: string | null; category: string | null
  description: string; vip: boolean; status: 'new' | 'in_progress' | 'handled' | 'closed'; assigneeId: string | null; assignee: string | null
  employeeId: string | null; employee: string | null; employeeConfirmed: boolean; contactDue: string; resolveDue: string; firstContactAt: string | null
  closedAt: string | null; closeKind: 'satisfied' | 'no_answer' | null; createdBy: string; createdAt: string; overdueContact: boolean; overdueResolve: boolean; fixBooking: string | null
  events?: { event: string; actor: string | null; note: string | null; at: string }[]
  objections?: Objection[]
}
export type Objection = { id: string; accountId: string; name: string; reason: string; status: 'pending' | 'accepted' | 'rejected'; decidedBy: string | null; decidedAt: string | null; note: string | null; createdAt: string }
export const OBJ: Record<Objection['status'], [string, string]> = { pending: ['⚖️ اعتراض ينتظر القرار', 'warn'], accepted: ['✅ انقبل — انشال الربط', 'ok'], rejected: ['❌ انرفض', 'danger'] }
export const CSTATUS: Record<Complaint['status'], [string, string]> = {
  new: ['جديدة', 'danger'],
  in_progress: ['قيد المعالجة', 'warn'],
  handled: ['تمت المعالجة', 'primary'],
  closed: ['مغلقة', 'ok'],
}
export const EVENTS: Record<string, string> = {
  created: 'انسجلت', assigned: 'انكلّفت', reassigned: 'تبدّل المكلّف', contacted: 'اتصال بالزبون', note: 'ملاحظة', handled: 'تمت المعالجة',
  reopened: 'رجعت (الزبون مو راضي)', closed: 'انغلقت', employee_linked: 'ربط الموظف', overdue_contact: '⏰ ما انتصل بمهلته', overdue_resolve: '⏰ ما انحلت بمهلتها',
  booking_linked: 'انربط حجز المعالجة', from_followup: 'من متابعة ما بعد الحجز',
  objected: '⚖️ الموظف اعترض على الربط', objection_accepted: '✅ انقبل الاعتراض', objection_rejected: '❌ انرفض الاعتراض',
}
export function StatusBadge({ c }: { c: Complaint }) {
  const [l, tone] = CSTATUS[c.status]
  return (
    <span className="row gap-1">
      {c.vip && <span title="شخصية مهمة">👑</span>}
      <Badge tone={tone as Tone}>{l}</Badge>
      {(c.overdueContact || c.overdueResolve) && <Badge tone="danger">متأخرة</Badge>}
    </span>
  )
}
