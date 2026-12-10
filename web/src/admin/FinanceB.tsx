import { useState } from 'react'
import { api, post, put, upload, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Field, Loading, Modal, PageHead, Stat, fmtDate, fmtDateTime, nowLocal, today } from '../ui/kit'
import { AddButton, ApproveButton, CancelButton, DetailsButton, RejectButton, SaveButton, WarnButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { money } from './Finance'
import { MonthNav } from '../ui/attendance'
import { PrintSheet } from '../ui/printSheet'

type Expense = { id: string; code: string; account: string; type: string; amount: number; description: string; spentOn: string; status: string; reason: string | null; checkedBy: string | null; createdAt: string; decidedAt: string | null }
type Move = { id: number; kind: string; amount: number; booking: string | null; statement: string | null; review: string | null; reviewNote: string | null; by: string; at: string }
type Box = { id: string; nameAr: string; holderId: string; holder: string; ceiling: number; balance: number; pending: number; status: string; createdAt: string; moves?: Move[] }
type Voucher = { id: string; code: string; target: string; for: string; amount: number; recipient: string; paidAt: string; note: string | null; status: string; reason: string | null; by: string; issuedAt: string | null }

const EX_STATUS: Record<string, [string, string]> = {
  submitted: ['ينتظر التدقيق', ''], returned: ['راجع — ناقص', 'warn'], approval: ['بانتظار الموافقة', ''],
  approved: ['انوافق', 'ok'], rejected: ['مرفوض', 'danger'], withdrawn: ['مسحوب', ''],
}
const badge = (m: Record<string, [string, string]>, k: string) => <span className={'badge ' + (m[k]?.[1] ?? '')}>{m[k]?.[0] ?? k}</span>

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

// «مصاريفي» (قواعد الأموال ٣.١): المصروف بإيصال إجباري، والراجع ينعاد بإيصال جديد.
export function MyExpenses() {
  const d = useLoad(() => api<{ list: Expense[] }>('/me/expenses'), [])
  const types = useLoad(() => api<{ id: string; nameAr: string }[]>('/settings/lists/expense_types'), [])
  const [f, setF] = useState({ typeId: '', amount: 0, description: '', spentOn: today() })
  const [file, setFile] = useState<File | null>(null)
  const [key, setKey] = useState(0)
  const submit = (e: React.FormEvent) => {
    e.preventDefault()
    if (!file) return
    const fd = new FormData()
    fd.append('receipt', file)
    Object.entries(f).forEach(([k, v]) => fd.append(k, String(v)))
    run(upload('/me/expenses', fd), 'انرفع المصروف — ينتظر تدقيق الحسابات', () => {
      setF({ ...f, amount: 0, description: '' })
      setFile(null)
      setKey(key + 1)
      d.reload()
    })
  }
  const resubmit = (id: string) => (e: React.ChangeEvent<HTMLInputElement>) => {
    const x = e.target.files?.[0]
    if (!x) return
    const fd = new FormData()
    fd.append('receipt', x)
    run(upload('/me/expenses/' + id + '/resubmit', fd), 'انعاد للتدقيق', d.reload)
    e.target.value = ''
  }
  return (
    <>
      <PageHead title="مصاريفي" sub="صورة الإيصال إجبارية. المحاسب يدققه، وبعدين الموافقة حسب المبلغ." />
      <form className="card stack" onSubmit={submit}>
        <div className="grid2">
          <Field label="النوع"><select className="input" required value={f.typeId} onChange={(e) => setF({ ...f, typeId: e.target.value })}>
            <option value="">— اختار —</option>{types.data?.map((t) => <option key={t.id} value={t.id}>{t.nameAr}</option>)}</select></Field>
          <Field label="المبلغ (د.ع)"><input className="input" type="number" min={1} required value={f.amount || ''} onChange={(e) => setF({ ...f, amount: Number(e.target.value) })} /></Field>
          <Field label="شنو صرفت"><input className="input" required minLength={3} value={f.description} onChange={(e) => setF({ ...f, description: e.target.value })} /></Field>
          <Field label="يوم الصرف"><input className="input" type="date" max={today()} required value={f.spentOn} onChange={(e) => setF({ ...f, spentOn: e.target.value })} /></Field>
          <Field label="صورة الإيصال (إجبارية)"><input key={key} className="input" type="file" accept="image/*,application/pdf" capture="environment" required onChange={(e) => setFile(e.target.files?.[0] ?? null)} /></Field>
        </div>
        <div className="actions"><SaveButton disabled={!file || !f.typeId || f.amount <= 0}>رفع المصروف</SaveButton></div>
      </form>
      <ErrorBox error={d.error ?? types.error} />
      {!d.data ? <Loading /> : d.data.list.length === 0 ? <Empty title="ما رفعت مصاريف" reason="المصروف يترفع من فوگ بصورة الإيصال، ويطلع هنا بحالته." /> : (
        <div className="table-wrap mt-4"><table className="table">
          <thead><tr><th>الرقم</th><th>النوع</th><th>المبلغ</th><th>الحالة</th><th /></tr></thead>
          <tbody>{d.data.list.map((x) => (
            <tr key={x.id}>
              <td><code>{x.code}</code><div className="hint">{fmtDate(x.spentOn)} · {x.description}</div></td>
              <td>{x.type}</td><td>{money(x.amount)}</td>
              <td>{badge(EX_STATUS, x.status)}{x.reason && <div className="hint">{x.reason}</div>}</td>
              <td className="row">
                <a className="btn sm" href={'/api/v1/me/expenses/' + x.id + '/receipt'} target="_blank" rel="noreferrer">🧾 الإيصال</a>
                {x.status === 'returned' && <label className="btn sm">📎 إيصال جديد<input type="file" accept="image/*,application/pdf" hidden onChange={resubmit(x.id)} /></label>}
              </td>
            </tr>
          ))}</tbody>
        </table></div>
      )}
    </>
  )
}

// «تدقيق المصاريف» (٣.٢): المحاسب يطابق الإيصال — مطابق يروح للموافقة، ناقص يرجع للموظف بسبب. مصروفك ما تدققه.
// «💸 إدارة المصاريف» بشكل ExpensesReview القديم (12-10): مربعات العدّ تفلتر، مجموع الموافق والمعلّق، وبطاقة لكل مصروف.
// الحكم نفسه (قواعد الأموال ٣.٢): المحاسب يطابق الإيصال — «مطابق» يروح للموافقة، «ناقص» يرجع للموظف بسبب.
const EX_TILES: [string, string, string][] = [['all', 'الكل', 'slate'], ['submitted', 'تنتظر التدقيق', 'amber'], ['approval', 'بالموافقة', 'violet'], ['approved', 'معتمدة', 'green'], ['returned', 'راجعة/مرفوضة', 'red']]
export function ExpenseCheck() {
  const [status, setStatus] = useState('submitted')
  const d = useLoad(() => api<{ list: Expense[] }>('/finance/expenses?status=all'), [])
  const short = async (x: Expense) => {
    const reason = await askInput('مصروف ناقص ' + x.code, 'شنو الناقص؟ (يرجع للموظف)')
    if (reason) run(post('/finance/expenses/' + x.id + '/check', { ok: false, reason }), 'رجع للموظف', d.reload)
  }
  const all = d.data?.list ?? []
  const of = (k: string) => (k === 'all' ? all : k === 'returned' ? all.filter((x) => x.status === 'returned' || x.status === 'rejected') : all.filter((x) => x.status === k))
  const sum = (l: Expense[]) => l.reduce((n, x) => n + x.amount, 0)
  const rows = of(status)
  return (
    <>
      <PageHead title="إدارة المصاريف" sub="مراجعة واعتماد مصاريف الموظفين الميدانية: طابق الإيصال ويا المبلغ، والمطابق يروح للموافقة (لحد السقف رئيس الحسابات، وفوگه الإدارة)." />
      <div className="fn-tiles">
        {EX_TILES.map(([k, label, tone]) => (
          <button key={k} type="button" className={'fn-tile fn-' + tone + (status === k ? ' on' : '')} aria-pressed={status === k} onClick={() => setStatus(k)}>
            <b>{d.data ? of(k).length : '…'}</b><span>{label}</span>
          </button>
        ))}
      </div>
      <div className="ex-sums">
        <div className="ex-sum ok"><b>{money(sum(of('approved')))}</b><span>إجمالي المعتمد</span></div>
        <div className="ex-sum wait"><b>{money(sum([...of('submitted'), ...of('approval')]))}</b><span>إجمالي المعلّق</span></div>
      </div>
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : rows.length === 0 ? <Empty icon="👌" title="ماكو مصاريف هنا" reason="ماكو مصروف بهالقائمة — الجديد يطلع أول ما موظف يرفعه." /> : (
        <div className="ex-list">
          {rows.map((x) => (
            <article key={x.id} className="ex-card">
              <header>
                <span className="ex-av" aria-hidden>{x.account.trim().charAt(0)}</span>
                <div className="ex-who"><b>{x.account}</b><small>{x.type} · <code>{x.code}</code></small></div>
                <div className="row">
                  <a className="btn sm" href={'/api/v1/finance/expenses/' + x.id + '/receipt'} target="_blank" rel="noreferrer">🧾 الإيصال</a>
                  {x.status === 'submitted' ? <>
                    <WarnButton sm onClick={() => short(x)}>↩ ناقص</WarnButton>
                    <ApproveButton sm onClick={() => run(post('/finance/expenses/' + x.id + '/check', { ok: true }), 'راح للموافقة', d.reload)}>✓ مطابق</ApproveButton>
                  </> : badge(EX_STATUS, x.status)}
                </div>
              </header>
              <footer>
                <span className="ex-date">{fmtDate(x.spentOn)}</span>
                <span className="ex-desc">{x.description}{x.checkedBy && <small> · دققه {x.checkedBy}</small>}{x.reason && <small> · {x.reason}</small>}</span>
                <b className="ex-amt">{x.amount.toLocaleString('en-US')} <small>د.ع</small></b>
              </footer>
            </article>
          ))}
        </div>
      )}
    </>
  )
}

