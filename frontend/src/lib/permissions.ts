import type { CurrentUser } from "./auth";

export const PERMISSIONS = {
  systemAdministration: "system.administration",
  // سجل النشاطات؛ يضيفه الخادم ويفتح به باب السجل.
  viewAudit: "audit.view_log",
} as const;

export type Permissions = ReadonlySet<string> | null;

export function permissionsOf(user: CurrentUser): Permissions {
  return Array.isArray(user.permissions) ? new Set(user.permissions) : null;
}

export function hasPermission(permissions: Permissions, code: string) {
  return permissions?.has(code) ?? false;
}
