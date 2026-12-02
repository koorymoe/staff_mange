import { api, type Query } from "./api.ts";

export type Permission = { id: number; code: string; name_en: string; name_ar: string; description: string; is_active: boolean };

export type Role = {
  id: number;
  code: string;
  name_en: string;
  name_ar: string;
  description: string;
  is_active: boolean;
  permissions: string[];
  active_assignments: number;
  is_template: boolean;
  section: string;
};

export type PermissionSection = { section: string; label: string; count: number; permissions: Permission[] };

export type ScopeType = "GLOBAL" | "ORGANISATION" | "UNIT" | "SUBTREE" | "SELF";
export const SCOPE_TYPES: readonly ScopeType[] = ["SELF", "UNIT", "SUBTREE", "ORGANISATION", "GLOBAL"];
// نطاق الدور الممنوح عبر منصب نسبيٌّ إلى وحدة المنصب، ولا يكون شاملاً أبداً.
export type PositionScopeType = Exclude<ScopeType, "GLOBAL">;
export const POSITION_SCOPE_TYPES: readonly PositionScopeType[] = ["UNIT", "SUBTREE", "ORGANISATION", "SELF"];
type Ref = { id: number; code: string; name_en: string; name_ar: string | null };
export type PositionRole = {
  id: number;
  role: Ref;
  position: (Ref & { unit: { id: number; name_en: string; name_ar: string | null } | null }) | null;
  position_kind: Ref | null;
  scope_type: PositionScopeType;
  is_active: boolean;
};

export type Anchor = { id: number; code: string; name_en: string; name_ar: string | null };

export type RoleAssignment = {
  id: number;
  role: { id: number; code: string; name_en: string; name_ar: string };
  person: { user_id: number; username: string; name: string };
  scope: { id: number; scope_type: ScopeType; organisation: Anchor | null; organisation_unit: Anchor | null };
  valid_from: string;
  valid_until: string | null;
  is_active: boolean;
  revoked_at: string | null;
  revoke_reason: string;
};

export type NewRole = { code: string; name_en: string; name_ar: string; description: string };

export type NewAssignment = {
  role: number;
  user: number;
  scope_type: ScopeType;
  organisation?: number | null;
  organisation_unit?: number | null;
  valid_from?: string | null;
  valid_until?: string | null;
};

const BASE = "/api/authorization";

export const authorizationApi = {
  permissions: () => api.get<Permission[]>(`${BASE}/permissions`),
  sections: () => api.get<PermissionSection[]>(`${BASE}/permissions/sections`),
  roles: () => api.get<Role[]>(`${BASE}/roles`),
  setTemplate: (role: number, isTemplate: boolean, section: string) => api.post<Role>(`${BASE}/roles/${role}/template`, { is_template: isTemplate, section }),
  createRole: (input: NewRole) => api.post<Role>(`${BASE}/roles`, input),
  grant: (role: number, permission: number) => api.post<Role>(`${BASE}/roles/${role}/grant`, { permission }),
  withdraw: (role: number, permission: number) => api.post<Role>(`${BASE}/roles/${role}/withdraw`, { permission }),
  setRoleActive: (role: number, active: boolean) => api.post<Role>(`${BASE}/roles/${role}/${active ? "activate" : "deactivate"}`),
  assignments: (query: { role?: number; user?: number; is_active?: boolean } = {}) =>
    api.get<RoleAssignment[]>(`${BASE}/assignments`, query as Query),
  assign: (input: NewAssignment) => api.post<RoleAssignment>(`${BASE}/assignments`, input),
  revoke: (assignment: number, reason: string) => api.post<RoleAssignment>(`${BASE}/assignments/${assignment}/revoke`, { reason }),
  anchors: () => api.get<{ organisations: Anchor[]; units: Anchor[] }>(`${BASE}/scope-anchors`),
  positionRoles: () => api.get<PositionRole[]>(`${BASE}/position-roles`),
  createPositionRole: (input: { role: number; scope_type: PositionScopeType; position: number | null; position_kind: number | null }) =>
    api.post<PositionRole>(`${BASE}/position-roles`, input),
  setPositionRoleActive: (id: number, active: boolean) => api.post<PositionRole>(`${BASE}/position-roles/${id}/${active ? "activate" : "deactivate"}`),
};

