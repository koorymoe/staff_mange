import { api, type Query } from "./api.ts";

export type ManagedPolicy = {
  id: number;
  code: string;
  title: string;
  content: string;
  version: number;
  is_required: boolean;
  is_active: boolean;
  published_at: string | null;
  created_at: string;
  acceptance_count: number;
};

export type NewPolicy = { code: string; title: string; content: string; is_required: boolean };

const POLICIES = "/api/accounts/policies";

export const policiesApi = {
  list: () => api.get<ManagedPolicy[]>(POLICIES),
  create: (input: NewPolicy) => api.post<ManagedPolicy>(POLICIES, input),
  edit: (id: number, changes: Partial<Omit<NewPolicy, "code">>) => api.patch<ManagedPolicy>(`${POLICIES}/${id}`, changes),
  publish: (id: number) => api.post<ManagedPolicy>(`${POLICIES}/${id}/publish`),
  nextVersion: (id: number) => api.post<ManagedPolicy>(`${POLICIES}/${id}/next-version`),
  suspend: (id: number) => api.post<ManagedPolicy>(`${POLICIES}/${id}/suspend`),
  reactivate: (id: number) => api.post<ManagedPolicy>(`${POLICIES}/${id}/reactivate`),
};

export function groupPolicies(rows: readonly ManagedPolicy[]): { code: string; versions: ManagedPolicy[] }[] {
  const groups = new Map<string, ManagedPolicy[]>();
  for (const row of rows) groups.set(row.code, [...(groups.get(row.code) ?? []), row]);
  return [...groups.entries()]
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([code, versions]) => ({ code, versions: [...versions].sort((a, b) => b.version - a.version) }));
}

export type PolicyState = "draft" | "published" | "suspended";

export function policyState(row: ManagedPolicy): PolicyState {
  if (!row.is_active) return "suspended";
  return row.published_at ? "published" : "draft";
}

export type AuditEntry = {
  id: number;
  created_at: string;
  actor: string;
  action: string;
  target_type: string | null;
  target_object_id: number | null;
  changes: unknown;
  ip_address: string | null;
  device_type: string;
  device_name: string;
  browser: string;
};

export type AuditFilters = { action?: string; actor?: number; target_type?: string; target_id?: number; from?: string; until?: string; page?: number };

export const auditApi = {
  entries: (filters: AuditFilters) => api.page<AuditEntry>("/api/audit/entries", cleanFilters(filters) as Query),
  filters: () => api.get<{ actions: { value: string; label: string }[]; target_types: string[] }>("/api/audit/filters"),
};

export function cleanFilters(filters: AuditFilters): AuditFilters {
  return Object.fromEntries(Object.entries(filters).filter(([, value]) => value !== "" && value !== undefined && value !== null)) as AuditFilters;
}