const MOVE: Record<string, string> = { spend: 'صرف', topup: 'تعبئة', close: 'تصفية' }
const REVIEW: Record<string, [string, string]> = { pending: ['ينتظر التسوية', 'warn'], approved: ['انقبل', 'ok'], rejected: ['انرفض', 'danger'] }
const BOX: Record<string, [string, string]> = { active: ['فعّال', 'ok'], closing: ['بالتصفية', 'warn'], closed: ['مصفّى', ''] }

function Moves({ moves, pick }: { moves: Move[]; pick?: { sel: Record<number, string>; set: (s: Record<number, string>) => void } }) {
  if (moves.length === 0) return <Empty title="ماكو حركات" reason="الصرف والتعبئة ينكتبون هنا أول بأول." />
  return (
    <div className="table-wrap"><table className="table">
      <thead><tr><th>الوقت</th><th>الحركة</th><th>المبلغ</th><th>البيان</th><th>التسوية</th>{pick && <th />}</tr></thead>
      <tbody>{moves.map((m) => (
        <tr key={m.id}>
          <td>{fmtDateTime(m.at)}<div className="hint">{m.by}</div></td><td>{MOVE[m.kind]}</td>
          <td dir="ltr" style={{ textAlign: 'right' }}>{money(m.amount)}</td>
          <td>{m.booking && <code>{m.booking}</code>} {m.statement}</td>
          <td>{m.review && badge(REVIEW, m.review)}{m.reviewNote && <div className="hint">{m.reviewNote}</div>}</td>
          {pick && <td>{m.review === 'pending' && (
            <select className="input" aria-label="التسوية" value={pick.sel[m.id] ?? ''} onChange={(e) => pick.set({ ...pick.sel, [m.id]: e.target.value })}>
              <option value="">—</option><option value="ok">قبول</option><option value="no">رفض</option>
            </select>
          )}</td>}
        </tr>
      ))}</tbody>
    </table></div>
  )
}

