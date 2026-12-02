import { api, download } from "./api.ts";

export type Priority = "NORMAL" | "IMPORTANT" | "URGENT";
export type Category = "ANNOUNCEMENT" | "CIRCULAR" | "MEETING" | "REMINDER" | "SYSTEM";
export type AudienceKind = "ALL" | "UNIT" | "POSITION" | "USER_TYPE" | "USER";

export type Attachment = { id: number; name: string; size: number; is_image: boolean };

export type Notice = {
  attachments: Attachment[];
  id: number;
  title: string;
  body: string;
  priority: Priority;
  category: Category;
  sender_name: string;
  sender_title: string;
  requires_acknowledgement: boolean;
  send_email: boolean;
  publish_at: string;
  expires_at: string | null;
  status: "SCHEDULED" | "PUBLISHED" | "EXPIRED" | "WITHDRAWN";
  /** القسم الذي أرسل إشعار النظام (مثل halls) وصفحته داخل النظام. */
  source?: string;
  link?: string;
};

export type InboxItem = { id: number; notification: Notice; read_at: string | null; acknowledged_at: string | null };
export type InboxSummary = { unread: number; pending_acknowledgement: number; latest: InboxItem[] };
export type InboxView = "all" | "unread" | "important" | "acknowledge";

export type SentNotice = Notice & {
  total: number;
  read: number;
  acknowledged: number;
  withdrawn_at: string | null;
  audiences: { kind: AudienceKind; label: string; include_descendants: boolean }[];
  email?: Partial<Record<"NONE" | "PENDING" | "SENT" | "FAILED" | "NOT_AVAILABLE", number>>;
};

export type Recipient = { id: number; name: string; username: string; read_at: string | null; acknowledged_at: string | null; email_status: string };

export type AudienceOptions =
  | { can_send: false }
  | {
      can_send: true;
      can_target_everyone: boolean;
      sender_titles: string[];
      units: { id: number; name: string; parent: number | null; type: string; members: number }[];
      positions: { id: number; name: string; unit: string }[];
      user_types: { id: string; name: string }[];
    };

export type AudienceRow = { kind: AudienceKind; id?: string; include_descendants?: boolean; label: string };

export type Compose = {
  title: string;
  body: string;
  priority: Priority;
  category: Category;
  sender_title: string;
  requires_acknowledgement: boolean;
  send_email: boolean;
  publish_at: string | null;
  expires_at: string | null;
  audiences: AudienceRow[];
  attachments: File[];
};

const BASE = "/api/notifications";

const wire = (rows: AudienceRow[]) => rows.map(({ kind, id, include_descendants }) => ({ kind, id, include_descendants }));

export const notificationsApi = {
  summary: () => api.get<InboxSummary>(`${BASE}/inbox/summary`),
  inbox: (query: { page?: number; view?: InboxView; search?: string; source?: string; category?: Category; since?: string }) => api.page<InboxItem>(`${BASE}/inbox`, query),
  read: (id: number) => api.post<InboxItem>(`${BASE}/inbox/${id}/read`),
  acknowledge: (id: number) => api.post<InboxItem>(`${BASE}/inbox/${id}/acknowledge`),
  readAll: () => api.post<{ updated: number }>(`${BASE}/inbox/read-all`),
  sent: (query: { page?: number; search?: string }) => api.page<SentNotice>(`${BASE}/sent`, query),
  sentOne: (id: number) => api.get<SentNotice>(`${BASE}/sent/${id}`),
  recipients: (id: number, query: { page?: number; state?: string }) => api.page<Recipient>(`${BASE}/sent/${id}/recipients`, query),
  withdraw: (id: number) => api.post<SentNotice>(`${BASE}/sent/${id}/withdraw`),
  send: (input: Compose) => api.post<SentNotice>(`${BASE}/sent`, composeBody(input)),
  attachment: (id: number) => download(`${BASE}/attachments/${id}`, { inline: 1 }),
  options: () => api.get<AudienceOptions>(`${BASE}/audience`),
  users: (search: string) => api.get<{ id: number; name: string; username: string }[]>(`${BASE}/audience/users`, { search }),
  preview: (rows: AudienceRow[]) => api.post<{ recipients: number }>(`${BASE}/audience/preview`, { audiences: wire(rows) }),
};

export const ATTACHMENT_TYPES = ".pdf,.jpg,.jpeg,.png";
export const MAX_ATTACHMENTS = 5;
export const MAX_ATTACHMENT_BYTES = 10 * 1024 * 1024;

export function composeBody(input: Compose): FormData | Record<string, unknown> {
  const { attachments, ...rest } = input;
  const payload = { ...rest, audiences: wire(input.audiences) };
  if (!attachments.length) return payload;
  const form = new FormData();
  form.append("payload", JSON.stringify(payload));
  for (const file of attachments) form.append("attachments", file);
  return form;
}

export function acceptAttachment(file: Pick<File, "name" | "size">) {
  const extension = file.name.toLowerCase().split(".").pop() ?? "";
  if (!["pdf", "jpg", "jpeg", "png"].includes(extension)) return "type" as const;
  if (file.size > MAX_ATTACHMENT_BYTES) return "size" as const;
  return null;
}

export function fileSize(bytes: number, locale: "ar" | "en") {
  const number = new Intl.NumberFormat(locale === "ar" ? "ar-IQ-u-nu-latn" : "en-GB", { maximumFractionDigits: 1 });
  if (bytes < 1024 * 1024) return `${number.format(Math.max(1, bytes / 1024))} KB`;
  return `${number.format(bytes / (1024 * 1024))} MB`;
}

export function audienceKey(row: Pick<AudienceRow, "kind" | "id">) {
  return `${row.kind}:${row.id ?? ""}`;
}

export function toggleAudience(rows: AudienceRow[], row: AudienceRow): AudienceRow[] {
  if (row.kind === "ALL") return rows.some((item) => item.kind === "ALL") ? [] : [row];
  const key = audienceKey(row);
  const rest = rows.filter((item) => item.kind !== "ALL");
  return rest.some((item) => audienceKey(item) === key) ? rest.filter((item) => audienceKey(item) !== key) : [...rest, row];
}

export function readRate(notice: Pick<SentNotice, "total" | "read">) {
  return notice.total ? Math.round((notice.read / notice.total) * 100) : 0;
}
