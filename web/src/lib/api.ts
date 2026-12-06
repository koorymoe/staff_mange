// الاتصال الوحيد بالسيرفر. الكوكي HttpOnly ينرسل تلقائياً، وX-Requested-With
// لازم ويا أي طلب كتابة (حماية CSRF بالسيرفر).
export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

type Opts = { method?: 'GET' | 'POST' | 'PUT'; body?: unknown }

// SESSION_EXPIRED الجلسة خلصت بالسيرفر (401 من أي طلب غير الدخول) — App يرجع لشاشة الدخول
// والمسودات والطوابير المحلية تبقى (L21).
export const SESSION_EXPIRED = 'alamani:session-expired'

function expired(status: number, path: string) {
  if (status === 401 && !path.startsWith('/auth/')) window.dispatchEvent(new Event(SESSION_EXPIRED))
}

export async function api<T>(path: string, opts: Opts = {}): Promise<T> {
  const res = await fetch('/api/v1' + path, {
    method: opts.method ?? 'GET',
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json', 'X-Requested-With': 'alamani-web' },
    body: opts.body === undefined ? undefined : JSON.stringify(opts.body),
  })
  const text = await res.text()
  let data: unknown
  try {
    data = text ? JSON.parse(text) : null
  } catch {
    data = null
  }
  if (!res.ok) {
    expired(res.status, path)
    const msg = (data as { error?: string } | null)?.error ?? 'صار خطأ (' + res.status + ')'
    throw new ApiError(res.status, msg)
  }
  return data as T
}

export const post = <T>(path: string, body: unknown = {}) => api<T>(path, { method: 'POST', body })

// upload رفع ملف (FormData) — نفس الكوكي وحماية CSRF ورسائل الخطأ.
export async function upload<T>(path: string, form: FormData): Promise<T> {
  const res = await fetch('/api/v1' + path, { method: 'POST', credentials: 'same-origin', headers: { 'X-Requested-With': 'alamani-web' }, body: form })
  const data = await res.json().catch(() => null)
  expired(res.status, path)
  if (!res.ok) throw new ApiError(res.status, (data as { error?: string } | null)?.error ?? 'صار خطأ (' + res.status + ')')
  return data as T
}
export const put = <T>(path: string, body: unknown) => api<T>(path, { method: 'PUT', body })

// apiBlob ملف (صورة…) — null إذا الجواب 204 (ماكو).
export async function apiBlob(path: string): Promise<Blob | null> {
  const res = await fetch('/api/v1' + path, { credentials: 'same-origin', headers: { 'X-Requested-With': 'alamani-web' } })
  if (res.status === 204) return null
  expired(res.status, path)
  if (!res.ok) throw new ApiError(res.status, 'صار خطأ (' + res.status + ')')
  return res.blob()
}

export function errMsg(e: unknown): string {
  return e instanceof Error ? e.message : 'صار خطأ'
}
