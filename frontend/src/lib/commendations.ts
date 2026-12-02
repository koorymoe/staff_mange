import { api, download } from "./api.ts";

export type CommendationState = "DRAFT" | "IN_REVIEW" | "APPROVED" | "REJECTED" | "CANCELLED";
export type Named = { id: number; name_en: string; name_ar: string | null };
export type Person = { id: number; name: string; employee_number: string | null };
// id فارغ: كتاب خارج نطاقك؛ يُعرف وجود التطابق دون تفاصيله.
export type DuplicateRow = {
  id: number | null;
  code: string;
  title: string;
  reference_number: string;
  letter_date: string;
  state: CommendationState;
  score?: number | null;
  reasons?: string[];
  shared_recipients?: number;
};

export type LiveStep = {
  step: { name_en: string; name_ar: string | null };
  status: string;
  position: string;
  unit: string;
  due_at: string | null;
  overdue: boolean;
  since: string;
};
export type FieldChange = { field: string; old: unknown; new: unknown };
export type TimelineRow = {
  at: string;
  actor: string | null;
  source: "record" | "workflow";
  code: string;
  note: string;
  step?: Named | null;
  changes?: FieldChange[];
};

export type CommendationSummary = {
  id: number;
  title: string;
  state: CommendationState;
  kind: Named;
  reference_number: string;
  // الرقم الداخلي ش/YYYY/NNNN؛ فارغ حتى الاعتماد، ويمنحه الخادم وحده.
  serial_number: string;
  letter_date: string;
  received_on: string | null;
  issuer: Named | null;
  issuer_type: "unit" | "party";
  registering_unit: Named;
  recipients_count: number | null;
  has_file: boolean;
  supersedes: number | null;
  created_at: string;
  duplicate_acknowledged: boolean;
  live?: LiveStep | null;
};

export type CommendationDetail = CommendationSummary & {
  reason: string;
  recipients: (Person & { unit_at_issue: Named | null })[];
  issuer_unit?: number | null;
  issuer_party?: number | null;
  archive_reference?: string;
  duplicate_note?: string;
  cancel_reason?: string;
  replacements?: { id: number; state: CommendationState }[];
  run?: {
    id: number;
    status: string;
    live_steps: { name_en: string; name_ar: string | null; status: string; position: string; unit: string; step_type: string }[];
    history: { event: string; action: string | null; comment: string; at: string; actor: string | null }[];
  } | null;
  timeline?: TimelineRow[];
  can_edit?: boolean;
  can_submit?: boolean;
  can_cancel?: boolean;
  can_correct?: boolean;
  can_acknowledge?: boolean;
  can_open_file?: boolean;
};

export type Stats = Record<CommendationState, number> & { total: number; overdue: number };
export type Page = { count: number; next: string | null; previous: string | null; results: CommendationSummary[]; stats: Stats };
export type Options = {
  kinds: (Named & { code: string; seniority_months: number | null })[];
  units: (Named & { parent: number | null })[];
  parties: Named[];
  staff: (Person & { units?: number[] })[];
};
export type Mine = { results: CommendationDetail[]; stats: { total: number; by_kind: (Named & { count: number })[]; recorded_months: number } };
export type Duplicates = { confirmed: DuplicateRow[]; possible: DuplicateRow[] };
export type PersonRow = Person & { approved: number };
export type PersonRecord = {
  person: Person;
  stats: { approved: number; all: number; by_kind: (Named & { count: number })[]; recorded_months: number };
  results: (CommendationSummary & { reason: string })[];
};
export type Report = {
  totals: { letters: number; recipients: number; employees: number };
  by_year: { year: number; count: number }[];
  by_kind: (Named & { count: number })[];
  by_issuer: { key: string; name_en: string | null; name_ar: string | null; count: number }[];
  by_unit: ({ id: number | null; name_en: string | null; name_ar: string | null; count: number })[];
  by_employee: (Person & { count: number })[];
  years: number[];
};
export type RecipientScope = "specific" | "unit" | "all";

export type FormInput = {
  kind: string;
  title: string;
  reason: string;
  issuer_type: "unit" | "party";
  issuer_unit: string;
  issuer_party: string;
  reference_number: string;
  archive_reference: string;
  letter_date: string;
  received_on: string;
  registering_unit: string;
  recipients: number[];
  recipient_scope: RecipientScope;
  recipient_unit: string;
  include_subunits: boolean;
  file: File | null;
  acknowledge: boolean;
  duplicate_note: string;
};

const BASE = "/api/commendations";