// «صندوقي» (٤.١): الماسك يصرف ببيان (حجز أو وصف)، والرصيد ما ينزل تحت الصفر.
export function MyPetty() {
  const d = useLoad(() => api<{ box: Box | null }>('/me/petty'), [])
  const [f, setF] = useState({ amount: 0, bookingCode: '', statement: '' })
  const b = d.data?.box
  return (
    <>
      <PageHead title="صندوقي الدوّار" sub="كل صرف ببيان: رقم الحجز أو وصف واضح. الحسابات تسوّي الصرف وتعبّي المقبول." />
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : !b ? <Empty title="ما عندك صندوق دوّار" reason="الصندوق تفتحه الحسابات باسمك — إذا تحتاج واحد، اطلبه منهم." /> : (
        <div className="stack">
          <div className="stats mb-0">
            <Stat tone="green" icon="💵" label={<>{b.nameAr} {badge(BOX, b.status)}</>} value={money(b.balance)} hint={'من ' + money(b.ceiling)} />
            <Stat tone={b.pending > 0 ? 'amber' : 'slate'} icon="⏳" label="صرف ينتظر التسوية" value={b.pending} />
          </div>
          {b.status === 'active' && (
            <form className="card row mt-0" style={{ alignItems: 'flex-end' }} onSubmit={(e) => { e.preventDefault(); run(post('/me/petty/spend', f), 'انسجل الصرف', () => { setF({ amount: 0, bookingCode: '', statement: '' }); d.reload() }) }}>
              <Field label="المبلغ"><input className="input w-sm" type="number" min={1} max={b.balance} value={f.amount || ''} onChange={(e) => setF({ ...f, amount: Number(e.target.value) })} /></Field>
              <Field label="رقم الحجز (اختياري)"><input className="input w-sm" value={f.bookingCode} onChange={(e) => setF({ ...f, bookingCode: e.target.value })} /></Field>
              <Field label="البيان"><input className="input" placeholder="شنو صرفت" value={f.statement} onChange={(e) => setF({ ...f, statement: e.target.value })} /></Field>
              <SaveButton disabled={f.amount <= 0 || (!f.bookingCode && f.statement.trim().length < 5)}>صرف</SaveButton>
            </form>
          )}
          <Moves moves={b.moves ?? []} />
        </div>
      )}
    </>
  )
}

