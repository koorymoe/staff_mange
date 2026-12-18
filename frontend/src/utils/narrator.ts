import { useSyncExternalStore } from 'react'
import { arabicVoice, onSpeakingChange, splitSpeech, stopSpeaking, unlockAudio, voicesReady } from './speak'

// ═══ 🎧 مشغّل السرد الطويل — صوت كمال (ع 12-18) ═══
// «اريده يطول ٤٠ دقيقة بدون اخطاء بالكلام»: الملخص يتقطّع بالخادم مقاطع (جمل كاملة ≤ ٧٠٠ حرف)،
// وهنا تنسمع بالترتيب بلا سكتة:
//   • عنصر <audio> واحد للصفحة — يكمل والشاشة مقفولة، وأزرار القفل والسماعة (Media Session) تشتغل،
//     والسرعة تتغيّر بلا ما يتغيّر الصوت (preservesPitch).
//   • المقطعين الجايين يتجهّزون وهذا يشتغل، وكل مقطع يطلب «نفس المزوّد» حتى الصوت ما يتبدّل بالنص.
//   • مقطع فشل؟ يعيد مرتين بمهلة، وبعدها يقراه صوت المتصفح ويكمل — ما يوقف الاستماع.
//   • الموضع ينحفظ: يرجع بكرة يكمل من نفس المقطع.

export type NarrationFetch = (i: number, prefer: string, signal: AbortSignal) => Promise<{ blob: Blob; provider: string }>
export interface NarrationTrack {
  /** مفتاح الحفظ (موضع الاستماع) — briefing:<id> أو msg:<id> */
  key: string
  title: string
  chunks: { text: string; section?: number; seconds?: number }[]
  /** عناوين الأقسام (للشاشة وزر «القسم الجاي») */
  sections?: string[]
  fetch: NarrationFetch
  /** الملخص بعده يُكتب: من يوصل آخر مقطع ينتظر الجديد بدل ما يخلص */
  growing?: boolean
  /** يحفظ موضع الاستماع (الملخصات الطويلة) — ردود المحادثة لا */
  remember?: boolean
}
export type NarratorStatus = 'idle' | 'loading' | 'playing' | 'paused' | 'ended'
export interface NarratorState {
  key: string
  title: string
  count: number
  sections: string[]
  /** القسم لكل مقطع */
  chunkSection: number[]
  status: NarratorStatus
  index: number
  /** الثواني المسموعة من كل الملخص (تقدير يتصحّح بالمدد الحقيقية) */
  elapsed: number
  total: number
  rate: number
  provider: string
  /** المقطع الحالي يقراه صوت المتصفح (الخادم بلا صوت أو تعذّر) */
  browser: boolean
  retrying: boolean
  /** وصل آخر المكتوب وينتظر كمال يكمل القسم الجاي */
  waiting: boolean
  notice: string
}

const RATE_KEY = 'kamal:listen-rate'
const POS_KEY = (k: string) => `kamal:listen:${k}`
const WPS = 125 / 60 // كلمة بالثانية — نفس تقدير الخادم
const estimate = (t: string) => Math.max(2, t.split(/\s+/).filter(Boolean).length / WPS)
const sleep = (ms: number) => new Promise<void>((r) => window.setTimeout(r, ms))

function readRate(): number {
  try {
    const v = Number(localStorage.getItem(RATE_KEY))
    return v >= 0.75 && v <= 1.5 ? v : 1
  } catch {
    return 1
  }
}

/** آخر مقطع وصله بهالملخص (أو null) — للزر «كمّل من حيث توقفت» */
export function savedListenIndex(key: string): number | null {
  try {
    const raw = localStorage.getItem(POS_KEY(key))
    if (!raw) return null
    const v = JSON.parse(raw) as { i?: number }
    return typeof v.i === 'number' && v.i > 0 ? v.i : null
  } catch {
    return null
  }
}

