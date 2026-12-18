import { useEffect, useState } from 'react'
import { API_URL, apiRequest } from './api'

// ═══ 📸 تنبيهات ماتركس للميدان (ع 12-16) ═══
// «اريد صلاحيه انطيها لموظف… لازم ماتركس يدز اشعارات صوتيه واشعارات بارزة… يبلغ الموظف المعني
// انو هذا الكادر حاليا طالع يشتغل… الان هوه بالموقع اطلب منهم صور». والحجوزات الكبيرة (كلية،
// جامعة، مؤسسة، شركة، سوق) تنفرز وينبّه عليها. كل المسارات بصلاحية site_photo_alerts.

export const SITE_ALERTS_PERM = 'site_photo_alerts'

export type SiteCrew = { id: string; name: string; phone: string | null; isLeader: boolean }

export type SiteAlert = {
  id: string
  bookingId: string
  kind: 'ON_SITE' | 'BIG_CLIENT'
  day: string
  signalAt: string | null
  crew: string | null
  leaderId: string | null
  keyword: string | null
  createdAt: string
  handledAt: string | null
  handledByName: string | null
  handledNote: string | null
  code: string
  customer: string | null
  address: string | null
  scheduledAt: string | null
  status: string
  leaderName: string | null
  leaderPhone: string | null
  photosToday: number
  photosTotal: number
  lastPhotoAt: string | null
  crewContacts: SiteCrew[]
  /** شنو طالعين يشتغلون (ع 12-18): «كاميرات مراقبة، شبكات · 8 أجهزة» — الفارغ = الحجز بلا خدمة */
  service: string
  bookingType: string
  deviceCount: number | null
}

export type BigBooking = {
  id: string; code: string; customer: string; status: string; scheduledAt: string | null
  createdAt: string; address: string | null; onSiteToday: boolean; keyword: string
}

export type SitePhoto = { id: string; phase: 'BEFORE' | 'AFTER'; createdAt: string }

export const siteAlertsApi = {
  list: (day?: string) => apiRequest<SiteAlert[]>(`/site-alerts${day ? `?day=${encodeURIComponent(day)}` : ''}`),
  live: () => apiRequest<SiteAlert[]>('/site-alerts/live'),
  handled: (id: string, note?: string) =>
    apiRequest<{ ok: boolean }>(`/site-alerts/${id}/handled`, { method: 'POST', body: JSON.stringify({ note: note ?? '' }) }),
  bigBookings: (scope: 'active' | 'recent') =>
    apiRequest<{ bookings: BigBooking[]; keywords: string[] }>(`/site-alerts/big-bookings?scope=${scope}`),
  keywords: () => apiRequest<{ keywords: string[] }>('/site-alerts/keywords'),
  setKeywords: (keywords: string[]) =>
    apiRequest<{ keywords: string[] }>('/site-alerts/keywords', { method: 'PUT', body: JSON.stringify({ keywords }) }),
  photos: (bookingId: string) => apiRequest<SitePhoto[]>(`/site-alerts/bookings/${bookingId}/photos`),
  /** الصورة نفسها تحتاج توكن، و<img> ما يرسله — نجيبها blob ونعرض رابطها المحلي */
  photoUrl: async (bookingId: string, photoId: string): Promise<string> => {
    const token = localStorage.getItem('authToken')
    const res = await fetch(`${API_URL}/site-alerts/bookings/${bookingId}/photos/${photoId}/file`, {
      headers: token ? { Authorization: `Bearer ${token}` } : {},
    })
    if (!res.ok) throw new Error('تعذر فتح الصورة')
    return URL.createObjectURL(await res.blob())
  },
}

/** رقم عراقي لرابط واتساب: 0770… ← 964770… */
export function waNumber(phone: string): string {
  const d = phone.replace(/\D/g, '')
  if (d.startsWith('964')) return d
  if (d.startsWith('0')) return `964${d.slice(1)}`
  return d
}

/** نص رسالة الواتساب الجاهزة للكادر */
export function photoRequestText(a: Pick<SiteAlert, 'code'>): string {
  return `هلا بيكم، ممكن تدزولي صور الشغل مال الحجز ${a.code} (قبل وأثناء الشغل)؟ تسلمون 🙏`
}

export const timeOf = (iso: string | null) =>
  iso ? new Date(iso).toLocaleTimeString('ar-IQ', { hour: 'numeric', minute: '2-digit', timeZone: 'Asia/Baghdad' }) : ''

// ═══ فرز الحجوزات الكبيرة بالواجهة — نفس model.MatchBigClient بالخادم حرف بحرف ═══

/** يوحّد الكتابة: «جامعه» = «جامعة»، «موسسة» = «مؤسسة»، «الكلية» = «كلية» */
export function normalizeArabicName(s: string): string {
  let out = ''
  for (const ch of s.trim()) {
    if (ch === 'ـ' || /\p{Mn}/u.test(ch)) continue
    let c = ch
    if ('أإآٱ'.includes(c)) c = 'ا'
    else if (c === 'ة') c = 'ه'
    else if (c === 'ى' || c === 'ئ') c = 'ي'
    else if (c === 'ؤ') c = 'و'
    else if (/\s/u.test(c) || '-_/،,.()'.includes(c)) c = ' '
    out += c.toLowerCase()
  }
  out = out.split(/\s+/).filter(Boolean).join(' ')
  const runes = [...out]
  if (out.startsWith('ال') && runes.length > 4) out = runes.slice(2).join('')
  return out
}

/** الكلمة الي يبدي بيها الاسم (كلمة كاملة)، أو '' إذا زبون عادي */
export function matchBigClient(name: string | null | undefined, keywords: string[]): string {
  const n = normalizeArabicName(name ?? '')
  if (!n) return ''
  let best = ''
  let bestLen = 0
  for (const k of keywords) {
    const nk = normalizeArabicName(k)
    if (!nk) continue
    if (n === nk || n.startsWith(`${nk} `)) {
      const l = [...nk].length
      if (l > bestLen) { best = k.trim(); bestLen = l }
    }
  }
  return best
}

// كلمات الفرز تنجاب مرة وحدة للجلسة (علامة «🏢 جهة كبيرة» بقوائم الحجوزات)
let kwCache: Promise<string[]> | null = null
export function resetBigClientKeywords() { kwCache = null }

/** enabled = عنده الصلاحية أو مدير/مالك — غيرهم ما ينادي المسار أصلاً (حتى ما تنحسب مخالفة) */
export function useBigClientKeywords(enabled: boolean): string[] {
  const [kws, setKws] = useState<string[]>([])
  useEffect(() => {
    if (!enabled) return
    let alive = true
    if (!kwCache) {
      kwCache = siteAlertsApi.keywords().then((r) => r.keywords).catch(() => { kwCache = null; return [] })
    }
    void kwCache.then((k) => { if (alive) setKws(k) })
    return () => { alive = false }
  }, [enabled])
  return kws
}
