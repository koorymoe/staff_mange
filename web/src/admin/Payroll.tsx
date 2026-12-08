import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, Stat, Tabs, fmtDate, fmtDateTime, shiftMonth, thisMonth, today, type Tone } from '../ui/kit'
import { ApproveButton, CancelButton, DeleteButton, DetailsButton, RejectButton, SaveButton } from '../ui/buttons'
import { askConfirm, askInput, askNumber } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { money } from './Finance'
import { ProfitTab, SplitTab, TargetsTab } from './PayrollB'
import { MonthNav } from '../ui/attendance'
import { PrintSheet } from '../ui/printSheet'
import { useSession } from '../lib/session'

type Slip = { accountId: string; name: string; salary: number; unpaidDays: number; unpaid: number; remoteHours: number; remoteRate: number; remote: number; additions: number; advance: number; net: number }
type Run = { id: string; month: string; status: string; computedAt: string; lockedAt: string | null; lockedBy: string | null; people: number; total: number }
type Adj = { id: string; accountId: string; name: string; month: string; kind: string; kindAr: string; amount: number; refMonth: string | null; reason: string; by: string; at: string; voidedAt: string | null; voidReason: string | null }
type Advance = { id: string; accountId: string; name: string; amount: number; installments: number; installment: number; note: string | null; status: string; statusAr: string; startMonth: string | null; reason: string | null; paid: number; remaining: number; createdAt: string }
type Salary = { id: string; amount: number; from: string; to: string | null; reason: string; by: string; at: string }
type StaffSalary = { accountId: string; name: string; active: boolean; current: number | null; next: Salary | null }
type MonthView = { month: string; run: Run | null; slips: Slip[]; estimate: boolean; adjustments: Adj[]; canDraft: boolean; why?: string }

const ADV: Record<string, Tone | ''> = { requested: 'warn', active: '', rejected: 'danger', withdrawn: '', settled: 'ok' }
const KINDS: [string, string][] = [['bonus', 'مكافأة'], ['overtime', 'دوام إضافي'], ['remote_extra', 'ساعات بيت فوگ الخطة'], ['correction', 'تصحيح شهر سابق']]
// الشهر الفات ببغداد (مراجعة الهجوم L58: چان يقرا منتصف الليل بتوقيت الجهاز ويحوله UTC — ببغداد يطلع قبل شهرين)
const prevMonth = () => shiftMonth(thisMonth(), -1)

async function run(p: Promise<unknown>, ok: string, after?: () => void) {
  try {
    await p
    toast(ok)
    after?.()
    return true
  } catch (e) {
    toast(errMsg(e), true)
    return false
  }
}

function SlipLines({ s }: { s: Slip }) {
  return (
    <ul className="stack" style={{ gap: 2 }}>
      <li className="spread"><span>الراتب الثابت</span><b>{money(s.salary)}</b></li>
      {s.unpaid > 0 && <li className="spread"><span>بلا راتب ({s.unpaidDays} يوم × الراتب ÷ 30)</span><span>− {money(s.unpaid)}</span></li>}
      {s.remote > 0 && <li className="spread"><span>ساعات البيت ({s.remoteHours} ساعة × {money(s.remoteRate)})</span><span>+ {money(s.remote)}</span></li>}
      {s.additions !== 0 && <li className="spread"><span>الإضافات</span><span>{s.additions > 0 ? '+ ' : '− '}{money(Math.abs(s.additions))}</span></li>}
      {s.advance > 0 && <li className="spread"><span>قسط السلفة</span><span>− {money(s.advance)}</span></li>}
      <li className="spread" style={{ borderTop: '1px solid var(--border)', paddingTop: 4 }}><b>الصافي</b><b>{money(s.net)}</b></li>
    </ul>
  )
}

