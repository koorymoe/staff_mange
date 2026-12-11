import { useCallback, useEffect, useState } from 'react'
import { apiRequest } from '../api'

// أدوات مركز القيادة غير المكونات (طلبات، أخطاء، تحميل، إشعار، سؤال) — مفصولة عن kit.tsx لقاعدة fast-refresh.
// ⚠️ كل الطلبات تروح لـ/api/command/… — توكن المركز ما يشتغل على غيرها (السيرفر يرفض).

export type Tone = 'ok' | 'warn' | 'danger' | 'info'

const CMD = '/command'
export const api = <T,>(path: string) => apiRequest<T>(CMD + path)
export const post = <T,>(path: string, body?: unknown) => apiRequest<T>(CMD + path, { method: 'POST', body: JSON.stringify(body ?? {}) })
export const put = <T,>(path: string, body?: unknown) => apiRequest<T>(CMD + path, { method: 'PUT', body: JSON.stringify(body ?? {}) })
export const errMsg = (e: unknown) => (e instanceof Error ? e.message : 'تعذر')

// الإشعار والسؤال يطلعون بثيم المركز (مو نوافذ نظام الشركة البيضا) — المضيف بـkit.tsx.
export const TOAST_EVT = 'cmd-toast'
export const ASK_EVT = 'cmd-ask'
export const toast = (m: string, bad = false) => window.dispatchEvent(new CustomEvent(TOAST_EVT, { detail: { m, bad } }))
export type AskReq = { message: string; initial: string; multiline: boolean; resolve: (v: string | null) => void }
/** سؤال نصي بنافذة المركز — يرجّع null إذا أُلغي. (بديل window.prompt الممنوع) */
export const askText = (message: string, initial = '', opts: { multiline?: boolean } = {}) =>
  new Promise<string | null>((resolve) => {
    window.dispatchEvent(new CustomEvent<AskReq>(ASK_EVT, { detail: { message, initial, multiline: !!opts.multiline, resolve } }))
  })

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
export const fmtDate = (s: string | null | undefined) => (s ? s.slice(0, 10).split('-').reverse().join('/') : '—')
/** المبلغ بالدينار بفواصل. الفراغ (null) = «—» مو صفر. */
export const money = (v: number | null | undefined, unit = true) => (v == null || !Number.isFinite(v) ? '—' : Math.round(v).toLocaleString('en-US') + (unit ? ' د.ع' : ''))
/** مبلغ مختصر للبطاقات: 1.25 م / 830 ألف */
export const short = (v: number | null | undefined) => {
  if (v == null || !Number.isFinite(v)) return '—'
  const a = Math.abs(v)
  if (a >= 1e9) return (v / 1e9).toFixed(2).replace(/\.?0+$/, '') + ' مليار'
  if (a >= 1e6) return (v / 1e6).toFixed(1).replace(/\.0$/, '') + ' م'
  if (a >= 1e3) return Math.round(v / 1e3) + ' ألف'
  return String(Math.round(v))
}
export const pct = (v: number | null | undefined, digits = 0) => (v == null || !Number.isFinite(v) ? '—' : (v * 100).toFixed(digits) + '%')
export const today = () => new Date(Date.now() + 3 * 3600_000).toISOString().slice(0, 10)
