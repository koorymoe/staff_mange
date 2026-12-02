import { api, download, uploadWithProgress, type Query } from "./api.ts";

const BASE = "/api/hr";

export const HR_CODES = { view: "hr.view_personal_record", change: "hr.change_personal_record" } as const;

export const NAME_FIELDS = [
  "first_name_ar", "second_name_ar", "third_name_ar", "fourth_name_ar", "surname_ar",
  "first_name_en", "second_name_en", "third_name_en", "fourth_name_en", "surname_en",
] as const;
export const MOTHER_FIELDS = [
  "mother_first_name_ar", "mother_second_name_ar", "mother_third_name_ar",
  "mother_first_name_en", "mother_second_name_en", "mother_third_name_en",
] as const;
export const HEALTH_FLAGS = ["has_chronic_disease", "needs_treatment", "is_contagious"] as const;

type NameField = (typeof NAME_FIELDS)[number] | (typeof MOTHER_FIELDS)[number];
export type Place = { id: number; name_ar: string; name_en: string } | null;

export type PersonalRecord = Record<NameField, string> & Record<(typeof HEALTH_FLAGS)[number], boolean> & {
  chronic_disease_name: string;
  health_notes: string;
  birth_date: string | null;
  birth_governorate: Place;
  birth_district: Place;
  nearest_landmark: string;
  job_title: string;
  employment_type: EmploymentType | "";
  appointment_date: string | null;
  job_grade: number | null;
  grade_step: number | null;
  updated_at: string;
  updated_by: { id: number; name: string } | null;
};

export type RecordInput = Partial<Record<NameField, string> & Record<(typeof HEALTH_FLAGS)[number], boolean> & {
  chronic_disease_name: string;
  health_notes: string;
  birth_date: string | null;
  birth_governorate: number | null;
  birth_district: number | null;
  nearest_landmark: string;
  job_title: string;
  employment_type: EmploymentType | "";
  appointment_date: string | null;
  job_grade: number | null;
  grade_step: number | null;
}>;

export const EMPLOYMENT_TYPES = ["permanent", "contract", "daily", "external"] as const;
export type EmploymentType = (typeof EMPLOYMENT_TYPES)[number];
export type ArchivedDocument = { id: number; kind: string; kind_label: string; title: string; original_name: string; archived_at: string; reason: string; archived_by: string | null };

export type StaffRow = {
  id: number;
  username: string;
  name: string;
  user_types: { code: string; name: string }[];
  is_active: boolean;
  has_record: boolean;
  filled: number;
  updated_at: string | null;
};

export type PendingChange = {
  id: number;
  changes: Record<string, string | number | boolean | null>;
  previous: Record<string, string | number | boolean | null>;
  created_at: string;
  requested_by: { id: number; name: string };
};
export type SelfMode = "hidden" | "view" | "request" | "direct";
export type PolicySection = "names" | "mother" | "birth" | "health" | "employment" | "personal" | "address" | "contact" | "emergency" | "qualifications" | "documents"
  | "teaching" | "research" | "training" | "supervision";
export const POLICY_SECTIONS: PolicySection[] = ["names", "mother", "birth", "health", "employment", "personal", "address", "contact", "emergency", "qualifications", "documents",
  "teaching", "research", "training", "supervision"];
export type Completeness = { percent: number; missing: { key: string; label: string }[] };
export type RecordResponse = {
  record: PersonalRecord | null; fields: string[]; can_edit: boolean; can_approve?: boolean; pending?: PendingChange | null; person?: StaffRow;
  sections?: Record<PolicySection, SelfMode>; sections_editable?: Record<PolicySection, boolean>; completeness?: Completeness;
  field_modes?: Record<string, SelfMode>;
};
export type PolicyField = { name: string; label: string; mode: SelfMode | null };
export type ScopedMode = SelfMode | "inherit";
export type PolicyResponse = {
  unit: number | null; user: number | null; include_children: boolean; modes: Record<PolicySection, ScopedMode>;
  college: Record<PolicySection, SelfMode>;
  units: { id: number; name: string; rules: number }[];
  people: { id: number; name: string; username: string; rules: number }[];
  can_manage: boolean; item_sections: PolicySection[]; fields: Partial<Record<PolicySection, PolicyField[]>>;
};
export type ChangeStatus = "PENDING" | "APPROVED" | "REJECTED";
export type MyChange = {
  id: number; status: ChangeStatus; status_label: string; created_at: string; reviewed_at: string | null;
  reviewed_by: string | null; rejection_reason: string; self_request: boolean; requested_by: string | null;
  fields: { key: string; label: string; old: string; new: string }[];
};
export type MyChanges = { counts: Record<ChangeStatus, number>; results: MyChange[] };
export type InboxRow = PendingChange & {
  person: StaffRow; self_request: boolean; mine: boolean; status: ChangeStatus;
  reviewed_by: { id: number; name: string } | null; reviewed_at: string | null; rejection_reason: string;
};
export type Inbox = { counts: Record<ChangeStatus, number>; results: InboxRow[] };