// صمت ١٠٠ ملي ثانية — يفتح عنصر الصوت بنفس ضغطة الزر (آيفون يمنع التشغيل بعد الانتظار إلا هيچ)
let silentUrl = ''
function silence(): string {
  if (silentUrl) return silentUrl
  const rate = 8000
  const n = 800
  const buf = new ArrayBuffer(44 + n)
  const v = new DataView(buf)
  const w = (o: number, s: string) => [...s].forEach((c, i) => v.setUint8(o + i, c.charCodeAt(0)))
  w(0, 'RIFF')
  v.setUint32(4, 36 + n, true)
  w(8, 'WAVE')
  w(12, 'fmt ')
  v.setUint32(16, 16, true)
  v.setUint16(20, 1, true)
  v.setUint16(22, 1, true)
  v.setUint32(24, rate, true)
  v.setUint32(28, rate, true)
  v.setUint16(32, 1, true)
  v.setUint16(34, 8, true)
  w(36, 'data')
  v.setUint32(40, n, true)
  for (let i = 0; i < n; i++) v.setUint8(44 + i, 128)
  silentUrl = URL.createObjectURL(new Blob([buf], { type: 'audio/wav' }))
  return silentUrl
}

type Entry = { url: string; provider: string } | 'browser' | 'skip'

const EMPTY: NarratorState = {
  key: '',
  title: '',
  count: 0,
  sections: [],
  chunkSection: [],
  status: 'idle',
  index: 0,
  elapsed: 0,
  total: 0,
  rate: 1,
  provider: '',
  browser: false,
  retrying: false,
  waiting: false,
  notice: '',
}

class Narrator {
  private el: HTMLAudioElement | null = null
  private track: NarrationTrack | null = null
  private ctl: AbortController | null = null
  private cache = new Map<number, Promise<Entry>>()
  private urls = new Map<number, string>()
  private durs = new Map<number, number>()
  private est: number[] = []
  private token = 0
  private provider = ''
  private serverOff = false
  private posInChunk = 0
  private st: NarratorState = { ...EMPTY, rate: readRate() }
  private subs = new Set<() => void>()

  constructor() {
    // كمال يحچي رد ثاني (صوت المحادثة) = السرد يتوقف مؤقتاً بدل ما يتداخلون
    onSpeakingChange((on) => {
      if (on && this.st.status === 'playing') this.pause()
    })
  }

  subscribe = (fn: () => void) => {
    this.subs.add(fn)
    return () => {
      this.subs.delete(fn)
    }
  }
  getState = () => this.st
  private set(p: Partial<NarratorState>) {
    this.st = { ...this.st, ...p }
    this.subs.forEach((fn) => fn())
  }

  private audio(): HTMLAudioElement {
    if (this.el) return this.el
    const a = document.createElement('audio')
    a.preload = 'auto'
    a.setAttribute('playsinline', '')
    a.addEventListener('timeupdate', () => this.onTime())
    a.addEventListener('ended', () => void this.onEnded())
    a.addEventListener('error', () => void this.onError())
    this.el = a
    return a
  }

  /** نفس ضغطة الزر: يفتح عنصر الصوت وWebAudio (آيفون) — نادِه قبل أي انتظار */
  unlock() {
    unlockAudio()
    const a = this.audio()
    if (!a.src || a.src === silentUrl) {
      a.src = silence()
      a.play().catch(() => {})
    }
  }

  /** يبدأ مسار جديد من مقطع (افتراضياً من حيث توقف آخر مرة) */
  play(track: NarrationTrack, from?: number) {
    this.unlock()
    if (this.track?.key === track.key && this.st.status !== 'idle' && from === undefined) {
      if (this.st.status === 'paused' || this.st.status === 'ended') this.resume()
      return
    }
    this.reset()
    if (!track.chunks.length) return
    this.track = track
    this.ctl = new AbortController()
    this.est = track.chunks.map((c) => c.seconds ?? estimate(c.text))
    const start = Math.min(track.chunks.length - 1, Math.max(0, from ?? (track.remember ? savedListenIndex(track.key) : null) ?? 0))
    this.set({
      ...EMPTY,
      rate: this.st.rate,
      key: track.key,
      title: track.title,
      count: track.chunks.length,
      sections: track.sections ?? [],
      chunkSection: track.chunks.map((c) => c.section ?? 0),
      total: this.est.reduce((a, b) => a + b, 0),
    })
    this.updateMediaSession()
    void this.playFrom(start)
  }

