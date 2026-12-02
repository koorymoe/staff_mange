import { api, download } from "./api.ts";

export type Status = "DRAFT" | "NEW" | "ACKNOWLEDGED" | "IN_PROGRESS" | "ON_HOLD" | "IN_REVIEW" | "RETURNED" | "DONE" | "CANCELLED";
// مؤشر الوقت مستقل عن حالة العمل.
export type Timing = "none" | "on_time" | "due_soon" | "overdue" | "done_on_time" | "done_late";
export type Priority = "LOW" | "NORMAL" | "HIGH" | "URGENT";
export type Box = "mine" | "outgoing" | "review" | "watching" | "unit";
export type Named = { id: number; name_en: string; name_ar: string | null };
export type Person = { id: number; name: string; employee_number: string | null };

export type Kind = "ASSIGNED" | "PERSONAL";
export type Mode = "person" | "unit" | "team" | "stages";
export type TeamRow = { user: number; lead: boolean; part: string; due_date: string };
export type StageRow = { title: string; assignee: number | null; due_date: string; days: string; reviewer: number | null };

export type Summary = {
  id: number;
  title: string;
  status: Status;
  priority: Priority;
  kind: Kind;
  target_unit: Named | null;
  stage_order: number | null;
  lead: Person | null;
  type: Named | null;
  unit: Named;
  created_by: Person;
  reviewer: Person | null;
  assignees: Person[];
  start_date: string | null;
  due_date: string | null;
  assigned_at: string | null;
  overdue: boolean;
  timing: Timing;
  progress: number;
  progress_source: "reported" | "steps";
  hold_reason: string;
  effective_due: string | null;
  parent: number | null;
  subtasks_count: number | null;
  created_at: string;
  updated_at: string;
  completed_at: string | null;
};

export type EventKind = "CREATED" | "STARTED" | "PROGRESS" | "SUBMITTED" | "RETURNED" | "APPROVED" | "COMPLETED" | "EDITED" | "CANCELLED" | "COMMENT"
  | "ATTACHMENT" | "ACKNOWLEDGED" | "REASSIGNED" | "EXT_REQUEST" | "EXT_APPROVED" | "EXT_REJECTED" | "SENT" | "HELD" | "RESUMED" | "CLARIFY_ASK" | "CLARIFY_ANS" | "ENDORSED";
export type Detail = Summary & {
  description: string;
  cancel_reason: string;
  submitted_at: string | null;
  requires_review: boolean;
  acknowledged: { user: number; at: string }[];
  requires_attachment: boolean;
  approvals: { round: number; level: number; user: Person; unit: Named | null; status: "PENDING" | "APPROVED" | "RETURNED" | "SKIPPED";
    decided_at: string | null; note: string }[];
  recurrence: { id: number; cycle: string } | null;
  links: { link_id: number; kind: LinkKind; id?: number; label: string | null; url: string | null; hidden?: boolean }[];
  pending_clarification: { question: string; by: Person; at: string } | null;
  submissions: {
    at: string; by: Person; summary: string; outcome: "PENDING" | "APPROVED" | "RETURNED" | "COMPLETED";
    decided_at: string | null; decided_by: Person | null; decision_note: string;
    clarifications: { kind: "CLARIFY_ASK" | "CLARIFY_ANS"; at: string; by: Person; text: string }[];
  }[];
  blocking: { id: number; order: number; title: string; status: Status; lead: Person | null; timing: Timing; overdue: boolean; due_date: string | null } | null;
  times: {
    created_at: string; assigned_at: string | null; expected_start: string | null; started_at: string | null; due_date: string | null;
    effective_due: string | null; estimated_hours: number | null; submitted_at: string | null; completed_at: string | null;
    paused_days: number; paused_hours: number; hold_excluded: boolean;
  };
  extensions: {
    requested_at: string; by: Person; reason: string; from: string | null; to: string; status: "PENDING" | "APPROVED" | "REJECTED";
    decided_by: Person | null; decided_at: string | null; note: string;
  }[];
  pending_extension: { due_date: string; reason: string; by: Person; at: string } | null;
  watchers: Person[];
  team: { person: Person; lead: boolean; part: string; due_date: string | null; overdue: boolean; acknowledged: boolean }[];
  staged: boolean;
  subtasks: (Summary & { locked: boolean })[];
  attachments: { id: number; name: string; size: number; created_at: string }[];
  events: { id: number; kind: EventKind; note: string; data: Record<string, unknown>; at: string; actor: Person }[];
  can: Record<"edit" | "cancel" | "start" | "progress" | "submit" | "review" | "attach" | "subtask" | "acknowledge" | "extend" | "decide_extension"
    | "send" | "hold" | "resume" | "clarify" | "answer" | "reassign" | "link", boolean>;
};

