import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, today } from '../ui/kit'
import { AddButton, CancelButton, DeleteButton, SaveButton } from '../ui/buttons'
import { toast } from '../ui/toast'
import { LEAVE_STATUS, LeaveForm, leaveAmount, leaveWhen, type Balance, type Leave, type LeaveType } from '../ui/leaves'
import { myLeavesShown } from '../lib/myLeaves'
import { Bidi } from '../ui/Bidi'
import { MonthGrid, MonthNav, ScheduleText, SummaryCards, type MonthView, thisMonth } from '../ui/attendance'

// دوامي — نفس الحساب اللي يشوفه المدير (قواعد الدوام المعتمدة 12-02).
export default function MyAttendance() {
  const [month, setMonth] = useState(thisMonth())
  const v = useLoad(() => api<MonthView>('/me/attendance?month=' + month), [month])
  return (
    <>
      <PageHead title="دوامي" sub="حضورك ينسجل أول ما تفتح النظام من شبكة الشركة (والميداني من أول شغلة بيومه). الانصراف تلقائي بنهاية الشفت.">
        <MonthNav month={month} onChange={setMonth} />
      </PageHead>
      <ErrorBox error={v.error} />
      {!v.data ? !v.error && <Loading /> : (
        <>
          <div className="card is-info spread mb-3">
            <div>
              <div className="hint">جدولك اليوم</div>
              <ScheduleText s={v.data.schedule} />
            </div>
            {v.data.schedule?.kind === 'fixed' && <ShiftChanges onChange={v.reload} />}
          </div>
          <SummaryCards s={v.data.summary} />
        </>
      )}
      <MyLeaves onChange={v.reload} />
      {v.data && <><h2 className="mt-4 mb-3">أيام الشهر</h2><MonthGrid days={v.data.days} /></>}
    </>
  )
}

// ٦.١ الإجازة من أول شاشة «دوامي»: الرصيد، والطلب، والمتابعة، والسحب.
function MyLeaves({ onChange }: { onChange: () => void }) {
  const m = useLoad(() => api<{ requests: Leave[]; balances: Balance[]; types: LeaveType[] }>('/me/leaves'), [])
  const [asking, setAsking] = useState(false)
  const [all, setAll] = useState(false)
  const withdraw = async (l: Leave) => {
    await post('/me/leaves/' + l.id + '/withdraw', {})
    toast('انسحب')
    m.reload()
    onChange()
  }
  // ٦.١ «ويتابعها»: اللي تنتظر تبين دايماً وبالأول، وبعدها آخر 5، والباقي ورا «المزيد»
  const { shown: recent, more } = myLeavesShown(m.data?.requests ?? [], 5, all)
  return (
    <div className="card stack mb-3">
      <div className="spread">
        <h2>🌴 إجازاتي</h2>
        <AddButton sm onClick={() => setAsking(true)} disabled={!m.data?.types.length}>+ طلب إجازة</AddButton>
      </div>
      <ErrorBox error={m.error} />
      {m.data && m.data.balances.length > 0 && (
        <div className="grid2">{m.data.balances.map((b) => (
          <div key={b.typeId + b.year} className="balance">
            <div className="spread"><b>{b.typeName}{b.year !== Number(today().slice(0, 4)) && <span className="hint"> · سنة {b.year}</span>}</b><span><b>{b.available}</b> <span className="hint">متاح من {b.entitlement}</span></span></div>
            <div className="bar"><i className="primary" style={{ width: (b.entitlement ? Math.max(0, Math.min(100, (b.available * 100) / b.entitlement)) : 0) + '%' }} /></div>
            {b.pending > 0 && <span className="hint">محجوز {b.pending} بطلبات تنتظر</span>}
          </div>
        ))}</div>
      )}
      {m.data && (recent.length === 0 ? <Empty bare icon="🌴" title="ماكو طلبات إجازة" reason="اطلب إجازة من «+ طلب إجازة» فوگ — تطلع هنا وتشوف وين واصلة." /> : recent.map((l) => {
        const [label, tone] = LEAVE_STATUS[l.status]
        return (
          <div key={l.id} className="row">
            <span className={'badge ' + tone}>{label}</span>
            <span>{l.typeName} · <Bidi text={leaveWhen(l)} /> · {leaveAmount(l)}</span>
            {l.byOther && <span className="hint">(انقدّمت بالنيابة)</span>}
            {l.status === 'pending' && <DeleteButton label="⏹ سحب" ok="سحب" confirm={'تسحب طلب ' + l.typeName + ' (' + leaveWhen(l) + ')؟'} onConfirm={() => withdraw(l)} />}
          </div>
        )
      }))}
      {m.data && (more > 0 || all) && (
        <button className="btn sm soft" onClick={() => setAll(!all)}>{all ? 'أقل' : 'المزيد (' + more + ')'}</button>
      )}
      {asking && m.data && <LeaveForm types={m.data.types} url="/me/leaves" title="طلب إجازة" onClose={() => setAsking(false)} onDone={() => { m.reload(); onChange() }} />}
    </div>
  )
}

type ShiftChange = { id: string; day: string; shift: string; start: string; end: string; reason: string; status: string }
const SC_STATUS: Record<string, string> = { pending: 'بانتظار الموافقة', approved: 'معتمد', rejected: 'مرفوض', withdrawn: 'مسحوب' }

// ١.٤ تغيير الشفت ليوم معين بموافقة — حضورك ذاك اليوم ينحسب على الشفت الجديد.
function ShiftChanges({ onChange }: { onChange: () => void }) {
  const list = useLoad(() => api<ShiftChange[]>('/me/attendance/shift-changes'), [])
  const [open, setOpen] = useState(false)
  const [f, setF] = useState({ day: today(), shift: 'morning', start: '08:00', end: '16:00', reason: '' })
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/me/attendance/shift-changes', f)
      toast('انقدّم — راح يوصل للموافقة')
      list.reload()
      onChange()
      setOpen(false)
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  const pending = (list.data ?? []).filter((c) => c.status === 'pending' || (c.status === 'approved' && c.day >= today()))
  return (
    <span className="row">
      {pending.map((c) => <Badge key={c.id}>{c.day}: {c.start}–{c.end} ({SC_STATUS[c.status]})</Badge>)}
      <button className="btn sm" onClick={() => setOpen(true)}>تغيير شفت ليوم</button>
      {open && (
        <Modal title="تغيير شفت ليوم معين" onClose={() => setOpen(false)}>
          <form className="stack" onSubmit={save}>
            <div className="grid2">
              <Field label="اليوم"><input className="input" type="date" min={today()} value={f.day} onChange={(e) => setF({ ...f, day: e.target.value })} /></Field>
              <Field label="الشفت"><select className="input" value={f.shift} onChange={(e) => setF({ ...f, shift: e.target.value })}><option value="morning">صباحي</option><option value="evening">مسائي</option></select></Field>
              <Field label="من"><input className="input" type="time" dir="ltr" value={f.start} onChange={(e) => setF({ ...f, start: e.target.value })} /></Field>
              <Field label="لحد" hint="24:00 = نص الليل"><input className="input" dir="ltr" value={f.end} onChange={(e) => setF({ ...f, end: e.target.value })} /></Field>
            </div>
            <Field label="السبب"><input className="input" value={f.reason} onChange={(e) => setF({ ...f, reason: e.target.value })} /></Field>
            <ErrorBox error={err} />
            <div className="actions"><SaveButton>تقديم</SaveButton><CancelButton onClick={() => setOpen(false)} /></div>
          </form>
        </Modal>
      )}
    </span>
  )
}
