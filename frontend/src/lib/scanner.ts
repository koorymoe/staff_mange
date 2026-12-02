// عميل خدمة المسح المحلية (asbat-scanner على 127.0.0.1). لا يتصل بالخادم: الرفع يمر بـ archiveApi بجلسة المستخدم.
// رمز الاقتران يُحفظ في localStorage لهذا المصدر فقط، ويُرسل في ترويسة X-Scanner-Token (لا في الرابط).

export const SCANNER_URL = (process.env.NEXT_PUBLIC_SCANNER_URL ?? "http://127.0.0.1:47115").replace(/\/$/, "");
const TOKEN_KEY = "asbat.scanner.token";
const SESSION_KEY = "asbat.scanner.session.";

export type ScannerError =
  | "UNAVAILABLE" | "NOT_PAIRED" | "ORIGIN_NOT_ALLOWED" | "PAIRING_REFUSED" | "NO_DEVICE" | "UNSUPPORTED" | "BUSY"
  | "PAPER_JAM" | "NO_PAPER" | "OFFLINE" | "SCAN_FAILED" | "SESSION_NOT_FOUND" | "BAD_REQUEST" | "INTERNAL";
export type Device = { id: string; name: string; connector: string; manufacturer: string };
export type Capabilities = { resolutions: number[]; colors: string[]; papers: string[]; flatbed: boolean; adf: boolean; duplex: boolean };
export type ScanSettings = { dpi: number; color: string; paper: string; source: "flatbed" | "adf"; duplex: boolean };
export type Page = { id: string; rotation: 0 | 90 | 180 | 270 };
export type Session = { id: string; device: string; model: string; settings: ScanSettings; pages: Page[] };
export type Result<T> = { ok: true; data: T } | { ok: false; error: ScannerError; session?: Session };

function read(key: string) {
  try {
    return window.localStorage.getItem(key);
  } catch {
    return null;
  }
}

function write(key: string, value: string | null) {
  try {
    if (value === null) window.localStorage.removeItem(key);
    else window.localStorage.setItem(key, value);
  } catch {
    // التخزين غير متاح (نافذة خاصة): الاقتران يُطلب مرة أخرى.
  }
}

async function call<T>(method: string, path: string, body?: unknown, as: "json" | "blob" = "json"): Promise<Result<T>> {
  const headers: Record<string, string> = {};
  const token = read(TOKEN_KEY);
  if (token) headers["X-Scanner-Token"] = token;
  if (body !== undefined) headers["Content-Type"] = "application/json";
  let response: Response;
  try {
    response = await fetch(`${SCANNER_URL}${path}`, {
      method, headers, body: body === undefined ? undefined : JSON.stringify(body), cache: "no-store", credentials: "omit", mode: "cors",
      // Chrome: طلب صريح للوصول إلى شبكة محلية (Private/Local Network Access).
      ...({ targetAddressSpace: "loopback" } as RequestInit),
    });
  } catch {
    return { ok: false, error: "UNAVAILABLE" };
  }
  if (!response.ok) {
    let data: { error?: ScannerError; session?: Session } = {};
    try {
      data = await response.json();
    } catch {
      // ردّ بلا JSON
    }
    if (data.error === "NOT_PAIRED") write(TOKEN_KEY, null);
    return { ok: false, error: data.error ?? "INTERNAL", session: data.session };
  }
  return { ok: true, data: (as === "blob" ? await response.blob() : await response.json()) as T };
}

export const scanner = {
  status: () => call<{ service: string; version: string; paired: boolean; connectors: string[] }>("GET", "/v1/status"),
  async pair(code: string) {
    const result = await call<{ token: string }>("POST", "/v1/pair", { code: code.trim() });
    if (result.ok) write(TOKEN_KEY, result.data.token);
    return result;
  },
  unpair: () => write(TOKEN_KEY, null),
  devices: () => call<{ devices: Device[] }>("GET", "/v1/devices"),
  capabilities: (device: string) => call<Capabilities>("GET", `/v1/devices/${encodeURIComponent(device)}/capabilities`),
  open: (device: string, settings: ScanSettings) => call<Session>("POST", "/v1/sessions", { device, settings }),
  session: (id: string) => call<Session>("GET", `/v1/sessions/${id}`),
  scan: (id: string, replace?: string) => call<Session>("POST", `/v1/sessions/${id}/scan`, replace ? { replace } : {}),
  page: (id: string, page: string) => call<Blob>("GET", `/v1/sessions/${id}/pages/${page}`, undefined, "blob"),
  arrange: (id: string, change: { order?: string[]; rotate?: Record<string, number> }) => call<Session>("PATCH", `/v1/sessions/${id}`, change),
  remove: (id: string, page: string) => call<Session>("DELETE", `/v1/sessions/${id}/pages/${page}`),
  pdf: (id: string) => call<Blob>("POST", `/v1/sessions/${id}/pdf`, undefined, "blob"),
  discard: (id: string) => call<{ discarded: boolean }>("DELETE", `/v1/sessions/${id}`),
};

/** الجلسة المفتوحة لكتاب معيّن، لاستئنافها بعد انقطاع أو إعادة تحميل الصفحة. */
export const resumable = {
  get: (key: number | string) => read(`${SESSION_KEY}${key}`),
  set: (key: number | string, id: string | null) => write(`${SESSION_KEY}${key}`, id),
};

/** تفاصيل المصدر التي تُرسل مع الرفع؛ الخادم يقبل هذه المفاتيح فقط. */
export function scanDetails(session: Session, pages: number) {
  const connector = session.device.split(":", 1)[0];
  return {
    connector, pages, dpi: session.settings.dpi, color: session.settings.color, paper: session.settings.paper,
    duplex: session.settings.duplex, adf: session.settings.source === "adf", session: session.id.slice(0, 64),
    ...(session.model ? { model: session.model.replace(/[^\w .()/+-]/gu, "").slice(0, 80) } : {}),
  };
}
