import { fmtClock, narrator, useNarrator } from '../../utils/narrator'
import { KmIcon } from './KamalArt'

// ═══ 🎧 شريط الاستماع (ع 12-18) — فوق خانة الكتابة، يبقى ظاهر وانت تتنقّل بأقسام كمال ═══

const RATES = [0.85, 1, 1.15, 1.3]
const ord = ['الأول', 'الثاني', 'الثالث', 'الرابع', 'الخامس', 'السادس', 'السابع', 'الثامن', 'التاسع', 'العاشر', 'الحادي عشر', 'الثاني عشر']

export default function KamalPlayer() {
  const s = useNarrator()
  if (s.status === 'idle') return null
  const secIdx = s.chunkSection[s.index] ?? 0
  const sec = s.sections[secIdx]
  const pct = s.total ? Math.min(100, (s.elapsed / s.total) * 100) : 0
  const left = Math.max(0, (s.total - s.elapsed) / s.rate)
  const playing = s.status === 'playing' || s.status === 'loading'
  const line =
    s.status === 'loading'
      ? s.retrying
        ? 'الخادم بطيء — أعيد المحاولة…'
        : 'أجهّز الصوت…'
      : s.status === 'ended'
        ? 'انتهى الاستماع'
        : sec
          ? `القسم ${ord[secIdx] ?? secIdx + 1}: ${sec}`
          : s.count > 1
            ? `المقطع ${s.index + 1} من ${s.count}`
            : ''
  return (
    <div className={`kmc-player ${playing ? 'is-playing' : ''}`} role="region" aria-label="الاستماع إلى كمال">
      <div className="kmc-player-row">
        <span className="kmc-player-eq" aria-hidden="true">
          <i />
          <i />
          <i />
          <i />
        </span>
        <span className="kmc-player-txt">
          <b>{s.title}</b>
          <small>
            {line}
            {s.browser && <em> · بصوت المتصفح</em>}
          </small>
        </span>
        <div className="kmc-player-ctl">
          {s.sections.length > 1 && (
            <button type="button" onClick={() => narrator.section(-1)} aria-label="القسم السابق" title="القسم السابق">
              <KmIcon n="next" />
            </button>
          )}
          <button type="button" onClick={() => narrator.nudge(-15)} aria-label="رجوع ١٥ ثانية" title="رجوع ١٥ ثانية">
            <KmIcon n="fwd15" />
          </button>
          <button type="button" className="kmc-player-main" onClick={() => narrator.toggle()} aria-label={playing ? 'إيقاف مؤقت' : 'تشغيل'}>
            <KmIcon n={playing ? 'pause' : 'play'} />
          </button>
          <button type="button" onClick={() => narrator.nudge(15)} aria-label="تقديم ١٥ ثانية" title="تقديم ١٥ ثانية">
            <KmIcon n="back15" />
          </button>
          {s.sections.length > 1 && (
            <button type="button" onClick={() => narrator.section(1)} aria-label="القسم التالي" title="القسم التالي">
              <KmIcon n="prev" />
            </button>
          )}
        </div>
        <select className="kmc-player-rate" value={s.rate} onChange={(e) => narrator.setRate(Number(e.target.value))} aria-label="سرعة القراءة">
          {RATES.map((r) => (
            <option key={r} value={r}>
              {r === 1 ? 'عادي' : `${r}×`}
            </option>
          ))}
        </select>
        <button type="button" className="kmc-player-x" onClick={() => narrator.stop()} aria-label="إغلاق المشغّل" title="إغلاق">
          <KmIcon n="close" />
        </button>
      </div>
      <div className="kmc-player-time">
        <span>{fmtClock(s.elapsed)}</span>
        <button
          type="button"
          className="kmc-player-bar"
          aria-label="انتقل إلى موضع"
          onClick={(e) => {
            const r = e.currentTarget.getBoundingClientRect()
            // الشريط من اليمين لليسار (RTL)
            narrator.seekFraction((r.right - e.clientX) / r.width)
          }}
        >
          <span style={{ width: `${pct}%` }} />
        </button>
        <span title="المتبقي">−{fmtClock(left)}</span>
      </div>
      {s.notice && <p className="kmc-player-note">{s.notice}</p>}
    </div>
  )
}