// «راتبي» (قواعد الأموال ٧.١): الموظف يشوف راتبه وكشوفه المقفولة هو بس، ويطلب سلفة.
export function MySalary() {
  const d = useLoad(() => api<{ salary: number | null; next: { amount: number; from: string } | null; slips: { month: string; slip: Slip; adjustments: Adj[] }[]; advances: Advance[]; maxInstallments: number }>('/me/salary'), [])
  const [f, setF] = useState({ amount: 0, installments: 1, note: '' })
  const [printing, setPrinting] = useState<{ month: string; slip: Slip; adjustments: Adj[] } | null>(null)
  const me = useSession().me
  const v = d.data
  const open = v?.advances.find((a) => a.status === 'requested' || a.status === 'active')
  const inst = f.amount > 0 && f.installments > 0 ? Math.ceil(f.amount / f.installments) : 0
  const salary = v?.salary ?? null
  return (
    <>
      <PageHead title="راتبي" sub="الراتب ثابت. الكشف يطلعلك بعد ما يعتمده المالك." />
      <ErrorBox error={d.error} />
      {!v ? <Loading /> : (
        <div className="stack">
          <div className="grid2">
            <Stat tone="blue" icon="💰" label="راتبي هالشهر" value={v.salary != null ? money(v.salary) : 'ما مسجل'} hint={v.next ? 'من ' + v.next.from + ': ' + money(v.next.amount) : undefined} />
            <div className="card"><div className="hint">السلفة</div>
              {open ? <><div><b>{money(open.amount)}</b> <Badge tone={ADV[open.status]}>{open.statusAr}</Badge></div>
                <div className="hint">{open.installments} قسط × {money(open.installment)}{open.status === 'active' && ' · الباقي ' + money(open.remaining)}</div>
                {open.status === 'requested' && <div className="actions"><DeleteButton label="⏹ سحب الطلب" ok="سحب" confirm="تسحب طلب السلفة؟" onConfirm={() => run(post('/me/advances/' + open.id + '/withdraw'), 'انسحب', d.reload)} /></div>}</> : <div className="hint">ماكو سلفة مفتوحة</div>}
            </div>
          </div>
          {!open && salary != null && (
            <form className="filters mb-0" onSubmit={(e) => { e.preventDefault(); run(post('/me/advances', f), 'انطلبت السلفة — تنتظر موافقة المالك', () => { setF({ amount: 0, installments: 1, note: '' }); d.reload() }) }}>
              <Field label="مبلغ السلفة"><input className="input" type="number" min={1} value={f.amount || ''} onChange={(e) => setF({ ...f, amount: Number(e.target.value) })} /></Field>
              <Field label="عدد الأقساط"><select className="input" value={f.installments} onChange={(e) => setF({ ...f, installments: Number(e.target.value) })}>
                {Array.from({ length: v.maxInstallments }, (_, i) => i + 1).map((n) => <option key={n} value={n}>{n} قسط</option>)}
              </select></Field>
              <Field label="ملاحظة (اختياري)"><input className="input" value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} /></Field>
              <button className="btn primary" disabled={f.amount <= 0 || inst * 2 > salary}>طلب سلفة</button>
              {inst > 0 && <span className={'hint' + (inst * 2 > salary ? ' danger' : '')}>القسط {money(inst)}{inst * 2 > salary ? ' — أكثر من نص الراتب، زيد الأقساط' : ''}</span>}
            </form>
          )}
          <h2>كشوفي</h2>
          {v.slips.length === 0 ? <Empty title="ماكو كشوف مقفولة بعد" reason="الكشف يطلع هنا بعد ما يعتمد المالك كشف الشهر." /> : v.slips.map((x) => (
            <details key={x.month} className="card">
              <summary className="spread"><b>{x.month}</b><span>{money(x.slip.net)}</span></summary>
              <SlipLines s={x.slip} />
              {x.adjustments.length > 0 && <ul>{x.adjustments.map((a) => <li key={a.id} className="hint">{a.kindAr}: {money(a.amount)} — {a.reason}{a.refMonth ? ' (عن ' + a.refMonth + ')' : ''}</li>)}</ul>}
              <div className="actions"><button type="button" className="btn sm" onClick={() => setPrinting(x)}>🖨️ طباعة الكشف</button></div>
            </details>
          ))}
        </div>
      )}
      {printing && <PrintSheet title="كشف راتب" number={printing.month} onClose={() => setPrinting(null)}
        rows={[['الموظف', me.displayName], ['الشهر', printing.month], ['الصافي', <b key="n">{money(printing.slip.net)}</b>]]}
        signers={[{ role: 'الموظف', name: me.displayName }, { role: 'المالك' }]}>
        <SlipLines s={printing.slip} />
        {printing.adjustments.length > 0 && <ul>{printing.adjustments.map((a) => <li key={a.id}>{a.kindAr}: {money(a.amount)} — {a.reason}{a.refMonth ? ' (عن ' + a.refMonth + ')' : ''}</li>)}</ul>}
      </PrintSheet>}
    </>
  )
}

