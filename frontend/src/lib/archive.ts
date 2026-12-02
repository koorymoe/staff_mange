import { api, download, type ApiError, type Query } from "./api.ts";

const BASE = "/api/archive";

export type Direction = "IN" | "OUT";
export type LetterState = "DRAFT" | "REGISTERED" | "ARCHIVED";
export type EventKind = "DRAFTED" | "REGISTERED" | "CHANGED" | "ARCHIVED" | "RESTORED" | "FILE_ADDED" | "FILE_REPLACED"
  | "VIEWED" | "DOWNLOADED" | "REFERRED" | "ACKNOWLEDGED" | "ANSWERED" | "WITHDRAWN" | "REPLIED" | "CLOSED" | "REOPENED"
  | "DEADLINE" | "ESCALATED" | "PRINTED" | "RESTRICTED" | "ACCESS" | "DISPOSED" | "HOLD" | "LINKED" | "UNLINKED" | "DUPLICATE";
export type Tracking = "NEW" | "REFERRED" | "IN_PROGRESS" | "ANSWERED" | "CLOSED";
export type ReferralStatus = "PENDING" | "ACKNOWLEDGED" | "FORWARDED" | "ANSWERED" | "WITHDRAWN";
export type PartyKind = "MINISTRY" | "GOVERNMENT" | "REGULATOR" | "UNIVERSITY" | "ACADEMIC" | "COMPANY" | "BANK" | "PERSON" | "OTHER";
export type AppliesTo = Direction | "BOTH";
export type NumberPart = "PREFIX" | "YEAR" | "SEQUENCE";
export type Separator = "-" | "/" | "." | "_" | "";

export type Named = { id: number; name: string };
export type Person = { id: number; name: string } | null;
export type Level = { code: string; name: string; rank: number };

export type LetterRow = {
  id: number;
  direction: Direction;
  state: LetterState;
  registry_number: string | null;
  external_reference: string;
  letter_date: string | null;
  subject: string;
  party: Named | null;
  confidentiality: Level;
  owning_unit: Named | null;
  registered_at: string | null;
  files_count: number;
  tracking: Tracking | null;
  due_date: string | null;
  urgent: boolean;
  match: string | null;
  restricted: boolean;
  disposed_at: string | null;
  legal_hold: boolean;
  hold_reason: string;
};

export type ThreadLetter = {
  id: number; registry_number: string | null; subject: string; direction: Direction; letter_date: string | null; party: string | null;
  current: boolean; link: "REPLY" | "FOLLOW_UP" | "RELATED" | null; side: "in" | "out" | null;
  files: { id: number; original_name: string; purged: boolean }[];
};

export type ArchiveFile = {
  id: number;
  original_name: string;
  content_type: string;
  page_count: number | null;
  size: number;
  sha256: string;
  source: "UPLOAD" | "SCAN";
  created_at: string;
  uploaded_by: Person;
  supersedes: number | null;
  purged_at?: string | null;
  text_source?: string;
};

export type Ranked = { id: number; name: string; open: number; late: number };
export type Insights = {
  period: { from: string; to: string };
  totals: { incoming: number; outgoing: number; open: number; overdue: number; urgent_open: number; closed: number; avg_days: number | null; on_time_rate: number | null };
  stages: Record<"NEW" | "REFERRED" | "IN_PROGRESS" | "ANSWERED", number>;
  months: { month: string; IN: number; OUT: number }[];
  parties: Ranked[];
  units: Ranked[];
  owners: Ranked[];
};
export type RetentionAction = "PERMANENT" | "REVIEW" | "DESTROY";
export type RetentionRule = {
  id: number; name: string; category: number | null; letter_type: number | null; years: number | null; action: RetentionAction;
  is_active: boolean; category_name?: string | null; letter_type_name?: string | null;
};
export type Retention = {
  rule: { id: number; name: string; action: RetentionAction; years: number | null } | null;
  until: string | null;
  disposal: { reference: string; reason: string; at: string; by: string; files: { name: string; sha256: string; size: number }[] } | null;
};
export type AccessRow = { user: { id: number; name: string }; granted_by: string; at: string };
export type DueLetter = { id: number; registry_number: string | null; subject: string; direction: Direction; letter_date: string | null; until: string; rule: { name: string; action: RetentionAction } };

