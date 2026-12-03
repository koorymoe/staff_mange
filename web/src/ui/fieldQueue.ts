// قواعد الحجوزات ٤.٣: مراحل الميدان والصور تنحفظ بالجهاز أول، وترتفع لما يرجع النت — بوقتها الحقيقي.
// المراحل بـlocalStorage، والصور بـIndexedDB (حجمها كبير). السيرفر يقبل إعادة رفع نفس الضغطة بلا تكرار.
import { ApiError, post, upload } from '../lib/api'

type StageItem = { kind: 'stage'; booking: string; body: Record<string, unknown> }
type PhotoItem = { kind: 'photo'; id: number; booking: string; takenAt: string; name: string }

const KEY = 'alamani-field-queue'
const DB = 'alamani-field'

function readStages(): StageItem[] {
  try {
    return JSON.parse(localStorage.getItem(KEY) ?? '[]') as StageItem[]
  } catch {
    return []
  }
}
function writeStages(q: StageItem[]) {
  try {
    localStorage.setItem(KEY, JSON.stringify(q))
  } catch {
    /* المساحة خلصت — الضغطة تبقى بالذاكرة لحد ما ترتفع */
  }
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

export function queueStage(booking: string, body: Record<string, unknown>) {
  writeStages([...readStages(), { kind: 'stage', booking, body }])
}

export async function queuePhoto(booking: string, file: File, takenAt: string) {
  await photoStore('readwrite', (s) => s.add({ booking, takenAt, name: file.name, blob: file }))
}

export async function pending(booking: string): Promise<number> {
  const photos = await photoStore<PhotoItem[]>('readonly', (s) => s.getAll() as IDBRequest<PhotoItem[]>).catch(() => [] as PhotoItem[])
  return readStages().filter((x) => x.booking === booking).length + photos.filter((p) => p.booking === booking).length
}

const offline = (e: unknown) => !(e instanceof ApiError) // fetch فشل = ماكو نت؛ ApiError = السيرفر رفض

// flush يرفع اللي بالطابور بالترتيب. يرجع رسائل الرفض (السيرفر رفض = ينشال من الطابور ويطلع للفني).
export async function flush(): Promise<string[]> {
  const errors: string[] = []
  let q = readStages()
  while (q.length) {
    const it = q[0]
    try {
      await post('/me/bookings/' + it.booking + '/stages', it.body)
    } catch (e) {
      if (offline(e)) return errors
      errors.push((e as Error).message)
    }
    q = q.slice(1)
    writeStages(q)
  }
  const photos = await photoStore<(PhotoItem & { blob: Blob })[]>('readonly', (s) => s.getAll() as IDBRequest<(PhotoItem & { blob: Blob })[]>).catch(() => [])
  for (const p of photos) {
    const fd = new FormData()
    fd.append('photo', p.blob, p.name)
    fd.append('takenAt', p.takenAt)
    try {
      await upload('/me/bookings/' + p.booking + '/photos', fd)
    } catch (e) {
      if (offline(e)) return errors // ماكو نت — تبقى
      errors.push((e as Error).message)
    }
    await photoStore('readwrite', (s) => s.delete(p.id))
  }
  return errors
}