// «الرواتب» (٧) — للمالك بس: الكشف الشهري، الرواتب، والسلف.
export default function Payroll() {
  const q = new URLSearchParams(location.search)
  const [tab, setTab] = useState(q.get('tab') ?? 'run')
  return (
    <>
      <PageHead title="الرواتب" sub="للمالك بس. الراتب ثابت، والكشف: مسودة ← اعتمادك ← مقفول. أي تصحيح بعد القفل ينزل بالشهر الجاي." />
      <Tabs label="الرواتب" value={tab} onChange={setTab} items={[['run', 'الكشف الشهري'], ['salaries', 'الرواتب'], ['advances', 'السلف'], ['targets', 'التكاليف والأهداف'], ['split', 'توزيع الفلوس'], ['profit', 'صافي الربح']].map(([key, label]) => ({ key, label }))} />
      {tab === 'run' && <RunTab initial={q.get('month') ?? prevMonth()} />}
      {tab === 'salaries' && <Salaries />}
      {tab === 'advances' && <Advances />}
      {tab === 'targets' && <TargetsTab />}
      {tab === 'split' && <SplitTab />}
      {tab === 'profit' && <ProfitTab />}
    </>
  )
}

function RunTab({ initial }: { initial: string }) {
  const [month, setMonth] = useState(initial)
  const d = useLoad(() => api<MonthView>('/payroll/runs/' + month), [month])
  const staff = useLoad(() => api<{ list: StaffSalary[] }>('/payroll/salaries'), [])
  const [open, setOpen] = useState<Slip | null>(null)
  const [adj, setAdj] = useState(false)
  const v = d.data
  const locked = v?.run?.status === 'locked'
  const total = v?.slips.reduce((t, s) => t + s.net, 0) ?? 0
  return (
    <div className="stack">
      <div className="row">
        <MonthNav month={month} onChange={setMonth} />
        {v && (v.run ? <Badge tone={locked ? 'ok' : 'warn'}>{locked ? '🔒 مقفول ' + fmtDate(v.run.lockedAt) + ' — ' + v.run.lockedBy : 'مسودة — حُسبت ' + fmtDateTime(v.run.computedAt)}</Badge>
          : <Badge>تقدير من هسه — بعده ما انسحب</Badge>)}
        {v && !locked && <button className="btn sm" disabled={!v.canDraft} title={v.why} onClick={() => run(post('/payroll/runs/' + month + '/draft'), v.run ? 'انعاد الحساب' : 'انسحبت المسودة', d.reload)}>{v.run ? 'إعادة حساب' : 'سحب المسودة'}</button>}
        {v?.run && !locked && <ApproveButton sm onClick={async () => {
          if (await askConfirm('تعتمد كشف ' + month + '؟ بعد القفل ما يتعدل — التصحيح بكشف الشهر الجاي.', { ok: 'اعتماد وقفل' })) run(post('/payroll/runs/' + month + '/lock'), 'انقفل الكشف', d.reload)
        }}>✓ اعتماد وقفل</ApproveButton>}
        {v?.run && <a className="btn sm" href={'/api/v1/payroll/runs/' + month + '/export'} download>⬇ إكسل</a>}
        {!locked && <button className="btn soft sm" onClick={() => setAdj(true)}>+ إضافة يدوية</button>}
        {v && !v.canDraft && v.why && !locked && <span className="hint">{v.why}</span>}
      </div>
      <ErrorBox error={d.error} />
      {!v ? <Loading /> : v.slips.length === 0 ? <Empty title="ماكو موظفين براتب بهالشهر" reason="سجّل راتب الموظف من تبويب «الرواتب» وبعدين اسحب المسودة." /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>الموظف</th><th>الراتب</th><th>بلا راتب</th><th>ساعات البيت</th><th>الإضافات</th><th>السلفة</th><th>الصافي</th><th /></tr></thead>
          <tbody>{v.slips.map((s) => (
            <tr key={s.accountId} onClick={() => setOpen(s)} style={{ cursor: 'pointer' }}>
              <td>{s.name}</td><td>{money(s.salary)}</td>
              <td>{s.unpaid ? <>− {money(s.unpaid)} <span className="hint">({s.unpaidDays} يوم)</span></> : '—'}</td>
              <td>{s.remote ? <>{money(s.remote)} <span className="hint">({s.remoteHours} س)</span></> : '—'}</td>
              <td>{s.additions ? money(s.additions) : '—'}</td><td>{s.advance ? '− ' + money(s.advance) : '—'}</td><td><b>{money(s.net)}</b></td>
              <td><DetailsButton onClick={(e) => { e.stopPropagation(); setOpen(s) }} /></td>
            </tr>
          ))}</tbody>
          <tfoot><tr><td colSpan={6}><b>المجموع ({v.slips.length})</b></td><td><b>{money(total)}</b></td><td /></tr></tfoot>
        </table></div>
      )}
      {v && v.adjustments.length > 0 && <>
        <h2>الإضافات اليدوية</h2>
        <ul>{v.adjustments.map((a) => (
          <li key={a.id} className="spread"><span style={a.voidedAt ? { textDecoration: 'line-through' } : undefined}>{a.name} — {a.kindAr}: <b>{money(a.amount)}</b>{a.refMonth ? ' (عن ' + a.refMonth + ')' : ''} · {a.reason} <span className="hint">{a.by}</span></span>
            {a.voidedAt ? <span className="hint">ملغية: {a.voidReason}</span> : !locked && <RejectButton sm onClick={async () => {
              const r = await askInput('إلغاء الإضافة', 'السبب')
              if (r) run(post('/payroll/adjustments/' + a.id + '/void', { reason: r }), 'انلغت', d.reload)
            }}>✕ إلغاء الإضافة</RejectButton>}</li>
        ))}</ul>
      </>}
      {open && <Modal title={open.name + ' — ' + month} onClose={() => setOpen(null)}><SlipLines s={open} /></Modal>}
      {adj && <AdjForm month={month} staff={staff.data?.list ?? []} onClose={() => setAdj(false)} onDone={() => { setAdj(false); d.reload() }} />}
    </div>
  )
}

