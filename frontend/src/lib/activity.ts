import { api, download, type Query } from "./api.ts";

const BASE = "/api/accounts/activity";

export type ActivityFilters = { action?: string; user?: number; date_from?: string; date_to?: string; search?: string };

export type ActivityRow = {
  id: number;
  actor: string;
  actor_username: string;
  action: string;
  action_label: string;
  created_at: string;
  target_type: string;
  target_label: string;
  ip_address: string | null;
  device: string;
  os: string;
  browser: string;
  event: string;
};

export type ActivitySummary = {
  total: number;
  accounts: number;
  by_action: { action: string; label: string; count: number }[];
  top_actors: { username: string; count: number }[];
  per_day: { day: string; count: number }[];
};

export type ActivityPage = { count: number; results: ActivityRow[]; summary: ActivitySummary; columns: { key: string; label: string }[] };

function query(filters: ActivityFilters, extra: Query = {}): Query {
  return { ...Object.fromEntries(Object.entries(filters).filter(([, value]) => value !== undefined && value !== "")), ...extra } as Query;
}

export const activityApi = {
  page: (filters: ActivityFilters, page: number, size = 25) => api.get<ActivityPage>(`${BASE}/`, query(filters, { page, page_size: size })),
  exportCsv: (filters: ActivityFilters, ids?: number[], columns?: string[]) =>
    download(`${BASE}/export/`, query(filters, { ...(ids?.length ? { ids: ids.join(",") } : {}), ...(columns?.length ? { columns: columns.join(",") } : {}) })),
};

// --- حفظ الملف المصدَّر في جهاز المستخدم ---

export function saveBlob(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  document.body.append(link);
  link.click();
  link.remove();
  window.setTimeout(() => URL.revokeObjectURL(url), 30_000);
}