// أقسام النموذج (الاسم، الأم، الولادة، الصحة) من سياسة الخادم أو صلاحيات القسم.
export function formModes(data: RecordResponse): Partial<Record<"name" | "mother" | "birth" | "health" | "employment", SelfMode>> | undefined {
  const pick = (key: PolicySection): SelfMode | undefined =>
    data.sections ? data.sections[key] : data.sections_editable ? (data.sections_editable[key] ? "request" : "view") : undefined;
  if (!data.sections && !data.sections_editable) return undefined;
  return { name: pick("names"), mother: pick("mother"), birth: pick("birth"), health: pick("health"), employment: pick("employment") };
}
export type Division = { id: number; name_ar: string; name_en: string; has_children: boolean };

export const hrApi = {
  mine: () => api.get<RecordResponse>(`${BASE}/me/`),
  saveMine: (input: RecordInput) => api.put<RecordResponse>(`${BASE}/me/`, input),
  // طلبات تعديل ملفي وحالتها (جاري المصادقة / معتمد / مرفوض وسببه)
  myChanges: () => api.get<MyChanges>(`${BASE}/me/changes/`),
  summary: (userId: number | "me") => api.get<ProfileSummary>(userId === "me" ? `${BASE}/me/summary/` : `${BASE}/staff/${userId}/summary/`),
  inbox: (status: ChangeStatus = "PENDING") => api.get<Inbox>(`${BASE}/changes/`, { status }),
  // النطاق: الكلية (لا شيء)، أو وحدة (unit)، أو موظف بعينه (user) — منح فردي يتقدّم على وحدته والكلية
  policy: (unit: number | null = null, user: number | null = null) =>
    api.get<PolicyResponse>(`${BASE}/policy/`, user ? { user } : unit ? { unit } : {}),
  savePolicy: (modes: Record<string, ScopedMode>, unit: number | null = null, includeChildren = true, user: number | null = null) =>
    api.put<PolicyResponse>(`${BASE}/policy/`, { modes, unit, user, include_children: includeChildren }),
  staff: (query: { page?: number; page_size?: number; search?: string }) => api.page<StaffRow>(`${BASE}/staff/`, query as Query),
  record: (userId: number) => api.get<RecordResponse>(`${BASE}/staff/${userId}/record/`),
  save: (userId: number, input: RecordInput) => api.put<RecordResponse>(`${BASE}/staff/${userId}/record/`, input),
  review: (userId: number, changeId: number, decision: "approve" | "reject", reason = "") =>
    api.post<RecordResponse>(`${BASE}/staff/${userId}/record/changes/${changeId}/${decision}/`, { reason }),
  distribution: (governorate: number | null, district: number | null = null, basis: GeoBasis = "residence") =>
    api.get<Distribution>(`${BASE}/distribution/`, { governorate: governorate ?? undefined, district: district ?? undefined, basis }),
};

// --- التوزيع الجغرافي: أعداد مجمّعة فقط ---

export type GeoBasis = "residence" | "birth";
export type DistributionCounts = {
  total: number; employees: number; teaching: number; complete: number; incomplete: number;
  postgrad: number; no_degree: number; no_documents: number; expired: number;
};
type Area = { id: number; code: string; name_ar: string; name_en: string };
export type Distribution = {
  level: "governorate" | "district";
  basis: GeoBasis;
  scope: Area | null;
  totals: DistributionCounts & { no_record: number };
  area: DistributionCounts;
  unplaced: DistributionCounts;
  regions: (Area & DistributionCounts)[];
  district: number | null;
  insights: {
    people: number;
    completion_rate: number;
    ages: Record<"under_30" | "30_39" | "40_49" | "50_59" | "60_plus" | "unknown", number>;
    degrees: Record<"phd" | "master" | "higher_diploma" | "bachelor" | "diploma" | "preparatory" | "none", number>;
    documents: Record<"national_id" | "residence_card" | "education_docs" | "expired" | "none", number>;
  };
};

