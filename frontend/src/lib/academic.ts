import { api } from "./api.ts";

// --- التطوير الأكاديمي: الخبرة التدريسية، البحوث، الدورات، الإشراف ---

export type AcademicSection = "teaching" | "research" | "training" | "supervision";
export type AcademicVerification = "UNVERIFIED" | "PENDING" | "VERIFIED" | "REJECTED";
export type AcademicItem = Record<string, string | number | null | undefined> & {
  id: number; verification: AcademicVerification; updated_at: string;
  evidence: { id: number; kind: string; has_file: boolean; verification_status: string; original_name: string } | null;
};
export type AcademicSummary = {
  qualifications: { completed: number; ongoing: number; verified: number;
    latest_verified: { id: number; degree: string; specialization: string; institution: string; year: number | null } | null };
  teaching: { count: number; verified_years: number; recorded_years: number };
  research: { published: number; verified: number; in_progress: number; withdrawn: number };
  training: { count: number; verified: number; hours: number; verified_hours: number };
  supervision: { ongoing: number; completed: number };
};
export type ReportPeriod = { mode: "last_365" | "calendar"; year: number | null; start: string; end: string };
export type AcademicReport = {
  filters: { unit: number | null; subtree: boolean; specialization: string | null };
  period: ReportPeriod;
  courses: { recorded: number; verified: number };
  top_courses: { title: string; count: number; verified: number }[];
  top_fields: { field: string; count: number; verified: number }[];
  // المتدرّب: دورة موثّقة في الفترة؛ «غير متدرّب» = بلا دورة موثّقة فيها
  needs_development: { specialization: string; staff: number; untrained: number }[];
  people: number;
  trained: number;
  with_unverified_only: number;
  unverified_courses: { id: number; person: string; user_id: number; title: string; start_date: string; verification: string }[];
};
export type ReportFilters = { unit?: number; subtree?: boolean; specialization?: string; period?: "last_365" | "calendar"; year?: number };

// نوع وثيقة الإثبات لكل قسم (يُرفع الملف إلى الوثائق ويُربط بالسجل؛ التوثيق هناك)
export const EVIDENCE_KIND: Record<AcademicSection, string> = {
  teaching: "experience_proof", research: "publication_proof", training: "training_certificate", supervision: "supervision_order",
};

// معاملات التقرير كما يقبلها الخادم؛ السنة تُرسل مع «سنة تقويمية» فقط
export function reportQuery(filters: ReportFilters) {
  const calendar = filters.period === "calendar" && filters.year;
  return {
    unit: filters.unit, subtree: filters.unit && filters.subtree ? 1 : undefined, specialization: filters.specialization || undefined,
    period: calendar ? "calendar" : undefined, year: calendar ? filters.year : undefined,
  };
}

const owner = (userId: number | "me") => (userId === "me" ? "/api/hr/me" : `/api/hr/staff/${userId}`);

export const academicApi = {
  list: (userId: number | "me", section: AcademicSection) =>
    api.get<{ results: AcademicItem[]; can_edit: boolean }>(`${owner(userId)}/academic/${section}/`),
  create: (userId: number | "me", section: AcademicSection, input: Record<string, unknown>) =>
    api.post<AcademicItem>(`${owner(userId)}/academic/${section}/`, input),
  update: (userId: number | "me", section: AcademicSection, id: number, input: Record<string, unknown>) =>
    api.patch<AcademicItem>(`${owner(userId)}/academic/${section}/${id}/`, input),
  remove: (userId: number | "me", section: AcademicSection, id: number) => api.delete(`${owner(userId)}/academic/${section}/${id}/`),
  summary: (userId: number | "me") => api.get<AcademicSummary>(`${owner(userId)}/academic/summary/`),
  report: (filters: ReportFilters = {}) => api.get<AcademicReport>("/api/hr/academic/report/", reportQuery(filters)),
};

// سنوات الخبرة من الخادم (لا حساب هنا)؛ هذه للعرض فقط.
export function years(value: number, locale: "ar" | "en") {
  return locale === "ar" ? `${value} سنة` : `${value} yrs`;
}
