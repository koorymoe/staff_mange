import { api, download } from "./api.ts";

export type LeaveUnit = "DAY" | "HOUR";
export type LeaveStatus = "PENDING" | "RETURNED" | "APPROVED" | "REJECTED" | "WITHDRAWN";
export type Part = "FULL" | "FIRST_HALF" | "SECOND_HALF";
export type Routing = "routine" | "needs_intervention" | "no_actor" | "blocked";
export type Person = { id: number; name: string; employee_number: string | null };

export type LeaveType = {
  id: number;
  code: string;
  name_ar: string;
  name_en: string;
  description: string;
  is_active: boolean;
  unit: LeaveUnit;
  allows_half_day: boolean;
  has_balance: boolean;
  deducts: boolean;
  balance_from: number | null;
  excludes_weekends: boolean;
  excludes_holidays: boolean;
  requires_document: boolean;
  document_note: string;
  allows_past: boolean;
  // يرسلها الخادم فقط لمن يحق له معرفتها.
  sensitive?: boolean;
  workflow_code: string;
  user_types: number[];
  sort_order: number;
  // null أو "" = مؤهل؛ نص = سبب عدم الأهلية (من الخادم).
  eligibility?: string | null;
};

export type Can = Record<"view_request" | "view_sensitive" | "manage_leavetype" | "manage_rules" | "approve_rules" | "manage_balances" | "view_reports", boolean>;

export type Options = {
  types: LeaveType[];
  units: { id: number; name: string }[];
  profile: { user_type: number | null; service_start: string | null } | null;
  user_types: { id: number; name: string; code: string }[];
  rule_keys: { key: string; label: string; help: string }[];
  rule_sources: { key: string; label: string }[];
  workflows: { code: string; name: string }[];
  can: Can;
  // لـ superuser الفعّال: رموز الإجازات الناقصة في فهرس الصلاحيات (لا تجاوز بلا رمز).
  catalog_missing: string[];
};

export type Balance = {
  year: number;
  configured: boolean;
  opening: string;
  accrual: string;
  carryover: string;
  adjust: string;
  expired: string;
  carried_out: string;
  used: string;
  booked: string;
  reserved: string;
  available: string;
};

export type LeaveRow = {
  id: number;
  // النوع الحساس لغير المخوّل: id وcode فارغان والاسم عام (من الخادم).
  leave_type: { id: number | null; code: string | null; name_ar: string; unit: LeaveUnit; sensitive?: boolean };
  requester: Person;
  organisation_unit: { id: number; name: string };
  start_date: string;
  end_date: string;
  part: Part;
  hours: string | null;
  amount: string;
  status: LeaveStatus;
  created_at: string;
  decided_at: string | null;
  round: number;
  mine: boolean;
  workflow_instance: number | null;
  // حالة التوجيه للعرض فقط (لا تغيّر حالة الطلب): للطلبات المعلّقة.
  routing?: Routing | null;
};

export type LeaveDetail = LeaveRow & {
  reason: string | null;
  sensitive_hidden: boolean;
  attachments: { id: number; name: string; size: number; content_type: string; created_at: string }[];
  rules_snapshot: Record<string, { id: number; value: string; source: string; reference: string }>;
  history: { type: string; action: string | null; step: string | null; actor: Person | null; comment: string; at: string }[];
  can_resubmit: boolean;
  can_withdraw: boolean;
  open_task: number | null;
};

export type Rule = {
  id: number;
  leave_type: number;
  key: string;
  key_label: string;
  value: string;
  user_type: number | null;
  source: string;
  source_label: string;
  binding: boolean;
  reference_number: string;
  reference_date: string | null;
  issuer: string;
  description: string;
  effective_from: string;
  effective_to: string | null;
  status: "DRAFT" | "APPROVED" | "RETIRED";
  supersedes: number | null;
  approved_by: Person | null;
  approved_at: string | null;
  status_reason: string;
};

export type Calendar = {
  holidays: { id: number; date: string; name: string; source_note: string; is_active: boolean }[];
  workweeks: { id: number; weekend_days: number[]; effective_from: string; source_note: string }[];
};

export type Employee = Person & {
  profile: { user_type: number | null; service_start: string | null; source_note: string } | null;
  balances: (Balance & { leave_type: number })[];
};

export type Report = {
  year: number;
  total: number;
  by_type: { leave_type__name_ar: string; leave_type__unit: LeaveUnit; requests: number; approved: number; pending: number; rejected: number; days: string }[];
  by_unit: { organisation_unit__name_ar: string; requests: number; days: string }[];
};