export type Letter = LetterRow & {
  manual_number: boolean;
  received_or_issued_on: string | null;
  summary: string;
  letter_type: (Named & { code: string }) | null;
  category: (Named & { code: string }) | null;
  organisation: Named | null;
  created_by: Person;
  created_at: string;
  registered_by: Person;
  archived_at: string | null;
  archived_by: Person;
  files: ArchiveFile[];
  reply_letter: { id: number; registry_number: string | null; subject: string } | null;
  tracking_closed_at: string | null;
  tracking_closed_by: Person;
  body: string;
  signatory: Person;
  signatory_title: string;
};

export type Referral = {
  id: number;
  letter: { id: number; registry_number: string | null; subject: string; tracking: Tracking | null; party: Named | null };
  parent: number | null;
  from_user: Person;
  to_user: Person;
  to_unit: Named | null;
  instruction: string;
  due_date: string | null;
  status: ReferralStatus;
  acknowledged_by: Person;
  acknowledged_at: string | null;
  answer: string;
  answered_by: Person;
  answered_at: string | null;
  closed_at: string | null;
  created_at: string;
  files: ArchiveFile[];
  overdue: boolean;
  mine: boolean;
  escalated_at: string | null;
  escalated_to: Person;
};

export type SimilarLetter = {
  id: number; registry_number: string | null; subject: string; direction: Direction; letter_date: string | null;
  party: string | null; external_reference: string; reasons: ("reference" | "party" | "subject" | "date")[];
};

export type TrackingSettings = {
  default_days: number | null; ministry_days: number | null; urgent_days: number | null; remind_days_before: number;
  notify_on_due_day: boolean; notify_referrer_when_late: boolean; escalation_enabled: boolean; escalate_after_days: number;
  ocr_available?: boolean;
};

export type ReferralBox = "mine" | "sent" | "done";
export type Recipient = { kind: "user" | "unit"; id: number; name: string; head?: string | null };
export type ReferInput = { to_user?: number | null; to_unit?: number | null; instruction: string; due_date?: string | null };

export type LetterFields = {
  owning_unit?: number | null;
  party?: number | null;
  letter_type?: number | null;
  category?: number | null;
  confidentiality?: string;
  subject?: string;
  summary?: string;
  external_reference?: string;
  letter_date?: string | null;
  received_or_issued_on?: string | null;
  body?: string;
  signatory?: number | null;
  signatory_title?: string;
};

export type LetterTemplate = {
  id: number; code: string; name: string; letter_type: number | null; category: number | null; subject: string; body: string;
  signatory: number | null; signatory_title: string; is_active: boolean; signatory_name: string | null;
};
export type Suggestion = {
  based_on: number;
  letter_type?: { id: number; share: number } | null;
  category?: { id: number; share: number } | null;
  owning_unit?: { id: number; share: number } | null;
  refer_unit?: { id: number; share: number } | null;
};

export type DraftInput = LetterFields & {
  direction: Direction;
  client_request_id: string;
  organisation: number;
  confidentiality: string;
  subject: string;
};

export type ArchiveEvent = { id: number; kind: EventKind; actor: Person; created_at: string; details: Record<string, unknown> };

export type OptionUnit = { id: number; name: string; parent: number | null; organisation: number };
export type Options = { codes: string[]; units: Record<Direction, OptionUnit[]> };

export type AttachmentPolicy = { max_file_bytes: number; max_pages: number; accept_images: boolean; updated_at?: string };

export type NumberingPolicy = {
  id: number;
  direction: Direction;
  version: number;
  parts: NumberPart[];
  prefix: string;
  separator: Separator;
  padding: number;
  start_at: number;
  reset: "NEVER" | "YEARLY";
  year_source: "REGISTRATION" | "LETTER_DATE";
  entry_mode: "AUTO" | "AUTO_OR_MANUAL";
  is_current: boolean;
  created_at: string;
  retired_at: string | null;
  created_by: Person;
};

export type NumberingInput = Pick<NumberingPolicy, "parts" | "prefix" | "separator" | "padding" | "start_at" | "reset" | "year_source" | "entry_mode">;

export type Party = { id: number; name_ar: string; name_en: string; kind: PartyKind; parent: number | null; is_active: boolean };
export type LetterType = { id: number; code: string; name_ar: string; name_en: string; applies_to: AppliesTo; is_active: boolean };
export type CategoryRow = { id: number; code: string; name_ar: string; name_en: string; parent: number | null; is_active: boolean };
export type LevelRow = { id: number; code: string; name_ar: string; name_en: string; rank: number; required_code: string; is_active: boolean };

export type Catalogs = { parties: Party; "letter-types": LetterType; categories: CategoryRow; confidentiality: LevelRow };
export type CatalogKind = keyof Catalogs;

