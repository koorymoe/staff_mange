// مشترك: عرض شهر ساعات البيت (للموظف وللمالك).
export type RSession = { id: string; startedAt: string; endedAt: string | null; running: boolean; hours: number; note: string | null; endNote: string | null; voided: boolean; voidReason?: string }
export type RSummary = { worked: number; required: number; remaining: number; overtime: number; rate: number; pay: number; overtimePay: number }
export type RMonth = { month: string; plan: { requiredHours: number; hourlyRate: number; from: string; to: string | null } | null; summary: RSummary; sessions: RSession[]; running: RSession | null; closesAt: string; closed: boolean }

import { Empty, Stat } from './kit'
import { RejectButton } from './buttons'

export const money = (n: number) => n.toLocaleString('en-US') + ' د.ع'
const t = (s: string | null) => (s ? new Date(s).toLocaleString('ar-IQ-u-nu-latn', { timeZone: 'Asia/Baghdad', day: 'numeric', month: 'numeric', hour: '2-digit', minute: '2-digit' }) : 'شغال')

export function RemoteSummary({ m }: { m: RMonth }) {
  const s = m.summary
  return (
    <>
      <div className="stats">
        <Stat tone="blue" icon="⏱️" label="اشتغلت" value={s.worked + ' ساعة'} />
        {m.plan && <>
          <Stat icon="🎯" label="المطلوب" value={s.required + ' ساعة'} />
          <Stat tone={s.overtime > 0 ? 'violet' : 'amber'} icon={s.overtime > 0 ? '➕' : '⏳'} label={s.overtime > 0 ? 'إضافي' : 'الباقي'} value={(s.overtime > 0 ? s.overtime : s.remaining) + ' ساعة'} />
          <Stat icon="💵" label="سعر الساعة" value={money(s.rate)} />
          <Stat tone="green" icon="💰" label="المستحق بالراتب" value={money(s.pay)} hint={s.overtime > 0 ? 'الإضافي ' + s.overtime + ' ساعة ما ينصرف تلقائي' : undefined} />
        </>}
      </div>
      {!m.plan && <div className="hint mb-3">ماكو خطة بهالشهر (المالك يحطها: الساعات المطلوبة وسعر الساعة)</div>}
    </>
  )
}

export function Sessions({ list, onVoid }: { list: RSession[]; onVoid?: (s: RSession) => void }) {
  if (list.length === 0) return <Empty icon="🏠" title="ماكو جلسات بهالشهر" reason="الجلسة تنسجل من يشغّل العدّاد بصفحة «ساعات البيت»." />
  return (
    <div className="table-wrap">
      <table className="table">
        <thead><tr><th>من</th><th>لحد</th><th>الساعات</th><th>ملاحظة</th>{onVoid && <th />}</tr></thead>
        <tbody>{list.map((s) => (
          <tr key={s.id} className={s.voided ? 'inactive' : ''}>
            <td>{t(s.startedAt)}</td><td>{t(s.endedAt)}</td><td>{s.hours}</td>
            <td className="hint">{[s.note, s.endNote, s.voided ? 'ملغية: ' + s.voidReason : ''].filter(Boolean).join(' · ')}</td>
            {onVoid && <td>{!s.voided && <RejectButton sm onClick={() => onVoid(s)}>✕ إلغاء الساعات</RejectButton>}</td>}
          </tr>
        ))}</tbody>
      </table>
    </div>
  )
}