export type Preview = { ok: true; amount: string; unit: LeaveUnit; balance: Balance | null } | { ok: false; errors: Record<string, string[] | string> };

export type NewLeave = {
  leave_type: number;
  organisation_unit: number;
  start_date: string;
  end_date: string;
  part: Part;
  hours: string;
  reason: string;
  files: File[];
};

const BASE = "/api/leaves";

// يبني جسم الطلب: ملفات ⇒ multipart، وإلا JSON. الحقول الفارغة لا تُرسل.
export function leaveBody(values: Partial<NewLeave>): FormData | Record<string, unknown> {
  const plain: Record<string, unknown> = {};
  for (const [key, value] of Object.entries(values)) {
    if (key === "files" || value === "" || value === undefined || value === null) continue;
    plain[key] = value;
  }
  if (!values.files?.length) return plain;
  const form = new FormData();
  for (const [key, value] of Object.entries(plain)) form.append(key, String(value));
  for (const file of values.files) form.append("files", file);
  return form;
}

// كل قرار في الخادم؛ هذه استدعاءات فقط.
export const leavesApi = {
  options: () => api.get<Options>(`${BASE}/options`),
  balance: (year?: number) => api.get<{ year: number; balances: (Balance & { leave_type: { id: number; name_ar: string; unit: LeaveUnit } })[] }>(`${BASE}/balance`, { year }),
  preview: (values: Omit<NewLeave, "files" | "reason" | "organisation_unit">) =>
    api.get<Preview>(`${BASE}/preview`, { ...values, hours: values.hours || undefined }),
  mine: () => api.get<LeaveRow[]>(`${BASE}/requests`, { box: "mine" }),
  team: (filters: Record<string, string> = {}) => api.get<LeaveRow[]>(`${BASE}/requests`, { box: "team", ...filters }),
  submit: (values: NewLeave) => api.post<LeaveDetail>(`${BASE}/requests`, leaveBody(values)),
  get: (id: number) => api.get<LeaveDetail>(`${BASE}/requests/${id}`),
  resubmit: (id: number, values: Partial<NewLeave>) => api.post<LeaveDetail>(`${BASE}/requests/${id}/resubmit`, leaveBody(values)),
  withdraw: (id: number, reason: string) => api.post<LeaveDetail>(`${BASE}/requests/${id}/withdraw`, { reason }),
  attachmentUrl: (id: number) => `${BASE}/attachments/${id}`,
  types: () => api.get<LeaveType[]>(`${BASE}/types`),
  saveType: (values: Partial<LeaveType>, id?: number) =>
    id ? api.patch<LeaveType>(`${BASE}/types/${id}`, values) : api.post<LeaveType>(`${BASE}/types`, values),
  rules: (leaveType?: number) => api.get<Rule[]>(`${BASE}/rules`, { leave_type: leaveType }),
  createRule: (values: Record<string, unknown>) => api.post<Rule>(`${BASE}/rules`, values),
  ruleAction: (id: number, action: "approve" | "retire", reason: string, reference = "") =>
    api.post<Rule>(`${BASE}/rules/${id}/${action}`, { reason, reference }),
  settings: () => api.get<{ remind_after_days: number | null }>(`${BASE}/settings`),
  saveSettings: (remind_after_days: number | null) => api.put<{ remind_after_days: number | null }>(`${BASE}/settings`, { remind_after_days }),
  calendar: (year?: number) => api.get<Calendar>(`${BASE}/calendar`, { year }),
  addHoliday: (values: { date: string; name: string; source_note: string }) => api.post<{ id: number }>(`${BASE}/calendar`, values),
  addWorkweek: (values: { weekend_days: number[]; effective_from: string; source_note: string }) =>
    api.post<{ id: number }>(`${BASE}/calendar`, { kind: "workweek", ...values }),
  toggleHoliday: (id: number, is_active: boolean) => api.patch<{ id: number }>(`${BASE}/calendar/holidays/${id}`, { is_active }),
  employees: (q = "", year?: number) => api.get<{ year: number; employees: Employee[] }>(`${BASE}/employees`, { q: q || undefined, year }),
  saveProfile: (userId: number, values: { user_type: number | null; service_start: string; source_note: string }) =>
    api.put<Employee["profile"]>(`${BASE}/employees/${userId}/profile`, values),
  balanceAction: (action: "opening" | "adjust" | "grant" | "close-year", values: Record<string, unknown>) =>
    api.post<Record<string, unknown>>(`${BASE}/balances/${action}`, values),
  report: (year?: number) => api.get<Report>(`${BASE}/reports`, { year }),
};

// --- لوحة الإجازات ---

