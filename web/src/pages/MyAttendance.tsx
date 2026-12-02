import { useState } from 'react'
import { api } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Loading, PageHead } from '../ui/kit'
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