export type LetterQuery = {
  page?: number;
  direction?: Direction;
  state?: LetterState;
  tracking?: Tracking | "OPEN";
  overdue?: 1;
  urgent?: 1;
  search?: string;
  date_from?: string;
  date_to?: string;
  party?: number;
  letter_type?: number;
  category?: number;
  owning_unit?: number;
  ordering?: string;
};

// --- الصلاحيات ---

export const ARCHIVE = {
  view: "archive.view_letter",
  download: "archive.download_file",
  registerIn: "archive.register_incoming",
  registerOut: "archive.register_outgoing",
  manualNumber: "archive.enter_manual_number",
  change: "archive.change_letter",
  addFile: "archive.add_file",
  replaceFile: "archive.replace_file",
  archive: "archive.archive_letter",
  restore: "archive.restore_letter",
  settings: "archive.manage_settings",
  parties: "archive.manage_parties",
  refer: "archive.refer_letter",
  escalate: "archive.escalate_referral",
  reports: "archive.view_reports",
  print: "archive.print_letter",
  restrict: "archive.restrict_letter",
  dispose: "archive.dispose_letter",
  hold: "archive.hold_letter",
  link: "archive.link_letters",
  useStation: "archive.use_station",
} as const;

export const ARCHIVE_PREFIX = "archive.";

export function registerCode(direction: Direction) {
  return direction === "IN" ? ARCHIVE.registerIn : ARCHIVE.registerOut;
}

export function holds(codes: readonly string[], ...wanted: string[]) {
  return wanted.some((code) => codes.includes(code));
}

// --- الطلبات ---

