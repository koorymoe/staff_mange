import { hasPermission, PERMISSIONS, type Permissions } from "./permissions.ts";

export function canSeeSystem(permissions: Permissions, superuser = false) {
  return superuser || hasPermission(permissions, PERMISSIONS.systemAdministration);
}
