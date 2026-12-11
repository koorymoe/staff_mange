import { short } from '../kitlib'

// ◆ أنواع شاشات مركز القيادة العامة (12-11): نظرة عامة، المعلومات، الأقسام، التقارير، الأمان، الأوامر.
// كلها تقرأ من نظام الشركة الحقيقي عبر /api/command/center/… (قراءة فقط، إلا إصدار الأوامر).

export type Tile = { key: string; label: string; value: number; hint: string; tone: 'ok' | 'warn' | 'danger' | 'info' }
export type Ping = { employeeId: string; name: string; lat: number; lng: number; at: string; booking: string | null; stage: string | null }
export type Event = { at: string; kind: string; title: string; detail: string; action: string | null }
export type Overview = { tiles: Tile[]; pings: Ping[]; events: Event[] }
export type Day = { day: string; created: number; completed: number; collected: number }
export type Stuck = { label: string; count: number; maxDays: number }
export type Pulse = { tiles: Tile[]; days: Day[]; stuck: Stuck[] }
export type Alert = { level: 'red' | 'warn'; title: string; count: number; items: string[] }
export type Count = { label: string; count: number; sum: number }
export type Ops = { open: Count[]; types: Count[]; roles: Count[]; services: Count[]; staff: { active: number; onDuty: number; present: number; leave: number; online: number } }
export type Money = { month: string; in: number; out: number; net: number; lines: { label: string; amount: number; kind: 'in' | 'out' }[]; days: { day: string; in: number; out: number }[] }
export type Customers = { total: number; newMonth: number; repeat: number; complaint: number; months: Count[]; places: Count[] }
export type Field = {
  services: { label: string; open: number; today: number; month: number; collected: number }[]
  divisions: { id: string; name: string; staff: number; present: number; units: number; head: string }[]
}
export type Support = {
  stock: { items: number; tracked: number; out: number; value: number; countedAt: string | null }
  low: Count[]
  fleet: { vehicles: number; running: number; kmMonth: number; incident: number }
  running: Count[]
  accounts: { pendingCount: number; pendingSum: number; approved: number; collected: number; unverified: number }
}
export type ReportDay = {
  day: string; created: number; completed: number; cancelled: number; collected: number; expenses: number
  customers: number; complaints: number; resolved: number; attendance: number; missions: number; directives: number
}
export type Report = { from: string; to: string; totals: ReportDay; days: ReportDay[] }
export type Sessions = {
  online: { name: string; role: string; lastSeenAt: string }[]
  logins: { at: string; username: string; name: string | null; success: boolean; ip: string | null; agent: string | null }[]
  failed24: number; locked: number; suspended: number
}
export type Audit = {
  rows: { at: string; actor: string | null; actorKind: string; action: string; method: string; pattern: string; outcome: string; status: number; ip: string | null }[]
  events: { at: string; name: string | null; kind: string; detail: string | null; ip: string | null }[]
}
export type Order = {
  id: string; scope: string; divisionId: string | null; unitId: string | null; place: string; title: string; body: string
  issuedBy: string | null; issuedAt: string; archivedAt: string | null; acks: number; audience: number
}
export type ScopeOpt = { divisionId: string; division: string; unitId: string | null; unit: string | null }
export type Orders = { orders: Order[]; scopes: ScopeOpt[] }

// مفاتيح التقرير ومسمياتها — نفسها بالجدول والتصدير والتقرير المخصص
export const REPORT_FIELDS: { key: keyof ReportDay; label: string; money?: boolean }[] = [
  { key: 'created', label: 'حجوزات جديدة' },
  { key: 'completed', label: 'حجوزات منجزة' },
  { key: 'cancelled', label: 'حجوزات ملغاة' },
  { key: 'collected', label: 'المحصّل', money: true },
  { key: 'expenses', label: 'المصاريف المعتمدة', money: true },
  { key: 'customers', label: 'زبائن جدد' },
  { key: 'complaints', label: 'شكاوى جديدة' },
  { key: 'resolved', label: 'شكاوى محلولة' },
  { key: 'attendance', label: 'الحضور (شخص)' },
  { key: 'missions', label: 'مهمات منجزة' },
  { key: 'directives', label: 'توجيهات صادرة' },
]

export const EVENT_ICON: Record<string, string> = {
  booking: '＋', done: '✓', stop: '⛔', order: '▶', complaint: '⚠', expense: '◈', security: '⛨', project: '▦',
}

export const STAGE_AR: Record<string, string> = {
  ASSIGNED: 'مُسندة', MATERIALS_PREP: 'تجهيز المواد', MATERIALS_READY: 'المواد جاهزة', EN_ROUTE: 'بالطريق',
  ARRIVED: 'وصل', WORK_STARTED: 'بدأ العمل', COMPLETED: 'أنجز', STOPPED: 'متوقف',
}

export const sumMoney = (r: Count) => short(r.sum)

// أدوات الوقت (بتوقيت بغداد) — خارج المكونات حتى يبقى الرسم نقياً
const BG = 3 * 3600_000
export const bgDay = (iso: string) => new Date(new Date(iso).getTime() + BG).toISOString().slice(0, 10)
export const bgDaysAgo = (n: number) => new Date(Date.now() + BG - n * 86400_000).toISOString().slice(0, 10)
export const hoursSince = (iso: string) => (Date.now() - new Date(iso).getTime()) / 3600_000
