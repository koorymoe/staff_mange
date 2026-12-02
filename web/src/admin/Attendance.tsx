import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Field, Loading, Modal, PageHead, today } from '../ui/kit'
import { toast } from '../ui/toast'
import { LeaveForm, type LeaveType } from '../ui/leaves'
import { DAYS, MonthGrid, ScheduleText, SummaryCards, type MonthView, type Schedule, type Summary, shiftMonth, thisMonth } from '../ui/attendance'

type Row = { accountId: string; name: string; units: string[]; schedule: Schedule | null; summary: Summary }
type SchedRow = Schedule & { id: string; from: string; to: string | null; reason: string }

// دوام الموظفين بنطاقك — نفس الحساب ونفس الأرقام اللي يشوفها الموظف بـ«دوامي».
export default function Attendance() {
  const [month, setMonth] = useState(thisMonth())
  const team = useLoad(() => api<Row[]>('/attendance/team?month=' + month), [month])
  const [open, setOpen] = useState<Row | null>(null)
  return (
    <>
      <PageHead title="الدوام" sub="موظفين وحداتك. التأخير بعد نص ساعة ينحسب من وقت الدوام، والغياب = يوم دوام بلا حضور وبلا إجازة.">
        <div className="row">
          <button className="btn sm" onClick={() => setMonth(shiftMonth(month, -1))}>→</button>
          <strong>{month}</strong>
          <button className="btn sm" onClick={() => setMonth(shiftMonth(month, 1))} disabled={month >= thisMonth()}>←</button>
          <a className="btn sm" href={'/api/v1/attendance/export?month=' + month} download>⬇ إكسل</a>
        </div>
      </PageHead>
      <ErrorBox error={team.error} />
      {!team.data ? !team.error && <Loading /> : team.data.length === 0 ? <div className="card empty">ماكو موظفين بنطاقك</div> : (
        <div className="table-wrap">
          <table className="table">
            <thead><tr><th>الموظف</th><th>الوحدة</th><th>الجدول</th><th>حاضر</th><th>متأخر</th><th>غايب</th><th>إجازة</th><th /></tr></thead>
            <tbody>{team.data.map((r) => (
              <tr key={r.accountId}>
                <td>{r.name}</td>
                <td className="hint">{r.units.join('، ') || '—'}</td>
                <td className="hint"><ScheduleText s={r.schedule} /></td>
                <td>{r.summary.present}</td>
                <td>{r.summary.late ? r.summary.late + ' (' + r.summary.lateMin + 'د)' : 0}</td>
                <td>{r.summary.absent ? <span className="badge danger">{r.summary.absent}</span> : 0}</td>
                <td>{r.summary.leave}</td>
                <td><button className="btn sm" onClick={() => setOpen(r)}>التفاصيل</button></td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
      {open && <Employee row={open} month={month} onClose={() => setOpen(null)} onChanged={team.reload} />}
    </>
  )
}

function Employee({ row, month, onClose, onChanged }: { row: Row; month: string; onClose: () => void; onChanged: () => void }) {
  const s = useSession()
  const manage = s.can('attendance.manage_schedules')
  const v = useLoad(() => api<MonthView>('/attendance/accounts/' + row.accountId + '?month=' + month), [row.accountId, month])
  const scheds = useLoad(() => (manage ? api<SchedRow[]>('/attendance/accounts/' + row.accountId + '/schedules') : Promise.resolve([])), [row.accountId, manage])
  const [f, setF] = useState({ kind: 'fixed', shift: 'morning', start: '08:00', end: '16:00', days: [] as number[], from: today(), reason: '' })
  const [err, setErr] = useState('')
  const canFor = s.can('leaves.request_for')
  const [asking, setAsking] = useState(false)
  const types = useLoad(() => (canFor ? api<LeaveType[]>('/leaves/for/types') : Promise.resolve([])), [canFor])
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/attendance/accounts/' + row.accountId + '/schedules', f)
      toast('انحط الجدول — القديم يتسكّر باليوم اللي قبله')
      setErr('')
      scheds.reload()
      v.reload()
      onChanged()
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  return (
    <Modal title={'دوام ' + row.name + ' — ' + month} onClose={onClose}>
      <ErrorBox error={v.error} />
      <div className="actions" style={{ marginBottom: 8 }}>
        <a className="btn sm" href={'/api/v1/attendance/export?month=' + month + '&account=' + row.accountId} download>⬇ إكسل</a>
        {canFor && <button className="btn sm" onClick={() => setAsking(true)} disabled={!types.data?.length}>+ إجازة بالنيابة</button>}
      </div>
      {asking && types.data && <LeaveForm types={types.data} url={'/leaves/for/' + row.accountId} title={'إجازة بالنيابة عن ' + row.name} onClose={() => setAsking(false)} onDone={() => { v.reload(); onChanged() }} />}
      {!v.data ? !v.error && <Loading /> : (<><SummaryCards s={v.data.summary} /><MonthGrid days={v.data.days} /></>)}
      {manage && (
        <div className="stack" style={{ marginTop: 16 }}>
          <strong>الجداول</strong>
          {scheds.data?.map((x) => (
            <div key={x.id} className="hint">{x.from} ← {x.to ?? 'لهسه'}: <ScheduleText s={x} /> — {x.reason}</div>
          ))}
          <form className="card stack" onSubmit={save}>
            <div className="grid2">
              <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => setF({ ...f, kind: e.target.value })}>
                <option value="fixed">ثابت (شفت)</option><option value="flexible">مرن</option>
              </select></Field>
              {f.kind === 'fixed' && (<>
                <Field label="الشفت"><select className="input" value={f.shift} onChange={(e) => setF({ ...f, shift: e.target.value })}>
                  <option value="morning">صباحي</option><option value="evening">مسائي</option>
                </select></Field>
                <Field label="من"><input className="input" type="time" dir="ltr" value={f.start} onChange={(e) => setF({ ...f, start: e.target.value })} /></Field>
                <Field label="لحد" hint="24:00 = نص الليل"><input className="input" dir="ltr" value={f.end} onChange={(e) => setF({ ...f, end: e.target.value })} /></Field>
              </>)}
              <Field label="يسري من"><input className="input" type="date" value={f.from} min={today()} onChange={(e) => setF({ ...f, from: e.target.value })} /></Field>
              <Field label="السبب"><input className="input" value={f.reason} onChange={(e) => setF({ ...f, reason: e.target.value })} /></Field>
            </div>
            <div className="hint">الأيام (بلا اختيار = كل الأيام — ماكو عطلة أسبوعية):</div>
            <div className="row">{DAYS.map((d, i) => (
              <label key={i} className="check"><input type="checkbox" checked={f.days.includes(i)} onChange={(e) => setF({ ...f, days: e.target.checked ? [...f.days, i] : f.days.filter((x) => x !== i) })} /><span>{d}</span></label>
            ))}</div>
            <ErrorBox error={err} />
            <div className="actions"><button className="btn primary">حفظ الجدول</button></div>
          </form>
        </div>
      )}
    </Modal>
  )
}