export const archiveApi = {
  options: () => api.get<Options>(`${BASE}/options/`),
  letters: (query: LetterQuery) => api.page<LetterRow>(`${BASE}/letters/`, query as Query),
  letter: (id: number) => api.get<Letter>(`${BASE}/letters/${id}/`),
  createDraft: (input: DraftInput) => api.post<Letter>(`${BASE}/letters/`, input),
  update: (id: number, fields: LetterFields) => api.patch<Letter>(`${BASE}/letters/${id}/`, fields),
  register: (id: number, manualNumber?: string, confirmDuplicate = false) =>
    api.post<Letter>(`${BASE}/letters/${id}/register/`, {
      ...(manualNumber ? { manual_number: manualNumber } : {}), ...(confirmDuplicate ? { confirm_duplicate: true } : {}),
    }),
  hold: (id: number, hold: boolean, reason: string) => api.post<Letter>(`${BASE}/letters/${id}/hold/`, { hold, reason }),
  thread: (id: number) => api.get<{ letters: ThreadLetter[]; hidden: number }>(`${BASE}/letters/${id}/thread/`),
  link: (id: number, target: number, kind: "REPLY" | "FOLLOW_UP" | "RELATED", remove = false) =>
    api.post<{ letters: ThreadLetter[]; hidden: number }>(`${BASE}/letters/${id}/thread/`, { target, kind, remove }),
  qr: (id: number, base: string) => download(`${BASE}/letters/${id}/qr/`, { base }),
  archive: (id: number, note: string) => api.post<Letter>(`${BASE}/letters/${id}/archive/`, { note }),
  restore: (id: number, reason: string) => api.post<Letter>(`${BASE}/letters/${id}/restore/`, { reason }),
  events: (id: number) => api.get<ArchiveEvent[]>(`${BASE}/letters/${id}/events/`),
  referrals: (id: number) => api.get<{ referrals: Referral[]; can_refer: boolean }>(`${BASE}/letters/${id}/referrals/`),
  refer: (id: number, input: ReferInput) => api.post<Referral>(`${BASE}/letters/${id}/referrals/`, input),
  track: (id: number, action: "reply" | "close" | "reopen" | "deadline", body: Record<string, unknown>) =>
    api.post<Letter>(`${BASE}/letters/${id}/${action}/`, body),
  inbox: (box: ReferralBox, overdue = false) => api.get<Referral[]>(`${BASE}/referrals/`, overdue ? { box, overdue: 1 } : { box }),
  referralCount: () => api.get<{ waiting: number; overdue: number }>(`${BASE}/referrals/count/`),
  recipients: (q: string) => api.get<Recipient[]>(`${BASE}/referrals/recipients/`, { q }),
  similar: (query: { subject?: string; external_reference?: string; party?: number; letter_date?: string; exclude?: number }) =>
    api.get<SimilarLetter[]>(`${BASE}/letters/similar/`, query as Query),
  templates: (all = false) => api.get<LetterTemplate[]>(`${BASE}/templates/`, all ? { all: 1 } : undefined),
  createTemplate: (row: Omit<LetterTemplate, "id" | "signatory_name">) => api.post<LetterTemplate>(`${BASE}/templates/`, row),
  updateTemplate: (id: number, row: Partial<LetterTemplate>) => api.patch<LetterTemplate>(`${BASE}/templates/${id}/`, row),
  suggest: (query: { subject?: string; party?: number }) => api.get<Suggestion>(`${BASE}/letters/suggest/`, query as Query),
  insights: (query: { from?: string; to?: string }) => api.get<Insights>(`${BASE}/insights/`, query as Query),
  restrict: (id: number, restricted: boolean) => api.post<Letter>(`${BASE}/letters/${id}/restrict/`, { restricted }),
  access: (id: number) => api.get<AccessRow[]>(`${BASE}/letters/${id}/access/`),
  changeAccess: (id: number, user: number, allow: boolean) => api.post<AccessRow[]>(`${BASE}/letters/${id}/access/`, { user, allow }),
  printCopy: (id: number) => api.post<{ letter: Letter; stamp: { by: string; at: string; body: string } }>(`${BASE}/letters/${id}/print/`, {}),
  retention: (id: number) => api.get<Retention>(`${BASE}/letters/${id}/retention/`),
  dispose: (id: number, reason: string, reference: string) => api.post<Letter>(`${BASE}/letters/${id}/dispose/`, { reason, reference }),
  dueForDisposal: () => api.get<DueLetter[]>(`${BASE}/retention/due/`),
  retentionRules: () => api.get<RetentionRule[]>(`${BASE}/settings/retention/`),
  createRule: (row: Omit<RetentionRule, "id">) => api.post<RetentionRule>(`${BASE}/settings/retention/`, row),
  updateRule: (id: number, row: Partial<RetentionRule>) => api.patch<RetentionRule>(`${BASE}/settings/retention/${id}/`, row),
  trackingSettings: () => api.get<TrackingSettings>(`${BASE}/settings/tracking/`),
  saveTrackingSettings: (values: TrackingSettings) => api.put<TrackingSettings>(`${BASE}/settings/tracking/`, {
    default_days: values.default_days, ministry_days: values.ministry_days, urgent_days: values.urgent_days,
    remind_days_before: values.remind_days_before, notify_on_due_day: values.notify_on_due_day,
    notify_referrer_when_late: values.notify_referrer_when_late, escalation_enabled: values.escalation_enabled,
    escalate_after_days: values.escalate_after_days,
  }),
  referralAct: (id: number, action: "acknowledge" | "answer" | "withdraw" | "forward" | "escalate", body: Record<string, unknown> = {}) =>
    api.post<Referral>(`${BASE}/referrals/${id}/${action}/`, body),
  answerFile: (id: number, file: File, uploadId: string) => api.post<ArchiveFile>(`${BASE}/referrals/${id}/files/`, uploadForm(file, uploadId)),
  files: (id: number, history = false) => api.get<ArchiveFile[]>(`${BASE}/letters/${id}/files/`, history ? { history: 1 } : undefined),
  addFile: (id: number, file: File, uploadId: string) => api.post<ArchiveFile>(`${BASE}/letters/${id}/files/`, uploadForm(file, uploadId)),
  // ملف ممسوح من محطة المسح: مسار الرفع نفسه، مع المصدر وتفاصيل المسح المحددة (يتطلب use_station وadd_file).
  addScan: (id: number, file: File, uploadId: string, details: Record<string, unknown>) => {
    const form = uploadForm(file, uploadId);
    form.append("source", "SCAN");
    form.append("scan", JSON.stringify(details));
    return api.post<ArchiveFile>(`${BASE}/letters/${id}/files/`, form);
  },
  replaceFile: (fileId: number, file: File, uploadId: string, reason: string) =>
    api.post<ArchiveFile>(`${BASE}/files/${fileId}/replace/`, uploadForm(file, uploadId, reason)),
  content: (fileId: number) => download(`${BASE}/files/${fileId}/content/`),
  preview: (direction: Direction, query: { owning_unit?: number; letter_date?: string }) =>
    api.get<{ direction: Direction; next: string; reserved: boolean }>(`${BASE}/numbering/${direction}/preview/`, query),
  attachmentPolicy: () => api.get<AttachmentPolicy>(`${BASE}/settings/attachments/`),
  saveAttachmentPolicy: (policy: AttachmentPolicy) => api.put<AttachmentPolicy>(`${BASE}/settings/attachments/`, {
    max_file_bytes: policy.max_file_bytes, max_pages: policy.max_pages, accept_images: policy.accept_images,
  }),
  numbering: () => api.get<NumberingPolicy[]>(`${BASE}/settings/numbering/`),
  publishNumbering: (direction: Direction, input: NumberingInput) => api.post<NumberingPolicy>(`${BASE}/settings/numbering/${direction}/`, input),
  catalog: <K extends CatalogKind>(kind: K, includeInactive = false) =>
    api.get<Catalogs[K][]>(`${BASE}/settings/${kind}/`, includeInactive ? { include_inactive: 1 } : undefined),
  createRow: <K extends CatalogKind>(kind: K, row: Omit<Catalogs[K], "id">) => api.post<Catalogs[K]>(`${BASE}/settings/${kind}/`, row),
  updateRow: <K extends CatalogKind>(kind: K, id: number, row: Partial<Omit<Catalogs[K], "id">>) =>
    api.patch<Catalogs[K]>(`${BASE}/settings/${kind}/${id}/`, row),
};

