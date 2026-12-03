import { fmtDateTime } from './kit'

// مشترك بين «دوامي» وشاشة المدير — نفس العرض ونفس الأرقام.
export type Schedule = { kind: 'fixed' | 'flexible'; shift?: string; start?: number; end?: number; days: number }
export type Day = { date: string; status: string; checkIn: string | null; checkOut: string | null; lateMin: number; holiday?: string; leave?: string; shift?: string }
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
const time = (s: string | null) => (s ? new Date(s).toLocaleTimeString('ar-IQ', { hour: '2-digit', minute: '2-digit', timeZone: 'Asia/Baghdad' }) : '—')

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

export function SummaryCards({ s }: { s: Summary }) {
  const items: [string, number | string, string][] = [
    ['أيام الدوام', s.workdays, ''],
    ['حاضر', s.present, 'ok'],
    ['متأخر', s.late ? s.late + ' (' + s.lateMin + ' دقيقة)' : 0, 'warn'],
    ['غايب', s.absent, 'danger'],
    ['إجازة', s.leave, 'primary'],
    ['عطلة رسمية', s.holiday, 'primary'],
  ]
  return (
    <div className="row" style={{ marginBottom: 12, flexWrap: 'wrap' }}>
      {items.map(([l, v, tone]) => (
        <div key={l} className="card" style={{ margin: 0, minWidth: 120 }}>
          <div className="hint">{l}</div>
          <strong className={tone ? 'badge ' + tone : ''}>{v}</strong>
        </div>
      ))}
    </div>
  )
}

export function MonthGrid({ days }: { days: Day[] }) {
  return (
    <div className="table-wrap">
      <table className="table">
        <thead><tr><th>اليوم</th><th>الحالة</th><th>الحضور</th><th>الانصراف</th><th>التأخير</th></tr></thead>
        <tbody>{days.filter((d) => d.status !== 'upcoming').map((d) => {
          const [label, tone] = STATUS[d.status] ?? [d.status, '']
          const wd = DAYS[new Date(d.date + 'T12:00:00Z').getUTCDay()]
          return (
            <tr key={d.date}>
              <td>{wd} {d.date.slice(8)}</td>
              <td><span className={'badge ' + tone}>{label}</span>{d.holiday && <span className="hint"> {d.holiday}</span>}{d.leave && <span className="hint"> {d.leave}</span>}</td>
              <td title={d.checkIn ? fmtDateTime(d.checkIn) : ''}>{time(d.checkIn)}</td>
              <td>{time(d.checkOut)}</td>
              <td>{d.lateMin ? d.lateMin + ' دقيقة' : '—'}</td>
            </tr>
          )
        })}</tbody>
      </table>
    </div>
  )
}