  /** نفس المسار بعد ما انكتب أكثر (الملخص يكبر) — المقاطع القديمة ما تتغيّر، والانتظار يكمل */
  update(track: NarrationTrack) {
    if (!this.track || this.track.key !== track.key) return
    this.track = track
    this.est = track.chunks.map((c) => c.seconds ?? estimate(c.text))
    this.set({
      count: track.chunks.length,
      sections: track.sections ?? [],
      chunkSection: track.chunks.map((c) => c.section ?? 0),
      total: this.totalNow(),
    })
    const w = this.waitAt
    if (w === null) return
    if (w < track.chunks.length) {
      this.waitAt = null
      if (this.st.status === 'paused') this.set({ waiting: false, notice: '', index: w })
      else {
        this.set({ waiting: false, notice: '' })
        void this.playFrom(w)
      }
    } else if (!track.growing) {
      this.waitAt = null
      this.finish()
    }
  }

  pause() {
    if (this.st.status !== 'playing' && this.st.status !== 'loading') return
    if (this.waitAt !== null) {
      this.set({ status: 'paused' })
      return
    }
    this.token++
    const a = this.el
    if (a && !a.paused) a.pause()
    try {
      window.speechSynthesis?.cancel()
    } catch {
      /* بلا صوت متصفح */
    }
    this.set({ status: 'paused' })
    this.media('paused')
  }

  resume() {
    if (!this.track) return
    if (this.waitAt !== null) {
      this.set({ status: 'loading' })
      return
    }
    this.unlock()
    const a = this.audio()
    const i = this.st.index
    if (this.st.status === 'ended') {
      void this.playFrom(0)
      return
    }
    // نفس المقطع محمّل بالعنصر ووگف بالنص = يكمل من نفس الثانية
    const url = this.urls.get(i)
    if (url && a.src === url && !this.st.browser && a.currentTime > 0 && !a.ended) {
      const me = ++this.token
      this.stopOthers()
      a.playbackRate = this.st.rate
      a.play().then(
        () => {
          if (me === this.token) {
            this.set({ status: 'playing', notice: '' })
            this.media('playing')
          }
        },
        () => {
          if (me === this.token) this.set({ status: 'paused', notice: 'اضغط ▶ للاستماع' })
        },
      )
      this.playing = { me, i }
      return
    }
    void this.playFrom(i)
  }

  toggle() {
    if (this.st.status === 'playing' || this.st.status === 'loading') this.pause()
    else this.resume()
  }

  /** ينتقل لمقطع */
  seek(i: number) {
    if (!this.track) return
    this.unlock()
    void this.playFrom(Math.min(this.track.chunks.length - 1, Math.max(0, i)))
  }

  /** ضغطة على الشريط: نسبة من كل الملخص ← المقطع الي يقابلها */
  seekFraction(f: number) {
    if (!this.track) return
    const goal = Math.min(1, Math.max(0, f)) * this.totalNow()
    let s = 0
    for (let j = 0; j < this.est.length; j++) {
      s += this.durs.get(j) ?? this.est[j]
      if (s >= goal) {
        this.seek(j)
        return
      }
    }
    this.seek(this.est.length - 1)
  }

  /** ثواني للأمام/للخلف داخل المقطع — وإذا طلع برّاه ينتقل للي جنبه */
  nudge(sec: number) {
    const a = this.el
    if (!this.track) return
    if (!a || this.st.browser || !this.urls.get(this.st.index)) {
      this.seek(this.st.index + (sec > 0 ? 1 : -1))
      return
    }
    const t = a.currentTime + sec
    if (t < 0) {
      if (a.currentTime > 2 || this.st.index === 0) a.currentTime = 0
      else this.seek(this.st.index - 1)
    } else if (Number.isFinite(a.duration) && t >= a.duration - 0.2) this.seek(this.st.index + 1)
    else a.currentTime = t
    this.onTime()
  }

