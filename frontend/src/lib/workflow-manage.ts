import { api } from "./api.ts";
import { hasPermission, type Permissions } from "./permissions.ts";

export const MANAGE_DEFINITION = "workflow.manage_definition";
export const PUBLISH_DEFINITION = "workflow.publish_definition";

export type DefinitionStatus = "DRAFT" | "ACTIVE" | "ARCHIVED";
export type Named = { id: number; name_en: string; name_ar: string | null };
export type DefinitionSummary = {
  id: number;
  code: string;
  version: number;
  subject_type: string;
  name_en: string;
  name_ar: string | null;
  status: DefinitionStatus;
  activated_at: string | null;
  predecessor: number | null;
  withdraw_policy: string;
  past_handlers_see: boolean;
  created_at: string;
};
export type StepRow = {
  id: number;
  code: string;
  name_en: string;
  name_ar: string | null;
  step_type: string;
  order: number;
  assignment_strategy: string;
  unit: Named | null;
  position: Named | null;
  position_kind: Named | null;
  due_days: number | null;
  escalate_own: boolean;
};
export type TransitionRow = { id: number; from_step: number; to_step: number; action: string; requires_comment: boolean; conditions: number };
export type Problem = { code: string; message: string; ref: string };
export type DefinitionDetail = DefinitionSummary & { steps: StepRow[]; transitions: TransitionRow[]; problems: Problem[] };
export type Choice = { value: string; label: string };
export type Choices = {
  subjects: { key: string; label: string }[];
  step_types: Choice[];
  strategies: Choice[];
  actions: Choice[];
  withdraw_policies: Choice[];
  units: Named[];
  positions: (Named & { unit: number })[];
  position_kinds: Named[];
};
export type Values = Record<string, string | number | boolean | null>;

const BASE = "/api/workflow/manage";
const one = (id: number) => `${BASE}/definitions/${id}`;

// حذف التعريف كاملاً للمسودة فقط؛ الخادم يرفض غيرها.
export const workflowApi = {
  list: () => api.get<DefinitionSummary[]>(`${BASE}/definitions`),
  choices: () => api.get<Choices>(`${BASE}/choices`),
  create: (values: Values) => api.post<DefinitionDetail>(`${BASE}/definitions`, values),
  get: (id: number) => api.get<DefinitionDetail>(one(id)),
  rename: (id: number, values: Values) => api.patch<DefinitionDetail>(one(id), values),
  deleteDraft: (id: number) => api.delete(one(id)),
  publish: (id: number) => api.post<DefinitionDetail>(`${one(id)}/publish`),
  newVersion: (id: number) => api.post<DefinitionDetail>(`${one(id)}/new-version`),
  addStep: (id: number, values: Values) => api.post<DefinitionDetail>(`${one(id)}/steps`, values),
  updateStep: (id: number, step: number, values: Values) => api.patch<DefinitionDetail>(`${one(id)}/steps/${step}`, values),
  deleteStep: (id: number, step: number) => api.delete<DefinitionDetail>(`${one(id)}/steps/${step}`),
  addTransition: (id: number, values: Values) => api.post<DefinitionDetail>(`${one(id)}/transitions`, values),
  updateTransition: (id: number, transition: number, values: Values) =>
    api.patch<DefinitionDetail>(`${one(id)}/transitions/${transition}`, values),
  deleteTransition: (id: number, transition: number) => api.delete<DefinitionDetail>(`${one(id)}/transitions/${transition}`),
};

// إظهار فقط؛ القرار في الخادم.
export function canSeeWorkflows(permissions: Permissions, superuser: boolean) {
  return superuser || hasPermission(permissions, MANAGE_DEFINITION) || hasPermission(permissions, PUBLISH_DEFINITION);
}

export function localName(row: { name_en: string; name_ar: string | null; code?: string }, locale: "ar" | "en") {
  const arabic = row.name_ar?.trim() || null;
  const english = row.name_en?.trim() || null;
  return (locale === "ar" ? arabic ?? english : english ?? arabic) ?? row.code ?? "";
}

// المقعد يحدد ما يلزم من حقول: وحدة للـ UNIT، ومنصب للـ POSITION، ونوع منصب للـ SUBJECT_KIND، ولا شيء لغيرها.
export function seatNeeds(strategy: string): { unit: boolean; position: boolean; kind: boolean } {
  return { unit: strategy === "UNIT", position: strategy === "POSITION", kind: strategy === "SUBJECT_KIND" };
}

// التصعيد خيار لخطوة «رئيس وحدة صاحب الطلب» وحدها.
export const ESCALATING_STRATEGY = "SUBJECT_HEAD";

export function stepValues(input: Record<string, string>, creating: boolean): Values {
  const needs = seatNeeds(input.assignment_strategy ?? "NONE");
  const values: Values = {
    name_en: (input.name_en ?? "").trim(),
    name_ar: (input.name_ar ?? "").trim(),
    step_type: input.step_type || "NORMAL",
    assignment_strategy: input.assignment_strategy || "NONE",
    order: Number(input.order) || 0,
    unit: needs.unit && input.unit ? Number(input.unit) : null,
    position: needs.position && input.position ? Number(input.position) : null,
    position_kind: needs.kind && input.position_kind ? Number(input.position_kind) : null,
    due_days: input.due_days ? Number(input.due_days) : null,
    escalate_own: input.assignment_strategy === ESCALATING_STRATEGY && input.escalate_own === "true",
  };
  if (creating) values.code = (input.code ?? "").trim();
  return values;
}

// تجميع النسخ حسب (الموضوع، الرمز)، الأحدث أولاً.
export function families(rows: DefinitionSummary[]) {
  const groups = new Map<string, DefinitionSummary[]>();
  for (const row of rows) {
    const key = `${row.subject_type}::${row.code}`;
    groups.set(key, [...(groups.get(key) ?? []), row]);
  }
  return [...groups.values()].map((versions) => versions.sort((a, b) => b.version - a.version));
}