export type Period = "today" | "week" | "month";
export type DashRow = {
  id: number;
  person: { id: number; name: string };
  unit: string;
  leave_type: string;
  kind_unit: LeaveUnit;
  start_date: string;
  end_date: string;
  amount: string;
  status: LeaveStatus;
  days_left: number | null;
  state: "now" | "upcoming" | "past";
  routing?: Routing | null;
  since_appointment?: { since: string | null; requests: number; days: string; hours: string };
};
export type Dashboard = {
  mode: "team" | "personal";
  period: Period;
  from: string;
  to: string;
  today: string;
  units: { id: number; name: string }[];
  stats: { on_leave_today: number; back_tomorrow: number; starting_week: number; pending: number; needs_attention: number;
    month_requests: number; month_days: string };
  by_type: { name: string; unit: LeaveUnit; requests: number; amount: string }[];
  calendar: { date: string; count: number; names: string[]; weekday: number }[];
  upcoming: DashRow[];
  pending: DashRow[];
  on_leave: DashRow[];
  me?: { balances: { name: string; unit: LeaveUnit; available: string; used: string }[]; since: string | null; approved_since: number;
    days_since: string; next: { id: number; start_date: string; end_date: string; leave_type: string } | null; pending: number };
};

export const dashboardApi = (period: Period, unit?: number | null) =>
  api.get<Dashboard>(`${BASE}/dashboard`, { period, unit: unit ?? undefined });

// ملف Excel من الخادم (النطاق والخصوصية نفسهما، ويُسجَّل في التدقيق).
export const exportDashboard = (period: Period, unit?: number | null, q = "") =>
  download(`${BASE}/dashboard/export`, { period, unit: unit ?? undefined, q: q.trim() || undefined });

// شبكة تقويم الشهر: خانات فارغة قبل اليوم الأول ليبدأ الأسبوع يوم السبت (weekday: الاثنين = 0).
export function monthGrid<T extends { weekday: number }>(days: T[]): (T | null)[] {
  if (!days.length) return [];
  const lead = (days[0].weekday + 2) % 7;
  return [...Array<null>(lead).fill(null), ...days];
}

// تصدير الجدول إلى CSV (يفتح في Excel بالعربية بفضل BOM).
export function toCsv(headers: string[], rows: (string | number | null | undefined)[][]): string {
  const cell = (value: string | number | null | undefined) => {
    const text = value === null || value === undefined ? "" : String(value);
    return /[",\n]/.test(text) ? `"${text.replace(/"/g, '""')}"` : text;
  };
  return "﻿" + [headers, ...rows].map((row) => row.map(cell).join(",")).join("\n");
}

// يطابق الاسم أو الوحدة أو النوع، بلا حساسية للحالة.
export function matches(row: Pick<DashRow, "person" | "unit" | "leave_type">, query: string): boolean {
  const text = query.trim().toLowerCase();
  if (!text) return true;
  return [row.person.name, row.unit, row.leave_type].some((value) => value.toLowerCase().includes(text));
}

// --- عرض ---

export function statusTone(status: LeaveStatus): "success" | "warning" | "danger" | "muted" | "info" {
  if (status === "APPROVED") return "success";
  if (status === "RETURNED") return "warning";
  if (status === "REJECTED") return "danger";
  if (status === "WITHDRAWN") return "muted";
  return "info";
}

// «2.00» ⇒ «2»، «0.50» ⇒ «0.5».
export function amount(value: string | number | null | undefined): string {
  if (value === null || value === undefined || value === "") return "";
  const number = Number(value);
  return Number.isFinite(number) ? String(Math.round(number * 100) / 100) : String(value);
}

export function period(row: Pick<LeaveRow, "start_date" | "end_date">): string {
  return row.start_date === row.end_date ? row.start_date : `${row.start_date} → ${row.end_date}`;
}

// أول رسالة خطأ لحقل، أيا كان شكلها (نص أو قائمة).
export function fieldError(errors: Record<string, string[] | string> | undefined, field: string): string | undefined {
  const value = errors?.[field];
  if (!value) return undefined;
  return Array.isArray(value) ? value[0] : value;
}

// شارة التوجيه: لا شيء للمسار الاعتيادي؛ تحذير منفصل عن حالة الطلب للبقية.
export function routingNotice(row: Pick<LeaveRow, "status" | "routing">): Exclude<Routing, "routine"> | null {
  if (row.status !== "PENDING" || !row.routing || row.routing === "routine") return null;
  return row.routing;
}

export function eligible(kind: Pick<LeaveType, "eligibility">): boolean {
  return !kind.eligibility;
}