// «الصناديق الدوّارة» (٤.٢): فتح ومبلغ، تسوية وتعبئة، وطلب تصفية بموافقة الإدارة. صندوقك ما تسوّيه.
export function Petty() {
  const d = useLoad(() => api<{ list: Box[] }>('/finance/petty'), [])
  const [open, setOpen] = useState<string | null>(null)
  const [add, setAdd] = useState(false)
  return (
    <>
      <PageHead title="الصناديق الدوّارة" sub="الصرف ببيان، والتسوية تعبّي المقبول تلقائي. التصفية بعد ما تخلص التسوية، وبموافقة الإدارة.">
        <AddButton what="صندوق" onClick={() => setAdd(true)} />
      </PageHead>
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.list.length === 0 ? <Empty title="ماكو صناديق" reason="افتح صندوق لموظف يصرف منه ببيان — بـ«إضافة صندوق»." /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>الصندوق</th><th>الماسك</th><th>الرصيد</th><th>ينتظر التسوية</th><th>الحالة</th><th /></tr></thead>
          <tbody>{d.data.list.map((b) => (
            <tr key={b.id}>
              <td>{b.nameAr}</td><td>{b.holder}</td><td>{money(b.balance)} <span className="hint">من {money(b.ceiling)}</span></td>
              <td>{b.pending > 0 ? <span className="badge warn">{b.pending}</span> : '—'}</td><td>{badge(BOX, b.status)}</td>
              <td><DetailsButton open={open === b.id} onClick={() => setOpen(b.id)} /></td>
            </tr>
          ))}</tbody>
        </table></div>
      )}
      {add && <NewBox onClose={() => setAdd(false)} onDone={() => { setAdd(false); d.reload() }} />}
      {open && <BoxDetail id={open} onClose={() => setOpen(null)} onChange={d.reload} />}
    </>
  )
}

