import { Archive, Building2, Warehouse, ClipboardCheck, FileText, GitBranch, KeyRound, ListChecks, Network, ScrollText, UsersRound, type LucideIcon } from "lucide-react";
import type { Permissions } from "../../lib/permissions.ts";
import { canManageRequestTypes } from "../../lib/request-types.ts";
import { canSeeWorkflows } from "../../lib/workflow-manage.ts";
import { canViewUsers } from "../../lib/users.ts";
import { TASKS_PATH } from "../assignments/sections.ts";
import { HR_PATH } from "./hr/sections.ts";

export type AdminAreaKey = "users" | "hr" | "tasks" | "archive" | "roles" | "structure" | "audit" | "policies" | "requestTypes" | "workflows" | "inventory";
export type AdminArea = { key: AdminAreaKey; icon: LucideIcon; href: string; allowed: (permissions: Permissions, superuser: boolean) => boolean };

// --- مجالات الإدارة: بطاقات صفحة الإدارة وعناصر قائمتها المنسدلة، كلٌّ لمن يملك صلاحية صفحته ---

// المدير العام يرى كل البطاقات؛ غيره يحتاج رمزاً واحداً على الأقل يبدأ بإحدى بادئات القسم.
export function holdsAny(permissions: Permissions, superuser: boolean, ...prefixes: string[]) {
  return superuser || [...(permissions ?? [])].some((code) => prefixes.some((prefix) => code.startsWith(prefix)));
}

export const ADMIN_AREAS: AdminArea[] = [
  { key: "users", icon: UsersRound, href: "/users", allowed: (permissions) => canViewUsers(permissions) },
  { key: "hr", icon: Building2, href: HR_PATH, allowed: (permissions, superuser) => holdsAny(permissions, superuser, "hr.", "commendations.", "activities.", "leaves.") },
  { key: "tasks", icon: ClipboardCheck, href: TASKS_PATH, allowed: (permissions, superuser) => holdsAny(permissions, superuser, "assignments.") },
  { key: "archive", icon: Archive, href: "/archive", allowed: (permissions, superuser) => holdsAny(permissions, superuser, "archive.") },
  { key: "inventory", icon: Warehouse, href: "/inventory", allowed: (permissions, superuser) => holdsAny(permissions, superuser, "inventory.", "procurement.") },
  { key: "roles", icon: KeyRound, href: "/roles", allowed: (_, superuser) => superuser },
  { key: "structure", icon: Network, href: "/organisation", allowed: (permissions, superuser) => superuser || (permissions?.has("organisation.view_structure") ?? false) },
  { key: "audit", icon: ScrollText, href: "/audit", allowed: (_, superuser) => superuser },
  { key: "policies", icon: FileText, href: "/policies/manage", allowed: (_, superuser) => superuser },
  // الإظهار تسهيل فقط؛ الخادم يقرر (المدير العام أو requests.manage_requesttype بنطاق عام).
  { key: "requestTypes", icon: ListChecks, href: "/requests/types", allowed: (permissions, superuser) => canManageRequestTypes(permissions, superuser) },
  { key: "workflows", icon: GitBranch, href: "/workflows", allowed: (permissions, superuser) => canSeeWorkflows(permissions, superuser) },
];

export function areasFor(permissions: Permissions, superuser: boolean) {
  return ADMIN_AREAS.filter((area) => area.allowed(permissions, superuser));
}
