import { api, type ApiError, type Query } from "./api.ts";
import { hasPermission, type Permissions } from "./permissions.ts";

export const USER_CODES = {
  view: "accounts.view_user",
  add: "accounts.add_user",
  setPassword: "accounts.set_user_password",
} as const;

export type UserType = { id: number; code: string; name: string };

export type ManagedUser = {
  id: number;
  username: string;
  display_name: string;
  first_name: string;
  last_name: string;
  email: string;
  student_number: string;
  employee_number: string;
  user_types: UserType[];
  is_active: boolean;
  is_staff: boolean;
  is_superuser: boolean;
  date_joined: string;
  last_login: string | null;
  last_seen: string | null;
  last_device: string;
  last_browser: string;
};

export type UserOverview = {
  total: number;
  activity: Record<"online" | "today" | "week" | "older" | "never", number>;
  devices: Record<"desktop" | "mobile" | "tablet" | "unknown", number>;
  status: Record<"active" | "inactive", number>;
};

export type UserHistoryEntry = {
  id: number;
  direction: "by" | "on";
  actor: string;
  action: string;
  action_label: string;
  created_at: string;
  target_type: string;
  target_app: string;
  target_id: number | null;
  target_label: string;
  ip_address: string | null;
  device: string;
  os: string;
  browser: string;
  user_agent: string;
  changes: Record<string, unknown>;
};

export const ONLINE_MINUTES = 15;

export function isOnline(lastSeen: string | null, now = Date.now()) {
  return !!lastSeen && now - new Date(lastSeen).getTime() <= ONLINE_MINUTES * 60_000;
}

export type NewUser = {
  username: string;
  password?: string;
  email: string;
  first_name: string;
  last_name: string;
  display_name: string;
  student_number: string;
  employee_number: string;
  user_types: string[];
  phone: string;
  phone_country: number | null;
};

export type UserStatistics = { users: number; students: number; teaching_staff: number; employees: number };

const BASE = "/api/accounts/users";

export const usersApi = {
  types: () => api.get<UserType[]>("/api/accounts/user-types"),
  statistics: () => api.get<UserStatistics>("/api/accounts/statistics"),
  page: (query: { page?: number; page_size?: number; search?: string; is_active?: boolean; activity?: string; device?: string }) => api.page<ManagedUser>(BASE, query as Query),
  create: (input: NewUser) => api.post<ManagedUser>(BASE, input),
  setPassword: (id: number, password: string) => api.post<undefined>(`${BASE}/${id}/set-password`, { password }),
  activate: (id: number) => api.post<ManagedUser>(`${BASE}/${id}/activate`),
  deactivate: (id: number) => api.post<ManagedUser>(`${BASE}/${id}/deactivate`),
  deleteCheck: (id: number) => api.post<{ deletes: Record<string, number>; blockers: Record<string, number> }>(`${BASE}/${id}/delete`, { check: true }),
  remove: (id: number, username: string) => api.post<undefined>(`${BASE}/${id}/delete`, { username }),
  overview: () => api.get<UserOverview>(`${BASE}/overview`),
  history: (id: number, query: { action?: string; limit?: number } = {}) => api.get<UserHistoryEntry[]>(`${BASE}/${id}/history`, query),
};

export function createPayload(input: NewUser): NewUser {
  const payload: NewUser = { ...input, username: input.username.trim(), email: input.email.trim() };
  if (!payload.password) delete payload.password;
  return payload;
}

export type UserOffers = { add: boolean; setPassword: boolean; activation: boolean };

export function userOffers(permissions: Permissions): UserOffers {
  return {
    add: hasPermission(permissions, USER_CODES.add),
    setPassword: hasPermission(permissions, USER_CODES.setPassword),
    activation: hasPermission(permissions, USER_CODES.view),
  };
}

export function canViewUsers(permissions: Permissions) {
  return hasPermission(permissions, USER_CODES.view);
}

export type UserErrorTexts = Record<"denied" | "notFound" | "throttled" | "serverError" | "unavailable" | "failed", string>;

export function userMessage(error: ApiError, texts: UserErrorTexts): string {
  switch (error.kind) {
    case "validation":
      return error.detail ?? texts.failed;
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
    default:
      return texts.failed;
  }
}

export const NEW_USER_FIELDS = [
  "username",
  "password",
  "email",
  "first_name",
  "last_name",
  "display_name",
  "student_number",
  "employee_number",
  "user_types",
] as const;

export function userFieldErrors(error: ApiError | null) {
  if (!error || error.kind !== "validation") return { fields: {} as Record<string, string>, general: [] as string[] };
  const fields: Record<string, string> = {};
  const general: string[] = [];
  for (const [key, messages] of Object.entries(error.fields)) {
    if ((NEW_USER_FIELDS as readonly string[]).includes(key)) fields[key] = messages.join(" ");
    else general.push(...messages);
  }
  if (error.detail) general.push(error.detail);
  return { fields, general };
}
