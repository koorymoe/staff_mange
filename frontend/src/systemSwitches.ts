import { api } from './api'

// ═══ مفاتيح إطفاء الميزات — قراءة الواجهة ═══
//
// 🔴 **ليش وحدة لحالها**: مكوّنان منفصلان (الكائن والإعلانات) يحتاجان
// نفس الجواب، وكل واحد ينادي لحاله يعني **نداءان بكل تنقّل لكل
// موظف** — ونفس الجواب.
//
// ⚠️ **والافتراضي «شغّال» لمّا نفشل**: لو رد الخادم خطأ أو الشبكة
// مقطوعة، نفترض إن الميزات شغّالة. والعكس يعني إن خللاً بالشبكة
// **يطفّي نظام الموظف** بهدوء — وهذا أسوأ بكثير من إعلان يبين لحظة
// زيادة.

export const SWITCH_ENTITY = 'entity_enabled'
export const SWITCH_ANNOUNCEMENTS = 'announcements_enabled'
export const SWITCH_MATRIX_AUTOPILOT = 'matrix_autopilot_enabled'
export const SWITCH_MATRIX_STAFF_EYE = 'matrix_staff_eye_enabled'
// المرحلة الثالثة — مطفية افتراضياً بالخادم (المالك يشغّلها).
export const SWITCH_MATRIX_AUTO_CREW = 'matrix_auto_crew'
export const SWITCH_MATRIX_MONITOR_ESCALATE = 'matrix_monitor_escalate'
export const SWITCH_MATRIX_SCORING = 'matrix_scoring'
// (ع 12-18) كمال وماتركس يفتحون الروابط الخارجية — شغّال، والمالك وحده يطفيه.
export const SWITCH_AI_WEB_LINKS = 'ai_web_links'

type Switches = Record<string, boolean>

let cache: Promise<Switches> | null = null

export function getSwitches(): Promise<Switches> {
  if (!cache) {
    cache = api.getSystemSwitches().catch(() => ({} as Switches))
  }
  return cache
}

/** ⚠️ **تُنادى بعد أي تبديل**: بلاها (ع) يطفّي المفتاح وما يتغيّر
 *  شي على شاشته هو لحد ما يعيد تحميل الصفحة، فيحسب إنه ما انحفظ. */
export function forgetSwitches(): void {
  cache = null
}

/** هل الميزة شغّالة؟ المجهول = شغّالة (الميزة الي انبنت تبقى تشتغل). */
export async function isEnabled(key: string): Promise<boolean> {
  const all = await getSwitches()
  return all[key] !== false
}

// مفاتيح توفير الكلفة — كل ميزة تستعمل هايكو (المطفي يرجع للقواعد). المدير والمالك.
export const AI_COST_SWITCHES = ['ai_guide', 'ai_judge', 'ai_discovery', 'ai_voice', 'ai_ask', 'ai_learning', 'ai_employee_report', 'ai_peer', 'ai_tone', 'ai_chat']