export const commendationsApi = {
  list: (query: Record<string, string | number> = {}) => api.get<Page>(BASE, query),
  options: () => api.get<Options>(`${BASE}/options`),
  mine: () => api.get<Mine>(`${BASE}/mine`),
  get: (id: number) => api.get<CommendationDetail>(`${BASE}/${id}`),
  check: (form: FormData, exclude?: number) => api.post<Duplicates>(`${BASE}/check${exclude ? `?exclude=${exclude}` : ""}`, form),
  create: (form: FormData) => api.post<CommendationDetail>(BASE, form),
  update: (id: number, form: FormData) => api.patch<CommendationDetail>(`${BASE}/${id}`, form),
  submit: (id: number) => api.post<CommendationDetail>(`${BASE}/${id}/submit`),
  cancel: (id: number, reason: string) => api.post<CommendationDetail>(`${BASE}/${id}/cancel`, { reason }),
  correct: (id: number) => api.post<CommendationDetail>(`${BASE}/${id}/correct`),
  file: (id: number) => download(`${BASE}/${id}/file`, { inline: 1 }),
  fileDownload: (id: number) => download(`${BASE}/${id}/file`),
  people: (query: Record<string, string | number> = {}) => api.get<{ count: number; next: string | null; previous: string | null; results: PersonRow[] }>(`${BASE}/people`, query),
  person: (id: number) => api.get<PersonRecord>(`${BASE}/people/${id}`),
  report: (query: Record<string, string>) => api.get<Report>(`${BASE}/reports`, query),
  exportCsv: (query: Record<string, string>) => download(`${BASE}/reports/export`, query),
  audience: (query: { scope: RecipientScope; unit?: string; subunits?: boolean }) =>
    api.get<{ count: number; people: Person[] }>(`${BASE}/audience`, {
      scope: query.scope,
      ...(query.unit ? { unit: query.unit } : {}),
      subunits: query.subunits ? "true" : "false",
    }),
};

// الجهة المانحة واحدة فقط؛ الأخرى تُرسل فارغة صراحة. الملف يُرسل فقط إن اختير.
export function toFormData(input: FormInput, { withFile = true } = {}) {
  const form = new FormData();
  const put = (name: string, value: string) => form.append(name, value);
  put("kind", input.kind);
  put("title", input.title.trim());
  put("reason", input.reason.trim());
  put("reference_number", input.reference_number.trim());
  // مرجع نصي اختياري لسجل الأرشيف؛ لا علاقة بين التطبيقين.
  put("archive_reference", input.archive_reference.trim());
  put("letter_date", input.letter_date);
  if (input.received_on) put("received_on", input.received_on);
  put("registering_unit", input.registering_unit);
  if (input.issuer_type === "unit") put("issuer_unit", input.issuer_unit);
  else put("issuer_party", input.issuer_party);
  // موظفون محددون، أو «كل موظفي وحدة» / «كل الموظفين» يوسّعها الخادم إلى أفراد ضمن نطاقك.
  put("recipient_scope", input.recipient_scope);
  if (input.recipient_scope === "specific") put("recipients", JSON.stringify(input.recipients));
  if (input.recipient_scope === "unit") {
    put("recipient_unit", input.recipient_unit);
    put("include_subunits", input.include_subunits ? "true" : "false");
  }
  if (input.acknowledge) {
    put("acknowledge", "true");
    put("duplicate_note", input.duplicate_note.trim());
  }
  if (withFile && input.file) form.append("file", input.file);
  return form;
}

export function localName(row: Pick<Named, "name_en" | "name_ar"> | null | undefined, locale: "ar" | "en") {
  if (!row) return "";
  const arabic = row.name_ar?.trim() || null;
  const english = row.name_en?.trim() || null;
  return (locale === "ar" ? arabic ?? english : english ?? arabic) ?? "";
}

export const STATE_TONE: Record<CommendationState, "success" | "warning" | "danger" | "primary" | undefined> = {
  DRAFT: undefined,
  IN_REVIEW: "primary",
  APPROVED: "success",
  REJECTED: "danger",
  CANCELLED: "warning",
};

// قيمة حقل في سجل التعديلات بصيغة مقروءة (القوائم أرقام معرّفات، والفارغ شرطة).
export function changeText(value: unknown) {
  if (value === null || value === undefined || value === "") return "—";
  if (Array.isArray(value)) return value.length ? value.join("، ") : "—";
  if (typeof value === "object") return JSON.stringify(value);
  return String(value);
}

// معايير البحث المتقدم: تُرسل غير الفارغة فقط.
export type SearchInput = Partial<Record<"q" | "number" | "year" | "issuer" | "employee" | "unit" | "kind" | "reason" | "from" | "to" | "state", string>>;
export function searchQuery(input: SearchInput) {
  const out: Record<string, string> = {};
  for (const [key, value] of Object.entries(input)) if (value && value.trim()) out[key] = value.trim();
  return out;
}