// --- الجغرافيا: المحافظات ثم أقضية المحافظة المختارة ---

export const geoApi = {
  countries: () => api.get<{ id: number; code: string }[] | { results: { id: number; code: string }[] }>("/api/geo/countries/"),
  divisions: (query: { country?: number; parent?: number }) =>
    api.get<Division[] | { results: Division[] }>("/api/geo/administrative-divisions/", query as Query),
};

export function listOf<T>(data: T[] | { results: T[] }): T[] {
  return Array.isArray(data) ? data : data.results;
}

// --- تحويل الملف إلى قيم النموذج والعكس ---

export function inputOf(record: PersonalRecord | null): RecordInput {
  const blank = Object.fromEntries([...NAME_FIELDS, ...MOTHER_FIELDS].map((field) => [field, ""])) as Record<NameField, string>;
  if (!record) {
    return { ...blank, has_chronic_disease: false, chronic_disease_name: "", needs_treatment: false, is_contagious: false, health_notes: "",
      birth_date: null, birth_governorate: null, birth_district: null, nearest_landmark: "",
      job_title: "", employment_type: "", appointment_date: null, job_grade: null, grade_step: null };
  }
  const names = Object.fromEntries([...NAME_FIELDS, ...MOTHER_FIELDS].map((field) => [field, record[field] ?? ""])) as Record<NameField, string>;
  return {
    ...names,
    has_chronic_disease: record.has_chronic_disease,
    chronic_disease_name: record.chronic_disease_name ?? "",
    needs_treatment: record.needs_treatment,
    is_contagious: record.is_contagious,
    health_notes: record.health_notes,
    birth_date: record.birth_date,
    birth_governorate: record.birth_governorate?.id ?? null,
    birth_district: record.birth_district?.id ?? null,
    nearest_landmark: record.nearest_landmark,
    job_title: record.job_title ?? "",
    employment_type: record.employment_type ?? "",
    appointment_date: record.appointment_date ?? null,
    job_grade: record.job_grade ?? null,
    grade_step: record.grade_step ?? null,
  };
}

// مدة الخدمة من تاريخ التعيين: سنوات وأشهر
export function serviceLength(appointment: string | null | undefined, today = new Date()) {
  if (!appointment) return null;
  const start = new Date(appointment);
  if (Number.isNaN(start.getTime()) || start > today) return null;
  let months = (today.getFullYear() - start.getFullYear()) * 12 + today.getMonth() - start.getMonth();
  if (today.getDate() < start.getDate()) months -= 1;
  return { years: Math.floor(months / 12), months: months % 12 };
}

export function splitDate(value: string | null | undefined) {
  const [year = "", month = "", day = ""] = (value ?? "").split("-");
  return { year, month: month.replace(/^0/, ""), day: day.replace(/^0/, "") };
}

export function joinDate(parts: { year: string; month: string; day: string }): string | null {
  if (!parts.year || !parts.month || !parts.day) return null;
  return `${parts.year.padStart(4, "0")}-${parts.month.padStart(2, "0")}-${parts.day.padStart(2, "0")}`;
}

export function fullName(record: PersonalRecord | null, locale: "ar" | "en") {
  if (!record) return "";
  const suffix = locale === "ar" ? "ar" : "en";
  return (["first_name", "second_name", "third_name", "fourth_name", "surname"] as const)
    .map((part) => record[`${part}_${suffix}` as NameField])
    .filter(Boolean)
    .join(" ");
}

// --- الشهادات الدراسية والوثائق ---

export const DEGREES = ["preparatory", "diploma", "bachelor", "higher_diploma", "master", "phd", "other"] as const;
export const GRADES = ["excellent", "very_good", "good", "fair", "pass"] as const;
export const STUDY_TYPES = ["morning", "evening", "other"] as const;
export const STUDY_STATUSES = ["graduated", "in_progress", "incomplete", "withdrawn"] as const;
export const GPA_SCALES = [100, 4, 5] as const;
export type Institution = { id: number; name_ar: string; name_en: string };
export const IDENTITY_KINDS = ["national_id", "civil_id", "residence_card", "passport", "nationality_certificate", "personal_photo"] as const;
export const EDUCATION_KINDS = ["graduation_confirmation", "graduation_certificate", "transcript"] as const;
export const EMPLOYMENT_KINDS = ["appointment_order"] as const;
export const ACADEMIC_KINDS = ["experience_proof", "publication_proof", "training_certificate", "supervision_order"] as const;
export const DOCUMENT_KINDS = [...IDENTITY_KINDS, ...EDUCATION_KINDS, ...EMPLOYMENT_KINDS, ...ACADEMIC_KINDS, "other"] as const;
export type Degree = (typeof DEGREES)[number];
export type DocumentKind = (typeof DOCUMENT_KINDS)[number];