function AdjForm({ month, staff, onClose, onDone }: { month: string; staff: StaffSalary[]; onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ accountId: '', month, kind: 'bonus', amount: 0, refMonth: '', reason: '' })
  const corr = f.kind === 'correction'
  return (
    <Modal title="إضافة يدوية بالكشف" onClose={onClose}>
      <form className="stack" onSubmit={(e) => { e.preventDefault(); run(post('/payroll/adjustments', f), 'انضافت — أعد حساب المسودة', onDone) }}>
        <div className="grid2">
          <Field label="الموظف"><select className="input" required value={f.accountId} onChange={(e) => setF({ ...f, accountId: e.target.value })}>
            <option value="">— اختار —</option>{staff.map((s) => <option key={s.accountId} value={s.accountId}>{s.name}</option>)}</select></Field>
          <Field label="بكشف شهر"><input className="input" type="month" required value={f.month} onChange={(e) => setF({ ...f, month: e.target.value })} /></Field>
          <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => setF({ ...f, kind: e.target.value })}>{KINDS.map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
          <Field label={corr ? 'المبلغ (السالب يرجّع الزايد)' : 'المبلغ'}><input className="input" type="number" min={corr ? undefined : 1} required value={f.amount || ''} onChange={(e) => setF({ ...f, amount: Number(e.target.value) })} /></Field>
          {corr && <Field label="تصحيح عن شهر (مقفول)"><input className="input" type="month" required value={f.refMonth} onChange={(e) => setF({ ...f, refMonth: e.target.value })} /></Field>}
          <Field label="السبب (إجباري)"><input className="input" required minLength={3} value={f.reason} onChange={(e) => setF({ ...f, reason: e.target.value })} /></Field>
        </div>
        <div className="hint">ماكو غرامات: الإضافة موجبة دائماً، والسالب بس تصحيح لشهر مقفول.</div>
        <div className="actions"><SaveButton disabled={!f.accountId || !f.amount}>إضافة</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function Salaries() {
  const d = useLoad(() => api<{ list: StaffSalary[] }>('/payroll/salaries'), [])
  const [open, setOpen] = useState<StaffSalary | null>(null)
  return (
    <div className="stack">
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.list.length === 0 ? <Empty title="ماكو موظفين" reason="الموظف يطلع هنا من ينضاف حسابه بالموظفين." /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>الموظف</th><th>راتب هالشهر</th><th>المجدول</th><th /></tr></thead>
          <tbody>{d.data.list.map((s) => (
            <tr key={s.accountId}>
              <td>{s.name} {!s.active && <Badge>موقوف</Badge>}</td><td>{s.current ? money(s.current) : <span className="hint">ما مسجل</span>}</td>
              <td>{s.next ? <>{money(s.next.amount)} <span className="hint">من {s.next.from}</span></> : '—'}</td>
              <td><button className="btn soft sm" onClick={() => setOpen(s)}>💰 الراتب</button></td>
            </tr>
          ))}</tbody>
        </table></div>
      )}
      {open && <SalaryForm s={open} onClose={() => setOpen(null)} onDone={d.reload} />}
    </div>
  )
}

