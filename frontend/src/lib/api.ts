import { authorizedFetch, currentAccessToken, UnavailableError } from "./auth.ts";
import { localizeServerMessage, pageLocale } from "./server-messages.ts";

export type FieldErrors = Record<string, string[]>;

export type ApiError =
  | { kind: "validation"; status: 400; fields: FieldErrors; detail?: string; code?: string }
  | { kind: "unauthenticated"; status: 401 | null }
  | { kind: "forbidden"; status: 403; detail?: string }
  | { kind: "not_found"; status: 404 }
  | { kind: "throttled"; status: 429; retryAfter: number | null }
  | { kind: "server"; status: number }
  | { kind: "http"; status: number; detail?: string; code?: string }
  | { kind: "unavailable"; status: null };

export type ApiResult<T> = { ok: true; status: number; data: T } | { ok: false; error: ApiError };

export type Paginated<T> = { count: number; next: string | null; previous: string | null; results: T[] };

export type Query = Record<string, string | number | boolean | null | undefined>;

export type Download = { blob: Blob; filename: string | null; contentType: string | null };

type Method = "GET" | "POST" | "PATCH" | "PUT" | "DELETE";
type Body = FormData | Record<string, unknown> | unknown[];

export function apiUrl(path: string, query?: Query): string {
  const base = path.length > 1 ? path.replace(/\/+$/, "") : path;
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query ?? {})) {
    if (value !== null && value !== undefined) params.append(key, String(value));
  }
  const search = params.toString();
  return search ? `${base}?${search}` : base;
}

function requestInit(method: Method, body: Body | undefined): RequestInit {
  if (body === undefined) return { method };
  if (body instanceof FormData) return { method, body };
  return { method, body: JSON.stringify(body), headers: { "Content-Type": "application/json" } };
}

async function readJson(response: Response): Promise<unknown> {
  if (response.status === 204) return undefined;
  const text = await response.text();
  if (!text) return undefined;
  try {
    return JSON.parse(text);
  } catch {
    return undefined;
  }
}

function messages(value: unknown): string[] {
  if (Array.isArray(value)) return value.flatMap(messages);
  if (value && typeof value === "object") return Object.values(value).flatMap(messages);
  return value === null || value === undefined ? [] : [localizeServerMessage(String(value), pageLocale())];
}

function text(value: unknown): string | undefined {
  if (typeof value === "string") return localizeServerMessage(value, pageLocale());
  const all = Array.isArray(value) ? messages(value) : [];
  return all.length ? all.join(" ") : undefined;
}

// الرمز للبرنامج لا للقارئ: لا يُترجم.
const codeOf = (value: unknown) => (typeof value === "string" ? value : undefined);

export function toFieldErrors(payload: unknown): FieldErrors {
  if (!payload || typeof payload !== "object" || Array.isArray(payload)) {
    const all = messages(payload);
    return all.length ? { non_field_errors: all } : {};
  }
  const fields: FieldErrors = {};
  for (const [key, value] of Object.entries(payload)) {
    if (key === "detail" || key === "code") continue;
    fields[key] = messages(value);
  }
  return fields;
}

function retryAfter(response: Response): number | null {
  const seconds = Number(response.headers.get("Retry-After"));
  return Number.isFinite(seconds) && seconds >= 0 ? seconds : null;
}

async function errorOf(response: Response): Promise<ApiError> {
  const payload = await readJson(response);
  const body = payload && typeof payload === "object" ? (payload as Record<string, unknown>) : {};
  const { status } = response;
  if (status === 400) return { kind: "validation", status, fields: toFieldErrors(payload), detail: text(body.detail), code: codeOf(body.code) };
  if (status === 401) return { kind: "unauthenticated", status };
  if (status === 403) {
    // سياسة إلزامية جديدة لم يوافق عليها: صفحة السياسات بدل خطأ في كل خدمة
    if (codeOf(body.code) === "policies_pending" && typeof window !== "undefined" && !window.location.pathname.startsWith("/policies")) {
      // طبقة الاتصال خارج أي مكوّن فلا router هنا، والانتقال الكامل مقصود: يبدأ صفحة السياسات من جديد.
      // eslint-disable-next-line @next/next/no-location-assign-relative-destination -- انتقال كامل مقصود خارج React.
      window.location.href = "/policies";
    }
    // كلمة مرور أعطاها المدير: صفحة تغييرها قبل أي خدمة
    if (codeOf(body.code) === "password_change_required" && typeof window !== "undefined" && !window.location.pathname.startsWith("/change-password")) {
      // eslint-disable-next-line @next/next/no-location-assign-relative-destination -- انتقال كامل مقصود خارج React.
      window.location.href = "/change-password";
    }
    return { kind: "forbidden", status, detail: text(body.detail) };
  }
  if (status === 404) return { kind: "not_found", status };
  if (status === 429) return { kind: "throttled", status, retryAfter: retryAfter(response) };
  if (status >= 500) return { kind: "server", status };
  const code = codeOf(body.code);
  return { kind: "http", status, detail: text(body.detail), ...(code ? { code } : {}) };
}