type Editor = { id: number; name: string } | null;

export type Qualification = {
  id: number;
  degree: Degree;
  degree_label: string;
  status: (typeof STUDY_STATUSES)[number];
  status_label: string;
  institution: Institution | null;
  institution_name: string;
  department: string;
  gpa_scale: (typeof GPA_SCALES)[number];
  academic_rank: number | null;
  general_specialization: string;
  specific_specialization: string;
  university: string;
  college: string;
  country: string;
  study_type: (typeof STUDY_TYPES)[number] | "";
  study_type_label: string;
  graduation_year: number | null;
  gpa: string | null;
  grade: (typeof GRADES)[number] | "";
  grade_label: string;
  thesis_title: string;
  award_date: string | null;
  certificate_number: string;
  start_date: string | null;
  expected_end_date: string | null;
  current_stage: string;
  notes: string;
  documents: { id: number; kind: DocumentKind; kind_label: string; has_file: boolean; verification_status: Verification }[];
  verification: Verification | "UNDOCUMENTED";
  updated_at: string;
  updated_by: Editor;
};

export type QualificationInput = Omit<Qualification, "id" | "degree_label" | "grade_label" | "study_type_label" | "status_label" | "institution"
  | "institution_name" | "documents" | "verification" | "updated_at" | "updated_by" | "graduation_year" | "academic_rank"> & {
  graduation_year: number | "";
  academic_rank: number | "";
  institution: number | null;
};

export const institutionsApi = {
  list: () => api.get<Institution[] | { results: Institution[] }>("/api/institutions/", { is_active: true, page_size: 200 }),
};

export type Verification = "PENDING" | "VERIFIED" | "REJECTED";

export type PersonalDocument = {
  id: number;
  verification_status: Verification;
  verification_label: string;
  verified_by: Editor;
  verified_at: string | null;
  rejection_reason: string;
  kind: DocumentKind;
  kind_label: string;
  category: "identity" | "education" | "employment" | "academic" | "other";
  title: string;
  number: string;
  issuer: string;
  issuing_institution: { id: number; name_ar: string; parent: number | null; path: string } | null;
  issue_date: string | null;
  expiry_date: string | null;
  qualification: { id: number; label: string } | null;
  notes: string;
  has_file: boolean;
  original_name: string;
  content_type: string;
  size: number;
  updated_at: string;
  updated_by: Editor;
};

export type DocumentInput = {
  kind: DocumentKind;
  title: string;
  number: string;
  issuer: string;
  issuing_institution: number | null;
  issue_date: string | null;
  expiry_date: string | null;
  qualification: number | null;
  notes: string;
};

export type ChecklistState = "MISSING" | "NO_FILE" | "PENDING" | "VERIFIED" | "REJECTED" | "COVERED";
export type ChecklistItem = {
  key: string; label: string; kinds: DocumentKind[]; hint: string; state: ChecklistState;
  document: number | null; expiry: "expired" | "soon" | null; needs_update: boolean; reason: string; required: boolean; covered_by: string | null;
};
export type DocumentSearch =
  | { mode: "missing"; item: string; count: number; page: number; page_size: number; results: { person: StaffRow }[] }
  | { mode: "documents"; count: number; page: number; page_size: number; results: { id: number; person: StaffRow; kind: DocumentKind; kind_label: string; title: string;
      status: Verification; expiry_date: string | null; updated_at: string; has_file: boolean }[] };
