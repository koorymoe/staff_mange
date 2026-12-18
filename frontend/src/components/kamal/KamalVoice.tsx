import { useEffect, useMemo, useRef, useState } from 'react'
import { api, type EarHealth, type EarTestResult, type KamalVoiceSettings, type LibraryVoice } from '../../api'
import { KmIcon } from './KamalArt'
import { AreaHead } from './KamalAreas'

// ═══ 🎚️ الصوت (ع 12-18 «رقيلي السمع والصوت») ═══
// المالك يختار أذن كمال وماتركس (من يحوّل صوته إلى نص) وصوتهما من مكتبة ElevenLabs العربية،
// ويسمع العينة قبل الاختيار. كل المسارات OwnerOnly، فالقسم يظهر للمالك وحده.
// الطلب إلى المكتبة فلاتر فقط (لغة، جنس، لهجة، بحث) — بلا أي اسم موظف أو زبون.

const EAR_LABEL: Record<string, { title: string; sub: string }> = {
  elevenlabs: { title: 'ElevenLabs Scribe', sub: 'الأدق في المقارنات المنشورة للعربية المحكية والمخلوطة بالإنجليزية' },
  gemini: { title: 'Gemini', sub: 'من Google' },
  'gemini-flash': { title: 'Gemini Flash', sub: 'نسخة Gemini الأسرع' },
  deepgram: { title: 'Deepgram', sub: 'مزوّد سريع' },
  soniox: { title: 'Soniox', sub: 'مزوّد احتياطي' },
}
const MODEL_LABEL: Record<string, string> = {
  eleven_v4_turbo: 'Eleven v4 Turbo',
  eleven_v4: 'Eleven v4',
  eleven_flash_v2_5: 'Eleven Flash v2.5',
  eleven_multilingual_v2: 'Eleven Multilingual v2',
  eleven_v3: 'Eleven v3',
  scribe_v3: 'Scribe v3',
  scribe_v2: 'Scribe v2',
}
const GENDER_AR: Record<string, string> = { male: 'رجل', female: 'امرأة', neutral: 'محايد' }
const AGE_AR: Record<string, string> = { young: 'شاب', middle_aged: 'متوسط العمر', old: 'كبير السن' }
const SAMPLE =
  'مرحباً، أنا كمال، سكرتيرك الخاص. هذا ملخص اليوم: لديك ثلاثة مواعيد، وطلبان بانتظار قرارك، وفريق الطاقة الشمسية وصل إلى الموقع في الساعة العاشرة صباحاً.'

// (ع 12-18 «ليش ميفهم البصمة؟») سبب فشل الأذن بكلام مفهوم
const KIND_AR: Record<string, string> = {
  key: 'المفتاح مرفوض أو بلا صلاحية — يُصلح من حساب المزوّد أو مفتاحه على الخادم',
  quota: 'الرصيد أو الحد اليومي انتهى — يُصلح من حساب المزوّد',
  timeout: 'تأخرت ولم ترد في الوقت',
  empty: 'لم تلتقط كلاماً واضحاً في البصمة',
  model: 'رفضت الطلب (الموديل أو صيغة الصوت)',
  network: 'تعذّر الاتصال بها من الخادم',
  other: 'خطأ غير معروف',
}
const ago = (iso?: string) => {
  if (!iso) return ''
  const m = Math.max(0, Math.round((Date.now() - new Date(iso).getTime()) / 60000))
  if (m < 1) return 'الآن'
  if (m < 60) return `قبل ${m} دقيقة`
  const h = Math.round(m / 60)
  return h < 24 ? `قبل ${h} ساعة` : `قبل ${Math.round(h / 24)} يوم`
}
function EarState({ h }: { h?: EarHealth }) {
  if (!h || (!h.lastOk && !h.lastFail)) return <span className="kmc-ear-state">لم تُستعمل منذ تشغيل الخادم</span>
  const failedLast = !!h.lastFail && (!h.lastOk || new Date(h.lastFail).getTime() > new Date(h.lastOk).getTime())
  if (failedLast)
    return (
      <span className="kmc-ear-state is-bad" title={h.detail}>
        ✕ فشلت {ago(h.lastFail)}: {KIND_AR[h.kind ?? 'other'] ?? KIND_AR.other}
      </span>
    )
  return (
    <span className="kmc-ear-state is-good">
      ✓ نجحت {ago(h.lastOk)}
      {h.fails > 0 ? ` · فشلت ${h.fails} مرة منذ التشغيل` : ''}
    </span>
  )
}