  /** القسم الجاي/السابق */
  section(delta: 1 | -1) {
    const s = this.st.chunkSection
    if (!s.length) return
    const cur = s[this.st.index] ?? 0
    if (delta > 0) {
      const j = s.findIndex((x) => x > cur)
      if (j >= 0) this.seek(j)
      return
    }
    // للخلف: بداية القسم الحالي، وإذا بديناه توّنا فالسابق
    const startCur = s.indexOf(cur)
    if (this.st.index > startCur + 1 || cur === s[0]) this.seek(startCur)
    else this.seek(s.indexOf(s[startCur - 1] ?? cur))
  }

  setRate(r: number) {
    const rate = Math.min(1.5, Math.max(0.75, r))
    try {
      localStorage.setItem(RATE_KEY, String(rate))
    } catch {
      /* بلا تخزين */
    }
    if (this.el) this.el.playbackRate = rate
    this.set({ rate })
  }

  stop() {
    this.reset()
    this.set({ ...EMPTY, rate: this.st.rate })
    this.media('none')
  }

  // ── الداخل ──
  private playing: { me: number; i: number } | null = null
  private waitAt: number | null = null

  private reset() {
    this.token++
    this.playing = null
    this.ctl?.abort()
    this.ctl = null
    const a = this.el
    if (a) {
      a.pause()
      a.removeAttribute('src')
      a.load()
    }
    try {
      window.speechSynthesis?.cancel()
    } catch {
      /* بلا صوت متصفح */
    }
    this.urls.forEach((u) => URL.revokeObjectURL(u))
    this.urls.clear()
    this.cache.clear()
    this.durs.clear()
    this.track = null
    this.waitAt = null
    this.provider = ''
    this.serverOff = false
    this.posInChunk = 0
  }

  private stopOthers() {
    // صوت رد كمال القصير (utils/speak) يوگف — واحد يحچي بالمرة
    stopSpeaking()
  }

  private elapsedAt(i: number, pos: number): number {
    let s = 0
    for (let j = 0; j < i; j++) s += this.durs.get(j) ?? this.est[j] ?? 0
    return s + pos
  }
  private totalNow(): number {
    let s = 0
    for (let j = 0; j < this.est.length; j++) s += this.durs.get(j) ?? this.est[j]
    return s
  }

  private onTime() {
    const a = this.el
    if (!a || !this.playing || this.st.browser) return
    const pos = a.currentTime
    if (Number.isFinite(a.duration) && a.duration > 0) this.durs.set(this.playing.i, a.duration)
    if (Math.abs(pos - this.posInChunk) < 0.25) return
    this.posInChunk = pos
    this.set({ elapsed: this.elapsedAt(this.playing.i, pos), total: this.totalNow() })
  }

  private async onEnded() {
    const p = this.playing
    if (!p || p.me !== this.token || this.st.browser) return
    await this.next(p.me, p.i)
  }

  private async onError() {
    const p = this.playing
    const a = this.el
    if (!p || p.me !== this.token || !a || !a.src || a.src === silentUrl) return
    // المتصفح ما گدر يفك المقطع — يقراه صوت المتصفح ويكمل
    await this.speakBrowser(p.me, p.i)
  }

  private async next(me: number, i: number) {
    if (!this.track || me !== this.token) return
    const n = i + 1
    if (n >= this.track.chunks.length) {
      if (this.track.growing) {
        // وصلنا آخر المكتوب — update() يكمل من ينكتب الجاي
        this.waitAt = n
        this.playing = null
        this.set({ status: 'loading', waiting: true, notice: 'كمال يكتب القسم التالي — يُستأنف الاستماع تلقائياً حين يجهز' })
        return
      }
      this.finish()
      return
    }
    // سكتة طبيعية بين الجمل، وأطول شوية بين الأقسام
    const newSection = (this.track.chunks[n].section ?? 0) !== (this.track.chunks[i].section ?? 0)
    await sleep(newSection ? 650 : 200)
    if (me !== this.token) return
    await this.playFrom(n)
  }

  private finish() {
    if (this.track?.remember)
      try {
        localStorage.removeItem(POS_KEY(this.track.key))
      } catch {
        /* بلا تخزين */
      }
    this.playing = null
    this.set({ status: 'ended', elapsed: this.totalNow(), total: this.totalNow(), browser: false })
    this.media('none')
  }

