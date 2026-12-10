import { TZ } from '../lib/time'

// أنواع ومساعدات «المولدات والكهرباء» المشتركة بين لوحة الإدارة وصفحة الفني (docs/rules/POWER.md).

export type Answer = { ok?: boolean; value?: number; text?: string; note?: string }
export type Item = { code: string; label: string; method: string; type: 'check' | 'number' | 'text'; unit?: string; min?: number; max?: number; critical?: boolean }
export type Checklist = { id: string; code: string; name: string; target: string; kind: string; items: Item[]; minPhotos: number; minMinutes: number; reference: string | null; active: boolean; system: boolean; plans: number }
export type Finding = { level: 'ok' | 'warn' | 'danger'; area: string; text: string; points?: number }
export type Why = Record<string, unknown>
export type Candidate = { id: string; name: string; score: number; parts: Record<string, number>; openTasks: number; level: number; skillOk: boolean; note?: string; tasks7d?: number }

export type Task = {
  id: string; code: string; kind: string; kindAr: string; title: string; site: string; siteLat: number | null; siteLng: number | null; target: string | null
  generatorId: string | null; panelId: string | null; breakerId: string | null; checklist: string | null; checklistId: string | null; faultCode: string | null
  priority: string; priorityAr: string; dueAt: string; overdue: boolean; status: string; statusAr: string; assigneeId: string | null; assignee: string | null
  byAi: boolean; aiReason: { rule?: string; skill?: string; chosen?: Candidate; runnersUp?: Candidate[]; considered?: number } | null
  assignedAt: string | null; acceptedAt: string | null; arrivedAt: string | null; submittedAt: string | null; reviewNote: string | null; note: string | null
  createdByAi: boolean; createdAt: string; aiScore: number | null; reportId: string | null
}

export type Report = {
  id: string; taskId: string; taskCode: string; taskTitle: string; kind: string; checklist: string | null; items: Item[] | null; by: string; byId: string
  arrivedAt: string | null; submittedAt: string; minutesOnSite: number | null; answers: Record<string, Answer>; repair: { fixed: boolean; rootCause: string; resolution: string } | null
  runHours: number | null; notes: string | null; lat: number | null; lng: number | null; aiScore: number; aiGrade: string; findings: Finding[]; flags: string[]
  decision: string | null; decidedBy: string | null; decisionNote: string | null; finalScore: number | null; photos: { fileId: string; itemCode: string | null }[]
}

export type Fault = {
  id: string; code: string; site: string; target: string; generatorId: string | null; breakerId: string | null; panelId: string | null; domain: string
  category: string; categoryCode: string; nature: string; natureAr: string; equipmentState: string; equipmentStateAr: string; severity: string; severityAr: string
  description: string; source: string; reporter: string | null; reportedAt: string; status: string; statusAr: string; rootCause: string | null; resolution: string | null
  repairCost: number; contractor: string | null; resolvedAt: string | null; downtimeMin: number | null; photos: string[]; task: string | null; taskStatus: string | null; assignee: string | null
}

export type Breaker = { id: string; code: string; panelId: string; label: string; kind: string; kindAr: string; ratingA: number; poles: number; curve: string | null; breakingKa: number | null; tripMa: number | null; state: string; stateAr: string; stateAt: string; lastTestOn: string | null; trips7: number; openFaults: number; active: boolean }
export type Panel = { id: string; code: string; siteId: string; site: string; name: string; kind: string; kindAr: string; generatorId: string | null; generator: string | null; ratedA: number | null; note: string | null; active: boolean; breakers: Breaker[] }
export type Generator = {
  id: string; code: string; siteId: string; site: string; name: string; brand: string | null; model: string | null; serial: string | null; kva: number; fuel: string; phases: number
  tankL: number | null; ratedLph: number | null; oilL: number | null; oilIntervalH: number; runHours: number; ampsCapacity: number | null; commissionedOn: string | null
  status: string; statusAr: string; statusAt: string; active: boolean; lastReadingAt: string | null; fuelPct: number | null; loadPct: number | null; oilDueInH: number | null
  openFaults: number; lph30: number | null; health: number; alerts: { level: string; what: string }[]
}
export type FaultCats = Record<'generator' | 'electric', { code: string; name: string; severity: string }[]>

export const num = (n: number | null | undefined, d = 0) => (n == null ? '—' : n.toLocaleString('en-US', { maximumFractionDigits: d }))
export const iqd = (n: number | null | undefined) => (n == null ? '—' : n.toLocaleString('en-US') + ' د.ع')