function NewBox({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const people = useLoad(() => api<{ list: { id: string; name: string }[] }>('/finance/petty-holders'), [])
  const [f, setF] = useState({ nameAr: '', holderId: '', ceiling: 0 })
  return (
    <Modal title="صندوق دوّار جديد" onClose={onClose}>
      <ErrorBox error={people.error} />
      <form className="stack" onSubmit={(e) => { e.preventDefault(); run(post('/finance/petty', f), 'انفتح الصندوق وتعبّى بمبلغه', onDone) }}>
        <Field label="اسم الصندوق"><input className="input" required value={f.nameAr} onChange={(e) => setF({ ...f, nameAr: e.target.value })} /></Field>
        <Field label="الماسك" hint="مو إنت — ماحد يمسك صندوق ينفتح من عنده"><select className="input" required value={f.holderId} onChange={(e) => setF({ ...f, holderId: e.target.value })}>
          <option value="">— اختار —</option>{people.data?.list.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}</select></Field>
        <Field label="مبلغ الصندوق (السقف)"><input className="input" type="number" min={1} required value={f.ceiling || ''} onChange={(e) => setF({ ...f, ceiling: Number(e.target.value) })} /></Field>
        <div className="actions"><SaveButton disabled={!f.holderId || f.ceiling <= 0}>فتح الصندوق</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function BoxDetail({ id, onClose, onChange }: { id: string; onClose: () => void; onChange: () => void }) {
  const d = useLoad(() => api<Box>('/finance/petty/' + id), [id])
  const [sel, setSel] = useState<Record<number, string>>({})
  const [top, setTop] = useState(0)
  const b = d.data
  const done = () => { setSel({}); setTop(0); d.reload(); onChange() }
  const settle = async () => {
    const approve: number[] = []
    const reject: Record<string, string> = {}
    for (const [k, v] of Object.entries(sel)) {
      if (v === 'ok') approve.push(Number(k))
      if (v === 'no') {
        const r = await askInput('رفض الصرف #' + k, 'سبب الرفض (المرفوض ما يتعبّى)')
        if (!r) return
        reject[k] = r
      }
    }
    run(post('/finance/petty/' + id + '/settle', { approve, reject }), 'تمت التسوية', done)
  }
  const close = async () => {
    const reason = await askInput('طلب تصفية الصندوق', 'السبب (يروح للإدارة)')
    if (reason) run(post('/finance/petty/' + id + '/close', { reason }), 'انطلبت التصفية', done)
  }
  return (
    <Modal title={b ? b.nameAr + ' — ' + b.holder : 'صندوق'} onClose={onClose}>
      <ErrorBox error={d.error} />
      {!b ? <Loading /> : (
        <div className="stack">
          <div>الرصيد <b>{money(b.balance)}</b> من {money(b.ceiling)} · {badge(BOX, b.status)}</div>
          <Moves moves={b.moves ?? []} pick={b.status !== 'closed' ? { sel, set: setSel } : undefined} />
          {b.status !== 'closed' && <div className="row" style={{ alignItems: 'flex-end' }}>
            <button className="btn primary" disabled={!Object.values(sel).some(Boolean)} onClick={settle}>تسوية المختار</button>
            {b.status === 'active' && <>
              <Field label="مبلغ التعبئة"><input className="input w-sm" type="number" min={1} max={b.ceiling - b.balance} value={top || ''} onChange={(e) => setTop(Number(e.target.value))} /></Field>
              <button className="btn" disabled={top <= 0} onClick={() => run(post('/finance/petty/' + id + '/topup', { amount: top }), 'تعبّى', done)}>تعبئة</button>
              <button className="btn warn-soft sm" disabled={b.pending > 0} title={b.pending > 0 ? 'سوّي الصرف المعلّق أول' : undefined} onClick={close}>طلب تصفية</button>
            </>}
          </div>}
        </div>
      )}
    </Modal>
  )
}

const V_STATUS: Record<string, [string, string]> = { issued: ['صادر', 'ok'], pending: ['ينتظر موافقة الإدارة', 'warn'], cancelled: ['ملغي', ''] }
const TARGET: Record<string, string> = { project: 'مشروع', booking: 'حجز', external: 'جهة برّا' }

// «سندات الصرف» (٥): رقم تسلسلي، لحد السقف ينصدر وفوگه موافقة الإدارة، والإلغاء بسبب. سند المشروع ينضاف لكلفته.
// «🧾 سندات الصرف» بشكل VouchersPage القديم: أزرار «على شنو»، «المبلغ وين» (الكاشير أو موظف)، ومربعات المجموع.
const CASHIER = 'الكاشير'
export function Vouchers() {
  const [month, setMonth] = useState(today().slice(0, 7))
  const d = useLoad(() => api<{ month: string; list: Voucher[]; issued: number }>('/finance/vouchers?month=' + month), [month])
  const blank = { target: 'booking', projectCode: '', bookingCode: '', externalName: '', amount: 0, recipient: CASHIER, paidAt: nowLocal(), note: '' }
  const [f, setF] = useState(blank)
  const [printing, setPrinting] = useState<Voucher | null>(null)
  const cancel = async (v: Voucher) => {
    const reason = await askInput('إلغاء السند ' + v.code, 'السبب (السند ما ينحذف)')
    if (reason) run(post('/finance/vouchers/' + v.id + '/cancel', { reason }), 'انلغى', d.reload)
  }
  return (
    <>
      <div className="spread">
        <PageHead title="🧾 سندات الصرف" icon={false} sub="الرقم من السيستم. الصادر ما يتعدل — يتلغى بسبب ويبقى بالسجل." />
        <MonthNav month={month} onChange={setMonth} />
      </div>
      <form className="card vc-form" onSubmit={(e) => { e.preventDefault(); run(post<{ code: string }>('/finance/vouchers', f), 'انسجل السند', () => { setF(blank); d.reload() }) }}>
        <h2>➕ صرف سند جديد</h2>
        <div className="vc-chips">
          {([['project', '🏗️ مشروع'], ['booking', '📋 حجز'], ['external', '🌐 مشروع خارجي']] as const).map(([k, l]) => (
            <button key={k} type="button" className={'vc-chip' + (f.target === k ? ' on' : '')} aria-pressed={f.target === k} onClick={() => setF({ ...f, target: k })}>{l}</button>
          ))}
        </div>
        <div className="grid2">
          {f.target === 'project' && <input className="input" dir="ltr" required placeholder="كود المشروع (PRJ-2026-0001)" aria-label="كود المشروع" value={f.projectCode} onChange={(e) => setF({ ...f, projectCode: e.target.value })} />}
          {f.target === 'booking' && <input className="input" dir="ltr" required placeholder="كود الحجز (B…)" aria-label="كود الحجز" value={f.bookingCode} onChange={(e) => setF({ ...f, bookingCode: e.target.value })} />}
          {f.target === 'external' && <input className="input" required placeholder="اسم المشروع الخارجي" aria-label="اسم المشروع الخارجي" value={f.externalName} onChange={(e) => setF({ ...f, externalName: e.target.value })} />}
          {!f.target && <p className="hint">اختار فوگ: السند على مشروع، حجز، لو مشروع خارجي.</p>}
          <input className="input" placeholder="السند لشنو (شراء كيبل، أجور نقل…)" aria-label="السند لشنو" value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} />
          <Field label="المبلغ (كلفة السند)"><input className="input" type="number" min={1} required dir="ltr" value={f.amount || ''} onChange={(e) => setF({ ...f, amount: Number(e.target.value) })} /></Field>
          <Field label="وقت الصرف"><input className="input" type="datetime-local" required max={nowLocal()} value={f.paidAt} onChange={(e) => setF({ ...f, paidAt: e.target.value })} /></Field>
        </div>
        <div className="vc-chips">
          <b>المبلغ:</b>
          <button type="button" className={'vc-chip green' + (f.recipient === CASHIER ? ' on' : '')} aria-pressed={f.recipient === CASHIER} onClick={() => setF({ ...f, recipient: CASHIER })}>🏦 انحط بالكاشير</button>
          <button type="button" className={'vc-chip green' + (f.recipient !== CASHIER ? ' on' : '')} aria-pressed={f.recipient !== CASHIER} onClick={() => setF({ ...f, recipient: f.recipient === CASHIER ? '' : f.recipient })}>👤 انسلّم لموظف</button>
          {f.recipient !== CASHIER && <input className="input vc-who" required placeholder="اسم المستلم" aria-label="المستلم" value={f.recipient} onChange={(e) => setF({ ...f, recipient: e.target.value })} />}
        </div>
        <div className="actions"><SaveButton disabled={!f.target || f.amount <= 0 || !f.recipient.trim()}>اصرف السند</SaveButton></div>
      </form>
      {d.data && (() => {
        const issued = d.data.list.filter((v) => v.status === 'issued')
        const cash = issued.filter((v) => v.recipient === CASHIER).reduce((n, v) => n + v.amount, 0)
        return (
          <div className="stats">
            <Stat tone="blue" icon="🧾" label="مجموع الشهر" value={money(d.data.issued)} />
            <Stat tone="green" icon="🏦" label="انحط بالكاشير" value={money(cash)} />
            <Stat tone="violet" icon="👤" label="انسلّم لموظفين" value={money(d.data.issued - cash)} />
          </div>
        )
      })()}
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.list.length === 0 ? <Empty title="ماكو سندات بهالشهر" reason="غيّر الشهر من فوگ، أو أصدر سند من النموذج." /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>#</th><th>لـ</th><th>لشنو</th><th>المبلغ</th><th>وقت الصرف</th><th>المبلغ وين</th><th>صرفه</th><th /></tr></thead>
          <tbody>{d.data.list.map((v) => (
            <tr key={v.id}>
              <td><code>{v.code}</code></td>
              <td>{TARGET[v.target]} <b>{v.for}</b></td>
              <td>{v.note ?? '—'}</td>
              <td className={v.status === 'cancelled' ? 'strike' : ''}><b>{money(v.amount)}</b>{v.status !== 'issued' && <div>{badge(V_STATUS, v.status)}</div>}{v.reason && <div className="hint">{v.reason}</div>}</td>
              <td className="hint">{fmtDateTime(v.paidAt)}</td>
              <td>{v.recipient === CASHIER ? '🏦 الكاشير' : '👤 ' + v.recipient}</td>
              <td className="hint">{v.by}</td>
              <td>{v.status === 'issued' && <div className="row"><button type="button" className="btn sm" onClick={() => setPrinting(v)}>🖨️ طباعة</button><RejectButton sm onClick={() => cancel(v)}>✕ إلغاء السند</RejectButton></div>}</td>
            </tr>
          ))}</tbody>
        </table></div>
      )}
      {printing && <PrintSheet title="سند صرف" number={printing.code} onClose={() => setPrinting(null)}
        rows={[['المبلغ', <b key="a">{money(printing.amount)}</b>], ['على', TARGET[printing.target] + ': ' + printing.for], ['المستلم', printing.recipient], ['وقت الصرف', fmtDateTime(printing.paidAt)], ['صدر', printing.issuedAt ? fmtDateTime(printing.issuedAt) : '—'], ...(printing.note ? [['ملاحظة', printing.note] as [string, string]] : [])]}
        signers={[{ role: 'المحاسب', name: printing.by }, { role: 'رئيس الحسابات' }, { role: 'المستلم', name: printing.recipient }]} />}
    </>
  )
}