const earTitle = (n: string) => EAR_LABEL[n]?.title ?? n
const modelTitle = (m: string) => MODEL_LABEL[m] ?? m

export default function KamalVoice({ agentName }: { agentName: string }) {
  const [st, setSt] = useState<KamalVoiceSettings | null>(null)
  const [err, setErr] = useState('')
  const [note, setNote] = useState('')
  const [reload, setReload] = useState(0)
  const [saving, setSaving] = useState('')
  // المكتبة
  const [gender, setGender] = useState('')
  const [accent, setAccent] = useState('')
  const [search, setSearch] = useState('')
  const [query, setQuery] = useState('')
  const [page, setPage] = useState(0)
  const [voices, setVoices] = useState<LibraryVoice[]>([])
  const [more, setMore] = useState(false)
  // آخر طلب مكتبة خلص (نجح أو فشل) — «جارٍ الجلب» ما دام الطلب الحالي غيره
  const [libDone, setLibDone] = useState('')
  const [libErr, setLibErr] = useState('')
  // التشغيل
  const [playing, setPlaying] = useState('')
  const [loadingAudio, setLoadingAudio] = useState('')
  const audio = useRef<HTMLAudioElement | null>(null)
  // 🩺 اختبار الأذن
  const [test, setTest] = useState<'idle' | 'recording' | 'sending'>('idle')
  const [testSecs, setTestSecs] = useState(0)
  const [testRes, setTestRes] = useState<EarTestResult | null>(null)
  const [testErr, setTestErr] = useState('')
  const rec = useRef<MediaRecorder | null>(null)
  const recTimer = useRef(0)
  const recCancel = useRef(false)
  const urlRef = useRef('')
  const abort = useRef<AbortController | null>(null)

  useEffect(() => {
    let alive = true
    api
      .kamalVoiceSettings()
      .then((s) => {
        if (!alive) return
        setSt(s)
        setErr('')
      })
      .catch((e: Error) => alive && setErr(e.message))
    return () => {
      alive = false
    }
  }, [reload])

  const libOn = !!st?.elevenlabs
  const libKey = `${gender}|${accent}|${query}|${page}`
  const libBusy = libOn && libDone !== libKey
  useEffect(() => {
    if (!libOn) return
    let alive = true
    const ctl = new AbortController()
    const key = `${gender}|${accent}|${query}|${page}`
    api
      .kamalVoiceLibrary({ gender, accent, q: query, page }, ctl.signal)
      .then((r) => {
        if (!alive) return
        setVoices((prev) => (page === 0 ? r.voices : [...prev, ...r.voices.filter((v) => !prev.some((p) => p.id === v.id))]))
        setMore(r.hasMore)
        setLibErr('')
      })
      .catch((e: Error) => {
        if (alive && e.name !== 'AbortError') setLibErr(e.message)
      })
      .finally(() => alive && setLibDone(key))
    return () => {
      alive = false
      ctl.abort()
    }
  }, [libOn, gender, accent, query, page])

  const stop = () => {
    abort.current?.abort()
    audio.current?.pause()
    if (urlRef.current) URL.revokeObjectURL(urlRef.current)
    urlRef.current = ''
    setPlaying('')
    setLoadingAudio('')
  }
  useEffect(
    () => () => {
      abort.current?.abort()
      audio.current?.pause()
      if (urlRef.current) URL.revokeObjectURL(urlRef.current)
      window.clearInterval(recTimer.current)
      recCancel.current = true
      if (rec.current?.state === 'recording') rec.current.stop()
    },
    [],
  )

  const runTest = async (blob: Blob) => {
    setTest('sending')
    try {
      const r = await api.kamalVoiceTest(blob)
      setTestRes(r)
      setReload((n) => n + 1) // حالة كل أذن تتحدّث بالنتيجة
    } catch (e) {
      setTestErr(e instanceof Error ? e.message : 'تعذّر الاختبار')
    } finally {
      setTest('idle')
    }
  }
  const startTest = async () => {
    if (test !== 'idle') return
    stop()
    setTestErr('')
    setTestRes(null)
    if (!navigator.mediaDevices?.getUserMedia || typeof MediaRecorder === 'undefined') {
      setTestErr('هذا المتصفح لا يدعم تسجيل الصوت')
      return
    }
    try {
      const stream = await navigator.mediaDevices.getUserMedia({ audio: true })
      const r = new MediaRecorder(stream)
      const parts: Blob[] = []
      recCancel.current = false
      r.ondataavailable = (e) => {
        if (e.data.size) parts.push(e.data)
      }
      r.onstop = () => {
        stream.getTracks().forEach((t) => t.stop())
        window.clearInterval(recTimer.current)
        rec.current = null
        if (recCancel.current) {
          setTest('idle')
          return
        }
        const blob = new Blob(parts, { type: r.mimeType || parts[0]?.type || 'audio/mp4' })
        if (blob.size < 1500) {
          setTest('idle')
          setTestErr('التسجيل قصير جداً — تحدّث جملة كاملة ثم اضغط «أوقف واختبر»')
          return
        }
        void runTest(blob)
      }
      rec.current = r
      r.start()
      setTestSecs(0)
      setTest('recording')
      const began = Date.now()
      recTimer.current = window.setInterval(() => {
        const s = Math.floor((Date.now() - began) / 1000)
        setTestSecs(s)
        if (s >= 15 && rec.current?.state === 'recording') rec.current.stop()
      }, 250)
    } catch {
      setTest('idle')
      setTestErr('تعذّر فتح الميكروفون. اسمح باستخدامه من إعدادات المتصفح.')
    }
  }
  const stopTest = (cancel: boolean) => {
    recCancel.current = cancel
    if (rec.current?.state === 'recording') rec.current.stop()
  }

  const play = async (key: string, load: (signal: AbortSignal) => Promise<{ blob: Blob }>) => {
    if (playing === key || loadingAudio === key) {
      stop()
      return
    }
    stop()
    const ctl = new AbortController()
    abort.current = ctl
    setLoadingAudio(key)
    setErr('')
    try {
      const { blob } = await load(ctl.signal)
      if (ctl.signal.aborted) return
      const url = URL.createObjectURL(blob)
      urlRef.current = url
      const a = new Audio(url)
      a.addEventListener('ended', () => setPlaying(''))
      audio.current = a
      await a.play()
      setPlaying(key)
    } catch (e) {
      if (!ctl.signal.aborted) setErr(e instanceof Error ? e.message : 'تعذّر تشغيل الصوت')
    } finally {
      if (abort.current === ctl) setLoadingAudio('')
    }
  }

  const save = async (key: string, body: Parameters<typeof api.kamalSetVoiceSettings>[0], done: string) => {
    if (saving) return
    setSaving(key)
    setErr('')
    setNote('')
    try {
      const s = await api.kamalSetVoiceSettings(body)
      setSt(s)
      setNote(done)
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'تعذّر الحفظ')
    } finally {
      setSaving('')
    }
  }

  const accents = useMemo(() => {
    const set = new Set<string>()
    voices.forEach((v) => v.accent && set.add(v.accent))
    if (accent) set.add(accent)
    return [...set].sort()
  }, [voices, accent])

  const resetLib = () => {
    setPage(0)
  }

  if (!st) {
    return (
      <div className="kmc-area kmc-voice">
        <AreaHead icon="wave" title="الصوت" sub={`أذن ${agentName} وصوته`} />
        {err ? <p className="kmc-err">{err}</p> : <p className="kmc-muted">جارٍ التحميل…</p>}
      </div>
    )
  }

  const voiceName = st.voice.name || (st.voice.source === 'server' ? 'الصوت المضبوط على الخادم' : '')
  const chosenEar = st.ear.chosen
  const elevenSpeaks = !!st.speak?.elevenlabs
  const fallbackSpeaker = st.speak?.gemini ? 'Gemini' : 'صوت المتصفح'

  return (
    <div className="kmc-area kmc-voice">
      <AreaHead
        icon="wave"
        title="الصوت"
        sub={`من يسمعك ومن يتكلم: أذن ${agentName} وماتركس وصوتهما`}
        onRefresh={() => {
          setReload((n) => n + 1)
          resetLib()
        }}
      />
      {err && <p className="kmc-err">{err}</p>}
      {note && <p className="kmc-ok">{note}</p>}

      <div className="kmc-voice-now">
        <div className="kmc-voice-card">
          <span className="kmc-voice-ic">
            <KmIcon n="mic" />
          </span>
          <small>الأذن (صوتك إلى نص)</small>
          <b>{st.ear.current ? earTitle(st.ear.current) : 'غير مربوطة'}</b>
          <em>{st.ear.current === 'elevenlabs' && st.models.ear ? modelTitle(st.models.ear) : chosenEar ? 'اختيارك' : 'تلقائي'}</em>
        </div>
        <div className="kmc-voice-card">
          <span className="kmc-voice-ic">
            <KmIcon n="speaker" />
          </span>
          <small>صوت الردود</small>
          <b>{elevenSpeaks ? modelTitle(st.models.reply) : fallbackSpeaker}</b>
          <em>{elevenSpeaks ? voiceName : 'لم يُختر صوت من ElevenLabs'}</em>
        </div>
        <div className="kmc-voice-card">
          <span className="kmc-voice-ic">
            <KmIcon n="headphones" />
          </span>
          <small>الملخصات الطويلة</small>
          <b>{elevenSpeaks ? modelTitle(st.models.long) : fallbackSpeaker}</b>
          <em>نبرة واحدة حتى آخر الملخص</em>
        </div>
      </div>

      <section className="kmc-voice-box">
        <h2>
          <KmIcon n="mic" /> الأذن
        </h2>
        <p className="kmc-muted">من يحوّل بصمتك إلى نص في {agentName} وماتركس. إذا تعثّرت الأذن الأساسية يكمل الاحتياط تلقائياً.</p>
        {st.ear.options.length === 0 ? (
          <p className="kmc-muted">لا توجد أذن مربوطة على الخادم — الكتابة فقط.</p>
        ) : (
          <div className="kmc-ear-list" role="radiogroup" aria-label="الأذن الأساسية">
            <button
              type="button"
              role="radio"
              aria-checked={chosenEar === ''}
              className={`kmc-ear ${chosenEar === '' ? 'is-on' : ''}`}
              disabled={!!saving}
              onClick={() => chosenEar !== '' && void save('ear', { ear: '' }, 'رجعت الأذن إلى الاختيار التلقائي.')}
            >
              <b>تلقائي</b>
              <small>الأدق المتاح: {earTitle(st.ear.options.some((o) => o.name === 'elevenlabs') ? 'elevenlabs' : st.ear.current)}</small>
            </button>
            {st.ear.options.map((o) => (
              <button
                key={o.name}
                type="button"
                role="radio"
                aria-checked={chosenEar === o.name}
                className={`kmc-ear ${chosenEar === o.name ? 'is-on' : ''}`}
                disabled={!!saving}
                onClick={() => chosenEar !== o.name && void save('ear', { ear: o.name }, `صارت الأذن الأساسية ${earTitle(o.name)}.`)}
              >
                <b>{earTitle(o.name)}</b>
                <small>{EAR_LABEL[o.name]?.sub ?? ''}</small>
                <EarState h={o.health} />
              </button>
            ))}
          </div>
        )}
        {st.ear.options.length > 0 && (
          <div className="kmc-ear-test">
            <div className="kmc-ear-test-head">
              <div>
                <b>اختبر الأذن</b>
                <small>سجّل جملة قصيرة، فتُرسل إلى كل أذن مربوطة معاً، وترى ما فهمته كل واحدة أو سبب فشلها.</small>
              </div>
              {test === 'recording' ? (
                <span className="kmc-ear-test-acts">
                  <span className="kmc-ear-rec" aria-live="polite">
                    <i /> {testSecs} ث
                  </span>
                  <button type="button" className="kmc-btn kmc-btn--line" onClick={() => stopTest(false)}>
                    <KmIcon n="check" /> أوقف واختبر
                  </button>
                  <button type="button" className="kmc-btn kmc-btn--ghost" onClick={() => stopTest(true)}>
                    إلغاء
                  </button>
                </span>
              ) : (
                <button type="button" className="kmc-btn kmc-btn--line" disabled={test === 'sending'} onClick={() => void startTest()}>
                  <KmIcon n="mic" />
                  {test === 'sending' ? 'جارٍ الاختبار…' : 'سجّل جملة'}
                </button>
              )}
            </div>
            {testErr && <p className="kmc-err">{testErr}</p>}
            {testRes && (
              <ul className="kmc-ear-results">
                {testRes.convertNote && <li className="is-bad">{testRes.convertNote}</li>}
                {testRes.results.map((x) => (
                  <li key={x.name} className={x.error || !x.text ? 'is-bad' : 'is-good'}>
                    <header>
                      <b>{earTitle(x.name)}</b>
                      {x.name === testRes.primary && <span className="kmc-chip">الأساسية</span>}
                      <small>{x.seconds} ث</small>
                    </header>
                    {x.error || !x.text ? (
                      <p title={x.error}>✕ {KIND_AR[x.kind ?? 'other'] ?? KIND_AR.other}</p>
                    ) : (
                      <p dir="auto">«{x.text}»</p>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}
      </section>

      <section className="kmc-voice-box">
        <h2>
          <KmIcon n="speaker" /> صوت {agentName}
        </h2>
        {!libOn ? (
          <p className="kmc-muted">صوت ElevenLabs غير مربوط على الخادم، فيرد {agentName} بصوت Gemini أو صوت المتصفح. بعد ربطه تظهر هنا مكتبة الأصوات العربية.</p>
        ) : (
          <>
            <div className="kmc-voice-cur">
              <div>
                <small>الصوت الحالي</small>
                <b>{voiceName || 'لم يُختر صوت بعد — اختر من المكتبة بالأسفل'}</b>
              </div>
              <button
                type="button"
                className="kmc-btn kmc-btn--line"
                disabled={st.voice.source === 'none'}
                onClick={() => void play('sample', (signal) => api.secretaryNarrate({ text: SAMPLE, prefer: 'elevenlabs' }, signal))}
              >
                <KmIcon n={playing === 'sample' ? 'pause' : 'play'} />
                {loadingAudio === 'sample' ? 'جارٍ التحضير…' : playing === 'sample' ? 'إيقاف' : 'اسمع عينة'}
              </button>
              {st.voice.source === 'library' && (
                <button type="button" className="kmc-btn kmc-btn--ghost" disabled={!!saving} onClick={() => void save('reset', { resetVoice: true }, 'رجع الصوت إلى صوت الخادم.')}>
                  الرجوع لصوت الخادم
                </button>
              )}
            </div>

            <h3 className="kmc-voice-sub">مكتبة الأصوات العربية</h3>
            <div className="kmc-voice-filters">
              <div className="kmc-seg" role="group" aria-label="الجنس">
                {[
                  ['', 'الكل'],
                  ['male', 'رجل'],
                  ['female', 'امرأة'],
                ].map(([k, l]) => (
                  <button
                    key={k}
                    type="button"
                    className={gender === k ? 'is-on' : ''}
                    aria-pressed={gender === k}
                    onClick={() => {
                      setGender(k)
                      resetLib()
                    }}
                  >
                    {l}
                  </button>
                ))}
              </div>
              <form
                className="kmc-voice-search"
                onSubmit={(e) => {
                  e.preventDefault()
                  setQuery(search.trim())
                  resetLib()
                }}
              >
                <KmIcon n="search" />
                <input value={search} onChange={(e) => setSearch(e.target.value)} placeholder="ابحث باسم الصوت أو وصفه (بالإنجليزية)" aria-label="بحث في الأصوات" maxLength={40} />
              </form>
            </div>
            {accents.length > 0 && (
              <div className="kmc-voice-accents" role="group" aria-label="اللهجة">
                <button
                  type="button"
                  className={accent === '' ? 'is-on' : ''}
                  aria-pressed={accent === ''}
                  onClick={() => {
                    setAccent('')
                    resetLib()
                  }}
                >
                  كل اللهجات
                </button>
                {accents.map((a) => (
                  <button
                    key={a}
                    type="button"
                    className={accent === a ? 'is-on' : ''}
                    aria-pressed={accent === a}
                    onClick={() => {
                      setAccent(a)
                      resetLib()
                    }}
                  >
                    {a}
                  </button>
                ))}
              </div>
            )}
            {libErr && <p className="kmc-err">{libErr}</p>}
            <div className="kmc-voice-grid">
              {voices.map((v) => {
                const isCur = st.voice.source === 'library' && st.voice.name === v.name && saving !== v.id
                return (
                  <article key={v.id} className={`kmc-voice-item ${isCur ? 'is-cur' : ''}`}>
                    <header>
                      <b dir="auto">{v.name}</b>
                      {isCur && (
                        <span className="kmc-chip tone-green">
                          <KmIcon n="check" /> الحالي
                        </span>
                      )}
                    </header>
                    <div className="kmc-voice-tags">
                      {v.gender && <span>{GENDER_AR[v.gender] ?? v.gender}</span>}
                      {v.age && <span>{AGE_AR[v.age] ?? v.age}</span>}
                      {v.accent && <span dir="auto">{v.accent}</span>}
                      {v.style && <span dir="auto">{v.style}</span>}
                    </div>
                    <div className="kmc-voice-acts">
                      <button
                        type="button"
                        className="kmc-btn kmc-btn--ghost"
                        disabled={!v.preview}
                        onClick={() => void play(v.id, (signal) => api.kamalVoicePreview(v.id, signal))}
                        aria-label={`عينة ${v.name}`}
                      >
                        <KmIcon n={playing === v.id ? 'pause' : 'play'} />
                        {loadingAudio === v.id ? '…' : playing === v.id ? 'إيقاف' : 'عينة'}
                      </button>
                      <button
                        type="button"
                        className="kmc-btn kmc-btn--line"
                        disabled={!!saving || isCur}
                        onClick={() => void save(v.id, { voice: { id: v.id, ownerId: v.ownerId, name: v.name } }, `صار صوت ${agentName} «${v.name}». اسمع العينة بالأعلى.`)}
                      >
                        {saving === v.id ? 'جارٍ الحفظ…' : 'اختر هذا الصوت'}
                      </button>
                    </div>
                  </article>
                )
              })}
            </div>
            {libBusy && <p className="kmc-muted">جارٍ جلب الأصوات…</p>}
            {!libBusy && voices.length === 0 && !libErr && <p className="kmc-muted">لا توجد أصوات بهذه الفلاتر.</p>}
            {more && !libBusy && (
              <button type="button" className="kmc-btn kmc-btn--ghost kmc-voice-more" onClick={() => setPage((p) => p + 1)}>
                أصوات أخرى
              </button>
            )}
          </>
        )}
      </section>
      <p className="kmc-muted kmc-small kmc-voice-note">
        الأذن والصوت من ElevenLabs ضمن اشتراكه الشهري المنفصل، ولا تُحسب في «الصرف». الأصوات ذات السعر الخاص لا تظهر هنا حتى تبقى الكلفة كما هي.
      </p>
    </div>
  )
}
