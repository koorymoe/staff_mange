import { api, type SecretaryBriefing, type SecretaryBriefingDetail } from '../../api'
import type { NarrationTrack } from '../../utils/narrator'

// ═══ 🗂️ كمال — دوال وثوابت مشتركة بين أقسامه (ع 12-18) ═══

export type KamalAction = { key: string; icon: string; title: string; sub: string; prompt: string; fill?: boolean }

const BAGHDAD = 'Asia/Baghdad'
/** اليوم بتوقيت بغداد YYYY-MM-DD */
export const dayKey = (v: string | number | Date) =>
  new Intl.DateTimeFormat('en-CA', { timeZone: BAGHDAD, year: 'numeric', month: '2-digit', day: '2-digit' }).format(new Date(v))
/** اليوم الي بعده (حساب على النص — بلا ساعة الجهاز) */
export function dayAfter(day: string): string {
  const d = new Date(`${day}T12:00:00Z`)
  d.setUTCDate(d.getUTCDate() + 1)
  return d.toISOString().slice(0, 10)
}
export const showWhen = (v: string) =>
  new Date(v).toLocaleString('ar-IQ', { timeZone: BAGHDAD, dateStyle: 'medium', timeStyle: 'short', numberingSystem: 'latn' })
export const timeOnly = (v: string) =>
  new Date(v).toLocaleTimeString('ar-IQ', { timeZone: BAGHDAD, hour: 'numeric', minute: '2-digit', numberingSystem: 'latn' })
/** وقت بغداد بصيغة datetime-local */
export const localInput = (v: string) =>
  `${dayKey(v)}T${new Intl.DateTimeFormat('en-GB', { timeZone: BAGHDAD, hour: '2-digit', minute: '2-digit', hour12: false }).format(new Date(v))}`

export const TASK_ACTIONS: KamalAction[] = [
  { key: 'task', icon: 'userTask', title: 'وجّه مهمة لموظف', sub: 'يصيغها ويرسلها له مع موعد', prompt: 'كلّف (اسم الموظف) بمهمة: (ما المطلوب) وآخر موعد (متى)', fill: true },
  { key: 'directive', icon: 'megaphone', title: 'عمّم توجيهاً', sub: 'لقسم أو للكل، ويصلهم إشعار', prompt: 'عمّم توجيهاً إلى (القسم أو الموظفين): (نص التوجيه)', fill: true },
  { key: 'crew', icon: 'users', title: 'كلّف كادراً بحجز', sub: 'يختار الكادر المناسب ويثبّت', prompt: 'كلّف كادراً بالحجز (رقم الحجز أو اسم الزبون) يوم (التاريخ)', fill: true },
  { key: 'late', icon: 'alert', title: 'تابع المتأخر', sub: 'المهام والحجوزات التي فات موعدها', prompt: 'ما المهام والحجوزات المتأخرة الآن؟ من المسؤول عن كل واحدة، وبماذا تنصحني؟' },
  { key: 'coordinate', icon: 'route', title: 'نسّق يوم الكوادر', sub: 'توزيع حجوزات الغد على الفرق', prompt: 'نسّق لي كوادر الغد على الحجوزات المثبتة، واعرض عليّ التوزيع قبل التنفيذ' },
  { key: 'who', icon: 'users', title: 'من المتاح الآن؟', sub: 'الحاضرون ومن عنده شغل', prompt: 'من الموظفون الحاضرون الآن؟ ومن منهم متاح لمهمة جديدة؟' },
]

export const AGENDA_ACTIONS: KamalAction[] = [
  { key: 'today', icon: 'calendar', title: 'ماذا عندي اليوم؟', sub: 'مواعيدك وما يحتاج متابعة', prompt: 'ماذا عندي اليوم؟ رتّب لي مواعيدي وما يحتاج متابعتي حسب الأهمية' },
  { key: 'meet', icon: 'users', title: 'رتّب اجتماعاً', sub: 'مع موظف أو ضيف', prompt: 'رتّب لي اجتماعاً مع (من) يوم (متى) بخصوص (الموضوع)', fill: true },
  { key: 'remind', icon: 'bell', title: 'ذكّرني', sub: 'بوقت تحدده', prompt: 'ذكّرني (بماذا) يوم (متى) الساعة (كم)', fill: true },
  { key: 'week', icon: 'list', title: 'خطة الأسبوع', sub: 'أهم ما يجب أن أتابعه', prompt: 'اعمل لي خطة لهذا الأسبوع: أهم ما يجب أن أتابعه يوماً بيوم' },
]

export const BRIEF_IN_PROGRESS: SecretaryBriefing['status'][] = ['QUEUED', 'RESEARCH', 'PLAN', 'WRITING']

/** الملخص كمسار للمشغّل — المقاطع والأقسام من الخادم، والصوت مقطع مقطع */
export function briefingTrack(d: SecretaryBriefingDetail): NarrationTrack {
  const b = d.briefing
  return {
    key: `briefing:${b.id}`,
    title: b.title || b.topic,
    chunks: (d.chunks ?? []).map((c) => ({ text: c.text, section: c.section, seconds: c.seconds })),
    sections: (d.sections ?? []).map((s) => s.title),
    fetch: (i, prefer, signal) => api.secretaryBriefingAudio(b.id, i, prefer, signal),
    growing: b.running || BRIEF_IN_PROGRESS.includes(b.status),
    remember: true,
  }
}
