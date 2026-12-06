import { fmtDateTime } from './kit'

// مشترك بين «دوامي» وشاشة المدير — نفس العرض ونفس الأرقام.
export type Schedule = { kind: 'fixed' | 'flexible'; shift?: string; start?: number; end?: number; days: number }
export type Day = { date: string; status: string; checkIn: string | null; checkOut: string | null; lateMin: number; holiday?: string; leave?: string; shift?: string; outsideShift?: boolean }
export type Summary = { workdays: number; present: number; late: number; lateMin: number; absent: number; leave: number; holiday: number; free: number }
export type MonthView = { month: string; days: Day[]; summary: Summary; schedule: Schedule | null }

export const STATUS: Record<string, [string, string]> = {
  present: ['حاضر', 'ok'],
  late: ['متأخر', 'warn'],
  absent: ['غايب', 'danger'],
  leave: ['إجازة', 'primary'],
  holiday: ['عطلة رسمية', 'primary'],
  free: ['مرن — ما داوم', ''],
  pending: ['بعده', ''],
  upcoming: ['', ''],
  off: ['مو من أيامه', ''],
  no_schedule: ['بلا جدول', ''],
  extra: ['داوم بيوم مو من جدوله', 'ok'],
}
export const DAYS = ['الأحد', 'الاثنين', 'الثلاثاء', 'الأربعاء', 'الخميس', 'الجمعة', 'السبت']
const hhmm = (m: number) => String(Math.floor(m / 60)).padStart(2, '0') + ':' + String(m % 60).padStart(2, '0')
const time = (s: string | null) => (s ? new Date(s).toLocaleTimeString('ar-IQ-u-nu-latn', { hour: '2-digit', minute: '2-digit', timeZone: 'Asia/Baghdad' }) : '—')

export const thisMonth = () => new Date().toLocaleDateString('en-CA', { timeZone: 'Asia/Baghdad' }).slice(0, 7)
export const shiftMonth = (m: string, d: number) => {
  const [y, mo] = m.split('-').map(Number)
  const t = new Date(Date.UTC(y, mo - 1 + d, 1))
  return t.getUTCFullYear() + '-' + String(t.getUTCMonth() + 1).padStart(2, '0')
}

export function ScheduleText({ s }: { s: Schedule | null }) {
  if (!s) return <b>بلا جدول</b>
  const days = s.days === 127 ? 'كل الأيام' : DAYS.filter((_, i) => s.days & (1 << i)).join('، ')
  if (s.kind === 'flexible') return <b>مرن (8 ساعات من الحضور، بلا تأخير) · {days}</b>
  return <b>{s.shift === 'evening' ? 'مسائي' : 'صباحي'} {hhmm(s.start ?? 0)} – {hhmm(s.end ?? 0)} · {days}</b>
}

// اسم الشهر بالحروف («كانون الأول ٢٠٢٦») — أوضح من 2026-12
export const monthName = (m: string) => new Date(m + '-15T12:00:00Z').toLocaleDateString('ar-IQ-u-nu-latn', { month: 'long', year: 'numeric', timeZone: 'UTC' })

// مبدّل الشهر — نفس الشكل بكل شاشة (دوامي، المدير، ساعات البيت)
export function MonthNav({ month, onChange, max = thisMonth() }: { month: string; onChange: (m: string) => void; max?: string | null }) {
  return (
    <div className="monthnav" role="group" aria-label="الشهر">
      <button className="btn ghost sm" onClick={() => onChange(shiftMonth(month, -1))} aria-label="الشهر اللي قبله">‹</button>
      <strong>{monthName(month)}</strong>
      <button className="btn ghost sm" onClick={() => onChange(shiftMonth(month, 1))} disabled={max != null && month >= max} aria-label="الشهر اللي بعده">›</button>
    </div>
  )
}

export function SummaryCards({ s }: { s: Summary }) {
  const pct = s.workdays ? Math.round((s.present * 100) / s.workdays) : null
  return (
    <>
      {pct != null && (
        <div className="card flat progress-line" style={{ marginBottom: 10 }}>
          <div className="spread"><b>حضرت {s.present} من {s.workdays} يوم دوام</b><span className={'badge ' + (pct >= 90 ? 'ok' : pct >= 80 ? 'warn' : 'danger')}>{pct}٪</span></div>
          <div className="bar"><i style={{ width: pct + '%' }} className={pct >= 90 ? 'ok' : pct >= 80 ? 'warn' : 'danger'} /></div>
        </div>
      )}
      <div className="stats">
        <div className="stat ok"><b>{s.present}</b><span>حاضر</span></div>
        <div className="stat warn"><b>{s.late}</b><span>متأخر{s.lateMin ? ' · ' + s.lateMin + ' دقيقة' : ''}</span></div>
        <div className="stat danger"><b>{s.absent}</b><span>غايب</span></div>
        <div className="stat primary"><b>{s.leave}</b><span>إجازة{s.holiday ? ' · ' + s.holiday + ' عطلة' : ''}</span></div>
      </div>
    </>
  )
}

// أيام الشهر: سطر لكل يوم (يقرا زين بالموبايل والكمبيوتر) — الجديد فوگ
export function MonthGrid({ days }: { days: Day[] }) {
  const list = days.filter((d) => d.status !== 'upcoming').slice().reverse()
  if (list.length === 0) return <div className="card empty">ماكو أيام بعد بهالشهر</div>
  return (
    <div className="daylist">
      {list.map((d) => {
        const [label, tone] = STATUS[d.status] ?? [d.status, '']
        const dt = new Date(d.date + 'T12:00:00Z')
        return (
          <div key={d.date} className={'dayrow ' + (tone ? 'is-' + tone : '')}>
            <div className="daydate"><b>{dt.getUTCDate()}</b><span>{DAYS[dt.getUTCDay()]}</span></div>
            <div className="dayinfo">
              <span className={'badge ' + tone}>{label || '—'}</span>
              {(d.holiday || d.leave) && <span className="hint">{d.holiday || d.leave}</span>}
            </div>
            <div className="daytimes">
              <span title={d.checkIn ? fmtDateTime(d.checkIn) : ''}>⬇ {time(d.checkIn)}</span>
              {/* L40: حضر بعد ما خلص الشفت — الانصراف مو معروف */}
              {d.outsideShift ? <span className="hint">بعد نهاية الشفت</span> : <span>⬆ {time(d.checkOut)}</span>}
              {d.lateMin > 0 && <span className="late">+{d.lateMin} د</span>}
            </div>
          </div>
        )
      })}
    </div>
  )
}
