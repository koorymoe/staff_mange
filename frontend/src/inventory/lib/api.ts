// اتصال صفحات المخزن بالخادم عبر جلسة الأسباط (JWT). الأسماء نفسها التي تستعملها الصفحات،
// والتنفيذ فوق authorizedFetch: يضيف رمز الدخول ويجدّده، ولا كوكي ولا CSRF.

import { authorizedFetch } from "@/lib/auth";
import { localizeServerMessage } from "@/lib/server-messages";

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}

type Params = Record<string, string | number | undefined | null>;

export function apiUrl(path: string, params: Params = {}): string {
  const clean = path.replace(/^\/+|\/+$/g, "");
  const query = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== null && value !== "") query.set(key, String(value));
  }
  const suffix = query.toString();
  return `/api/${clean}${suffix ? `?${suffix}` : ""}`;
}

/** أخطاء الحقول كما أرسلها الخادم، أسطرًا مقروءة: «الكمية: يجب ...». */
export function errorLines(body: unknown, labels: Record<string, string> = {}): string[] {
  // واجهة المخزن عربية: رسالة خادم إنگليزية تُترجم أو تُعطى سطرًا عربيًا عامًا.
  if (typeof body === "string") return [localizeServerMessage(body, "ar")];
  if (Array.isArray(body)) return body.flatMap((part) => errorLines(part, labels));
  if (body && typeof body === "object") {
    return Object.entries(body).flatMap(([key, value]) => {
      const lines = errorLines(value, labels);
      if (key === "detail" || key === "non_field_errors") return lines;
      const label = labels[key] ?? (/^\d+$/.test(key) ? `السطر ${Number(key) + 1}` : key);
      return lines.map((line) => `${label}: ${line}`);
    });
  }
  return [];
}

export class ApiWriteError extends ApiError {
  constructor(
    status: number,
    public body: unknown,
  ) {
    super(status, errorLines(body).join("\n"));
  }
}

async function send(url: string, init: RequestInit): Promise<Response> {
  let response: Response | null;
  try {
    response = await authorizedFetch(url, { ...init, headers: { Accept: "application/json", ...init.headers } });
  } catch {
    throw new ApiError(0, "تعذّر الاتصال بالخادم.");
  }
  if (!response) throw new ApiError(401, "authentication required");
  return response;
}

async function body(response: Response): Promise<unknown> {
  if (response.status === 204) return undefined;
  try {
    return await response.json();
  } catch {
    return response.statusText;
  }
}

export async function apiGet<T>(path: string, params?: Params): Promise<T> {
  const response = await send(apiUrl(path, params), {});
  const data = await body(response);
  if (!response.ok) {
    const detail = data && typeof data === "object" && "detail" in data ? String((data as { detail: unknown }).detail) : JSON.stringify(data);
    throw new ApiError(response.status, detail);
  }
  return data as T;
}

export async function apiSend<T>(method: "POST" | "PATCH" | "DELETE", path: string, payload?: unknown): Promise<T> {
  const response = await send(apiUrl(path), {
    method,
    headers: { "Content-Type": "application/json" },
    body: payload === undefined ? undefined : JSON.stringify(payload),
  });
  const data = await body(response);
  if (!response.ok) throw new ApiWriteError(response.status, data);
  return data as T;
}

/** رفع ملف (multipart)؛ المتصفح يضع حدود الأجزاء بنفسه. */
export async function apiUpload<T>(path: string, form: FormData): Promise<T> {
  const response = await send(apiUrl(path), { method: "POST", body: form });
  const data = await body(response);
  if (!response.ok) throw new ApiWriteError(response.status, data);
  return data as T;
}

/** يفتح ملفًا محميًا (مرفق) في نافذة جديدة: يُجلب برمز الدخول ثم يُعرض من الذاكرة. */
export async function openFile(path: string): Promise<void> {
  const opened = window.open("", "_blank");
  const response = await send(apiUrl(path), { headers: { Accept: "*/*" } });
  if (!response.ok) {
    opened?.close();
    throw new ApiError(response.status, "تعذّر فتح الملف.");
  }
  const url = URL.createObjectURL(await response.blob());
  if (opened) opened.location.href = url;
  else window.location.href = url;
  setTimeout(() => URL.revokeObjectURL(url), 60_000);
}