export const PRIO_TONE: Record<string, '' | 'danger' | 'warn' | 'info'> = { urgent: 'danger', high: 'warn', normal: 'info', low: '' }
export const STATUS_TONE: Record<string, '' | 'ok' | 'danger' | 'warn' | 'info' | 'primary' | 'violet'> = {
  open: 'warn', assigned: 'info', accepted: 'primary', on_site: 'violet', submitted: 'warn', approved: 'ok', returned: 'danger', cancelled: '',
  in_progress: 'primary', resolved: 'ok', closed: '', running: 'ok', standby: 'info', down: 'danger', maintenance: 'warn',
  on: 'ok', off: '', tripped: 'warn', faulty: 'danger', locked: 'violet', requested: 'warn', ordered: 'info', received: 'ok',
}
export const SEV_TONE: Record<string, '' | 'danger' | 'warn' | 'info'> = { critical: 'danger', major: 'warn', minor: 'info' }
export const GRADE_CLASS: Record<string, string> = { excellent: '', good: 'good', fair: 'fair', poor: 'poor' }
export const GRADE_AR: Record<string, string> = { excellent: 'ممتاز', good: 'جيد', fair: 'مقبول', poor: 'ضعيف' }
export const AREA_AR: Record<string, string> = { completeness: 'الاكتمال', evidence: 'الصور', time: 'الوقت بالموقع', timeliness: 'الموعد', consistency: 'الاتساق', notes: 'الملاحظات', equipment: 'الجهاز' }
export const AI_ICON: Record<string, string> = { plan: '🗓️', assign: '🎯', reassign: '🔁', evaluate: '🧮', alert: '⚠️', escalate: '🚩', fault: '🛠️', remind: '⏰' }
export const AI_KIND_AR: Record<string, string> = { plan: 'تخطيط', assign: 'توزيع', reassign: 'نقل', evaluate: 'تقييم', alert: 'تنبيه', escalate: 'تصعيد', fault: 'عطل', remind: 'تذكير' }
export const SKILL_AR: Record<string, string> = { generator: 'مولدات', electric: 'كهرباء', mechanic: 'ميكانيك', fuel: 'وقود' }
export const FUEL_KIND_AR: Record<string, string> = { fuel: 'تعبئة وقود', oil_change: 'تبديل دهن', oil_topup: 'إضافة دهن', coolant: 'ماي رادييتر' }
export const BRK_EVENT_AR: Record<string, string> = { trip: 'فصل (نزل)', reset: 'إرجاع', off: 'إطفاء', on: 'تشغيل', lockout: 'قفل LOTO', unlock: 'فك القفل', test: 'فحص', replace: 'تبديل', faulty: 'عاطل' }
export const CAUSE_AR: Record<string, string> = { overload: 'حمل زايد', short: 'قصر (شورت)', earth: 'تسريب أرضي', arc: 'قوس/شرارة', undervoltage: 'فولتية واطية', mechanical: 'ميكانيكي', manual: 'يدوي', unknown: 'ما معروف' }
export const NATURE_AR: Record<string, string> = { permanent: 'دائمي', transient: 'عابر (صار ورجع)', intermittent: 'متقطع (يرجع يتكرر)' }
export const STATE_AR: Record<string, string> = { working: 'شغال', partial: 'شغال جزئي', down: 'ما شغال' }

// يحوّل الإحداثيات لرابط خريطة (بلا خدمة خارجية بالصفحة — الرابط بس)
export const mapLink = (lat: number | null, lng: number | null) => (lat == null || lng == null ? null : 'https://www.google.com/maps?q=' + lat + ',' + lng)

const WHY_AR: Record<string, string> = {
  rule: 'القاعدة', plan: 'الخطة', dueOn: 'الموعد', dueAt: 'الموعد', skill: 'المهارة المطلوبة', considered: 'انفحص', status: 'الحالة', arrivedAt: 'وصل',
  waiting: 'ينتظر', moves: 'انتقلت', loadA: 'التيار', ratingA: 'أمبير القاطع', trips7: 'فصلات 7 أيام', cause: 'السبب', detail: 'التفاصيل', possible: 'الاحتمالات',
  liters: 'لتر', runHours: 'العداد', item: 'البند', result: 'النتيجة', reason: 'السبب', score: 'الدرجة', grade: 'التقدير', hours: 'ساعات', overdueH: 'فايت (ساعة)',
  fuelPct: 'الوقود ٪', lastReading: 'آخر قراءة', parts: 'القطع', flags: 'ملاحظات',
}
const STATUS_WORD: Record<string, string> = { assigned: 'انطت', accepted: 'استلمها', on_site: 'بالموقع', open: 'مفتوحة', returned: 'ترجّعت' }
const ISO = /^\d{4}-\d{2}-\d{2}T/

// whyText «ليش» الذكاء بكلمات عربية (الحقول التقنية مثل المعرّفات تنشال)
export const whyText = (w: Why | null | undefined): [string, string][] => {
  if (!w) return []
  const out: [string, string][] = []
  for (const [k, v] of Object.entries(w)) {
    if (k === 'chosen' || k === 'runnersUp' || k === 'event' || k === 'id' || v == null || typeof v === 'object' || !WHY_AR[k]) continue
    let t = String(v)
    if (ISO.test(t)) t = new Date(t).toLocaleString('ar-IQ-u-nu-latn', { timeZone: TZ, dateStyle: 'short', timeStyle: 'short' })
    else if (k === 'status') t = STATUS_WORD[t] ?? t
    else if (k === 'waiting') t = t.replace(/h/, ' ساعة ').replace(/m.*$/, ' دقيقة')
    out.push([WHY_AR[k], t])
  }
  return out
}