// «🔎 فحص الأرقام» (٦.٣) — للمالك: كل فحص يرجع لقاعدة واضحة.
export function NumberChecks() {
  const d = useLoad(() => api<{ list: { key: string; title: string; items: { ref: string; detail: string; amount?: number; at?: string }[] }[] }>('/finance/checks'), [])
  return (
    <>
      <PageHead title="فحص الأرقام" sub="أشياء غريبة تستاهل نظرة — مو اتهام. كل فحص لحد ١٠٠ سطر." />
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : (
        <div className="stack">{d.data.list.map((g) => (
          <details key={g.key} className="card" open={g.items.length > 0}>
            <summary><b>{g.title}</b> {g.items.length > 0 ? <span className="badge warn">{g.items.length}</span> : <span className="badge ok">ماكو 👌</span>}</summary>
            {g.items.length > 0 && <ul>{g.items.map((x, i) => <li key={i}><code>{x.ref}</code> — {x.detail}{x.amount != null && ' · ' + money(x.amount)}{x.at && <span className="hint"> · {fmtDate(x.at)}</span>}</li>)}</ul>}
          </details>
        ))}</div>
      )}
    </>
  )
}

// «إعدادات الأموال»: أيام تأخر الآجل، وسقف المصروف (رئيس الحسابات)، وسقف السند (الحسابات).
export function FinanceSettings() {
  const d = useLoad(() => api<{ creditOverdueDays: number; expenseLimit: number; voucherLimit: number }>('/finance/settings'), [])
  const [f, setF] = useState<{ creditOverdueDays: number; expenseLimit: number; voucherLimit: number } | null>(null)
  const cur = f ?? d.data
  return (
    <>
      <PageHead title="إعدادات الأموال" sub="فوگ السقف يروح للإدارة. التغيير يسري على الطلبات الجديدة بس." />
      <ErrorBox error={d.error} />
      {!cur ? <Loading /> : (
        <form className="card stack" onSubmit={(e) => { e.preventDefault(); run(put('/finance/settings', cur), 'انحفظ', () => { setF(null); d.reload() }) }}>
          <div className="grid2">
            <Field label="الآجل يصير متأخر بعد (يوم)"><input className="input" type="number" min={1} value={cur.creditOverdueDays} onChange={(e) => setF({ ...cur, creditOverdueDays: Number(e.target.value) })} /></Field>
            <Field label="سقف المصروف لرئيس الحسابات (د.ع)"><input className="input" type="number" min={1} value={cur.expenseLimit} onChange={(e) => setF({ ...cur, expenseLimit: Number(e.target.value) })} /></Field>
            <Field label="سقف السند للحسابات (د.ع)"><input className="input" type="number" min={1} value={cur.voucherLimit} onChange={(e) => setF({ ...cur, voucherLimit: Number(e.target.value) })} /></Field>
          </div>
          <div className="actions"><SaveButton disabled={!f} /></div>
        </form>
      )}
    </>
  )
}
