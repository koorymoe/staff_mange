// قواعد الحجوزات ٤.٣: مراحل الميدان والصور والتقرير تنحفظ بالجهاز أول، وترتفع لما يرجع النت — بوقتها الحقيقي.
// الطابور بـlocalStorage (بترتيب الضغط)، وملفات الصور بـIndexedDB (حجمها كبير). السيرفر يقبل إعادة رفع نفس الضغطة بلا تكرار.
// مراجعة الهجوم (12-06):
// C6 — ينشال من الطابور بس اللي السيرفر رفضه رفض نهائي (400/404/409/413/415/422). ماكو نت، الجلسة خلصت (401)،
//      السيرفر واگف (5xx)، ضغط (429)… = يبقى ويرتفع بعدين.
// C13 — المراحل والصور والتقرير بطابور واحد بترتيب الضغط (الصور والتقرير قبل «إنجاز» اللي بعدهن).
// C31 — كل حركة باسم حسابها: ترتفع بس بجلسة صاحبها، والخروج يوقف الرفع (تبقى لصاحبها لحد ما يرجع يدخل).
//      والكوكي مشترك بين التبويبات: قبل الرفع نتأكد منو صاحب الجلسة هسه (/me)، والطلب يحمل ?as= (السيرفر يرجع 412 إذا غيره)،
//      والرفض النهائي ما يمسح الحركة إلا إذا الجلسة بعدها لصاحبها.
import { ApiError, SESSION_EXPIRED, api, post, upload } from '../lib/api'
import { STAGE_AR } from './bookingField'

type Base = { seq: number; account: string; booking: string }
export type StageItem = Base & { kind: 'stage'; body: { stage: string; at: string } & Record<string, unknown> }
export type ReportItem = Base & { kind: 'report'; body: Record<string, unknown> }
export type PhotoItem = Base & { kind: 'photo'; blob: number; takenAt: string; name: string }
export type Item = StageItem | ReportItem | PhotoItem

const KEY = 'alamani-field-queue'
const DB = 'alamani-field'
export const CHANGED = 'alamani:field-queue' // ينطلق ويا كل تغيير بالطابور

// الحركة بلا حساب (من نسخة قديمة) ما تنعرف لمن — ما ترتفع لأحد
const valid = (x: Partial<Item>): x is Item => !!x && typeof x.account === 'string' && typeof x.seq === 'number' && typeof x.booking === 'string'

function readAll(): Item[] {
  try {
    const q = JSON.parse(localStorage.getItem(KEY) ?? '[]') as Partial<Item>[]
    return Array.isArray(q) ? q.filter(valid) : []
  } catch {
    return []
  }
}
function writeAll(q: Item[]) {
  try {
    localStorage.setItem(KEY, JSON.stringify(q))
  } catch {
    /* المساحة خلصت */
  }
  window.dispatchEvent(new Event(CHANGED))
}

function idb(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const r = indexedDB.open(DB, 1)
    r.onupgradeneeded = () => r.result.createObjectStore('photos', { keyPath: 'id', autoIncrement: true })
    r.onsuccess = () => resolve(r.result)
    r.onerror = () => reject(r.error)
  })
}
async function photoStore<T>(mode: IDBTransactionMode, fn: (s: IDBObjectStore) => IDBRequest<T>): Promise<T> {
  const db = await idb()
  return new Promise((resolve, reject) => {
    const req = fn(db.transaction('photos', mode).objectStore('photos'))
    req.onsuccess = () => resolve(req.result)
    req.onerror = () => reject(req.error)
  })
}

function add(it: Omit<StageItem, 'seq'> | Omit<ReportItem, 'seq'> | Omit<PhotoItem, 'seq'>): number {
  const q = readAll()
  const seq = Math.max(Date.now(), ...q.map((x) => x.seq + 1)) // بترتيب الضغط دائماً
  writeAll([...q, { ...it, seq } as Item])
  return seq
}

export function queueStage(account: string, booking: string, body: StageItem['body']): number {
  return add({ kind: 'stage', account, booking, body })
}

export function queueReport(account: string, booking: string, body: Record<string, unknown>): number {
  return add({ kind: 'report', account, booking, body })
}

export async function queuePhoto(account: string, booking: string, file: File, takenAt: string): Promise<number> {
  const blob = (await photoStore('readwrite', (s) => s.add({ blob: file }))) as number
  return add({ kind: 'photo', account, booking, blob, takenAt, name: file.name })
}

// queued حركات هالحساب بهالحجز (أو كلها) اللي بعدها بالجهاز — بالترتيب.
export function queued(account: string, booking?: string): Item[] {
  return readAll().filter((x) => x.account === account && (booking === undefined || x.booking === booking)).sort((a, b) => a.seq - b.seq)
}

export function isQueued(seq: number): boolean {
  return readAll().some((x) => x.seq === seq)
}

