import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Field, Loading, Modal, PageHead, today } from '../ui/kit'
import { DetailsButton, SaveButton } from '../ui/buttons'
import { toast } from '../ui/toast'
import { LeaveForm, type LeaveType } from '../ui/leaves'
import { DAYS, MonthGrid, MonthNav, ScheduleText, SummaryCards, type MonthView, type Schedule, type Summary, thisMonth } from '../ui/attendance'

type Row = { accountId: string; name: string; units: string[]; schedule: Schedule | null; summary: Summary; today?: { status: string; checkIn: string | null; lateMin: number } }

const TODAY_AR: Record<string, [string, string]> = { present: ['حاضر', 'ok'], late: ['متأخر', 'warn'], absent: ['غايب', 'danger'], pending: ['بعده ما سجّل', ''], leave: ['مجاز', 'info'], holiday: ['عطلة', ''], off: ['مو يوم دوامه', ''], no_schedule: ['بلا جدول', ''] }
const hhmm = (s: string | null) => (s ? new Date(s).toLocaleTimeString('ar-IQ-u-nu-latn', { timeZone: 'Asia/Baghdad', hour: 'numeric', minute: '2-digit' }) : '')
type SchedRow = Schedule & { id: string; from: string; to: string | null; reason: string }

// دوام الموظفين بنطاقك — نفس الحساب ونفس الأرقام اللي يشوفها الموظف بـ«دوامي».
export default function Attendance() {
  const [month, setMonth] = useState(thisMonth())
  const team = useLoad(() => api<Row[]>('/attendance/team?month=' + month), [month])
  const [open, setOpen] = useState<Row | null>(null)
  // قبول 12-08: بحث بالاسم وفلتر بالوحدة (الجدول چان كل الموظفين بلا فلتر)
  const [q, setQ] = useState('')
  const [unit, setUnit] = useState('')
  const units = [...new Set((team.data ?? []).flatMap((r) => r.units))].sort()
  const rows = (team.data ?? []).filter((r) => (!unit || r.units.includes(unit)) && (!q.trim() || r.name.includes(q.trim())))
  const s = useSession()
  const todayRows = (team.data ?? []).filter((r) => r.today && r.today.status !== 'off' && r.today.status !== 'no_schedule')
  return (
    <>
      {s.can('evaluation.my') && <ExcuseCard />}
      <PageHead title="الدوام" sub="موظفين وحداتك. التأخير بعد نص ساعة ينحسب من وقت الدوام، والغياب = يوم دوام بلا حضور وبلا إجازة.">
        <div className="row">
          <MonthNav month={month} onChange={setMonth} />
          <a className="btn sm" href={'/api/v1/attendance/export?month=' + month} download>⬇ إكسل</a>
        </div>
      </PageHead>
      <ErrorBox error={team.error} />
      {!team.data ? !team.error && <Loading /> : team.data.length === 0 ? <Empty title="ماكو موظفين بنطاقك" reason="الدوام يطلع لموظفين الوحدات اللي إنت مسؤول عليها — اسأل المالك إذا لازم تشوف وحدة ثانية." /> : (<>
        <div className="row mb-2">
          <input className="input" type="search" placeholder="🔍 اسم الموظف" aria-label="بحث باسم الموظف" value={q} onChange={(e) => setQ(e.target.value)} />
          {units.length > 1 && <select className="input" aria-label="الوحدة" value={unit} onChange={(e) => setUnit(e.target.value)}>
            <option value="">كل الوحدات</option>
            {units.map((u) => <option key={u} value={u}>{u}</option>)}
          </select>}
          <span className="hint">{rows.length} من {team.data.length}</span>
        </div>
        {month === thisMonth() && (
          <section className="at-today">
            <header>
              <div><h3>حضور الموظفين اليوم</h3><p>ملخص حضور كل موظف باليوم الحالي</p></div>
              <a className="btn sm" href={'/api/v1/attendance/export?month=' + month} download>تصدير إكسل لكل الموظفين</a>
            </header>
            {todayRows.length === 0 ? <p className="at-none">لا توجد سجلات حضور اليوم</p> : (
              <div className="at-chips">{todayRows.map((r) => {
                const [label, tone] = TODAY_AR[r.today!.status] ?? [r.today!.status, '']
                return <span key={r.accountId} className="at-chip"><b>{r.name}</b> <span className={'badge ' + tone}>{label}</span>{r.today!.checkIn && <small> {hhmm(r.today!.checkIn)}</small>}</span>
              })}</div>
            )}
          </section>
        )}
        {rows.length === 0 ? <Empty bare icon="🔍" title="ماكو موظف يطابق البحث" reason="غيّر الاسم أو الوحدة." /> : (
        <div className="table-wrap">
          <table className="table">
            <thead><tr><th>الموظف</th><th>الوحدة</th><th>الجدول</th><th>حاضر</th><th>متأخر</th><th>غايب</th><th>إجازة</th><th /></tr></thead>
            <tbody>{rows.map((r) => (
              <tr key={r.accountId}>
                <td>{r.name}</td>
                <td className="hint">{r.units.join('، ') || '—'}</td>
                <td className="hint"><ScheduleText s={r.schedule} /></td>
                <td>{r.summary.present}</td>
                <td>{r.summary.late ? r.summary.late + ' (' + r.summary.lateMin + 'د)' : 0}</td>
                <td>{r.summary.absent ? <span className="badge danger">{r.summary.absent}</span> : 0}</td>
                <td>{r.summary.leave}</td>
                <td><DetailsButton open={open?.accountId === r.accountId} onClick={() => setOpen(r)} /></td>
              </tr>
            ))}</tbody>
          </table>
        </div>
        )}
      </>)}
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
      <div className="actions mb-2">
        <a className="btn sm" href={'/api/v1/attendance/export?month=' + month + '&account=' + row.accountId} download>⬇ إكسل</a>
        {canFor && <button className="btn sm" onClick={() => setAsking(true)} disabled={!types.data?.length}>+ إجازة بالنيابة</button>}
      </div>
      {asking && types.data && <LeaveForm types={types.data} url={'/leaves/for/' + row.accountId} title={'إجازة بالنيابة عن ' + row.name} onClose={() => setAsking(false)} onDone={() => { v.reload(); onChanged() }} />}
      {!v.data ? !v.error && <Loading /> : (<><SummaryCards s={v.data.summary} /><MonthGrid days={v.data.days} /></>)}
      {manage && (
        <div className="stack mt-4">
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
            <div className="actions"><SaveButton>حفظ الجدول</SaveButton></div>
          </form>
        </div>
      )}
    </Modal>
  )
}

