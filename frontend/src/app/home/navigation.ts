import {
  DoorOpen,
  PhoneCall,
  Archive,
  Award,
  Bell,
  BookOpen,
  BriefcaseBusiness,
  Building2,
  CalendarDays,
  ChartColumn,
  ClipboardCheck, ClipboardList,
  Contact,
  FilePlus2,
  FileSignature,
  FileText,
  GraduationCap,
  House, Inbox,
  KeyRound,
  Network,
  Presentation,
  ScrollText,
  UserPlus,
  UserRound,
  UsersRound,
  type LucideIcon,
} from "lucide-react";
import type { Dictionary } from "@/i18n/dictionaries";
import { CONTACT_METHOD_CODES } from "../../lib/contact-methods.ts";
import { hasPermission, type Permissions } from "../../lib/permissions.ts";
import { USER_CODES } from "../../lib/users.ts";

type HomeContent = Dictionary["home"];

export type MenuItem<Key extends string> = {
  key: Key;
  icon: LucideIcon;
  href?: string;
  admin?: true;
  permission?: string;
  superuser?: true;
  permissionPrefix?: string;
};

export const navItems: MenuItem<keyof HomeContent["nav"]>[] = [
  { key: "home", icon: House, href: "/" },
  { key: "notifications", icon: Bell, href: "/notifications" },
  { key: "archive", icon: Archive, href: "/archive", permissionPrefix: "archive." },
  { key: "contactMethods", icon: Contact, href: "/contact-methods", permission: CONTACT_METHOD_CODES.view },
  { key: "administration", icon: Building2, href: "/administration" },
  { key: "users", icon: UsersRound, href: "/users", permission: USER_CODES.view },
  { key: "roles", icon: KeyRound, href: "/roles", superuser: true },
  { key: "audit", icon: ScrollText, href: "/audit", superuser: true },
  { key: "profile", icon: UserRound, href: "/profile" },
  // لكل موظف: المعاملات التي تنتظر قراره، والكتب المحالة إليه؛ ما يراه فيهما يقرره الخادم.
  // التكليفات المسندة إليه في «المهام ← مهامي المسندة».
  { key: "tasks", icon: ClipboardCheck, href: "/tasks" },
  { key: "referrals", icon: Inbox, href: "/archive/referrals" },
  // الهيكل التنظيمي لمن يُمنح «عرض الوحدات» فقط؛ صلاحيات التعديل وحدها لا تفتح الصفحة.
  { key: "structure", icon: Network, href: "/organisation", permission: "organisation.view_structure" },
  { key: "courses", icon: BookOpen },
  { key: "students", icon: GraduationCap },
  { key: "teachingStaff", icon: Presentation },
  { key: "employees", icon: BriefcaseBusiness },
  // لكل مستخدم مسجّل؛ ما يُسمح له به يقرره الخادم.
  { key: "requests", icon: ClipboardList, href: "/requests" },
  // يظهر لمن أُعطي أي صلاحية حجز قاعات.
  { key: "halls", icon: DoorOpen, href: "/halls", permissionPrefix: "halls." },
  // كتبي المعتمدة فقط؛ القرار في الخادم.
  { key: "achievements", icon: Award, href: "/achievements" },
  { key: "leaves", icon: CalendarDays, href: "/leaves" },
  { key: "extensions", icon: PhoneCall, href: "/extensions" },
  { key: "policies", icon: FileText, href: "/policies/manage", superuser: true },
  { key: "reports", icon: ChartColumn },
];

export const quickActions: MenuItem<Exclude<keyof HomeContent["quickActions"], "title">>[] = [
  { key: "newLetter", icon: FilePlus2, href: "/archive/new", permissionPrefix: "archive.register_" },
  { key: "addUser", icon: UserPlus, href: "/users?new=1", permission: USER_CODES.add },
  { key: "manageUsers", icon: UsersRound, href: "/users", permission: USER_CODES.view },
  { key: "sendNotice", icon: Bell, href: "/notifications/compose" },
  { key: "leaveRequest", icon: CalendarDays, href: "/leaves?new=1" },
  { key: "adminOrder", icon: FileSignature },
  { key: "addStudent", icon: GraduationCap },
  { key: "addTeachingStaff", icon: Presentation },
  { key: "addEmployee", icon: BriefcaseBusiness },
];

// الموظف الذي لم تُمنح له أي صلاحية يرى الأساسيات فقط (الرئيسية وملفه)، ويُفتح له الباقي مع كل صلاحية يُمنحها.
// (صلاحيات غير معروفة = null: لا نقيّد على تخمين.)
export const BASIC_ITEMS: ReadonlySet<string> = new Set(["home", "profile"]);

export function hasNoPermissions(permissions: Permissions, superuser = false) {
  return !superuser && permissions !== null && permissions.size === 0;
}

export function visibleItems<T extends MenuItem<string>>(items: readonly T[], permissions: Permissions, superuser = false, hasAdminAreas = true) {
  if (hasNoPermissions(permissions, superuser)) return items.filter((item) => BASIC_ITEMS.has(item.key));
  return items.filter((item) => {
    if (isSoon(item)) return superuser;
    if (item.key === "administration") return hasAdminAreas;
    if (item.permissionPrefix) return superuser || [...(permissions ?? [])].some((code) => code.startsWith(item.permissionPrefix!));
    if (item.superuser && !superuser) return false;
    return !item.permission || superuser || hasPermission(permissions, item.permission);
  });
}

export function searchItems<T extends MenuItem<string>>(items: readonly T[], label: (item: T) => string, query: string) {
  const wanted = normalise(query);
  if (!wanted) return [];
  return items.filter((item) => !isSoon(item) && normalise(label(item)).includes(wanted));
}

function normalise(text: string) {
  return text
    .trim()
    .toLowerCase()
    .replace(/[أإآ]/g, "ا")
    .replace(/ة/g, "ه")
    .replace(/ى/g, "ي")
    .replace(/[\u064B-\u0652\u0640]/g, "");
}

export function isSoon(item: MenuItem<string>) {
  return !item.href && !item.admin;
}

/** نص مربع البحث: البحث يشمل الصفحات المسموحة فقط، فنذكر مثالين منها بدل وعود عامة («كتاب، مهمة، نشاط»). */
export function searchHint<T extends { key: string }>(items: readonly T[], label: (item: T) => string, locale: string) {
  const examples = items.filter((item) => item.key !== "home").slice(0, 2).map(label);
  if (locale === "ar") return examples.length ? `ابحث في صفحاتك: ${examples.join("، ")}…` : "ابحث في صفحاتك…";
  return examples.length ? `Search your pages: ${examples.join(", ")}…` : "Search your pages…";
}
