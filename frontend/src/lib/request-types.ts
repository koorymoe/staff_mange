import { api } from "./api.ts";
import { hasPermission, type Permissions } from "./permissions.ts";

export const MANAGE_REQUEST_TYPES = "requests.manage_requesttype";

export type WorkflowState = "ACTIVE" | "DRAFT" | null;
export type RequestTypeRow = {
  id: number;
  code: string;
  name_en: string;
  name_ar: string | null;
  workflow_code: string;
  workflow_state: WorkflowState;
  is_active: boolean;
  include_descendants: boolean;
  asks_for_items: boolean;
  allowed_user_types: number[];
  allowed_units: number[];
  created_at: string;
};
export type Audience = {
  user_types: { id: number; code: string; name: string }[];
  units: { id: number; name_en: string; name_ar: string | null; parent: number | null }[];
};
export type WorkflowChoice = { code: string; state: Exclude<WorkflowState, null> };
export type RequestTypeInput = {
  code: string;
  name_ar: string;
  name_en: string;
  workflow_code: string;
  allowed_user_types?: number[];
  allowed_units?: number[];
  include_descendants?: boolean;
  asks_for_items?: boolean;
};

const BASE = "/api/requests/manage";
type TypeValues = Record<string, string | boolean | number[]>;

// لا DELETE: النوع يُعطَّل ولا يُحذف.
export const requestTypesApi = {
  list: () => api.get<RequestTypeRow[]>(`${BASE}/types`),
  workflows: () => api.get<WorkflowChoice[]>(`${BASE}/workflows`),
  audience: () => api.get<Audience>(`${BASE}/audience`),
  create: (values: TypeValues) => api.post<RequestTypeRow>(`${BASE}/types`, values),
  update: (id: number, values: TypeValues) => api.patch<RequestTypeRow>(`${BASE}/types/${id}`, values),
};

// إظهار فقط؛ القرار في الخادم.
export function canManageRequestTypes(permissions: Permissions, superuser: boolean) {
  return superuser || hasPermission(permissions, MANAGE_REQUEST_TYPES);
}

export function typeName(row: Pick<RequestTypeRow, "name_ar" | "name_en" | "code">, locale: "ar" | "en") {
  const arabic = row.name_ar?.trim() || null;
  const english = row.name_en?.trim() || null;
  return (locale === "ar" ? arabic ?? english : english ?? arabic) ?? row.code;
}

// الرمز يُرسَل عند الإنشاء فقط: لا يتغير بعده.
// الجمهور الفارغ = بلا قيد (كل أنواع الحسابات، كل وحدات المقدّم).
export function typeValues(input: RequestTypeInput, creating: boolean) {
  const values: TypeValues = {
    name_ar: input.name_ar.trim(),
    name_en: input.name_en.trim(),
    workflow_code: input.workflow_code.trim(),
    allowed_user_types: input.allowed_user_types ?? [],
    allowed_units: input.allowed_units ?? [],
    include_descendants: input.include_descendants ?? false,
    asks_for_items: input.asks_for_items ?? false,
  };
  if (creating) values.code = input.code.trim();
  return values;
}
