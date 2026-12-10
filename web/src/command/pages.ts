// ═══ صفحات النظام الأحمر (مركز المشاريع) — منفصلة عن سجل صفحات نظام الشركة (lib/pages.ts) ═══
// نفس الـAPI ونفس الصلاحيات ونفس حسابات الموظفين: الصفحة تطلع بس إذا الموظف يملك فعلها.
// الشاشات اللي إلها نسخة بنظام الشركة (المشاريع، العروض، صيت التصاميم) هي **نفس المكوّن** — ماكو منطق مكرر.

export type CmdGroup = 'projects' | 'design' | 'tools'
export const CMD_GROUPS: { key: CmdGroup; label: string; icon: string }[] = [
  { key: 'projects', label: 'المشاريع والعروض', icon: '🏗️' },
  { key: 'design', label: 'التصاميم والمخططات', icon: '📐' },
  { key: 'tools', label: 'الحاسبات', icon: '🧮' },
]

export interface CmdPage {
  path: string
  label: string
  icon: string
  group: CmdGroup
  // any: يكفي واحد من الأفعال
  any: string[]
}

export const CMD_PAGES: CmdPage[] = [
  { path: '/command/projects', label: 'المشاريع', icon: '🏗️', group: 'projects', any: ['projects.own', 'projects.all'] },
  { path: '/command/quotations', label: 'عروض الأسعار والبروشور', icon: '🧾', group: 'projects', any: ['quotations.create'] },
  { path: '/command/plans', label: 'سيت المخططات', icon: '🗂️', group: 'design', any: ['plansets.view'] },
  { path: '/command/elec', label: 'تصميم الكهرباء', icon: '⚡', group: 'design', any: ['elecdesign.work', 'elecdesign.review'] },
  { path: '/command/design', label: 'صيت التصاميم', icon: '📐', group: 'design', any: ['design.manage'] },
  { path: '/command/design-review', label: 'مراجعة التصاميم', icon: '🔍', group: 'design', any: ['design.review'] },
  { path: '/command/solar', label: 'حاسبة الطاقة الشمسية', icon: '☀️', group: 'tools', any: ['elecdesign.calc', 'elecdesign.settings'] },
]

export const cmdPagesFor = (can: (a: string) => boolean) => CMD_PAGES.filter((p) => p.any.some(can))
