// أنواع ومسميات إدارة عقارات الغير — نفس أسماء حقول الخادم (internal/service/re.go).

export type Property = {
  id: string; code: string; name: string; kind: string; ownerName: string; ownerPhone: string | null; customerId: string | null; address: string | null
  mgmtFeePct: number; notes: string | null; createdAt: string; units: number; occupied: number; rentRoll: number; overdue: number; ownerOwed: number; endingSoon: number
}
export type Unit = { id: string; code: string; kind: string; area: number | null; rooms: number | null; askingRent: number; notes: string | null; leaseId: string | null; tenantName: string | null; monthlyRent: number | null; leaseEnd: string | null; overdue: number }
export type Lease = {
  id: string; code: string; unitId: string; unitCode: string; tenantName: string; tenantPhone: string | null; startDate: string; endDate: string; monthlyRent: number; cycleMonths: number
  deposit: number; depositPaid: number; depositRefunded: number; status: string; endedOn: string | null; endNote: string | null; notes: string | null; billed: number; paid: number; overdue: number; daysLeft: number
}
export type Charge = { id: string; leaseId: string; leaseCode: string; unitCode: string; tenantName: string; kind: string; periodFrom: string | null; periodTo: string | null; dueDate: string; amount: number; paid: number; note: string | null; voidedAt: string | null; voidReason: string | null; lateDays: number }
export type Payment = { id: string; chargeId: string; amount: number; paidOn: string; method: string; note: string | null; createdByName: string; voidedAt: string | null; voidReason: string | null; kind: string; tenantName: string; unitCode: string }
export type Expense = { id: string; unitId: string | null; unitCode: string | null; spentOn: string; category: string; description: string; amount: number; chargeTo: string; vendor: string | null; createdByName: string; voidedAt: string | null; voidReason: string | null }
export type Payout = { id: string; amount: number; paidOn: string; method: string; note: string | null; createdByName: string; voidedAt: string | null; voidReason: string | null }
export type Statement = { from: string; to: string; collected: number; feePct: number; fee: number; ownerExpenses: number; net: number; paidOut: number; balance: number; payments: Payment[]; expenses: Expense[]; payouts: Payout[] }
export type Event = { actorName: string; action: string; detail: string; createdAt: string }
export type Detail = { property: Property; units: Unit[]; leases: Lease[]; charges: Charge[]; expenses: Expense[]; payouts: Payout[]; events: Event[]; statement: Statement; today: string; tickets: Ticket[] }
export type Overview = { properties: Property[]; totals: Record<string, number>; alerts: { propertyId: string; property: string; level: 'danger' | 'warn' | 'info'; text: string }[]; dueSoon: Charge[]; today: string }

export const PROP_KIND: Record<string, string> = { residential: 'سكني', commercial: 'تجاري', mixed: 'مختلط', land: 'أرض', other: 'آخر' }
export const UNIT_KIND: Record<string, string> = { apartment: 'شقة', house: 'بيت', shop: 'محل', office: 'مكتب', warehouse: 'مخزن', floor: 'طابق', land: 'قطعة أرض', other: 'أخرى' }
export const CYCLE: Record<number, string> = { 1: 'شهري', 3: 'كل 3 أشهر', 6: 'كل 6 أشهر', 12: 'سنوي' }
export const CHARGE_KIND: Record<string, string> = { rent: 'إيجار', deposit: 'تأمين', service: 'خدمات', other: 'أخرى' }
export const METHOD: Record<string, string> = { cash: 'نقد', transfer: 'تحويل', cheque: 'صك' }
export const EXP_CAT: Record<string, string> = { maintenance: 'صيانة', utility: 'خدمات (ماء/كهرباء)', tax: 'ضريبة ورسوم', insurance: 'تأمين', cleaning: 'تنظيف', commission: 'عمولة', other: 'أخرى' }
export type Ticket = {
  id: string; code: string; unitId: string | null; unitCode: string | null; leaseId: string | null; tenantName: string | null; title: string; description: string | null
  reportedBy: string | null; priority: 'low' | 'normal' | 'urgent'; status: 'open' | 'in_progress' | 'done' | 'cancelled'; assignee: string | null
  chargeTo: 'owner' | 'company' | 'tenant' | null; cost: number | null; closeNote: string | null; closedAt: string | null; closedByName: string | null; createdByName: string; createdAt: string; ageDays: number
}
export const PRIORITY: Record<string, string> = { low: 'منخفضة', normal: 'عادية', urgent: 'مستعجلة' }
export const TICKET_ST: Record<string, string> = { open: 'مفتوحة', in_progress: 'قيد المعالجة', done: 'منجزة', cancelled: 'ملغية' }
export const CHARGE_TO: Record<string, string> = { owner: 'على المالك', company: 'على الشركة', tenant: 'على المستأجر' }
export const EVENT: Record<string, string> = {
  'ticket.add': 'فتح طلب صيانة', 'ticket.start': 'بدأ معالجة طلب صيانة', 'ticket.close': 'أغلق طلب صيانة', 'ticket.cancel': 'ألغى طلب صيانة',
  'property.create': 'أضاف العقار', 'property.update': 'عدّل العقار', 'property.archive': 'أرشف العقار',
  'unit.add': 'أضاف وحدة', 'unit.update': 'عدّل وحدة', 'unit.archive': 'أزال وحدة',
  'lease.add': 'أنشأ عقد إيجار', 'lease.end': 'أنهى عقد إيجار', 'charge.add': 'أضاف مطالبة', 'charge.void': 'ألغى مطالبة',
  'payment.add': 'استلم دفعة', 'payment.void': 'ألغى دفعة', 'expense.add': 'سجّل مصروف', 'expense.void': 'ألغى مصروف',
  'payout.add': 'سلّم المالك', 'payout.void': 'ألغى تسليم',
}
