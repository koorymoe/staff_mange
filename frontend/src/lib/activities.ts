import { api, download } from "./api.ts";

export type ActivityState = "ACTIVE" | "CANCELLED";
export type ParticipantRole = "ATTENDEE" | "SPEAKER" | "TRAINER" | "ORGANIZER" | "PRESENTER" | "OTHER";
export type Named = { id: number; name_en: string; name_ar: string | null };
export type Person = { id: number; name: string; employee_number: string | null };

export type ActivitySummary = {
  id: number;
  title: string;
  state: ActivityState;
  type: Named;
  // تاريخ النشاط الفعلي (أساس التقارير)، غير تاريخ إنشاء السجل created_at وآخر تعديل updated_at.
  start_date: string;
  end_date: string | null;
  days: number;
  hours: number | null;
  location: string;
  organizer: string;
  organizing_unit: Named;
  participants_count: number | null;
  attachments_count: number | null;
  duplicate_acknowledged: boolean;
  created_at: string;
  updated_at: string;
};

export type HistoryRow = { at: string; actor: string | null; code: "created" | "edited" | "cancelled" | "attachments"; note: string; changes: { field: string; old: unknown; new: unknown }[] };

export type ActivityDetail = ActivitySummary & {
  description: string;
  notes: string;
  duplicate_note: string;
  cancel_reason: string;
  cancelled_at: string | null;
  // من هو خارج نطاقك لا يُرسل؛ يُعدّ فقط في hidden_participants، ويبقى في النشاط عند التعديل.
  participants: (Person & { role: ParticipantRole; unit_at_activity: Named | null })[];
  hidden_participants: number;
  attachments: { id: number; name: string; size: number; content_type: string; created_at: string }[];
  history: HistoryRow[];
  can_edit: boolean;
  can_cancel: boolean;
};

export type Page = { count: number; next: string | null; previous: string | null; results: ActivitySummary[]; stats: { total: number } & Record<ActivityState, number> };
export type Options = {
  types: (Named & { code: string; is_active: boolean })[];
  units: (Named & { parent: number | null })[];
  roles: { value: ParticipantRole; label: string }[];
  staff: (Person & { units: number[] })[];
  can_register: boolean;
  can_report: boolean;
  can_manage_types: boolean;
};
type UnitRow = { id: number | null; name_ar: string | null; name_en: string | null; parent: number | null };
export type Report = {
  totals: { activities: number; participations: number; employees: number; hours: number; without_evidence: number };
  by_type: (Named & { activities: number; employees: number })[];
  by_year: { year: number; activities: number }[];
  by_month: { year: number; month: number; activities: number }[];
  by_role: { role: ParticipantRole; participations: number; employees: number }[];
  by_unit: (UnitRow & { activities: number; employees: number })[];
  by_organizing_unit: (UnitRow & { activities: number })[];
  top_employees: (Person & { activities: number })[];
  years: number[];
};
export type PersonRecord = { person: Person; yearly: { year: number; activities: number; hours: number }[]; results: (ActivitySummary & { role: ParticipantRole | null })[] };
export type Similar = { id: number | null; title: string; start_date: string; shared_participants: number; reasons: string[] };

export type Filters = Partial<Record<"q" | "type" | "employee" | "role" | "unit" | "subunits" | "organizing_unit" | "year" | "month" | "from" | "to" | "no_attachment" | "state" | "span_from" | "span_to", string>>;

export type FormInput = {
  activity_type: string;
  title: string;
  description: string;
  start_date: string;
  end_date: string;
  hours: string;
  location: string;
  organizer: string;
  organizing_unit: string;
  notes: string;
  participants: { user: number; role: ParticipantRole }[];
  files: File[];
  acknowledge: boolean;
  duplicate_note: string;
};

const BASE = "/api/activities";

export const activitiesApi = {
  list: (query: Filters & { page?: number; page_size?: number } = {}) => api.get<Page>(BASE, query),
  options: () => api.get<Options>(`${BASE}/options`),
  get: (id: number) => api.get<ActivityDetail>(`${BASE}/${id}`),
  check: (form: FormData, exclude?: number) => api.post<{ possible: Similar[] }>(`${BASE}/check${exclude ? `?exclude=${exclude}` : ""}`, form),
  create: (form: FormData) => api.post<ActivityDetail>(BASE, form),
  update: (id: number, form: FormData) => api.patch<ActivityDetail>(`${BASE}/${id}`, form),
  cancel: (id: number, reason: string) => api.post<ActivityDetail>(`${BASE}/${id}/cancel`, { reason }),
  attach: (id: number, files: File[]) => {
    const form = new FormData();
    files.forEach((file) => form.append("files", file));
    return api.post<ActivityDetail>(`${BASE}/${id}/attachments`, form);
  },
  file: (id: number, attachment: number) => download(`${BASE}/${id}/attachments/${attachment}/file`, { inline: 1 }),
  report: (query: Filters) => api.get<Report>(`${BASE}/reports`, query),
  exportCsv: (query: Filters, kind: "detail" | "summary") => download(`${BASE}/reports/export`, { ...query, kind }),
  person: (id: number) => api.get<PersonRecord>(`${BASE}/people/${id}`),
  saveType: (values: { code?: string; name_ar?: string; name_en?: string; is_active?: boolean }, id?: number) =>
    api.post<Named & { code: string; is_active: boolean }>(`${BASE}/types${id ? `/${id}` : ""}`, values),
};