// رفض نهائي من السيرفر (القاعدة ما تقبلها) — غيره (نت، جلسة، سيرفر واگف) الحركة تبقى
const FINAL = [400, 404, 409, 413, 415, 422]
export const refused = (e: unknown) => e instanceof ApiError && FINAL.includes(e.status)

const what = (it: Item) => (it.kind === 'stage' ? '«' + (STAGE_AR[it.body.stage] ?? it.body.stage) + '»' : it.kind === 'report' ? 'التقرير' : 'الصورة')

class Gone extends ApiError {} // ملف الصورة انمسح من الجهاز — ما ينرفع أبد

// owner الجلسة (الكوكي) هسه لهالحساب؟ إذا لحساب ثاني (دخل غيره بتبويب ثاني) هالتبويب يرجع لشاشة الدخول.
async function owner(account: string): Promise<boolean> {
  let id: string
  try {
    id = (await api<{ id: string }>('/me')).id
  } catch {
    return false // ماكو نت أو الجلسة خلصت — نحاول بعدين
  }
  if (id === account) return true
  window.dispatchEvent(new Event(SESSION_EXPIRED))
  return false
}
const otherAccount = (e: unknown) => e instanceof ApiError && e.status === 412

async function send(it: Item) {
  const base = '/me/bookings/' + it.booking
  const as = '?as=' + encodeURIComponent(it.account) // السيرفر ما يكتبها باسم غير صاحبها
  if (it.kind === 'stage') return post(base + '/stages' + as, it.body)
  if (it.kind === 'report') return post(base + '/report' + as, it.body)
  const row = await photoStore<{ blob: Blob } | undefined>('readonly', (s) => s.get(it.blob) as IDBRequest<{ blob: Blob } | undefined>)
  if (!row) throw new Gone(400, 'ملف الصورة انمسح من الجهاز')
  const fd = new FormData()
  fd.append('photo', row.blob, it.name)
  fd.append('takenAt', it.takenAt)
  return upload(base + '/photos' + as, fd)
}

function drop(it: Item) {
  writeAll(readAll().filter((x) => x.seq !== it.seq))
  if (it.kind === 'photo') photoStore('readwrite', (s) => s.delete(it.blob)).catch(() => undefined)
}

let epoch = 0 // يزيد بالخروج — الرفع الشغال يوقف قبل الحركة الجاية
let running: Promise<FlushResult> | null = null
let runningFor = ''
let again = false

export type FlushResult = { errors: string[]; sent: number }

// drain يرفع حركات الحساب وحدة وحدة بالترتيب. يرجع false إذا وگف (ماكو نت، جلسة، سيرفر، خروج).
async function drain(account: string, mine: number, r: FlushResult): Promise<boolean> {
  if (!queued(account).length) return true
  if (!(await owner(account))) return false
  for (;;) {
    if (epoch !== mine) return false
    const it = queued(account)[0]
    if (!it) return true
    try {
      await send(it)
      r.sent++
    } catch (e) {
      if (otherAccount(e)) {
        await owner(account) // الجلسة صارت لغيره — هالتبويب يرجع لشاشة الدخول
        return false
      }
      if (!refused(e)) return false // تبقى — ترتفع بالمحاولة الجاية
      // 404 ممكن من جلسة غيره (ما عنده الفعل) — ما نمسح إلا إذا الجلسة بعدها لصاحبها
      if (epoch !== mine || !(await owner(account))) return false
      r.errors.push(what(it) + ' ما انقبلت: ' + (e as Error).message)
    }
    drop(it)
  }
}

// flush يرفع اللي بالطابور لهالحساب بس. مرة وحدة بنفس الوقت (والتبويبات الثانية تنتظر بقفل المتصفح) — حتى الصورة ما تنرفع مرتين.
export function flush(account: string): Promise<FlushResult> {
  if (running) {
    if (runningFor === account) {
      again = true
      return running
    }
    return running.then(() => flush(account))
  }
  const mine = epoch
  const r: FlushResult = { errors: [], sent: 0 }
  const work = async () => {
    do {
      again = false
    } while ((await drain(account, mine, r)) && again)
    return r
  }
  runningFor = account
  running = (navigator.locks ? navigator.locks.request('alamani-field-flush', work) : work()).finally(() => {
    running = null
  })
  return running
}

// ═══ آخر نسخة انحملت (C13): بلا نت الشاشة تبقى على آخر بيانات — باسم الحساب ═══
const views = new Map<string, unknown>()

export function keep<T>(account: string, key: string, data: T | undefined): T | undefined {
  const k = account + '|' + key
  if (data !== undefined) views.set(k, data)
  return data ?? (views.get(k) as T | undefined)
}

// stopFieldQueue بالخروج (أو انتهاء الجلسة): الرفع يوقف، والنسخ المحفوظة تنمسح. الحركات تبقى لصاحبها.
export function stopFieldQueue() {
  epoch++
  views.clear()
}
