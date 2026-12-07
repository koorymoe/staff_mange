// مشترك: عرض شهر ساعات البيت (للموظف وللمالك).
export type RSession = { id: string; startedAt: string; endedAt: string | null; running: boolean; hours: number; note: string | null; endNote: string | null; voided: boolean; voidReason?: string }
export type RSummary = { worked: number; required: number; remaining: number; overtime: number; rate: number; pay: number; overtimePay: number }
export type RMonth = { month: string; plan: { requiredHours: number; hourlyRate: number; from: string; to: string | null } | null; summary: RSummary; sessions: RSession[]; running: RSession | null; closesAt: string; closed: boolean }

export const money = (n: number) => n.toLocaleString('en-US') + ' د.ع'
const t = (s: string | null) => (s ? new Date(s).toLocaleString('ar-IQ-u-nu-latn', { timeZone: 'Asia/Baghdad', day: 'numeric', month: 'numeric', hour: '2-digit', minute: '2-digit' }) : 'شغال')

export function RemoteSummary({ m }: { m: RMonth }) {
  const s = m.summary
  const items: [string, string][] = [['اشتغلت', s.worked + ' ساعة']]
  if (m.plan) {
    items.push(['المطلوب', s.required + ' ساعة'], [s.overtime > 0 ? 'إضافي' : 'الباقي', (s.overtime > 0 ? s.overtime : s.remaining) + ' ساعة'], ['سعر الساعة', money(s.rate)], ['المستحق بالراتب', money(s.pay) + (s.overtime > 0 ? ' (الإضافي ' + s.overtime + ' ساعة ما ينصرف تلقائي)' : '')])
  }
  return (
    <div className="row" style={{ flexWrap: 'wrap', marginBottom: 12 }}>
      {items.map(([l, v]) => <div key={l} className="card" style={{ margin: 0, minWidth: 130 }}><div className="hint">{l}</div><strong>{v}</strong></div>)}
      {!m.plan && <div className="hint">ماكو خطة بهالشهر (المالك يحطها: الساعات المطلوبة وسعر الساعة)</div>}
    </div>
  )
}

export function Sessions({ list, onVoid }: { list: RSession[]; onVoid?: (s: RSession) => void }) {
  if (list.length === 0) return <div className="card empty">ماكو جلسات بهالشهر</div>
  return (
    <div className="table-wrap">
      <table className="table">
        <thead><tr><th>من</th><th>لحد</th><th>الساعات</th><th>ملاحظة</th>{onVoid && <th />}</tr></thead>
        <tbody>{list.map((s) => (
          <tr key={s.id} className={s.voided ? 'inactive' : ''}>
            <td>{t(s.startedAt)}</td><td>{t(s.endedAt)}</td><td>{s.hours}</td>
            <td className="hint">{[s.note, s.endNote, s.voided ? 'ملغية: ' + s.voidReason : ''].filter(Boolean).join(' · ')}</td>
            {onVoid && <td>{!s.voided && <button className="btn sm danger-soft" onClick={() => onVoid(s)}>✕ إلغاء الساعات</button>}</td>}
          </tr>
        ))}</tbody>
      </table>
    </div>
  )
}