export type Page = { count: number; next: string | null; previous: string | null; results: Summary[] };
export type Counts = Record<"open" | "overdue" | "due_soon" | "in_review" | "on_hold" | "returned" | "drafts" | "done_late" | "done" | "total", number>
  & Record<Status, number>;
export type Dashboard = { mine: Counts; outgoing: Counts; unit?: Counts; review: number; watching: number; can_unit: boolean; upcoming: Summary[] };
export type Options = {
  types: (Named & { code: string; category: number | null; requires_review: boolean; requires_attachment: boolean; approval_levels: number;
    sort_order: number; is_active: boolean })[];
  categories: (Named & { code: string; sort_order: number; is_active: boolean })[];
  templates: Template[];
  units: (Named & { parent: number | null })[];
  my_units: number[];
  staff: Person[];
  me: number;
  can_assign: boolean;
  can_view_unit: boolean;
  can_report: boolean;
  can_manage_types: boolean;
};
type Workload = { count: number; open: number; done: number; overdue: number; on_time_rate: number | null; rated_of: number;
  hours: number; urgent: number; staged: number };
// مؤشرات تشغيلية بمقاماتها؛ لا درجة ولا ترتيب لأحد.
export type Report = {
  totals: {
    all: number; open: number; done: number; cancelled: number; with_deadline: number; done_on_time: number; done_late: number;
    on_time_rate: number | null; late_rate: number | null; avg_duration_days: number | null; overdue: number;
    avg_open_delay_days: number | null; avg_done_delay_days: number | null; returned: number; return_events: number;
  };
  by_status: { status: Status; count: number }[];
  by_priority: { priority: Priority; count: number }[];
  by_assigner: (Workload & { id: number; name: string; units: number })[];
  by_unit: (Workload & { id: number; name_ar: string | null; name_en: string | null; avg_duration_days: number | null })[];
  open_by_owner: { id: number; name: string; open: number; overdue: number; on_hold: number; in_review: number; hours: number;
    urgent: number; staged: number; types: { assignment_type__name_ar: string | null; count: number }[] }[];
  stage_delays: { title: string; total: number; late: number; rate: number | null }[];
  periods: { period: "month" | "half" | "year"; labels: string[];
    units: { id: number; name_ar: string | null; name_en: string | null; values: Record<string, { count: number; done: number; on_time_rate: number | null; rated_of: number }> }[] };
};
export type LinkKind = "CORRESPONDENCE" | "REQUEST" | "DOCUMENT" | "ARCHIVE";
export type LinkTarget = { kind: LinkKind; id: number; label: string; url: string | null };
export type Suggestion = {
  duration_days: number | null; range_days: [number, number] | null; basis: number; source: "type" | "title" | "unit" | null;
  steps: { title: string; days: number | null; used: number }[];
};
export type Template = Named & {
  code: string; title: string; description: string; priority: Priority; type: Named | null; duration_days: number | null;
  estimated_hours: number | null; steps: { title: string; days: number }[]; is_active: boolean;
};
export type Recurrence = {
  id: number; template: Named; unit: Named; frequency: "WEEKLY" | "MONTHLY" | "YEARLY"; next_run: string; ends_on: string | null;
  is_active: boolean; paused_reason: string; assignees: Person[]; created_by: string; instances: number;
};
export type Settings = {
  reminder_days_before: number;
  notify_on_due_day: boolean;
  notify_creator_when_late: boolean;
  escalation_enabled: boolean;
  escalate_after_days: number;
  escalation_min_priority: Priority;
  exclude_hold_from_delay: boolean;
};
export type Filters = Partial<Record<"q" | "status" | "priority" | "type" | "unit" | "assignee" | "overdue" | "due_from" | "due_to" | "order" | "top"
  | "period", string>>;

