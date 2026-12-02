import { api, type Query } from "./api.ts";

type Named = { id: number; code: string; name_en: string; name_ar: string | null };

export type Organisation = Named & { is_active: boolean };
export type Version = { id: number; organisation: number; name_en: string; name_ar: string | null; effective_from: string; effective_to: string | null; is_active: boolean };
export type UnitType = Named & { is_active: boolean };
export type PositionKind = Named & { is_leadership: boolean };
export type Unit = Named & {
  structure_version: number; parent: number | null; unit_type: number; is_active: boolean; sort_order: number;
  requires_head: boolean; requires_official_email: boolean; official_email: string;
};
export type Holder = { assignment: number; user_id: number; name: string; type: string };
export type Position = Named & {
  kind: number | null;
  unit: number | null;
  parent: number | null;
  authority_rank: number;
  sort_order: number;
  is_leadership: boolean;
  allows_multiple_holders: boolean;
  is_active: boolean;
  holders: Holder[];
};
export type MembershipType = Named & { is_primary: boolean; allows_multiple: boolean; is_active: boolean };
export type Membership = {
  id: number;
  person: { user_id: number; username: string; name: string };
  organisation_unit: Named;
  membership_type: Named & { is_primary: boolean };
  start_date: string;
  end_date: string | null;
  note: string;
  is_active: boolean;
  cancelled_at: string | null;
  cancellation_reason: string;
};
export type AssignmentType = "REGULAR" | "ACTING";
export type Assignment = {
  id: number;
  person: { user_id: number; username: string; name: string };
  position: Named;
  organisation_unit: Named;
  assignment_type: AssignmentType;
  start_date: string;
  end_date: string | null;
  is_active: boolean;
  cancelled_at: string | null;
  cancellation_reason: string;
};

const BASE = "/api/organisation";

export const organisationApi = {
  organisations: () => api.get<Organisation[]>(`${BASE}/organisations`),
  versions: () => api.get<Version[]>(`${BASE}/versions`),
  unitTypes: () => api.get<UnitType[]>(`${BASE}/unit-types`),
  positionKinds: () => api.get<PositionKind[]>(`${BASE}/position-kinds`),
  units: (version: number) => api.get<Unit[]>(`${BASE}/units`, { structure_version: version }),
  allUnits: () => api.get<Unit[]>(`${BASE}/units`),
  positions: () => api.get<Position[]>(`${BASE}/positions`),
  assignments: (query: { is_active?: boolean; unit?: number; position?: number } = {}) => api.get<Assignment[]>(`${BASE}/assignments`, query as Query),
  createVersion: (input: { organisation: number; name_en: string; name_ar: string; effective_from: string }) =>
    api.post<Version>(`${BASE}/versions`, input),
  activateVersion: (id: number) => api.post<Version>(`${BASE}/versions/${id}/activate`, {}),
  createUnit: (input: { structure_version: number; unit_type: number; parent: number | null; code: string; name_en: string; name_ar: string }) =>
    api.post<Unit>(`${BASE}/units`, input),
  renameUnit: (id: number, changes: {
    name_en?: string; name_ar?: string; code?: string; unit_type?: number;
    requires_head?: boolean; requires_official_email?: boolean; official_email?: string;
  }) =>
    api.patch<Unit>(`${BASE}/units/${id}`, changes),
  setUnitActive: (id: number, active: boolean) => api.post<Unit>(`${BASE}/units/${id}/${active ? "reactivate" : "deactivate"}`),
  moveUnit: (id: number, parent: number | null) => api.post<Unit>(`${BASE}/units/${id}/move`, { parent }),
  reorderUnit: (id: number, index: number) => api.post<Unit>(`${BASE}/units/${id}/reorder`, { index }),
  deleteUnit: (id: number) => api.delete(`${BASE}/units/${id}`),
  deletePosition: (id: number) => api.delete(`${BASE}/positions/${id}`),
  updatePosition: (id: number, changes: { name_en?: string; name_ar?: string; code?: string }) =>
    api.patch<Position>(`${BASE}/positions/${id}`, changes),
  createPosition: (input: { code: string; name_en: string; name_ar: string; unit: number | null; kind: number | null }) =>
    api.post<Position>(`${BASE}/positions`, input),
  setPositionActive: (id: number, active: boolean) => api.post<Position>(`${BASE}/positions/${id}/${active ? "reactivate" : "deactivate"}`),
  // waiver_*: للوكالة من خارج الوحدة فقط (سبب ورقم الأمر الإداري، إلزاميان ويُحفظان في سجل التدقيق).
  assign: (input: { user: number; position: number; start_date: string; end_date?: string | null; assignment_type: AssignmentType;
    waiver_reason?: string; waiver_reference?: string }) =>
    api.post<Assignment>(`${BASE}/assignments`, input),
  endAssignment: (id: number, endDate: string | null) => api.post<Assignment>(`${BASE}/assignments/${id}/end`, { end_date: endDate }),
  cancelAssignment: (id: number, reason: string) => api.post<Assignment>(`${BASE}/assignments/${id}/cancel`, { reason }),
  membershipTypes: () => api.get<MembershipType[]>(`${BASE}/membership-types`),
  memberships: (query: { unit?: number; user?: number; is_active?: boolean } = {}) => api.get<Membership[]>(`${BASE}/memberships`, query as Query),
  addMembership: (input: { user: number; organisation_unit: number; membership_type: number; start_date: string; end_date: string | null; note: string }) =>
    api.post<Membership>(`${BASE}/memberships`, input),
  endMembership: (id: number, endDate: string | null) => api.post<Membership>(`${BASE}/memberships/${id}/end`, { end_date: endDate }),
  cancelMembership: (id: number, reason: string) => api.post<Membership>(`${BASE}/memberships/${id}/cancel`, { reason }),
};


