import { hasPermission, type Permissions } from "../../lib/permissions.ts";
import { CalendarDays, ChartPie, ClipboardCheck, GitPullRequestArrow, Inbox, LayoutDashboard, Network, Send, Settings2, type LucideIcon } from "lucide-react";

// --- أقسام «المهام»: تبويبات الصفحة وعناصر القائمة المنسدلة في الشريط الجانبي من مصدر واحد ---

export const TASKS_PATH = "/assignments";

export type TaskSectionKey = "dashboard" | "mine" | "outgoing" | "review" | "workflow" | "unit" | "calendar" | "reports" | "settings";

export const TASK_SECTIONS: { key: TaskSectionKey; icon: LucideIcon; href: string }[] = [
  { key: "dashboard", icon: LayoutDashboard, href: TASKS_PATH },
  { key: "mine", icon: Inbox, href: `${TASKS_PATH}/mine` },
  { key: "outgoing", icon: Send, href: `${TASKS_PATH}/outgoing` },
  { key: "review", icon: ClipboardCheck, href: `${TASKS_PATH}/review` },
  // معاملات سير العمل التي تنتظرك (كان «مهامي» في القائمة الرئيسية).
  { key: "workflow", icon: GitPullRequestArrow, href: `${TASKS_PATH}/workflow` },
  { key: "unit", icon: Network, href: `${TASKS_PATH}/unit` },
  { key: "calendar", icon: CalendarDays, href: `${TASKS_PATH}/calendar` },
  { key: "reports", icon: ChartPie, href: `${TASKS_PATH}/reports` },
  { key: "settings", icon: Settings2, href: `${TASKS_PATH}/settings` },
];

/** القسم الحالي من المسار: تفاصيل مهمة (/assignments/12) تتبع اللوحة، والمتكررة تتبع «الصادرة». */
export function taskSectionFromPath(pathname: string): TaskSectionKey | null {
  if (pathname !== TASKS_PATH && !pathname.startsWith(`${TASKS_PATH}/`)) return null;
  if (pathname.startsWith(`${TASKS_PATH}/recurring`)) return "outgoing";
  const match = TASK_SECTIONS.find((row) => row.href !== TASKS_PATH && pathname.startsWith(row.href));
  return match ? match.key : "dashboard";
}

// من يرى أي قسم: الاستلام والمتابعة لكل موظف؛ التكليف والوحدة والتقارير والإعدادات بصلاحياتها (المدير العام يرى الكل).
const SECTION_CODES: Partial<Record<TaskSectionKey, string>> = {
  outgoing: "assignments.create_assignment",
  unit: "assignments.view_assignment",
  reports: "assignments.view_reports",
  settings: "assignments.manage_assignmenttype",
};

export function visibleTaskSections(permissions: Permissions, superuser: boolean) {
  return TASK_SECTIONS.filter((row) => superuser || !SECTION_CODES[row.key] || hasPermission(permissions, SECTION_CODES[row.key]!));
}
