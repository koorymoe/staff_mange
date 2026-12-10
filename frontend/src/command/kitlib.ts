import { useCallback, useEffect, useState } from 'react'
import { apiRequest } from '../api'
import { notify } from '../ui/notify'

// أدوات مركز المشاريع غير المكونات (طلبات، أخطاء، تحميل) — مفصولة عن kit.tsx لقاعدة fast-refresh

export type Tone = 'ok' | 'warn' | 'danger' | 'info'

export const api = <T,>(path: string) => apiRequest<T>(path)
export const post = <T,>(path: string, body?: unknown) => apiRequest<T>(path, { method: 'POST', body: JSON.stringify(body ?? {}) })
export const put = <T,>(path: string, body?: unknown) => apiRequest<T>(path, { method: 'PUT', body: JSON.stringify(body ?? {}) })
export const errMsg = (e: unknown) => (e instanceof Error ? e.message : 'تعذر')
export const toast = (m: string, bad = false) => notify(m, bad ? 'error' : 'success')

export function useLoad<T>(fn: () => Promise<T>, deps: unknown[]) {
  const [tick, setTick] = useState(0)
  const key = JSON.stringify([...deps, tick])
  // الحالة تحفظ مفتاح آخر تحميل خلص — «دا يحمّل» = المفتاح الحالي بعده ما خلص (بلا setState داخل الـeffect)
  const [res, setRes] = useState<{ key: string; data: T | null; error: string | null }>({ key: '', data: null, error: null })
  useEffect(() => {
    let alive = true
    fn().then((d) => { if (alive) setRes({ key, data: d, error: null }) })
      .catch((e) => { if (alive) setRes((r) => ({ key, data: r.data, error: errMsg(e) })) })
    return () => { alive = false }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key])
  const reload = useCallback(() => setTick((n) => n + 1), [])
  return { data: res.data, error: res.error, loading: res.key !== key, reload }
}

export const fmtDateTime = (s: string) => new Date(s).toLocaleString('en-GB', { timeZone: 'Asia/Baghdad', day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit' })