export type ProfileSummary = {
  completeness: Completeness;
  documents: { done: number; total: number; missing: number; needs_update: number; verified: number; last_updated: string | null } | null;
  positions: { position: string; unit: string; type: string; since: string; until: string | null }[];
  memberships: { unit: string; type: string; primary: boolean; since: string }[];
  leaves: { approved_this_year: number; pending: number; on_leave_today: boolean } | null;
  commendations: { total: number; latest: { title: string; date: string }[] };
  activities: { total: number; latest: { title: string; date: string }[] };
};
export type Checklist = {
  done: number; total: number; items: ChecklistItem[]; missing: number; needs_update: number; verified: number;
  last_updated: string | null; profile_percent: number;
};
export type DocumentVersion = {
  id: number; original_name: string; content_type: string; size: number; uploaded_at: string | null; uploaded_by: Editor;
  replaced_at: string; replaced_by: Editor; verification_status: string;
};
export type HistoryArea = "documents" | "education" | "record" | "request" | "profile";
export type HistoryEvent = {
  id: number; at: string; kind: "added" | "updated" | "replaced" | "verified" | "rejected" | "deleted" | "requested" | "approved";
  area: HistoryArea; document: number | null; title: string; reason: string; fields: string[]; self: boolean;
  actor: { id: number; name: string } | null;
};
type Listing<T> = { results: T[]; can_edit: boolean; checklist?: Checklist; self?: boolean };
const owner = (userId: number | "me") => (userId === "me" ? `${BASE}/me` : `${BASE}/staff/${userId}`);

function documentForm(input: Partial<DocumentInput>, file?: File | null, removeFile?: boolean) {
  const form = new FormData();
  for (const [key, value] of Object.entries(input)) form.append(key, value === null || value === undefined ? "" : String(value));
  if (file) form.append("file", file);
  if (removeFile) form.append("remove_file", "true");
  return form;
}

export const educationApi = {
  list: (userId: number | "me") => api.get<Listing<Qualification>>(`${owner(userId)}/qualifications/`),
  create: (userId: number | "me", input: QualificationInput) => api.post<Qualification>(`${owner(userId)}/qualifications/`, input),
  update: (userId: number | "me", id: number, input: QualificationInput) => api.patch<Qualification>(`${owner(userId)}/qualifications/${id}/`, input),
  remove: (userId: number | "me", id: number) => api.delete(`${owner(userId)}/qualifications/${id}/`),
};

export const documentsApi = {
  list: (userId: number | "me") => api.get<Listing<PersonalDocument>>(`${owner(userId)}/documents/`),
  create: (userId: number | "me", input: DocumentInput, file: File | null, onProgress?: (percent: number) => void) =>
    onProgress && file ? uploadWithProgress<PersonalDocument>("POST", `${owner(userId)}/documents/`, documentForm(input, file), onProgress)
      : api.post<PersonalDocument>(`${owner(userId)}/documents/`, documentForm(input, file)),
  update: (userId: number | "me", id: number, input: DocumentInput, file: File | null, removeFile: boolean, onProgress?: (percent: number) => void) =>
    onProgress && file ? uploadWithProgress<PersonalDocument>("PATCH", `${owner(userId)}/documents/${id}/`, documentForm(input, file, removeFile), onProgress)
      : api.patch<PersonalDocument>(`${owner(userId)}/documents/${id}/`, documentForm(input, file, removeFile)),
  archive: (userId: number | "me", id: number, reason: string) => api.post(`${owner(userId)}/documents/${id}/archive/`, { reason }),
  archived: (userId: number) => api.get<ArchivedDocument[]>(`${owner(userId)}/documents/archived/`),
  restore: (userId: number, id: number) => api.post(`${owner(userId)}/documents/${id}/restore/`),
  review: (userId: number, id: number, decision: "VERIFIED" | "REJECTED", reason = "") =>
    api.post<PersonalDocument>(`${owner(userId)}/documents/${id}/review/`, { decision, reason }),
  file: (userId: number | "me", id: number, version?: number) =>
    download(`${owner(userId)}/documents/${id}/file/`, version ? { inline: 1, version } : { inline: 1 }),
  versions: (userId: number | "me", id: number) => api.get<DocumentVersion[]>(`${owner(userId)}/documents/${id}/versions/`),
  history: (userId: number | "me", area?: HistoryArea) => api.get<HistoryEvent[]>(`${owner(userId)}/documents/history/`, area ? { area } : {}),
  search: (query: { q?: string; kind?: string; status?: string; expiry?: string; missing?: string; from?: string; to?: string; page?: number; page_size?: number }) =>
    api.get<DocumentSearch>(`${BASE}/documents/search/`, query as Query),
};

export function expiryState(expiry: string | null): "expired" | "soon" | null {
  if (!expiry) return null;
  const days = (new Date(`${expiry}T00:00:00`).getTime() - Date.now()) / 86_400_000;
  return days < 0 ? "expired" : days <= 60 ? "soon" : null;
}
