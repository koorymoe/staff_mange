import { api } from "./api.ts";

const BASE = "/api/geo/manage";

export type DivisionRow = {
  id: number;
  code: string;
  name_ar: string;
  name_en: string;
  is_active: boolean;
  parent: number | null;
  type: string | null;
  type_name: string;
  children: number;
  active_children: number;
  usage: number;
};

export type Tree = {
  country: { id: number; code: string; name_ar: string };
  levels: { depth: number; division_type__code: string; division_type__name_ar: string }[];
  trail: { id: number; name_ar: string; code: string }[];
  totals: Record<string, { total: number; active: number }>;
  results: DivisionRow[];
};

export type PlanItem = { line: number; code: string; name_ar: string; name_en: string; parent_code: string; depth: number; old_name_ar?: string };
export type ImportPlan = {
  new: PlanItem[];
  renamed: PlanItem[];
  unchanged: PlanItem[];
  missing: { code: string; name_ar: string }[];
  errors: { line: number; message: string }[];
};

function fileForm(file: File) {
  const form = new FormData();
  form.append("file", file);
  return form;
}

export const geoManageApi = {
  access: () => api.get<{ can_manage: boolean }>(`${BASE}/access/`),
  tree: (query: { parent?: number; search?: string }) => api.get<Tree>(`${BASE}/tree/`, query),
  create: (input: { parent: number | null; name_ar: string; name_en: string; code?: string }) => api.post<{ id: number; code: string }>(`${BASE}/divisions/`, input),
  rename: (id: number, input: { name_ar: string; name_en: string }) => api.patch<{ id: number }>(`${BASE}/divisions/${id}/`, input),
  setActive: (id: number, active: boolean) => api.patch<{ id: number; affected?: number }>(`${BASE}/divisions/${id}/`, { is_active: active }),
  move: (id: number, parent: number | null) => api.post<{ id: number; code: string }>(`${BASE}/divisions/${id}/move/`, { parent }),
  preview: (file: File) => api.post<ImportPlan>(`${BASE}/import/preview/`, fileForm(file)),
  apply: (file: File) => api.post<ImportPlan>(`${BASE}/import/apply/`, fileForm(file)),
};
