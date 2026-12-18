import { api } from '../api'

// 🔊 (دازاي 11-17) تشغيل صوت رد كمال — واحد بالمرة.
// 🗣️ (12-07) «يرد بصوت مفهوم… ما يسكت»: الرد يتقطّع جمل ويشتغل بالترتيب (أول صوت يطلع بسرعة)،
// الصوت يمر من AudioContext المشترك (آيفون يمنع الصوت بعد الانتظار إلا إذا انفتح بضغطة)،
// وإذا السيرفر ما يگدر يحچي، المتصفح يحچي بصوته العربي. ولا شي يگدر = رسالة قصيرة بس.

let audioCtx: AudioContext | null = null
/** AudioContext واحد للصفحة كلها (البصمات وصوت كمال) — لازم ينفتح بضغطة بآيفون */
export function sharedAudioCtx(): AudioContext {
  if (!audioCtx) {
    const C =
      window.AudioContext ||
      (window as unknown as { webkitAudioContext: typeof AudioContext }).webkitAudioContext
    audioCtx = new C()
  }
  return audioCtx
}

/** يفتح الصوت بنفس الضغطة (تسجيل/إرسال) حتى الرد الي يوصل بعدين يشتغل بآيفون وسفاري */
export function unlockAudio() {
  try {
    const ctx = sharedAudioCtx()
    void ctx.resume()
    const src = ctx.createBufferSource()
    src.buffer = ctx.createBuffer(1, 1, 22050)
    src.connect(ctx.destination)
    src.start(0)
  } catch { /* متصفح بلا WebAudio — نكمل بـ<audio> */ }
  try {
    // صوت المتصفح هم يحتاج فتح بضغطة بآيفون
    if ('speechSynthesis' in window && !window.speechSynthesis.speaking) {
      const u = new SpeechSynthesisUtterance('')
      u.volume = 0
      window.speechSynthesis.speak(u)
    }
  } catch { /* بلا صوت متصفح */ }
}

// ── حالة «كمال يحچي» للمؤشر وزر الإيقاف ──
let speaking = false
const listeners = new Set<(on: boolean) => void>()
function setSpeaking(on: boolean) {
  if (speaking === on) return
  speaking = on
  listeners.forEach((fn) => fn(on))
}
export function onSpeakingChange(fn: (on: boolean) => void): () => void {
  listeners.add(fn)
  return () => { listeners.delete(fn) }
}

let run = 0 // كل تشغيل جديد يلغي الي قبله
let source: AudioBufferSourceNode | null = null
let element: HTMLAudioElement | null = null
/** مصدر الصوت بالسيرفر — كمال افتراضياً، وماتركس (ع 12-17) يمرّر مساره هو */
export type SpeechFetcher = (text: string) => Promise<Blob>
const kamalFetch: SpeechFetcher = (text) => api.secretarySpeak(text)
const serverOff = new Set<SpeechFetcher>() // 404 مرة = ماكو صوت بالسيرفر، فلا نعيد الطلب كل جملة