  private save(i: number) {
    if (!this.track?.remember) return
    try {
      if (i > 0) localStorage.setItem(POS_KEY(this.track.key), JSON.stringify({ i, at: Date.now() }))
      else localStorage.removeItem(POS_KEY(this.track.key))
    } catch {
      /* بلا تخزين */
    }
  }

  private get(i: number): Promise<Entry> {
    let p = this.cache.get(i)
    if (!p) {
      p = this.load(i)
      this.cache.set(i, p)
    }
    return p
  }

  private async load(i: number, attempts = 3): Promise<Entry> {
    const track = this.track
    const signal = this.ctl?.signal
    if (!track || !signal) return 'skip'
    if (this.serverOff) return 'browser'
    for (let k = 0; k < attempts; k++) {
      try {
        const a = await track.fetch(i, this.provider, signal)
        if (signal.aborted) return 'skip'
        const url = URL.createObjectURL(a.blob)
        this.urls.set(i, url)
        if (a.provider) {
          this.provider = a.provider
          if (this.st.provider !== a.provider) this.set({ provider: a.provider })
        }
        if (this.st.retrying && this.st.index === i) this.set({ retrying: false })
        return { url, provider: a.provider }
      } catch (e) {
        if (signal.aborted) return 'skip'
        const status = (e as { status?: number }).status
        if (status === 404) {
          this.serverOff = true
          this.set({ notice: 'صوت كمال عالي الجودة غير مربوط بالخادم — يقرأ الآن بصوت المتصفح' })
          return 'browser'
        }
        if (status === 400) return 'skip'
        if (k < attempts - 1) {
          if (this.st.index === i) this.set({ retrying: true })
          await sleep(k === 0 ? 1500 : 4000)
          if (signal.aborted) return 'skip'
        }
      }
    }
    if (this.st.index === i) this.set({ retrying: false })
    return 'browser'
  }

  private prefetch(i: number) {
    const t = this.track
    if (!t) return
    for (const j of [i + 1, i + 2]) if (j < t.chunks.length) void this.get(j)
    // المقاطع الي فاتت من زمان تنمسح من الذاكرة (٤٠ دقيقة ≈ ٤٠ ميغا لو بقت)
    for (const [j, u] of this.urls)
      if (j < i - 1) {
        URL.revokeObjectURL(u)
        this.urls.delete(j)
        this.cache.delete(j)
      }
  }

  private async playFrom(i: number) {
    const t = this.track
    if (!t) return
    const me = ++this.token
    this.playing = null
    this.waitAt = null
    this.stopOthers()
    const a = this.audio()
    if (!a.paused) a.pause()
    try {
      window.speechSynthesis?.cancel()
    } catch {
      /* بلا صوت متصفح */
    }
    this.posInChunk = 0
    this.set({ index: i, status: 'loading', browser: false, waiting: false, elapsed: this.elapsedAt(i, 0) })
    this.save(i)
    this.updateMediaSession()
    let entry = await this.get(i)
    if (me !== this.token) return
    // فشل بالتجهيز المسبق (مو لأن الخادم بلا صوت)؟ محاولة أخيرة قبل صوت المتصفح
    if (entry === 'browser' && !this.serverOff) {
      this.cache.delete(i)
      entry = await this.load(i, 1)
      this.cache.set(i, Promise.resolve(entry))
      if (me !== this.token) return
    }
    this.prefetch(i)
    if (entry === 'skip') {
      await this.next(me, i)
      return
    }
    if (entry === 'browser') {
      await this.speakBrowser(me, i)
      return
    }
    this.playing = { me, i }
    a.src = entry.url
    a.playbackRate = this.st.rate
    try {
      ;(a as HTMLAudioElement & { preservesPitch?: boolean }).preservesPitch = true
    } catch {
      /* متصفح قديم */
    }
    try {
      await a.play()
      if (me !== this.token) return
      this.set({ status: 'playing', notice: this.serverOff ? this.st.notice : '' })
      this.media('playing')
    } catch (e) {
      if (me !== this.token) return
      if ((e as DOMException).name === 'NotAllowedError') {
        // المتصفح يريد ضغطة — يبقى المقطع جاهز ويكمل من يضغط ▶
        this.set({ status: 'paused', notice: 'اضغط ▶ للاستماع' })
        this.media('paused')
        return
      }
      await this.speakBrowser(me, i)
    }
  }