async function send(path: string, init: RequestInit, query?: Query): Promise<Response | ApiError> {
  try {
    const response = await authorizedFetch(apiUrl(path, query), init);
    return response ?? { kind: "unauthenticated", status: null };
  } catch (error) {
    if (error instanceof UnavailableError) return { kind: "unavailable", status: null };
    throw error;
  }
}

export async function request<T>(method: Method, path: string, options: { body?: Body; query?: Query } = {}): Promise<ApiResult<T>> {
  const response = await send(path, requestInit(method, options.body), options.query);
  if (!(response instanceof Response)) return { ok: false, error: response };
  if (!response.ok) return { ok: false, error: await errorOf(response) };
  return { ok: true, status: response.status, data: (await readJson(response)) as T };
}

export const api = {
  get: <T>(path: string, query?: Query) => request<T>("GET", path, { query }),
  post: <T>(path: string, body?: Body) => request<T>("POST", path, { body }),
  patch: <T>(path: string, body: Body) => request<T>("PATCH", path, { body }),
  put: <T>(path: string, body: Body) => request<T>("PUT", path, { body }),
  delete: <T = undefined>(path: string) => request<T>("DELETE", path),
  page: <T>(path: string, query?: Query) => request<Paginated<T>>("GET", path, { query }),
};

export function isPaginated<T>(value: unknown): value is Paginated<T> {
  return (
    !!value &&
    typeof value === "object" &&
    typeof (value as Paginated<T>).count === "number" &&
    Array.isArray((value as Paginated<T>).results)
  );
}

function filenameOf(disposition: string | null): string | null {
  if (!disposition) return null;
  const encoded = /filename\*\s*=\s*(?:UTF-8'')?([^;]+)/i.exec(disposition);
  if (encoded) {
    try {
      return decodeURIComponent(encoded[1].trim().replace(/^"|"$/g, ""));
    } catch {
    }
  }
  const plain = /filename\s*=\s*"?([^";]+)"?/i.exec(disposition);
  return plain ? plain[1].trim() : null;
}

export async function download(path: string, query?: Query): Promise<ApiResult<Download>> {
  const response = await send(path, { method: "GET" }, query);
  if (!(response instanceof Response)) return { ok: false, error: response };
  if (!response.ok) return { ok: false, error: await errorOf(response) };
  return {
    ok: true,
    status: response.status,
    data: {
      blob: await response.blob(),
      filename: filenameOf(response.headers.get("Content-Disposition")),
      contentType: response.headers.get("Content-Type"),
    },
  };
}


// --- رفع ملف مع نسبة التقدّم (XHR يعطي تقدّم الإرسال، fetch لا يعطيه). عند انتهاء الجلسة يُعاد الطلب بالمسار العادي فيتجدّد الرمز. ---
export function uploadWithProgress<T>(method: "POST" | "PATCH", path: string, form: FormData, onProgress: (percent: number) => void): Promise<ApiResult<T>> {
  const token = currentAccessToken();
  if (!token || typeof XMLHttpRequest === "undefined") return request<T>(method, path, { body: form });
  return new Promise((resolve) => {
    const xhr = new XMLHttpRequest();
    xhr.open(method, apiUrl(path));
    xhr.setRequestHeader("Authorization", `Bearer ${token}`);
    xhr.upload.onprogress = (event) => { if (event.lengthComputable) onProgress(Math.round((100 * event.loaded) / event.total)); };
    xhr.onerror = () => resolve({ ok: false, error: { kind: "unavailable", status: null } });
    xhr.onload = async () => {
      if (xhr.status === 401) return resolve(await request<T>(method, path, { body: form }));
      const response = new Response(xhr.status === 204 ? null : xhr.responseText, { status: xhr.status });
      if (!response.ok) return resolve({ ok: false, error: await errorOf(response) });
      onProgress(100);
      resolve({ ok: true, status: xhr.status, data: (await readJson(response)) as T });
    };
    xhr.send(form);
  });
}
