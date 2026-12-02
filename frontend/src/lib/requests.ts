import { api } from "./api.ts";

export type Named = { id: number; code?: string; name_en: string; name_ar: string | null };
export type RunStatus = "ACTIVE" | "COMPLETED" | "REJECTED" | "CANCELLED";
export type LiveStep = {
  task: number;
  step: string;
  step_type: string;
  name_en: string;
  name_ar: string | null;
  status: "OPEN" | "BLOCKED";
  unit: string | null;
  position: string | null;
  due_at: string | null;
};
export type HistoryEvent = {
  event: string;
  action: string | null;
  actor: string | null;
  comment: string;
  at: string;
  to_step: string | null;
  to_step_name: { en: string; ar: string | null } | null;
};
export type RequestItem = { item: number; code: string; name: string; quantity: string };
export type RequestTypeOption = Named & { asks_for_items?: boolean };
export type RequestRow = {
  id: number;
  title: string;
  body: string;
  items?: RequestItem[];
  created_at: string;
  request_type: Named;
  organisation_unit: Named;
  previous: number | null;
  is_active: boolean;
  status: RunStatus | null;
  instance: number | null;
  live_steps: LiveStep[];
};
export type RequestDetail = RequestRow & { history: HistoryEvent[]; can_resubmit: boolean; can_withdraw: boolean };
export type Page<T> = { count: number; next: string | null; previous: string | null; results: T[] };
export type RequestStats = { total: number; in_progress: number; returned: number; approved: number; rejected: number; withdrawn: number };

const BASE = "/api/requests";

// كل قرار في الخادم؛ هذه استدعاءات فقط.
export const requestsApi = {
  mine: (page = 1) => api.get<Page<RequestRow> & { stats: RequestStats }>(BASE, { page }),
  units: () => api.get<Named[]>(`${BASE}/units`),
  types: () => api.get<RequestTypeOption[]>(`${BASE}/types`),
  submit: (values: { organisation_unit: number; request_type: number; title: string; body: string; items?: { item: number; quantity: string }[] }) =>
    api.post<RequestDetail>(BASE, values),
  get: (id: number) => api.get<RequestDetail>(`${BASE}/${id}`),
  resubmit: (id: number, values: { title: string; body: string }) => api.post<RequestDetail>(`${BASE}/${id}/resubmit`, values),
  withdraw: (id: number, reason: string) => api.post<RequestDetail>(`${BASE}/${id}/withdraw`, { reason }),
};

// حالة للعرض: «أُعيد إليك» حين تكون المهمة الحية خطوة البداية (أي بانتظار صاحب الطلب).
export type Stage = "with_handler" | "returned" | "blocked" | "approved" | "rejected" | "withdrawn";

export function stageOf(row: Pick<RequestRow, "status" | "live_steps">): Stage {
  if (row.status === "COMPLETED") return "approved";
  if (row.status === "REJECTED") return "rejected";
  if (row.status === "CANCELLED") return "withdrawn";
  if (row.live_steps.some((step) => step.status === "BLOCKED")) return "blocked";
  if (row.live_steps.some((step) => step.step_type === "START")) return "returned";
  return "with_handler";
}

export function localName(row: { name_en: string; name_ar: string | null } | null | undefined, locale: "ar" | "en") {
  if (!row) return "";
  const arabic = row.name_ar?.trim() || null;
  const english = row.name_en?.trim() || null;
  return (locale === "ar" ? arabic ?? english : english ?? arabic) ?? "";
}

// آخر تعليق إرجاع: ما طلبه المعالج من صاحب الطلب.
export function returnNote(history: HistoryEvent[]) {
  return [...history].reverse().find((event) => event.action === "RETURN")?.comment ?? "";
}