export type TreeRow = { unit: Unit; depth: number };

// أعضاء الوحدة الحاليون (غير الملغين، ولم ينتهِ انتماؤهم قبل اليوم)، بلا تكرار، مرتبين بالاسم. للاقتراح أولاً عند التكليف.
export function currentMembers(rows: readonly Membership[], today: string): Membership["person"][] {
  const seen = new Map<number, Membership["person"]>();
  for (const row of rows) {
    if (!row.is_active || row.start_date > today || (row.end_date !== null && row.end_date < today)) continue;
    seen.set(row.person.user_id, row.person);
  }
  return [...seen.values()].sort((a, b) => (a.name || a.username).localeCompare(b.name || b.username));
}

export function unitTree(units: readonly Unit[]): TreeRow[] {
  const ids = new Set(units.map((unit) => unit.id));
  const children = new Map<number | null, Unit[]>();
  for (const unit of units) {
    const parent = unit.parent !== null && ids.has(unit.parent) ? unit.parent : null;
    children.set(parent, [...(children.get(parent) ?? []), unit]);
  }
  const rows: TreeRow[] = [];
  const seen = new Set<number>();
  const walk = (parent: number | null, depth: number) => {
    for (const unit of [...(children.get(parent) ?? [])].sort((a, b) => a.sort_order - b.sort_order || a.id - b.id)) {
      if (seen.has(unit.id)) continue;
      seen.add(unit.id);
      rows.push({ unit, depth });
      walk(unit.id, depth + 1);
    }
  };
  walk(null, 0);
  return rows;
}

export function moveTargets(units: readonly Unit[], unitId: number): Unit[] {
  const blocked = new Set([unitId]);
  let grew = true;
  while (grew) {
    grew = false;
    for (const unit of units) {
      if (unit.parent !== null && blocked.has(unit.parent) && !blocked.has(unit.id)) {
        blocked.add(unit.id);
        grew = true;
      }
    }
  }
  return units.filter((unit) => !blocked.has(unit.id));
}

export function defaultVersion(versions: readonly Version[]): Version | null {
  return versions.find((version) => version.is_active) ?? versions[0] ?? null;
}

export function named(row: { name_en: string; name_ar?: string | null }, locale: "ar" | "en") {
  return locale === "ar" && row.name_ar ? row.name_ar : row.name_en;
}
