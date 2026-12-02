import type { AvailableLoginRole } from "./user-types";

const TOKENS_KEY = "asbat.tokens";

type Tokens = { access: string; refresh: string };
type Session = { tokens: Tokens; storage: Storage };

export type LoginResult = { ok: true } | { ok: false; reason: "invalid" | "unavailable" };

export type CurrentUser = {
  id: number;
  username: string;
  email: string;
  display_name: string;
  user_types: { code: string; name: string }[];
  date_joined: string;
  last_login: string | null;
  has_pending_policies: boolean;
  must_change_password?: boolean;
  permissions?: string[];
  is_superuser?: boolean;
};

export type CurrentUserResult =
  | { status: "ok"; user: CurrentUser }
  | { status: "unauthenticated" }
  | { status: "unavailable" };

export class UnavailableError extends Error {}

export function currentAccessToken(): string | null {
  return readSession()?.tokens.access ?? null;
}

function readSession(): Session | null {
  for (const storage of [localStorage, sessionStorage]) {
    try {
      const raw = storage.getItem(TOKENS_KEY);
      if (raw) return { tokens: JSON.parse(raw) as Tokens, storage };
    } catch {
      storage.removeItem(TOKENS_KEY);
    }
  }
  return null;
}

function saveSession(tokens: Tokens, storage: Storage) {
  clearSession();
  storage.setItem(TOKENS_KEY, JSON.stringify(tokens));
}

export function clearSession() {
  localStorage.removeItem(TOKENS_KEY);
  sessionStorage.removeItem(TOKENS_KEY);
}

export function signOut() {
  const session = readSession();
  clearSession();
  if (!session) return;
  fetch("/api/auth/logout", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ refresh: session.tokens.refresh }),
    keepalive: true,
  }).catch(() => undefined);
}