export type FormInput = {
  template: string;
  mode: Mode;
  target_unit: string;
  team: TeamRow[];
  stages: StageRow[];
  title: string;
  description: string;
  assignment_type: string;
  priority: Priority;
  unit: string;
  reviewer: number | null;
  start_date: string;
  due_date: string;
  estimated_hours: string;
  assignees: number[];
  watchers: number[];
  files: File[];
  parent: number | null;
};

const BASE = "/api/assignments";

export const assignmentsApi = {
  list: (box: Box, query: Filters & { page?: number; page_size?: number } = {}) => api.get<Page>(BASE, { box, ...query }),
  dashboard: () => api.get<Dashboard>(`${BASE}/dashboard`),
  options: () => api.get<Options>(`${BASE}/options`),
  get: (id: number) => api.get<Detail>(`${BASE}/${id}`),
  create: (form: FormData) => api.post<Detail>(BASE, form),
  update: (id: number, form: FormData) => api.patch<Detail>(`${BASE}/${id}`, form),
  act: (id: number, action: "start" | "submit" | "approve" | "return" | "cancel" | "comment" | "progress" | "acknowledge" | "extension" | "extension-decision"
    | "send" | "hold" | "resume" | "clarify" | "answer" | "reassign" | "link" | "unlink",
    body: Record<string, unknown> = {}) =>
    api.post<Detail>(`${BASE}/${id}/${action}`, body),
  attach: (id: number, files: File[]) => {
    const form = new FormData();
    files.forEach((file) => form.append("files", file));
    return api.post<Detail>(`${BASE}/${id}/attachments`, form);
  },
  file: (id: number, attachment: number) => download(`${BASE}/${id}/attachments/${attachment}/file`, { inline: 1 }),
  report: (query: Filters) => api.get<Report>(`${BASE}/reports`, query),
  settings: () => api.get<Settings>(`${BASE}/settings`),
  saveSettings: (values: Partial<Settings>) => api.post<Settings>(`${BASE}/settings`, values),
  unitHeads: (unit: string) => api.get<{ heads: Person[] }>(`${BASE}/unit-heads`, { unit }),
  saveTemplate: (values: Partial<Omit<Template, "id" | "type">> & { assignment_type?: number | null }, id?: number) =>
    api.post<Template>(`${BASE}/templates${id ? `/${id}` : ""}`, values),
  recurrences: () => api.get<Recurrence[]>(`${BASE}/recurrences`),
  linkSearch: (kind: LinkKind, q: string) => api.get<{ results: LinkTarget[] }>(`${BASE}/link-search`, { kind, q }),
  suggest: (query: { type?: string; title?: string; unit?: string }) => api.get<Suggestion>(`${BASE}/suggest`, query),
  createRecurrence: (values: { template: number; unit: string; assignees: number[]; frequency: string; start: string; ends_on?: string; reviewer?: number | null }) =>
    api.post<Recurrence>(`${BASE}/recurrences`, values),
  toggleRecurrence: (id: number, active: boolean) => api.post<Recurrence>(`${BASE}/recurrences/${id}`, { active }),
  saveCategory: (values: { code?: string; name_ar?: string; name_en?: string; sort_order?: number; is_active?: boolean }, id?: number) =>
    api.post<Named & { code: string; is_active: boolean }>(`${BASE}/categories${id ? `/${id}` : ""}`, values),
  saveType: (values: { code?: string; name_ar?: string; name_en?: string; requires_review?: boolean; requires_attachment?: boolean;
    approval_levels?: number; is_active?: boolean; category?: number | null },
    id?: number) =>
    api.post<Named & { code: string; requires_review: boolean; is_active: boolean }>(`${BASE}/types${id ? `/${id}` : ""}`, values),
};

