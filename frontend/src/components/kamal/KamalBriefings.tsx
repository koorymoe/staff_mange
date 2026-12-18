import { useEffect, useState } from 'react'
import { api, type SecretaryBriefing, type SecretaryBriefingDetail, type SecretaryBriefingList } from '../../api'
import { askConfirm } from '../../ui/dialogs'
import { fmtDateTime } from '../../utils/date'
import { narrator, savedListenIndex, useNarrator } from '../../utils/narrator'
import { BRIEF_IN_PROGRESS, briefingTrack } from './kamalShared'
import { KmIcon } from './KamalArt'

// ═══ 🎧 الملخصات الصوتية (ع 12-18) ═══
// «ينطيني ملخصات طويله مدتها مثلا ٤٠ دقيقه… من يقراها اريده يطول ٤٠ دقيقه بدون اخطاء بالكلام»:
// كمال يجمع المعلومات من النظام ← يرتّب الأقسام ← يكتبها قسماً قسماً بلغة تنحچي (الأرقام كلمات،
// بلا رموز)، والخادم ينظّف كل مقطع قبل الصوت. تگدر تبدي تسمع من يخلص أول قسم، والباقي يلحگ.

const IN_PROGRESS = BRIEF_IN_PROGRESS
const STATUS: Record<SecretaryBriefing['status'], string> = {
  QUEUED: 'بالانتظار',
  RESEARCH: 'يجمع المعلومات',
  PLAN: 'يرتّب الأقسام',
  WRITING: 'يكتب',
  READY: 'جاهز للاستماع',
  PAUSED: 'متوقف',
  FAILED: 'تعذّر',
}
const TONE: Record<SecretaryBriefing['status'], string> = {
  QUEUED: 'gold',
  RESEARCH: 'gold',
  PLAN: 'gold',
  WRITING: 'gold',
  READY: 'green',
  PAUSED: 'amber',
  FAILED: 'red',
}
const PRESETS = [
  { t: 'يوم الشركة', v: 'ملخص يوم الشركة اليوم: الحضور والغياب، الحجوزات المنجزة والمتأخرة، المهام المفتوحة، وما ينتظر قراري' },
  { t: 'الأسبوع', v: 'ملخص الأسبوع: ما أُنجز وما تأخر، أداء الفرق والموظفين، المال الداخل والخارج، وما يجب أن أركّز عليه الأسبوع القادم' },
  { t: 'المشاريع', v: 'وضع المشاريع المفتوحة: مرحلة كل مشروع، أين التأخير ولماذا، ومن المسؤول، وما الخطوة التالية' },
  { t: 'المالية', v: 'المالية هذا الشهر: الإيراد والمصاريف، الفواتير المعلّقة والمتأخرة، وأين يذهب المال' },
  { t: 'الموظفون', v: 'أداء الموظفين والفرق هذا الشهر: من يتقدّم، ومن يحتاج متابعة أو تدريباً، والانضباط بالحضور' },
  { t: 'الزبائن', v: 'الزبائن هذا الشهر: الحجوزات الجديدة، الشكاوى، الالتزامات المتأخرة، والزبائن الكبار' },
]
const MINUTES = [5, 10, 20, 30, 40, 50]

function mins(m: number): string {
  const r = Math.round(m)
  return m < 1 ? 'أقل من دقيقة' : r <= 1 ? 'دقيقة واحدة' : r === 2 ? 'دقيقتان' : r <= 10 ? `${r} دقائق` : `${r} دقيقة`
}