async function post(url: string, body: unknown): Promise<Response> {
  try {
    return await fetch(url, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
  } catch {
    throw new UnavailableError();
  }
}

export type LoginCredentials = { role: AvailableLoginRole; identifier: string };

function loginBody(credentials: LoginCredentials, password: string) {
  return { login_method: "identifier", user_type: credentials.role, identifier: credentials.identifier, password };
}

export async function login(credentials: LoginCredentials, password: string, remember: boolean): Promise<LoginResult> {
  let response: Response;
  try {
    response = await post("/api/auth/token", loginBody(credentials, password));
  } catch {
    return { ok: false, reason: "unavailable" };
  }

  if (response.status === 400 || response.status === 401) return { ok: false, reason: "invalid" };
  if (!response.ok) return { ok: false, reason: "unavailable" };

  saveSession(await response.json(), remember ? localStorage : sessionStorage);
  return { ok: true };
}

export type CodeChannel = "email" | "phone";

const codeUrls: Record<CodeChannel, string> = { email: "/api/auth/email-code", phone: "/api/auth/phone-code" };

export type EmailCodeRequestResult =
  | { ok: true; expiresIn: number; resendIn: number }
  | { ok: false; reason: "invalid" | "throttled" | "unavailable" };

export async function requestLoginCode(channel: CodeChannel, to: string): Promise<EmailCodeRequestResult> {
  let response: Response;
  try {
    response = await post(codeUrls[channel], { [channel]: to });
  } catch {
    return { ok: false, reason: "unavailable" };
  }
  if (response.status === 400) return { ok: false, reason: "invalid" };
  if (response.status === 429) return { ok: false, reason: "throttled" };
  if (!response.ok) return { ok: false, reason: "unavailable" };

  const data = (await response.json()) as { expires_in: number; resend_in: number };
  return { ok: true, expiresIn: data.expires_in, resendIn: data.resend_in };
}

const emailCodeErrors = ["invalid_code", "too_many_attempts", "code_expired"] as const;
export type EmailCodeError = (typeof emailCodeErrors)[number];

export type EmailCodeLoginResult = { ok: true } | { ok: false; reason: EmailCodeError | "throttled" | "unavailable" };

export async function loginWithCode(
  channel: CodeChannel,
  to: string,
  code: string,
  remember: boolean,
): Promise<EmailCodeLoginResult> {
  let response: Response;
  try {
    response = await post(`${codeUrls[channel]}/verify`, { [channel]: to, code });
  } catch {
    return { ok: false, reason: "unavailable" };
  }

  if (response.status === 400) return { ok: false, reason: "invalid_code" };
  if (response.status === 401) {
    const { code: reason } = (await response.json()) as { code?: EmailCodeError };
    return { ok: false, reason: reason && emailCodeErrors.includes(reason) ? reason : "code_expired" };
  }
  if (response.status === 429) return { ok: false, reason: "throttled" };
  if (!response.ok) return { ok: false, reason: "unavailable" };

  saveSession(await response.json(), remember ? localStorage : sessionStorage);
  return { ok: true };
}

let refreshing: Promise<boolean> | null = null;

function refreshAccessToken(session: Session): Promise<boolean> {
  refreshing ??= (async () => {
    const response = await post("/api/auth/token/refresh", { refresh: session.tokens.refresh });
    if (response.status === 400 || response.status === 401) {
      // كل تجديد يُبطل الـ refresh القديم؛ إن جدّد تبويب آخر قبلنا فالرمز الجديد محفوظ وما زالت الجلسة قائمة
      const latest = readSession();
      if (latest && latest.tokens.refresh !== session.tokens.refresh) return true;
      clearSession();
      return false;
    }
    if (!response.ok) throw new UnavailableError();

    const { access, refresh } = (await response.json()) as Partial<Tokens>;
    saveSession({ access: access!, refresh: refresh ?? session.tokens.refresh }, session.storage);
    return true;
  })().finally(() => {
    refreshing = null;
  });
  return refreshing;
}

export async function authorizedFetch(url: string, init: RequestInit = {}): Promise<Response | null> {
  const send = async (access: string) => {
    try {
      return await fetch(url, { ...init, headers: { ...init.headers, Authorization: `Bearer ${access}` } });
    } catch {
      throw new UnavailableError();
    }
  };

  const session = readSession();
  if (!session) return null;

  const response = await send(session.tokens.access);
  if (response.status !== 401) return response;
  if (!(await refreshAccessToken(session))) return null;

  const renewed = readSession();
  if (!renewed) return null;
  const retried = await send(renewed.tokens.access);
  // رُفض حتى بعد التجديد (مثلاً رمز صدر قبل ربط الرموز بكلمة المرور): الجلسة منتهية، فيُعاد إلى الدخول بدل «تعذّر الاتصال»
  if (retried.status === 401) {
    clearSession();
    return null;
  }
  return retried;
}

export async function fetchCurrentUser(): Promise<CurrentUserResult> {
  try {
    const response = await authorizedFetch("/api/auth/me");
    if (!response) return { status: "unauthenticated" };
    if (!response.ok) return { status: "unavailable" };
    return { status: "ok", user: await response.json() };
  } catch {
    return { status: "unavailable" };
  }
}

export type PendingPolicy = { id: number; code: string; title: string; version: number; content: string };

export type PendingPoliciesResult =
  | { status: "ok"; policies: PendingPolicy[] }
  | { status: "unauthenticated" }
  | { status: "unavailable" };

export async function fetchPendingPolicies(): Promise<PendingPoliciesResult> {
  try {
    const response = await authorizedFetch("/api/auth/policies");
    if (!response) return { status: "unauthenticated" };
    if (!response.ok) return { status: "unavailable" };
    return { status: "ok", policies: await response.json() };
  } catch {
    return { status: "unavailable" };
  }
}

// السياسات النافذة للقراءة، مع تاريخ موافقتي على كل وحدة (null = لم أوافق بعد)
export type MyPolicy = PendingPolicy & { accepted_at: string | null };

export async function fetchMyPolicies(): Promise<MyPolicy[] | null> {
  try {
    const response = await authorizedFetch("/api/auth/policies/mine");
    if (!response?.ok) return null;
    return await response.json();
  } catch {
    return null;
  }
}

export type AcceptPoliciesResult =
  | { status: "ok"; hasPendingPolicies: boolean }
  | { status: "rejected" }
  | { status: "unauthenticated" }
  | { status: "unavailable" };

export async function acceptPolicies(ids: number[]): Promise<AcceptPoliciesResult> {
  try {
    const response = await authorizedFetch("/api/auth/policies/accept", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ policies: ids }),
    });
    if (!response) return { status: "unauthenticated" };
    if (response.status === 400) return { status: "rejected" };
    if (!response.ok) return { status: "unavailable" };
    const { has_pending_policies } = (await response.json()) as { has_pending_policies: boolean };
    return { status: "ok", hasPendingPolicies: has_pending_policies };
  } catch {
    return { status: "unavailable" };
  }
}

export type ChangePasswordResult =
  | { status: "ok" }
  | { status: "invalid"; fields: Record<string, string[]> }
  | { status: "unauthenticated" }
  | { status: "unavailable" };

/** الموظف يغيّر كلمة مروره بنفسه؛ الخادم يعيد رموزاً جديدة (القديمة تسقط مع كلمة المرور السابقة). */
export async function changeOwnPassword(currentPassword: string, newPassword: string): Promise<ChangePasswordResult> {
  const session = readSession();
  let response: Response | null;
  try {
    response = await authorizedFetch("/api/auth/password", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ current_password: currentPassword, new_password: newPassword }),
    });
  } catch {
    return { status: "unavailable" };
  }
  if (response === null) return { status: "unauthenticated" };
  if (response.status === 400) return { status: "invalid", fields: (await response.json().catch(() => ({}))) as Record<string, string[]> };
  if (!response.ok) return { status: "unavailable" };
  saveSession((await response.json()) as Tokens, session?.storage ?? sessionStorage);
  return { status: "ok" };
}