export function uploadForm(file: File, uploadId: string, reason?: string) {
  const form = new FormData();
  form.append("file", file);
  form.append("upload_id", uploadId);
  if (reason !== undefined) form.append("reason", reason);
  return form;
}

// --- فحص الملف قبل الرفع ---

const PDF = /\.pdf$/i;
const IMAGE = /\.(jpe?g|png)$/i;

export function fileProblem(file: File, policy: AttachmentPolicy | null): "type" | "image" | "size" | null {
  const pdf = PDF.test(file.name);
  if (!pdf && !IMAGE.test(file.name)) return "type";
  if (!pdf && policy && !policy.accept_images) return "image";
  if (policy && file.size > policy.max_file_bytes) return "size";
  return null;
}

export function acceptList(policy: AttachmentPolicy | null) {
  return policy && !policy.accept_images ? ".pdf,application/pdf" : ".pdf,.jpg,.jpeg,.png,application/pdf,image/jpeg,image/png";
}

// --- الترقيم ---

export function renderNumber(policy: Pick<NumberingPolicy, "parts" | "prefix" | "separator" | "padding">, year: number, value: number) {
  const tokens: Record<NumberPart, string> = {
    PREFIX: policy.prefix,
    YEAR: String(year),
    SEQUENCE: String(value).padStart(policy.padding, "0"),
  };
  return policy.parts.map((part) => tokens[part]).join(policy.separator);
}

// --- الرسائل ---

export type ArchiveErrorTexts = Record<
  "denied" | "notFound" | "throttled" | "serverError" | "unavailable" | "failed" | "notConfigured" | "duplicateNumber" | "fileGone" | "tooLarge",
  string
>;

export function archiveMessage(error: ApiError, texts: ArchiveErrorTexts, conflict: keyof ArchiveErrorTexts = "notConfigured"): string {
  switch (error.kind) {
    case "validation":
      return error.detail ?? (Object.values(error.fields).flat()[0] || texts.failed);
    case "forbidden":
      return error.detail ?? texts.denied;
    case "not_found":
      return texts.notFound;
    case "throttled":
      return texts.throttled;
    case "server":
      return texts.serverError;
    case "unavailable":
      return texts.unavailable;
    case "http":
      if (error.status === 409) return error.detail ?? texts[conflict];
      if (error.status === 410) return texts.fileGone;
      if (error.status === 413) return texts.tooLarge;
      return error.detail ?? texts.failed;
    default:
      return texts.failed;
  }
}

export function fieldErrors(error: ApiError): Record<string, string> {
  if (error.kind !== "validation") return {};
  return Object.fromEntries(Object.entries(error.fields).map(([key, value]) => [key, value.join(" ")]));
}

export function fileSize(bytes: number, locale: "ar" | "en") {
  const units = locale === "ar" ? ["بايت", "ك.ب", "م.ب", "غ.ب"] : ["B", "KB", "MB", "GB"];
  let value = bytes;
  let index = 0;
  while (value >= 1024 && index < units.length - 1) {
    value /= 1024;
    index += 1;
  }
  return `${index ? value.toFixed(1) : value} ${units[index]}`;
}

export function newRequestId() {
  return crypto.randomUUID();
}

/** رفض التسجيل لأن كتاباً مطابقاً (الجهة + رقمها + السنة) مسجّل سابقاً؛ يُعاد الطلب بعد تأكيد الموظف. */
export function isDuplicate(error: ApiError) {
  return error.kind === "http" && error.status === 409 && error.code === "duplicate_letter";
}