export default function KamalBriefings({
  agentName,
  data,
  error,
  reload,
}: {
  agentName: string
  data: SecretaryBriefingList | null
  error: string
  reload: () => void
}) {
  const [openId, setOpenId] = useState<string | null>(null)
  const [detail, setDetail] = useState<{ key: string; d?: SecretaryBriefingDetail; error?: string } | null>(null)
  const [detailReload, setDetailReload] = useState(0)
  const [preset, setPreset] = useState<number | null>(0)
  const [topic, setTopic] = useState(PRESETS[0].v)
  const [minutes, setMinutes] = useState(40)
  const [style, setStyle] = useState<SecretaryBriefing['style']>('FUSHA')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const narr = useNarrator()

  const rows = data?.briefings ?? []
  const anyRunning = rows.some((b) => b.running || IN_PROGRESS.includes(b.status))
  // القائمة تتحدّث كل ٦ ثواني والملخص يُكتب
  useEffect(() => {
    if (!anyRunning) return
    const t = window.setInterval(reload, 6000)
    return () => window.clearInterval(t)
  }, [anyRunning, reload])

  const detailKey = openId ? `${openId}#${detailReload}` : ''
  useEffect(() => {
    if (!openId) return
    let alive = true
    const ctl = new AbortController()
    api
      .secretaryBriefing(openId, ctl.signal)
      .then((d) => {
        if (!alive) return
        setDetail({ key: detailKey, d })
        // يسمعه وهو يُكتب: المشغّل ياخذ المقاطع الجديدة
        narrator.update(briefingTrack(d))
      })
      .catch((e: unknown) => {
        if (alive) setDetail({ key: detailKey, error: e instanceof Error ? e.message : 'تعذّر فتح الملخص' })
      })
    return () => {
      alive = false
      ctl.abort()
    }
  }, [openId, detailKey])
  const cur = openId && detail?.key === detailKey ? detail : null
  const d = cur?.d
  const writing = !!d && (d.briefing.running || IN_PROGRESS.includes(d.briefing.status))
  useEffect(() => {
    if (!writing) return
    const t = window.setTimeout(() => setDetailReload((n) => n + 1), 6000)
    return () => window.clearTimeout(t)
  }, [writing, detailKey])

  const create = async () => {
    const t = topic.trim()
    if (!t || busy) return
    setBusy(true)
    setErr('')
    try {
      const b = await api.secretaryCreateBriefing({ topic: t, minutes, style })
      reload()
      setOpenId(b.id)
      setDetailReload((n) => n + 1)
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'تعذّر بدء الملخص')
    } finally {
      setBusy(false)
    }
  }
  const resume = async (id: string) => {
    setErr('')
    try {
      await api.secretaryResumeBriefing(id)
      reload()
      setDetailReload((n) => n + 1)
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'تعذّر إكمال الملخص')
    }
  }
  const remove = async (b: SecretaryBriefing) => {
    if (!(await askConfirm(`هل تريد حذف الملخص «${b.title || b.topic}»؟`, { danger: true, okLabel: 'احذف' }))) return
    setErr('')
    try {
      await api.secretaryDeleteBriefing(b.id)
      if (narr.key === `briefing:${b.id}`) narrator.stop()
      if (openId === b.id) setOpenId(null)
      reload()
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'تعذّر الحذف')
    }
  }
  const listen = (dd: SecretaryBriefingDetail, from?: number) => {
    const track = briefingTrack(dd)
    if (!track.chunks.length) return
    if (narr.key === track.key && from === undefined) {
      narrator.toggle()
      return
    }
    narrator.play(track, from)
  }

  const spent = data ? `${data.spentTodayUSD.toFixed(2)}$ من ${data.dailyLimitUSD.toFixed(2)}$` : ''

  // ── قارئ ملخص واحد ──
  if (openId) {
    const b = d?.briefing ?? rows.find((x) => x.id === openId)
    const sections = d?.sections ?? []
    const outline = d?.outline ?? []
    const trackKey = `briefing:${openId}`
    const mine = narr.key === trackKey && narr.status !== 'idle'
    const playingSec = mine ? narr.chunkSection[narr.index] ?? -1 : -1
    const firstChunk = (sec: number) => (d?.chunks ?? []).findIndex((c) => c.section === sec)
    const saved = savedListenIndex(trackKey)
    const listenMins = d ? d.totalSeconds / 60 : b?.listenMinutes ?? 0
    return (
      <div className="kmc-area kmc-brief">
        <button type="button" className="kmc-backlink" onClick={() => setOpenId(null)}>
          <KmIcon n="back" /> كل الملخصات
        </button>
        {cur?.error && (
          <div className="kmc-area-err" role="alert">
            <p>{cur.error}</p>
            <button type="button" className="kmc-btn" onClick={() => setDetailReload((n) => n + 1)}>
              أعد المحاولة
            </button>
          </div>
        )}
        {!b && !cur?.error && <p className="kmc-muted kmc-area-wait">جارٍ فتح الملخص…</p>}
        {b && (
          <>
            <header className="kmc-brief-head">
              <span className={`kmc-chip tone-${TONE[b.status]}`}>{STATUS[b.status]}</span>
              <h1>{b.title || b.topic}</h1>
              {b.title && <p className="kmc-brief-topic">{b.topic}</p>}
              <p className="kmc-brief-meta">
                <span>
                  <KmIcon n="clock" /> {listenMins > 0 ? `${mins(listenMins)} استماع` : `${mins(b.minutes)} مطلوبة`}
                </span>
                <span>{b.style === 'IRAQI' ? 'باللهجة العراقية' : 'بالفصحى'}</span>
                <span>{fmtDateTime(b.createdAt, { day: 'numeric', month: 'long', hour: 'numeric', minute: '2-digit', numberingSystem: 'latn' })}</span>
              </p>
              <div className="kmc-brief-acts">
                {d && (d.chunks?.length ?? 0) > 0 && (
                  <button type="button" className="kmc-btn kmc-btn--gold" onClick={() => listen(d)}>
                    <KmIcon n={mine && (narr.status === 'playing' || narr.status === 'loading') ? 'pause' : 'play'} />
                    {mine && (narr.status === 'playing' || narr.status === 'loading')
                      ? 'إيقاف مؤقت'
                      : mine && narr.status === 'paused'
                        ? 'تابع الاستماع'
                        : saved
                          ? 'كمّل من حيث توقفت'
                          : writing
                            ? 'استمع للمكتوب'
                            : 'استمع'}
                  </button>
                )}
                {d && (saved || mine) && (
                  <button type="button" className="kmc-btn kmc-btn--ghost" onClick={() => listen(d, 0)}>
                    من البداية
                  </button>
                )}
                {(b.status === 'PAUSED' || b.status === 'FAILED') && !b.running && (
                  <button type="button" className="kmc-btn" onClick={() => void resume(b.id)}>
                    <KmIcon n="refresh" /> كمّل الكتابة
                  </button>
                )}
                {!writing && (
                  <button type="button" className="kmc-btn kmc-btn--ghost kmc-btn--danger" onClick={() => void remove(b)}>
                    <KmIcon n="trash" /> حذف
                  </button>
                )}
              </div>
            </header>
            {(writing || b.status === 'PAUSED' || b.status === 'FAILED') && (
              <div className={`kmc-brief-progress tone-${TONE[b.status]}`} role="status">
                <div>
                  <b>
                    {b.status === 'QUEUED' || b.status === 'RESEARCH'
                      ? `${agentName} يجمع المعلومات من النظام…`
                      : b.status === 'PLAN'
                        ? 'يرتّب أقسام الملخص…'
                        : b.status === 'WRITING'
                          ? `يكتب القسم ${Math.min(sections.length + 1, Math.max(outline.length, 1))} من ${outline.length || '…'}`
                          : b.error || STATUS[b.status]}
                  </b>
                  {writing && <small>تقدر تبدأ الاستماع من يخلص أول قسم — الباقي يلحق وأنت تسمع.</small>}
                </div>
                {outline.length > 0 && (
                  <span className="kmc-meter" aria-hidden="true">
                    <i style={{ width: `${Math.round((sections.length / outline.length) * 100)}%` }} />
                  </span>
                )}
              </div>
            )}
            {err && (
              <p className="kmc-err" role="alert">
                {err}
              </p>
            )}
            <ol className="kmc-brief-secs">
              {outline.map((o, i) => {
                const s = sections[i]
                const at = s ? firstChunk(i) : -1
                return (
                  <li key={i} className={`${s ? '' : 'is-pending'} ${playingSec === i ? 'is-playing' : ''}`}>
                    <div className="kmc-brief-sec-head">
                      <span className="kmc-brief-n">{i + 1}</span>
                      <h2>{s?.title || o.title}</h2>
                      {s && d && at >= 0 && (
                        <button type="button" className="kmc-chipbtn" onClick={() => listen(d, at)} title="استمع من هذا القسم">
                          <KmIcon n={playingSec === i && narr.status === 'playing' ? 'wave' : 'play'} />
                          {playingSec === i ? 'يُقرأ الآن' : 'استمع من هنا'}
                        </button>
                      )}
                    </div>
                    {s ? (
                      <div className="kmc-brief-text">
                        {s.text
                          .split(/\n+/)
                          .filter((p) => p.trim())
                          .map((p, j) => (
                            <p key={j}>{p}</p>
                          ))}
                      </div>
                    ) : (
                      <p className="kmc-muted">{o.goal || 'لم يُكتب بعد'}</p>
                    )}
                  </li>
                )
              })}
              {outline.length === 0 && d && <p className="kmc-muted kmc-area-wait">ستظهر الأقسام هنا بعد ما يرتّبها {agentName}.</p>}
            </ol>
          </>
        )}
      </div>
    )
  }

  // ── القائمة + ملخص جديد ──
  return (
    <div className="kmc-area kmc-brief">
      <header className="kmc-area-head">
        <span className="kmc-area-ic">
          <KmIcon n="headphones" />
        </span>
        <div>
          <h1>الملخصات الصوتية</h1>
          <p>ملخص طويل من بيانات النظام، يقرأه {agentName} عليك بصوت واضح — حتى خمسين دقيقة.</p>
        </div>
        <button type="button" className="kmc-iconbtn" onClick={reload} aria-label="تحديث" title="تحديث">
          <KmIcon n="refresh" />
        </button>
      </header>
      {error && (
        <div className="kmc-area-err" role="alert">
          <p>{error}</p>
          <button type="button" className="kmc-btn" onClick={reload}>
            أعد المحاولة
          </button>
        </div>
      )}
      <form
        className="kmc-brief-new"
        onSubmit={(e) => {
          e.preventDefault()
          void create()
        }}
      >
        <h2>ملخص جديد</h2>
        <div className="kmc-chips" role="radiogroup" aria-label="موضوع جاهز">
          {PRESETS.map((p, i) => (
            <button
              key={p.t}
              type="button"
              role="radio"
              aria-checked={preset === i}
              className={preset === i ? 'is-on' : ''}
              onClick={() => {
                setPreset(i)
                setTopic(p.v)
              }}
            >
              {p.t}
            </button>
          ))}
          <button
            type="button"
            role="radio"
            aria-checked={preset === null}
            className={preset === null ? 'is-on' : ''}
            onClick={() => {
              setPreset(null)
              setTopic('')
            }}
          >
            موضوع آخر
          </button>
        </div>
        <label className="kmc-field">
          <span>عن ماذا يكون الملخص؟</span>
          <textarea
            value={topic}
            onChange={(e) => {
              setTopic(e.target.value)
              setPreset(null)
            }}
            rows={3}
            maxLength={600}
            placeholder="مثلاً: وضع مشاريع الطاقة الشمسية هذا الشهر، وأين التأخير، وماذا أقرر"
          />
        </label>
        <div className="kmc-brief-opts">
          <div className="kmc-field">
            <span>المدة</span>
            <div className="kmc-seg" role="radiogroup" aria-label="مدة الملخص">
              {MINUTES.map((m) => (
                <button key={m} type="button" role="radio" aria-checked={minutes === m} className={minutes === m ? 'is-on' : ''} onClick={() => setMinutes(m)}>
                  {m} د
                </button>
              ))}
            </div>
          </div>
          <div className="kmc-field">
            <span>الأسلوب</span>
            <div className="kmc-seg" role="radiogroup" aria-label="أسلوب الكلام">
              <button type="button" role="radio" aria-checked={style === 'FUSHA'} className={style === 'FUSHA' ? 'is-on' : ''} onClick={() => setStyle('FUSHA')}>
                فصحى واضحة
              </button>
              <button type="button" role="radio" aria-checked={style === 'IRAQI'} className={style === 'IRAQI' ? 'is-on' : ''} onClick={() => setStyle('IRAQI')}>
                عراقي
              </button>
            </div>
          </div>
        </div>
        <div className="kmc-brief-go">
          <button type="submit" className="kmc-btn kmc-btn--gold" disabled={busy || !topic.trim() || data?.enabled === false}>
            <KmIcon n="sparkle" /> {busy ? 'يبدأ…' : `اكتب الملخص (${minutes} دقيقة)`}
          </button>
          <small>
            يكتبه {agentName} بالخلفية — تقدر تطلع وترجع. {minutes >= 30 && 'الملخص الطويل يستهلك جزءاً كبيراً من حد الصرف اليومي، وإذا خلص الحد يتوقف ويكمل من نفس القسم.'}
            {spent && <> صرف {agentName} وماتركس اليوم: <b dir="ltr">{spent}</b>.</>}
          </small>
        </div>
        {data && !data.enabled && <p className="kmc-warn">{agentName} غير مفعّل على الخادم — يحتاج مفتاح الذكاء الاصطناعي.</p>}
        {data && data.enabled && !data.voice && (
          <p className="kmc-warn">صوت {agentName} عالي الجودة غير مربوط بالخادم — سيُقرأ الملخص بصوت المتصفح حتى يُضاف مفتاح الصوت.</p>
        )}
        {err && (
          <p className="kmc-err" role="alert">
            {err}
          </p>
        )}
      </form>

      <section className="kmc-area-list">
        <h2>ملخصاتي</h2>
        {!data && !error && <p className="kmc-muted kmc-area-empty">جارٍ التحميل…</p>}
        {data && rows.length === 0 && <p className="kmc-muted kmc-area-empty">لا توجد ملخصات بعد — اختر موضوعاً واضغط «اكتب الملخص».</p>}
        <ul>
          {rows.map((b) => {
            const run = b.running || IN_PROGRESS.includes(b.status)
            const live = narr.key === `briefing:${b.id}` && narr.status !== 'idle'
            return (
              <li key={b.id}>
                <button type="button" className={`kmc-area-item tone-${TONE[b.status]}`} onClick={() => setOpenId(b.id)}>
                  <KmIcon n={live ? 'wave' : 'headphones'} />
                  <span className="kmc-area-txt">
                    <b>{b.title || b.topic}</b>
                    <small>
                      {run
                        ? `${STATUS[b.status]}${b.planned ? ` · ${b.sections} من ${b.planned} أقسام` : ''}`
                        : b.status === 'READY'
                          ? `${mins(b.listenMinutes)} استماع · ${b.style === 'IRAQI' ? 'عراقي' : 'فصحى'}`
                          : b.error || STATUS[b.status]}
                    </small>
                  </span>
                  {run && b.planned > 0 && (
                    <span className="kmc-meter kmc-meter--sm" aria-hidden="true">
                      <i style={{ width: `${Math.round((b.sections / b.planned) * 100)}%` }} />
                    </span>
                  )}
                  <span className="kmc-area-badge">{live ? 'يُقرأ الآن' : STATUS[b.status]}</span>
                  <KmIcon n="chev" />
                </button>
              </li>
            )
          })}
        </ul>
      </section>
    </div>
  )
}
