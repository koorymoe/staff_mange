import { api, stageCtx, type Booking } from '../api'
import { swallow } from './swallow'

// ═══ مراحل الحجز بلا نت — قرار (ع) 10-14 ═══
//
// الليدر يدوس «استلام / المواد / انطلاق / وصلنا / بدأنا / تم الإنجاز» حتى لو ماكو نت عند الزبون:
// الضغطة تنحفظ بالموبايل **بوقتها الحقيقي وموقعها** (GPS ما يحتاج نت)،
// وترسل وحدها من يرجع النت. السيرفر يصحّح وقت المرحلة لوقت الضغطة.
// فـ«ماعندي نت» ما يصير عذر للتسجيل بالشركة آخر اليوم.

export type Stage = 'ACCEPTED' | 'MATERIALS' | 'DEPARTED' | 'ARRIVED' | 'STARTED' | 'COMPLETED'

interface QueuedStage {
  id: string
  /** (11-07) صاحب الضغطة — موبايل مشترك: ما ننرسلها بجلسة موظف ثاني */
  employeeId?: string
  bookingId: string
  code: string
  stage: Stage
  pressedAt: string
  lat?: number
  lng?: number
  accuracy?: number
  payload?: { missingToolIds?: string[]; completionNotes?: string; amountCollected?: number; advancePaid?: number }
}

const KEY = 'amani_stage_queue_v1'
const CACHE = 'amani_my_tasks_cache_v1'

function read(): QueuedStage[] {
  try { return JSON.parse(localStorage.getItem(KEY) || '[]') as QueuedStage[] } catch { return [] }
}
function write(q: QueuedStage[]) {
  try { localStorage.setItem(KEY, JSON.stringify(q)) } catch { /* ممتلئ/خاص */ }
  window.dispatchEvent(new Event('stage-queue'))
}
export const pendingStages = () => read()

/** الموظف المسجّل هسه بهذا الموبايل (فاضي = ماكو جلسة). */
export function currentEmployeeId(): string {
  try { return (JSON.parse(localStorage.getItem('currentEmployee') || 'null') as { id?: string } | null)?.id ?? '' } catch { return '' }
}

// الموقع من الأقمار الصناعية — يشتغل بلا نت. مهلة ٨ ثواني وبعدها نكمل بلاه.
export function currentPosition(): Promise<{ lat: number; lng: number; accuracy: number } | null> {
  return new Promise((resolve) => {
    if (!('geolocation' in navigator)) return resolve(null)
    navigator.geolocation.getCurrentPosition(
      (p) => resolve({ lat: p.coords.latitude, lng: p.coords.longitude, accuracy: p.coords.accuracy }),
      () => resolve(null),
      { enableHighAccuracy: true, timeout: 8000, maximumAge: 60000 },
    )
  })
}

// خطأ شبكة (مو رفض من السيرفر) → نحفظ الضغطة بدل ما نضيّعها
export const isNetworkError = (e: unknown) => !navigator.onLine || e instanceof TypeError ||
  (e instanceof Error && /fetch|network|تعذر الاتصال|الاتصال بالخادم/i.test(e.message))

function call(item: QueuedStage): Promise<unknown> {
  // (v2) الضغطة المحفوظة تنرسل بوقتها الحقيقي وموقعها
  Object.assign(stageCtx, { pressedAt: item.pressedAt, lat: item.lat, lng: item.lng, accuracy: item.accuracy })
  return callStage(item).finally(() => { for (const k of Object.keys(stageCtx)) delete stageCtx[k as keyof typeof stageCtx] })
}
function callStage(item: QueuedStage): Promise<unknown> {
  if (item.stage === 'ACCEPTED') return api.acceptBooking(item.bookingId)
  if (item.stage === 'MATERIALS') return api.setMaterialsReady(item.bookingId)
  if (item.stage === 'DEPARTED') return api.departBooking(item.bookingId, { lat: item.lat, lng: item.lng })
  if (item.stage === 'ARRIVED') return api.markArrived(item.bookingId)
  if (item.stage === 'STARTED') return api.startBooking(item.bookingId, item.payload?.missingToolIds)
  return api.completeBooking(item.bookingId, item.payload ?? {})
}

/**
 * runStage: ينفّذ المرحلة. بالنت → ينرسل فوراً ويّا دليل الموقع.
 * بلا نت → ينحفظ بالطابور ويرجّع null (الواجهة تعرض «محفوظ — ينرسل من يرجع النت»).
 */
