import { api } from "./api.ts";

const BASE = "/api/accounts";

export type TableKey = "user-types" | "phone-countries" | "phone-operators" | "phone-prefixes" | "extensions";
export type Row = { id: number } & Record<string, string | number | boolean | null>;

// --- جداول الحسابات: عرض وإضافة وتعديل وحذف؛ لمدير النظام فقط ---

export const tablesApi = {
  list: (table: TableKey) => api.get<Row[]>(`${BASE}/tables/${table}/`),
  create: (table: TableKey, input: Record<string, unknown>) => api.post<Row>(`${BASE}/tables/${table}/`, input),
  update: (table: TableKey, id: number, input: Record<string, unknown>) => api.patch<Row>(`${BASE}/tables/${table}/${id}/`, input),
  remove: (table: TableKey, id: number) => api.delete(`${BASE}/tables/${table}/${id}/`),
};

export type StatBlock = { cards: Record<string, number | string>; chart: { label: string; value: number }[] };
export type CodeStats = { sent: number; used: number; expired: number; with_wrong_attempts: number };
export type TableStats = Record<TableKey | "user-phones" | "policy-acceptances", StatBlock> & {
  "login-codes": StatBlock & { email: CodeStats; phone: CodeStats };
};
export type Acceptance = {
  id: number;
  username: string;
  display_name: string;
  accepted: number;
  required: number;
  last_accepted_at: string;
  policies: { id: number; policy_title: string; policy_version: number; accepted_at: string }[];
};

export const statsApi = {
  all: () => api.get<TableStats>(`${BASE}/tables/statistics/`),
  acceptances: (query: { page?: number; search?: string }) => api.page<Acceptance>(`${BASE}/tables/policy-acceptances/`, query),
};

export type PhoneCountry = { id: number; code: string; name: string; calling_code: string; is_default: boolean };

export type UserPhone = {
  id: number;
  number: string;
  normalized_number: string;
  country: number;
  country_name: string;
  operator_name: string;
  is_primary: boolean;
  is_active: boolean;
  is_verified: boolean;
  created_at: string;
};

export const phonesApi = {
  countries: () => api.get<PhoneCountry[]>(`${BASE}/phone-countries/`),
  list: (userId: number) => api.get<UserPhone[]>(`${BASE}/users/${userId}/phones/`),
  add: (userId: number, input: { number: string; country: number | null; make_primary: boolean }) =>
    api.post<UserPhone>(`${BASE}/users/${userId}/phones/`, input),
  edit: (userId: number, id: number, input: { number: string; country: number | null }) =>
    api.patch<UserPhone>(`${BASE}/users/${userId}/phones/${id}/`, input),
  primary: (userId: number, id: number) => api.post<UserPhone>(`${BASE}/users/${userId}/phones/${id}/primary/`),
  deactivate: (userId: number, id: number) => api.post<UserPhone>(`${BASE}/users/${userId}/phones/${id}/deactivate/`),
};