// غير الفارغ فقط، مقصوصاً.
export function cleanFilters(filters: Filters): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [key, value] of Object.entries(filters)) if (value && value.trim()) out[key] = value.trim();
  return out;
}

// الملفات تُرسل عند الإنشاء فقط؛ التعديل لا يمس المرفقات (لها مسارها). end_date/hours الفارغة تُرسل فارغة صراحة عند التعديل.
export function toFormData(input: FormInput, { editing = false } = {}) {
  const form = new FormData();
  const put = (name: string, value: string) => form.append(name, value);
  put("activity_type", input.activity_type);
  put("title", input.title.trim());
  put("description", input.description.trim());
  put("start_date", input.start_date);
  if (input.end_date) put("end_date", input.end_date);
  else if (editing) put("end_date", "");
  if (input.hours.trim()) put("hours", input.hours.trim());
  else if (editing) put("hours", "");
  put("location", input.location.trim());
  put("organizer", input.organizer.trim());
  put("organizing_unit", input.organizing_unit);
  put("notes", input.notes.trim());
  put("participants", JSON.stringify(input.participants));
  if (input.acknowledge) {
    put("acknowledge", "true");
    put("duplicate_note", input.duplicate_note.trim());
  }
  if (!editing) input.files.forEach((file) => form.append("files", file));
  return form;
}

export function localName(row: Pick<Named, "name_en" | "name_ar"> | null | undefined, locale: "ar" | "en") {
  if (!row) return "";
  const arabic = row.name_ar?.trim() || null;
  const english = row.name_en?.trim() || null;
  return (locale === "ar" ? arabic ?? english : english ?? arabic) ?? "";
}

// شبكة شهر للتقويم: أسابيع تبدأ السبت (العراق)، وكل خلية يومها (أو فارغة خارج الشهر).
export function monthGrid(year: number, month: number): (string | null)[][] {
  const first = new Date(Date.UTC(year, month - 1, 1));
  const days = new Date(Date.UTC(year, month, 0)).getUTCDate();
  const offset = (first.getUTCDay() + 1) % 7; // السبت = 0
  const cells: (string | null)[] = Array.from({ length: offset }, () => null);
  for (let day = 1; day <= days; day += 1) cells.push(`${year}-${String(month).padStart(2, "0")}-${String(day).padStart(2, "0")}`);
  while (cells.length % 7) cells.push(null);
  const weeks: (string | null)[][] = [];
  for (let index = 0; index < cells.length; index += 7) weeks.push(cells.slice(index, index + 7));
  return weeks;
}

// نشاطات يوم معين (متعددة الأيام تظهر في كل أيامها).
export function onDay(rows: ActivitySummary[], day: string) {
  return rows.filter((row) => row.start_date <= day && (row.end_date ?? row.start_date) >= day);
}

export function monthRange(year: number, month: number) {
  const last = new Date(Date.UTC(year, month, 0)).getUTCDate();
  const pad = (value: number) => String(value).padStart(2, "0");
  return { from: `${year}-${pad(month)}-01`, to: `${year}-${pad(month)}-${pad(last)}` };
}

// للتقويم: كل نشاط تتقاطع أيامه مع الشهر (لا تاريخ البداية فقط كما في التقارير).
export function monthSpan(year: number, month: number) {
  const range = monthRange(year, month);
  return { span_from: range.from, span_to: range.to };
}

// قيمة حقل في سجل التعديلات بصيغة مقروءة (القوائم تُفصل بفواصل، والفارغ شرطة).
export function changeText(value: unknown): string {
  if (value === null || value === undefined || value === "") return "—";
  if (Array.isArray(value)) return value.length ? value.map((item) => (Array.isArray(item) ? item.join(":") : String(item))).join("، ") : "—";
  if (typeof value === "object") return JSON.stringify(value);
  return String(value);
}