export type StagePos = { lat: number; lng: number; accuracy: number } | null
export async function runStage<T>(booking: Booking, stage: Stage, fn: (pos: StagePos) => Promise<T>,
  payload?: QueuedStage['payload']): Promise<{ result: T | null; queued: boolean }> {
  const pressedAt = new Date().toISOString()
  const pos = await currentPosition()
  const queue = () => {
    write([...read(), { id: crypto.randomUUID?.() ?? String(Date.now()), employeeId: currentEmployeeId(), bookingId: booking.id, code: booking.code, stage, pressedAt, ...(pos ?? {}), payload }])
    return { result: null, queued: true }
  }
  if (!navigator.onLine) return queue()
  try {
    Object.assign(stageCtx, { pressedAt, ...(pos ?? {}) })
    const result = await fn(pos).finally(() => { for (const k of Object.keys(stageCtx)) delete stageCtx[k as keyof typeof stageCtx] })
    api.stageProof(booking.id, { stage, pressedAt, offline: false, ...(pos ?? {}) }).catch(swallow)
    return { result, queued: false }
  } catch (e) {
    if (isNetworkError(e)) return queue()
    throw e
  }
}

// (مراجعة 11-07) وعد واحد مشترك: چان العلم ينحط بعد انتظار الصور، فنداءين بنفس اللحظة
// (حدث online + شاشة مهامي) يعبرون الاثنين ويرسلون نفس الضغطات مرتين.
let inflight: Promise<number> | null = null
/** يرسل الضغطات المحفوظة بالترتيب. يشتغل وحده من يرجع النت. */
export function flushStages(): Promise<number> {
  if (!navigator.onLine) return Promise.resolve(0)
  if (!inflight) inflight = doFlush().finally(() => { inflight = null })
  return inflight
}

async function doFlush(): Promise<number> {
  // الصور أول (11-06): «تم» يتحقق من عدد الصور، فلازم توصل قبل ضغطة الإنجاز
  const photos = await import('./offlinePhotos').catch(() => null)
  await photos?.flushPhotos().catch(swallow)
  const me = currentEmployeeId()
  let sent = 0
  for (const item of read()) {
    // ضغطة موظف ثاني (موبايل مشترك) تبقى لحد ما صاحبها يدخل
    if (item.employeeId && item.employeeId !== me) continue
    // (مراجعة 11-07) «تم» ما ينرسل وصور «بعد» هذا الحجز بعدها بالطابور: السيرفر يرفضه
    // على شرط الصور، والرفض چان يشيل الضغطة من الطابور فيضيع الإنجاز.
    if (item.stage === 'COMPLETED' && photos && (await photos.pendingPhotos(item.bookingId)).length > 0) break
    try {
      await call(item)
    } catch (e) {
      if (isNetworkError(e)) break
      // السيرفر رفض (مثلاً المرحلة انسجّلت أصلاً) — نكمل بالدليل حتى الوقت يتصحّح
    }
    try {
      await api.stageProof(item.bookingId, { stage: item.stage, pressedAt: item.pressedAt, offline: true, lat: item.lat, lng: item.lng, accuracy: item.accuracy })
    } catch (e) {
      // بلا نت أو الجلسة منتهية → نوقف ونخلي الضغطة بالطابور (ما تضيع)
      if (isNetworkError(e) || (e instanceof Error && /تسجيل الدخول|الجلسة|صلاحية/.test(e.message))) break
    }
    write(read().filter((x) => x.id !== item.id))
    sent++
  }
  return sent
}

export function startStageSync() {
  window.addEventListener('online', () => { void flushStages() })
  setInterval(() => { void flushStages() }, 60_000)
  void flushStages()
}

// كاش «مهامي» حتى الشاشة تفتح بلا نت
export function cacheMyTasks(rows: Booking[]) {
  try { localStorage.setItem(CACHE, JSON.stringify({ at: Date.now(), rows })) } catch { /* */ }
}
export function cachedMyTasks(): Booking[] | null {
  try {
    const c = JSON.parse(localStorage.getItem(CACHE) || 'null') as { at: number; rows: Booking[] } | null
    return c && Date.now() - c.at < 36 * 3600_000 ? c.rows : null
  } catch { return null }
}