export function anchorFor(scopeType: ScopeType): "organisation" | "unit" | null {
  if (scopeType === "ORGANISATION") return "organisation";
  if (scopeType === "UNIT" || scopeType === "SUBTREE") return "unit";
  return null;
}

export function assignmentPayload(input: { role: number; user: number; scopeType: ScopeType; anchor: number | null; validUntil: string }): NewAssignment {
  const payload: NewAssignment = { role: input.role, user: input.user, scope_type: input.scopeType };
  const kind = anchorFor(input.scopeType);
  if (kind === "organisation") payload.organisation = input.anchor;
  if (kind === "unit") payload.organisation_unit = input.anchor;
  if (input.validUntil) payload.valid_until = input.validUntil;
  return payload;
}

export function permissionChanges(current: readonly string[], wanted: readonly string[]) {
  return {
    grant: wanted.filter((code) => !current.includes(code)),
    withdraw: current.filter((code) => !wanted.includes(code)),
  };
}

export function label(row: { name_en: string; name_ar?: string | null }, locale: "ar" | "en") {
  return locale === "ar" && row.name_ar ? row.name_ar : row.name_en;
}

// --- شروط الصلاحيات: قيد إضافي على صلاحية داخل دور (وقت، ملكية، حالة، علاقة تنظيمية) ---
export type ConditionType = "TIME_WINDOW" | "OWNERSHIP" | "RESOURCE_STATE" | "ORG_RELATION";
export const CONDITION_TYPES: readonly ConditionType[] = ["ORG_RELATION", "OWNERSHIP", "TIME_WINDOW", "RESOURCE_STATE"];
export type Condition = { id: number; name: string; condition_type: ConditionType; params: Record<string, unknown>; is_active: boolean; label: string };
type Named = { code: string; name_ar: string; name_en: string };
export type ConditionLink = { id: number; is_active: boolean; condition: Condition; role: Named & { id: number }; permission: Named };

export const conditionsApi = {
  list: () => api.get<Condition[]>(`${BASE}/conditions`),
  create: (input: { name: string; condition_type: ConditionType; params: Record<string, unknown> }) => api.post<Condition>(`${BASE}/conditions`, input),
  setActive: (id: number, active: boolean) => api.post<Condition>(`${BASE}/conditions/${id}/${active ? "activate" : "deactivate"}`),
  links: () => api.get<ConditionLink[]>(`${BASE}/condition-links`),
  attach: (input: { role: number; permission: string; condition: number }) => api.post<ConditionLink>(`${BASE}/condition-links`, input),
  detach: (id: number) => api.post<ConditionLink>(`${BASE}/condition-links/${id}/detach`),
};

export type ConditionForm = {
  type: ConditionType; relation: string; field: string; owner: string; allowed: string;
  startTime: string; endTime: string; startDate: string; endDate: string; weekdays: number[];
};

// يحوّل حقول النموذج البسيطة إلى معاملات الشرط كما يتحقق منها الخادم؛ الفارغ لا يُرسل.
export function conditionParams(form: ConditionForm): Record<string, unknown> {
  if (form.type === "ORG_RELATION") return { relation: form.relation };
  if (form.type === "OWNERSHIP") return { field: form.field.trim(), owner: form.owner };
  if (form.type === "RESOURCE_STATE") {
    return { field: form.field.trim(), allowed: form.allowed.split(",").map((value) => value.trim()).filter(Boolean) };
  }
  const params: Record<string, unknown> = {};
  if (form.startTime) params.start_time = form.startTime;
  if (form.endTime) params.end_time = form.endTime;
  if (form.startDate) params.start_date = form.startDate;
  if (form.endDate) params.end_date = form.endDate;
  if (form.weekdays.length) params.weekdays = [...form.weekdays].sort((a, b) => a - b);
  return params;
}

// --- الصلاحيات المباشرة لشخص (تُحفظ في دوره الشخصي) ---
export type DirectPermissions = { codes: string[]; scope: { type: ScopeType; organisation: number | null; unit: number | null } | null };
export const directApi = {
  get: (user: number) => api.get<DirectPermissions>(`${BASE}/people/${user}/direct-permissions`),
  save: (user: number, input: { codes: string[]; scope_type: ScopeType | ""; organisation: number | null; unit: number | null }) =>
    api.put<DirectPermissions>(`${BASE}/people/${user}/direct-permissions`, input),
};