export function cleanFilters(filters: Filters): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [key, value] of Object.entries(filters)) if (value && value.trim()) out[key] = value.trim();
  return out;
}

// الحقول الفارغة الاختيارية تُرسل فارغة صراحة عند التعديل كي تُمسح.
export function toFormData(input: FormInput, { editing = false, draft = false } = {}) {
  const form = new FormData();
  if (draft && !editing) form.append("draft", "true");
  if (input.template && !editing) form.append("template", input.template);
  const put = (name: string, value: string) => form.append(name, value);
  put("title", input.title.trim());
  put("description", input.description.trim());
  put("priority", input.priority);
  if (input.unit) put("unit", input.unit);
  if (input.assignment_type) put("assignment_type", input.assignment_type);
  else if (editing) put("assignment_type", "");
  if (input.reviewer) put("reviewer", String(input.reviewer));
  else if (editing) put("reviewer", "");
  if (input.estimated_hours.trim()) put("estimated_hours", input.estimated_hours.trim());
  else if (editing) put("estimated_hours", "");
  for (const name of ["start_date", "due_date"] as const) {
    if (input[name]) put(name, input[name]);
    else if (editing) put(name, "");
  }
  // الإسناد حسب النوع: وحدة (رئيسها)، أو فريق بأجزاء، أو موظف؛ والمراحل مهام فرعية مرتبة.
  if (input.mode === "unit" && !editing) put("target_unit", input.target_unit);
  else if (input.mode === "team") put("team", JSON.stringify(input.team.map((row) => ({ ...row, due_date: row.due_date || null }))));
  else put("assignees", JSON.stringify(input.assignees));
  if (input.mode === "stages" && !editing) {
    put("stages", JSON.stringify(input.stages.filter((row) => row.title.trim()).map((row) => ({
      ...row, title: row.title.trim(), due_date: row.due_date || null, days: row.days ? Number(row.days) : null,
    }))));
  }
  put("watchers", JSON.stringify(input.watchers));
  if (input.parent && !editing) put("parent", String(input.parent));
  if (!editing) input.files.forEach((file) => form.append("files", file));
  return form;
}

export function localName(row: Pick<Named, "name_en" | "name_ar"> | null | undefined, locale: "ar" | "en") {
  if (!row) return "";
  const arabic = row.name_ar?.trim() || null;
  const english = row.name_en?.trim() || null;
  return (locale === "ar" ? arabic ?? english : english ?? arabic) ?? "";
}

// الأيام حتى الموعد (سالب = متأخر) بتوقيت الجهاز؛ الخادم يحسب «متأخرة» بتوقيت بغداد.
export function daysLeft(due: string | null, today = new Date().toLocaleDateString("en-CA")) {
  if (!due) return null;
  return Math.round((Date.parse(`${due}T00:00:00Z`) - Date.parse(`${today}T00:00:00Z`)) / 86_400_000);
}

// تاريخ بعد n يوم من اليوم (بتوقيت الجهاز)، بصيغة YYYY-MM-DD.
export function daysFromToday(days: number, now = Date.now()) {
  return new Date(now + days * 86_400_000).toLocaleDateString("en-CA");
}

export const OPEN: Status[] = ["NEW", "ACKNOWLEDGED", "IN_PROGRESS", "ON_HOLD", "IN_REVIEW", "RETURNED"];

// شريط الوقت: كم مضى من المدة بين الإسناد والموعد (0–100)، بتوقيت الجهاز.
export function elapsed(assignedAt: string | null, due: string | null, now = Date.now()) {
  if (!assignedAt || !due) return null;
  const start = Date.parse(assignedAt);
  const end = Date.parse(`${due}T23:59:59`);
  if (!(end > start)) return 100;
  return Math.max(0, Math.min(100, Math.round(((now - start) / (end - start)) * 100)));
}
