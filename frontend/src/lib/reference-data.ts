import { api } from "./api.ts";

export const LOOKUP_KINDS = [
  "user-types",
  "organisations",
  "unit-types",
  "position-kinds",
  "membership-types",
  "document-types",
  "contact-method-types",
  "correspondence-types",
  "institution-types",
  "institution-leadership-positions",
  "commendation-kinds",
  "commendation-issuers",
] as const;
export type LookupKind = (typeof LOOKUP_KINDS)[number];

export type LookupField = "name" | "description" | "name_en" | "name_ar" | "is_leadership" | "is_primary" | "allows_multiple" | "seniority_months" | "is_active";
export const TEXT_FIELDS: readonly LookupField[] = ["name", "name_en", "name_ar", "description", "seniority_months"];
export const FLAG_FIELDS: readonly LookupField[] = ["is_leadership", "is_primary", "allows_multiple", "is_active"];

export type LookupRow = { id: number; code: string } & Partial<Record<LookupField, string | number | boolean | null>>;
export type LookupKindInfo = { key: LookupKind; fields: LookupField[] };

const BASE = "/api/settings/lookups";

export const referenceApi = {
  kinds: () => api.get<LookupKindInfo[]>(BASE),
  rows: (kind: LookupKind) => api.get<LookupRow[]>(`${BASE}/${kind}`),
  create: (kind: LookupKind, values: Record<string, string | boolean>) => api.post<LookupRow>(`${BASE}/${kind}`, values),
  update: (kind: LookupKind, id: number, values: Record<string, string | boolean>) => api.patch<LookupRow>(`${BASE}/${kind}/${id}`, values),
};

export function rowName(row: LookupRow, locale: "ar" | "en") {
  const arabic = typeof row.name_ar === "string" && row.name_ar ? row.name_ar : null;
  const english = typeof row.name_en === "string" && row.name_en ? row.name_en : null;
  const plain = typeof row.name === "string" && row.name ? row.name : null;
  return (locale === "ar" ? arabic ?? english : english ?? arabic) ?? plain ?? row.code;
}

export function formValues(fields: readonly LookupField[], input: Record<string, string | boolean>, creating: boolean) {
  const values: Record<string, string | boolean> = {};
  if (creating) values.code = String(input.code ?? "").trim();
  for (const field of fields) {
    if (field === "is_active" && creating) continue;
    if (field in input) values[field] = FLAG_FIELDS.includes(field) ? Boolean(input[field]) : String(input[field] ?? "").trim();
  }
  return values;
}
