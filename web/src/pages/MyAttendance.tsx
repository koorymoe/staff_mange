import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Loading, PageHead } from '../ui/kit'
import { askConfirm } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { LEAVE_STATUS, LeaveForm, leaveAmount, leaveWhen, type Balance, type Leave, type LeaveType } from '../ui/leaves'
import { MonthGrid, ScheduleText, SummaryCards, type MonthView, thisMonth, shiftMonth } from '../ui/attendance'

// دوامي — نفس الحساب اللي يشوفه المدير (قواعد الدوام المعتمدة 12-02).
export default function MyAttendance() {
  const [month, setMonth] = useState(thisMonth())
  const v = useLoad(() => api<MonthView>('/me/attendance?month=' + month), [month])
  return (
    <>
      <PageHead title="دوامي" sub="الحضور: أول ما تفتح النظام من شبكة الشركة، والميدان من أول شغلة بيومك. الانصراف تلقائي بنهاية الشفت.">
        <div className="row">
          <button className="btn sm" onClick={() => setMonth(shiftMonth(month, -1))}>→ الشهر اللي قبله</button>
          <strong>{month}</strong>
          <button className="btn sm" onClick={() => setMonth(shiftMonth(month, 1))} disabled={month >= thisMonth()}>اللي بعده ←</button>
        </div>
      </PageHead>
      <MyLeaves onChange={v.reload} />
      <ErrorBox error={v.error} />
      {!v.data ? !v.error && <Loading /> : (
        <>
          <div className="card hint" style={{ marginBottom: 12 }}>جدولك اليوم: <ScheduleText s={v.data.schedule} /></div>
          <SummaryCards s={v.data.summary} />
          <MonthGrid days={v.data.days} />
        </>
      )}
    </>
  )
}

// ٦.١ الإجازة من أول شاشة «دوامي»: الرصيد، والطلب، والمتابعة، والسحب.
function MyLeaves({ onChange }: { onChange: () => void }) {
  const m = useLoad(() => api<{ requests: Leave[]; balances: Balance[]; types: LeaveType[] }>('/me/leaves'), [])
  const [asking, setAsking] = useState(false)
  const withdraw = async (l: Leave) => {
    if (!(await askConfirm('تسحب طلب ' + l.typeName + ' (' + leaveWhen(l) + ')؟', { danger: true, ok: 'سحب' }))) return
    try {
      await post('/me/leaves/' + l.id + '/withdraw', {})
      toast('انسحب')
      m.reload()
      onChange()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const recent = (m.data?.requests ?? []).slice(0, 5)
  return (
    <div className="card stack" style={{ marginBottom: 12 }}>
      <div className="spread">
        <strong>إجازاتي</strong>
        <button className="btn primary sm" onClick={() => setAsking(true)} disabled={!m.data?.types.length}>+ طلب إجازة</button>
      </div>
      <ErrorBox error={m.error} />
      {m.data && m.data.balances.length > 0 && (
        <div className="row" style={{ flexWrap: 'wrap' }}>{m.data.balances.map((b) => (
          <span key={b.typeId} className="badge primary">{b.typeName}: متاح {b.available}{b.pending ? ' (محجوز ' + b.pending + ')' : ''} من {b.entitlement}</span>
        ))}</div>
      )}
      {m.data && (recent.length === 0 ? <div className="hint">ماكو طلبات</div> : recent.map((l) => {
        const [label, tone] = LEAVE_STATUS[l.status]
        return (
          <div key={l.id} className="row">
            <span className={'badge ' + tone}>{label}</span>
            <span>{l.typeName} · {leaveWhen(l)} · {leaveAmount(l)}</span>
            {l.byOther && <span className="hint">(انقدّمت بالنيابة)</span>}
            {l.status === 'pending' && <button className="btn sm" onClick={() => withdraw(l)}>سحب</button>}
          </div>
        )
      }))}
      {asking && m.data && <LeaveForm types={m.data.types} url="/me/leaves" title="طلب إجازة" onClose={() => setAsking(false)} onDone={() => { m.reload(); onChange() }} />}
    </div>
  )
}
