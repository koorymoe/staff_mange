import { api, type ApiError, type ApiResult } from "./api.ts";
import { hasPermission, type Permissions } from "./permissions.ts";

export const CONTACT_METHOD_CODES = {
  view: "contact_types.view_contactmethod",
  add: "contact_types.add_contactmethod",
  change: "contact_types.change_contactmethod",
  deactivate: "contact_types.delete_contactmethod",
} as const;

export type ContactMethodType = { id: number; code: string; name_en: string; name_ar: string | null; is_active: boolean };

export type ContactMethod = {
  id: number;
  profile: number;
  contact_method_type: ContactMethodType;
  value: string;
  phone_number: number | null;
  resolved_value: string;
  is_active: boolean;
  created_at: string;
  updated_at: string;
};

export type ContactMethodInput = { contact_method_type: number; value: string };

const BASE = "/api/contact-methods";

export const contactMethodsApi = {
  types: () => api.get<ContactMethodType[]>(`${BASE}/types`),
  list: () => api.get<ContactMethod[]>(BASE),
  create: (input: ContactMethodInput) => api.post<ContactMethod>(BASE, input),
  update: (id: number, changes: Partial<ContactMethodInput>) => api.patch<ContactMethod>(`${BASE}/${id}`, changes),
  deactivate: (id: number) => api.delete<ContactMethod>(`${BASE}/${id}`),
  reactivate: (id: number) => api.post<ContactMethod>(`${BASE}/${id}/reactivate`),
};

export type Offers = { add: boolean; change: boolean; deactivate: boolean };

export function canView(permissions: Permissions) {
  return hasPermission(permissions, CONTACT_METHOD_CODES.view);
}

export function offersFor(permissions: Permissions): Offers {
  return {
    add: hasPermission(permissions, CONTACT_METHOD_CODES.add),
    change: hasPermission(permissions, CONTACT_METHOD_CODES.change),
    deactivate: hasPermission(permissions, CONTACT_METHOD_CODES.deactivate),
  };
}

export function typeName(type: Pick<ContactMethodType, "name_en" | "name_ar">, locale: "ar" | "en") {
  return locale === "ar" && type.name_ar ? type.name_ar : type.name_en;
}

export function changesFrom(method: ContactMethod, input: ContactMethodInput): Partial<ContactMethodInput> {
  const changes: Partial<ContactMethodInput> = {};
  if (input.contact_method_type !== method.contact_method_type.id) changes.contact_method_type = input.contact_method_type;
  if (method.phone_number === null && input.value.trim() !== method.value) changes.value = input.value.trim();
  return changes;
}

export function sortMethods(methods: ContactMethod[]) {
  return [...methods].sort((a, b) => Number(b.is_active) - Number(a.is_active));
}

export type ErrorTexts = Record<"denied" | "notFound" | "throttled" | "serverError" | "unavailable" | "failed", string>;

export function messageFor(error: ApiError, texts: ErrorTexts): string {
  switch (error.kind) {
    case "validation":
      return error.detail ?? texts.failed;
    case "forbidden":
      return texts.denied;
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

export function fieldErrors(error: ApiError | null): { type?: string; value?: string; general: string[] } {
  if (!error || error.kind !== "validation") return { general: [] };
  const { contact_method_type, value, ...rest } = error.fields;
  return { type: contact_method_type?.join(" "), value: value?.join(" "), general: Object.values(rest).flat() };
}

export type Failure = { signedOut: true } | { signedOut: false; text: string };

export function failureOf(error: ApiError, texts: ErrorTexts): Failure {
  return error.kind === "unauthenticated" ? { signedOut: true } : { signedOut: false, text: messageFor(error, texts) };
}

export type ListLoad =
  | { status: "signedOut" }
  | { status: "denied" }
  | { status: "unavailable"; message: string }
  | { status: "ready"; methods: ContactMethod[]; types: ContactMethodType[] };

export function listLoad(methods: ApiResult<ContactMethod[]>, types: ApiResult<ContactMethodType[]>, texts: ErrorTexts): ListLoad {
  for (const result of [methods, types]) {
    if (result.ok) continue;
    if (result.error.kind === "unauthenticated") return { status: "signedOut" };
    if (result.error.kind === "forbidden") return { status: "denied" };
    return { status: "unavailable", message: messageFor(result.error, texts) };
  }
  if (!methods.ok || !types.ok) return { status: "unavailable", message: texts.failed };
  return { status: "ready", methods: sortMethods(methods.data), types: types.data };
}
