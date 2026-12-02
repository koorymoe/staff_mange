import { api } from "./api.ts";

const BASE = "/api/institutions";

export type InstitutionChoice = { id: number; name_ar: string; name_en: string; parent: number | null; parent_name?: string; type: string };
export type InstitutionRow = {
  id: number; name_ar: string; name_en: string; is_active: boolean; parent: number | null;
  type: { id: number; name: string }; children: number; active_children: number;
  administrative_division: { id: number; name_ar: string } | null; governorate: string | null;
  aliases: { id: number; alias: string }[];
};
export type NameMatch = { id: number; name_ar: string; matched: string; source: "name" | "name_en" | "alias" };
export type InstitutionInput = { name_ar: string; name_en: string; type: number; administrative_division: number | null; confirm_similar?: boolean };
export type InstitutionLevel = { trail: { id: number; name_ar: string }[]; types: { id: number; name_ar: string }[]; results: InstitutionRow[] };

export const institutionChoicesApi = {
  all: () => api.get<InstitutionChoice[]>(`${BASE}/choices/`),
};

export const institutionManageApi = {
  access: () => api.get<{ can_manage: boolean }>(`${BASE}/manage/access/`),
  level: (query: { parent?: number; search?: string; type?: number; governorate?: number }) => api.get<InstitutionLevel>(`${BASE}/manage/`, query),
  create: (input: InstitutionInput & { parent: number | null }) => api.post<{ id: number }>(`${BASE}/manage/`, input),
  update: (id: number, input: Partial<InstitutionInput & { is_active: boolean }>) =>
    api.patch<{ id: number; affected?: number }>(`${BASE}/manage/${id}/`, input),
  addAlias: (id: number, alias: string) => api.post<{ id: number; alias: string }>(`${BASE}/manage/${id}/aliases/`, { alias }),
  removeAlias: (id: number, aliasId: number) => api.delete(`${BASE}/manage/${id}/aliases/${aliasId}/`),
};
