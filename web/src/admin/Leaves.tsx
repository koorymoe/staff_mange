import { useState } from 'react'
import { Link } from 'react-router-dom'
import { api } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Loading, PageHead, fmtDate, thisMonth, today } from '../ui/kit'
import { LEAVE_STATUS, leaveAmount, leaveWhen, type Leave } from '../ui/leaves'

// ═══ «🗓️ إجازات الموظفين» — نقل StaffLeavesPage القديم بشكله (12-10) ═══
// منو مجاز اليوم، وكل طلبات الشهر مقسومة: تنتظر قرار، معتمدة، مرفوضة أو مسحوبة، ومجموع الأيام المعتمدة.
// متابعة بس — القرار من «موافقاتي» حسب مسار كل نوع، والتقديم بالنيابة من «الدوام» ← تفاصيل الموظف.
export default function Leaves() {
  const [month, setMonth] = useState(thisMonth())
  const list = useLoad(() => api<Leave[]>('/leaves'), [])
  const day = today()
  const first = month + '-01'
  const last = month + '-31'
  const inMonth = (list.data ?? []).filter((l) => l.start <= last && l.end >= first)
  const onLeave = (list.data ?? []).filter((l) => l.status === 'approved' && l.start <= day && l.end >= day)
  const groups: [string, string, Leave[]][] = [
    ['⏳', 'تنتظر قرار', inMonth.filter((l) => l.status === 'pending')],
    ['✅', 'معتمدة', inMonth.filter((l) => l.status === 'approved')],
    ['✖', 'مرفوضة أو مسحوبة', inMonth.filter((l) => l.status === 'rejected' || l.status === 'withdrawn')],
  ]
  const approvedDays = groups[1][2].filter((l) => l.unit !== 'hour').reduce((n, l) => n + l.amount, 0)
  return (
    <div className="lv-page">
      <div className="lv-switch">
        <Link to="/me/approvals" className="lv-sw"><b>🏖️ الطلبات</b><small>طلباتي، والطلبات الي تنتظر قرارك</small></Link>
        <span className="lv-sw on"><b>🗓️ سجل إجازات الموظفين</b><small>منو مجاز اليوم، وكل طلبات الشهر</small></span>
      </div>
      <div className="spread">
        <PageHead icon={false} title="🗓️ الإجازات" sub="منو مجاز اليوم، وكل طلبات الشهر. القرار من «موافقاتي» حسب مسار كل نوع." />
        <label className="field"><span>الشهر</span><input className="input" type="month" value={month} onChange={(e) => e.target.value && setMonth(e.target.value)} /></label>
      </div>
      <ErrorBox error={list.error} />
      {!list.data ? !list.error && <Loading /> : (
        <>
          <section className="card lv-today">
            <h3>🏖️ مجازين اليوم ({onLeave.length})</h3>
            {onLeave.length ? <div className="lv-chips">{onLeave.map((l) => <span key={l.id} className="lv-chip">{l.name} · {l.typeName}</span>)}</div> : <p className="hint">ماكو أحد مجاز اليوم</p>}
          </section>
          <div className="lv-tiles">
            {groups.map(([ic, label, l]) => <div key={label} className="lv-tile"><small>{ic} {label}</small><b>{l.length}</b></div>)}
          </div>
          <p className="hint">مجموع أيام الإجازات المعتمدة بالشهر <b>{approvedDays} يوم</b></p>
          {groups.map(([ic, label, l], k) => (
            <section key={label} className="lv-group">
              <div className="spread">
                <h3>{ic} {label} ({l.length})</h3>
                {k === 0 && l.length > 0 && <Link to="/me/approvals" className="btn primary sm">افتح طلبات الإجازات ←</Link>}
              </div>
              {l.length === 0 ? <p className="hint">ماكو.</p> : l.map((x) => {
                const [st, tone] = LEAVE_STATUS[x.status]
                return (
                  <article key={x.id} className="lv-card">
                    <div className="spread"><b>{x.name}</b><span className={'badge ' + tone}>{st}</span></div>
                    <p className="hint">{leaveWhen(x)} · {leaveAmount(x)} · {x.typeName}{x.byOther && ' · بالنيابة'} · انقدّمت {fmtDate(x.createdAt)}</p>
                    {x.reason && <p className="hint">السبب: {x.reason}</p>}
                  </article>
                )
              })}
            </section>
          ))}
          {inMonth.length === 0 && <Empty title="ماكو إجازات بهالشهر" reason="غيّر الشهر من فوگ، أو الطلبات الجديدة تطلع هنا أول ما تنقدّم." />}
        </>
      )}
    </div>
  )
}