  private async speakBrowser(me: number, i: number) {
    const t = this.track
    if (!t || me !== this.token) return
    this.playing = { me, i }
    this.set({ status: 'playing', browser: true })
    this.media('playing')
    const ok = await this.say(t.chunks[i].text, me)
    if (me !== this.token) return
    if (!ok) {
      this.set({ status: 'paused', browser: false, notice: 'تعذّر تشغيل الصوت على هذا الجهاز — النص مكتوب أمامك' })
      this.media('paused')
      return
    }
    this.durs.set(i, this.est[i])
    await this.next(me, i)
  }

  private async say(text: string, me: number): Promise<boolean> {
    if (!('speechSynthesis' in window)) return false
    const voices = await voicesReady()
    const voice = arabicVoice(voices)
    if (voices.length && !voice) return false
    for (const part of splitSpeech(text, 180)) {
      if (me !== this.token) return true
      const done = await new Promise<boolean>((resolve) => {
        const u = new SpeechSynthesisUtterance(part)
        if (voice) u.voice = voice
        u.lang = voice?.lang || 'ar-SA'
        u.rate = this.st.rate
        const t = window.setTimeout(() => resolve(true), [...part].length * 260 + 6000)
        u.onend = () => {
          window.clearTimeout(t)
          resolve(true)
        }
        u.onerror = (e) => {
          window.clearTimeout(t)
          resolve(e.error === 'interrupted' || e.error === 'canceled')
        }
        window.speechSynthesis.speak(u)
      })
      if (!done) return false
    }
    return true
  }

  // ── أزرار شاشة القفل والسماعة ──
  private media(state: 'playing' | 'paused' | 'none') {
    try {
      if ('mediaSession' in navigator) navigator.mediaSession.playbackState = state
    } catch {
      /* متصفح بلا Media Session */
    }
  }
  private handlersSet = false
  private updateMediaSession() {
    if (!('mediaSession' in navigator) || !this.track) return
    try {
      const sec = this.track.sections?.[this.track.chunks[this.st.index]?.section ?? 0]
      navigator.mediaSession.metadata = new MediaMetadata({
        title: this.track.title,
        artist: 'كمال — السكرتير',
        album: sec || 'شركة الأماني المتحدة',
        artwork: [{ src: `${import.meta.env.BASE_URL}favicon.png?v=3`, sizes: '192x192', type: 'image/png' }],
      })
      if (this.handlersSet) return
      this.handlersSet = true
      const ms = navigator.mediaSession
      ms.setActionHandler('play', () => this.resume())
      ms.setActionHandler('pause', () => this.pause())
      ms.setActionHandler('previoustrack', () => this.seek(this.st.index - 1))
      ms.setActionHandler('nexttrack', () => this.seek(this.st.index + 1))
      ms.setActionHandler('seekbackward', () => this.nudge(-15))
      ms.setActionHandler('seekforward', () => this.nudge(15))
    } catch {
      /* بعض المتصفحات ما تدعم كل الأزرار */
    }
  }
}

export const narrator = new Narrator()

/** حالة المشغّل للواجهة — تتحدّث مع كل تغيير */
export function useNarrator(): NarratorState {
  return useSyncExternalStore(narrator.subscribe, narrator.getState, narrator.getState)
}

/** دقائق:ثواني (أو ساعة:دقائق:ثواني للطويل) — أرقام لاتينية مثل باقي النظام */
export function fmtClock(sec: number): string {
  const s = Math.max(0, Math.round(sec))
  const h = Math.floor(s / 3600)
  const m = Math.floor((s % 3600) / 60)
  const r = String(s % 60).padStart(2, '0')
  return h ? `${h}:${String(m).padStart(2, '0')}:${r}` : `${m}:${r}`
}