function SalaryForm({ s, onClose, onDone }: { s: StaffSalary; onClose: () => void; onDone: () => void }) {
  const h = useLoad(() => api<{ list: Salary[] }>('/payroll/salaries/' + s.accountId), [s.accountId])
  const [f, setF] = useState({ amount: 0, from: today().slice(0, 7), reason: '' })
  return (
    <Modal title={'راتب ' + s.name} onClose={onClose}>
      <ErrorBox error={h.error} />
      <form className="row" style={{ alignItems: 'flex-end' }} onSubmit={(e) => { e.preventDefault(); run(post('/payroll/salaries/' + s.accountId, f), 'انحفظ الراتب', () => { h.reload(); onDone() }) }}>
        <Field label="الراتب"><input className="input w-sm" type="number" min={1} value={f.amount || ''} onChange={(e) => setF({ ...f, amount: Number(e.target.value) })} /></Field>
        <Field label="من شهر"><input className="input w-sm" type="month" value={f.from} onChange={(e) => setF({ ...f, from: e.target.value })} /></Field>
        <Field label="السبب"><input className="input" placeholder="تعيين، زيادة…" value={f.reason} onChange={(e) => setF({ ...f, reason: e.target.value })} /></Field>
        <SaveButton disabled={f.amount <= 0 || f.reason.trim().length < 3} />
      </form>
      <div className="hint">الراتب ما يتعدل: الجديد يبدي من شهر، واللي قبله يتسكّر. الشهر المقفول ما يتغير.</div>
      {!h.data ? <Loading /> : <ul>{h.data.list.map((x) => <li key={x.id}><b>{money(x.amount)}</b> من {x.from}{x.to ? ' لحد ' + x.to : ''} — {x.reason} <span className="hint">{x.by}</span></li>)}</ul>}
    </Modal>
  )
}

function Advances() {
  const [status, setStatus] = useState('open')
  const d = useLoad(() => api<{ list: Advance[] }>('/payroll/advances?status=' + status), [status])
  const approve = async (a: Advance) => {
    const n = await askNumber('موافقة على سلفة ' + a.name + ' (' + money(a.amount) + ')', 'عدد الأقساط (طلب ' + a.installments + ')', { min: 1, max: 12 })
    if (n != null) run(post('/payroll/advances/' + a.id + '/decide', { approve: true, installments: n }), 'انوافق', d.reload)
  }
  const reject = async (a: Advance) => {
    const r = await askInput('رفض سلفة ' + a.name, 'السبب')
    if (r) run(post('/payroll/advances/' + a.id + '/decide', { approve: false, reason: r }), 'انرفضت', d.reload)
  }
  return (
    <div className="stack">
      <Tabs label="السلف" value={status} onChange={setStatus} items={[['open', 'المفتوحة'], ['settled', 'المسددة'], ['all', 'الكل']].map(([key, label]) => ({ key, label }))} />
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.list.length === 0 ? <Empty title="ماكو سلف" reason={status === 'open' ? 'ماكو سلفة مطلوبة ولا شغّالة هسه.' : 'ماكو سلف بهالتصفية.'} /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>الموظف</th><th>المبلغ</th><th>الأقساط</th><th>المدفوع</th><th>الحالة</th><th /></tr></thead>
          <tbody>{d.data.list.map((a) => (
            <tr key={a.id}>
              <td>{a.name}<div className="hint">{fmtDate(a.createdAt)}{a.note ? ' · ' + a.note : ''}</div></td><td>{money(a.amount)}</td>
              <td>{a.installments} × {money(a.installment)}{a.startMonth && <div className="hint">من {a.startMonth}</div>}</td>
              <td>{money(a.paid)}{a.status === 'active' && <div className="hint">الباقي {money(a.remaining)}</div>}</td>
              <td><Badge tone={ADV[a.status]}>{a.statusAr}</Badge>{a.reason && <div className="hint">{a.reason}</div>}</td>
              <td className="row">{a.status === 'requested' && <><ApproveButton sm onClick={() => approve(a)} /><RejectButton sm onClick={() => reject(a)} /></>}</td>
            </tr>
          ))}</tbody>
        </table></div>
      )}
    </div>
  )
}