// «⏰ أعذار التأخير والانضباط» — نفس كارت القديم فوگ جدول الدوام: عذرك يروح لمسؤولك، والمقبول ما ينحسب بالتقييم.
function ExcuseCard() {
  const [ex, setEx] = useState({ day: today(), reason: '' })
  const [busy, setBusy] = useState(false)
  const send = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      await post('/me/evaluation/excuses', ex)
      toast('انرسل لمسؤولك')
      setEx({ ...ex, reason: '' })
    } catch (err) {
      toast(errMsg(err), true)
    } finally {
      setBusy(false)
    }
  }
  return (
    <form className="card at-excuse" onSubmit={send}>
      <h3>⏰ أعذار التأخير والانضباط</h3>
      <p className="at-rule">التأخير فوگ نص ساعة بلا عذر مقبول ينقّص من الحضور بالتقييم الشهري. إذا راح تتأخر أو تأخرت لسبب، قدّم عذرك هنا ومسؤولك يوافق.</p>
      <div className="row">
        <Field label="اليوم"><input className="input" type="date" required max={today()} value={ex.day} onChange={(e) => setEx({ ...ex, day: e.target.value })} /></Field>
        <Field label="السبب"><input className="input" required minLength={5} placeholder="مثلاً: مراجعة دائرة، عطل سيارة، حالة صحية" value={ex.reason} onChange={(e) => setEx({ ...ex, reason: e.target.value })} /></Field>
        <SaveButton disabled={busy || ex.reason.trim().length < 5}>قدّم العذر</SaveButton>
      </div>
    </form>
  )
}
