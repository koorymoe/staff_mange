// مشترك: الشكوى وحالاتها (قواعد الزبائن ٥).
export type Complaint = {
  id: string; code: string; customerId: string; customerCode: string; customerName: string; bookingRef: string | null; category: string | null
  description: string; vip: boolean; status: 'new' | 'in_progress' | 'handled' | 'closed'; assigneeId: string | null; assignee: string | null
  employeeId: string | null; employee: string | null; employeeConfirmed: boolean; contactDue: string; resolveDue: string; firstContactAt: string | null
  closedAt: string | null; closeKind: 'satisfied' | 'no_answer' | null; createdBy: string; createdAt: string; overdueContact: boolean; overdueResolve: boolean; fixBooking: string | null
  events?: { event: string; actor: string | null; note: string | null; at: string }[]
}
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
}
export function StatusBadge({ c }: { c: Complaint }) {
  const [l, tone] = CSTATUS[c.status]
  return (
    <span className="row" style={{ gap: 4 }}>
      {c.vip && <span title="شخصية مهمة">👑</span>}
      <span className={'badge ' + tone}>{l}</span>
      {(c.overdueContact || c.overdueResolve) && <span className="badge danger">متأخرة</span>}
    </span>
  )
}