/** يقطّع الرد لجمل ≤ max حرف بلا ما يضيع شي (نفس قاعدة السيرفر) */
export function splitSpeech(text: string, max = 400): string[] {
  const clean = text
    .replace(/\[\[drawing:[0-9a-f-]{36}\]\]/g, '') // (ع 12-18) رمز الرسمة بطاقة بالشاشة، مو كلام
    .replace(/[*#_`•«»]/g, '')
    .replace(/\p{Extended_Pictographic}|\uFE0F/gu, '')
    .replace(/[ \t]+([.!?؟،,؛])/g, '$1')
  const sentences: string[] = []
  for (const line of clean.split(/\n+/)) {
    for (const s of line.match(/[^.!?؟؛;]+[.!?؟؛;]*/g) ?? []) {
      const t = s.replace(/\s+/g, ' ').trim()
      if (t) sentences.push(t)
    }
  }
  const out: string[] = []
  let buf = ''
  const push = () => { if (buf.trim()) out.push(buf.trim()); buf = '' }
  for (let s of sentences) {
    while ([...s].length > max) {
      const r = [...s]
      let cut = r.lastIndexOf(' ', max)
      if (cut <= 0) cut = max
      const part = r.slice(0, cut).join('').trim()
      s = r.slice(cut).join('').trim()
      if (buf && [...buf].length + 1 + [...part].length > max) push()
      buf = buf ? `${buf} ${part}` : part
      push()
    }
    if (!s) continue
    if (buf && [...buf].length + 1 + [...s].length > max) push()
    buf = buf ? `${buf} ${s}` : s
  }
  push()
  return out
}

async function fetchAudio(text: string, fetcher: SpeechFetcher): Promise<Blob | null> {
  if (serverOff.has(fetcher)) return null
  try {
    return await fetcher(text)
  } catch (e) {
    if ((e as { status?: number }).status === 404) serverOff.add(fetcher)
    return null
  }
}

// (مراجعة 12-07) وعد ما يعلّگ: آيفون ممكن ما يرد على resume() برّا الضغطة، وكروم أحياناً ما يطلّع onend
function within<T>(p: Promise<T>, ms: number, fallback: T): Promise<T> {
  return new Promise((resolve, reject) => {
    const t = window.setTimeout(() => resolve(fallback), ms)
    p.then((v) => { window.clearTimeout(t); resolve(v) }, (e) => { window.clearTimeout(t); reject(e) })
  })
}

// decodeAudioData بالشكلين: Safari القديم (webkit) يقبل callback بس
function decode(ctx: AudioContext, data: ArrayBuffer): Promise<AudioBuffer> {
  return new Promise((resolve, reject) => {
    const p = ctx.decodeAudioData(data, resolve, reject) as Promise<AudioBuffer> | undefined
    if (p && typeof p.then === 'function') p.then(resolve, reject)
  })
}

function playBlob(blob: Blob, me: number): Promise<void> {
  return (async () => {
    try {
      const ctx = sharedAudioCtx()
      if (ctx.state === 'suspended') await within(ctx.resume().catch(() => {}), 800, undefined)
      if (ctx.state === 'running') {
        // decodeAudioData يقرا mp3 (ElevenLabs) وwav (Gemini)
        const buf = await decode(ctx, await blob.arrayBuffer())
        if (me !== run) return
        await within(new Promise<void>((resolve) => {
          const node = ctx.createBufferSource()
          node.buffer = buf
          node.connect(ctx.destination)
          node.onended = () => { if (source === node) source = null; resolve() }
          source = node
          node.start(0)
        }), buf.duration * 1000 + 3000, undefined)
        return
      }
    } catch { /* نجرب <audio> */ }
    if (me !== run) return
    const url = URL.createObjectURL(blob)
    try {
      await new Promise<void>((resolve, reject) => {
        const a = new Audio(url)
        element = a
        a.onended = () => resolve()
        a.onpause = () => resolve()
        a.onerror = () => reject(new Error('audio'))
        a.play().catch(reject)
      })
    } finally {
      element = null
      URL.revokeObjectURL(url)
    }
  })()
}

// الأصوات بكروم توصل بعد شوية — ننتظرها مرة وحدة
export function voicesReady(): Promise<SpeechSynthesisVoice[]> {
  const now = window.speechSynthesis.getVoices()
  if (now.length) return Promise.resolve(now)
  return within(new Promise((resolve) => {
    window.speechSynthesis.addEventListener('voiceschanged', () => resolve(window.speechSynthesis.getVoices()), { once: true })
  }), 1200, [])
}

export function arabicVoice(voices: SpeechSynthesisVoice[]): SpeechSynthesisVoice | null {
  const lang = (v: SpeechSynthesisVoice) => v.lang.replace('_', '-').toLowerCase()
  return (
    voices.find((v) => lang(v) === 'ar-iq') ||
    voices.find((v) => lang(v) === 'ar-sa') ||
    voices.find((v) => lang(v).startsWith('ar')) ||
    null
  )
}

function sayOnce(text: string, voice: SpeechSynthesisVoice | null, me: number): Promise<void> {
  return new Promise((resolve, reject) => {
    if (me !== run) return resolve()
    const u = new SpeechSynthesisUtterance(text)
    if (voice) u.voice = voice
    u.lang = voice?.lang || 'ar-SA'
    u.rate = 1
    u.onend = () => resolve()
    u.onerror = (e) => (e.error === 'interrupted' || e.error === 'canceled' ? resolve() : reject(new Error('speech')))
    window.speechSynthesis.speak(u)
  })
}

async function browserSpeak(text: string, me: number): Promise<void> {
  if (!('speechSynthesis' in window) || me !== run) throw new Error('no-speech')
  const voices = await voicesReady()
  const voice = arabicVoice(voices)
  // أصوات معروفة بس ولا وحدة عربية = يقرا العربي غلط أو يسكت — أحسن نگول
  if (voices.length && !voice) throw new Error('no-arabic-voice')
  // كروم يقطع الجملة الطويلة (~١٥ ثانية) — قطع أقصر للمتصفح
  for (const part of splitSpeech(text, 180)) {
    if (me !== run) return
    await within(sayOnce(part, voice, me), [...part].length * 250 + 5000, undefined)
  }
}

const nothing = (who: string) => `تعذّر تشغيل صوت ${who} على هذا الجهاز — الرد مكتوب في الأعلى`

/** يحچي القطع بالترتيب: السيرفر أول، وإذا ما گدر صوت المتصفح. يرمي خطأ بس إذا ولا شي حچى. */
export async function speakChunks(chunks: string[], opts: { fetch?: SpeechFetcher; who?: string } = {}): Promise<void> {
  const fetcher = opts.fetch ?? kamalFetch
  const list = chunks.map((c) => c.trim()).filter(Boolean)
  stopSpeaking()
  if (!list.length) return
  const me = ++run
  setSpeaking(true)
  let spoke = false
  try {
    // نجيب القطعة الجاية والحالية تشتغل
    let next: Promise<Blob | null> = fetchAudio(list[0], fetcher)
    for (let i = 0; i < list.length; i++) {
      const blob = await next
      if (me !== run) return
      next = i + 1 < list.length ? fetchAudio(list[i + 1], fetcher) : Promise.resolve(null)
      let ok = false
      if (blob) {
        try { await playBlob(blob, me); ok = true } catch { ok = false }
      }
      if (me !== run) return
      if (!ok) {
        try { await browserSpeak(list[i], me); ok = true } catch { ok = false }
      }
      if (me !== run) return
      if (!ok && !spoke) throw new Error(nothing(opts.who ?? 'كمال'))
      spoke = spoke || ok
    }
  } finally {
    if (me === run) setSpeaking(false)
  }
}

export async function speakText(text: string, opts: { fetch?: SpeechFetcher; who?: string } = {}): Promise<void> {
  return speakChunks(splitSpeech(text), opts)
}

export function stopSpeaking() {
  run++
  if (source) {
    // onended يضل حتى الانتظار يخلص (والتشغيل القديم يطلع لأن run تغيّر)
    try { source.stop() } catch { /* وگف */ }
    source = null
  }
  element?.pause()
  element = null
  try { if ('speechSynthesis' in window) window.speechSynthesis.cancel() } catch { /* بلا صوت متصفح */ }
  setSpeaking(false)
}
