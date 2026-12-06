import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Field, Loading, Modal, PageHead, fmtDate, fmtDateTime, today } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { FieldView, type FieldInfo } from '../ui/bookingField'

type Row = {
  bookingId: string; code: string; customer: string; leader: string | null; doneAt: string | null; bookingInvoice: string | null; expected: number
  verdict: string | null; verdictAr: string | null; kind: string | null; received: number | null; note: string | null; status: string | null
  approvedInvoice: string | null; auditedBy: string | null; auditedAt: string | null; stale: boolean
}
type Detail = Row & {
  selfAudited: boolean
  lines: { service: string; item: string; qty: number; total: number }[]
  versions: { version: number; action: string; verdict: string; kind: string; expected: number; received: number; note: string | null; invoiceNo: string | null; reason: string | null; by: string; at: string }[]
}
type Credit = { id: string; booking: string; customer: string; phone: string; amount: number; paid: number; remaining: number; status: string; ageDays: number; overdue: boolean; openedAt: string
  payments?: { id: string; amount: number; paidOn: string; note: string | null; status: string; reason: string | null; by: string }[] }

export const money = (n: number | null | undefined) => (n == null ? '—' : n.toLocaleString('en-US') + ' د.ع')
const VERDICT: Record<string, [string, string]> = { match: ['مطابق', 'ok'], mismatch: ['غير مطابق', 'danger'], price_error: ['خطأ بالسعر', 'warn'] }
const KIND: Record<string, string> = { normal: 'عادي', credit: 'آجل', free: 'مجاني' }
const ACTION: Record<string, string> = { audit: 'تدقيق', edit: 'تعديل', approve: 'اعتماد', withdraw: 'سحب الاعتماد' }

function AuditTable({ list, onOpen }: { list: Row[]; onOpen: (r: Row) => void }) {
  if (list.length === 0) return <div className="card empty">ماكو حجوزات هنا 👌</div>
  return (
    <table className="table">
      <thead><tr><th>الحجز</th><th>الليدر</th><th>المتوقع</th><th>المستلم</th><th>الحكم</th><th /></tr></thead>
      <tbody>{list.map((r) => (
        <tr key={r.bookingId}>
          <td><code>{r.code}</code> {r.customer}<div className="hint">{r.doneAt ? 'انجز ' + fmtDate(r.doneAt) : 'انعاد فتحه — بالشغل'}{r.bookingInvoice ? ' · فاتورة ' + r.bookingInvoice : ''}</div></td>
          <td>{r.leader ?? '—'}</td><td>{money(r.expected)}</td><td>{money(r.received)}</td>
          <td>{r.verdict ? <span className={'badge ' + VERDICT[r.verdict][1]}>{VERDICT[r.verdict][0]}</span> : '—'} {r.kind && r.kind !== 'normal' && <span className="badge">{KIND[r.kind]}</span>}
            {r.status === 'approved' && <span className="badge ok">✓ {r.approvedInvoice ?? 'معتمد'}</span>} {r.stale && <span className="badge warn">{r.status === 'approved' ? 'انعاد فتحه — اسحب الاعتماد ودققه من جديد' : 'انعاد فتحه — دققه من جديد'}</span>}
            {r.note && <div className="hint">{r.note}</div>}</td>
          <td><button className="btn sm" onClick={() => onOpen(r)}>فتح</button></td>
        </tr>
      ))}</tbody>
    </table>
  )
}

// «التدقيق اليومي» (قواعد الأموال ١): المنجز بس — الحكم والمستلم، والمطابق ينعتمد برقم فاتورة (إلا الآجل والمجاني).
export default function FinanceAudit() {
  const s = useSession()
  const approver = s.can('finance.approve')
  const [tab, setTab] = useState('todo')
  const [range, setRange] = useState({ from: today(), to: today() })
  const d = useLoad(() => api<{ list: Row[] }>('/finance/audits?list=' + tab + (tab === 'approved' ? '&from=' + range.from + '&to=' + range.to : '')), [tab, range.from, range.to])
  const [open, setOpen] = useState<string | null>(null)
  const tabs: [string, string][] = [['todo', 'تنتظر التدقيق'], ...(approver ? [['approval', 'بانتظار الاعتماد'] as [string, string]] : []), ['mine', 'بلاغاتي'], ['approved', 'المعتمد']]
  return (
    <>
      <PageHead title="التدقيق اليومي" sub="الحجوزات المنجزة بس. غير المطابق وخطأ السعر بملاحظة وتروح للمراقبة. التعديل ما يمحي الأصل." />
      <div className="row" role="tablist" style={{ marginBottom: 8 }}>
        {tabs.map(([k, v]) => <button key={k} className={'btn sm' + (tab === k ? ' primary' : '')} onClick={() => setTab(k)}>{v}</button>)}
        {tab === 'approved' && <>
          <input className="input" type="date" style={{ maxWidth: 160 }} value={range.from} onChange={(e) => setRange({ ...range, from: e.target.value })} aria-label="من" />
          <input className="input" type="date" style={{ maxWidth: 160 }} value={range.to} onChange={(e) => setRange({ ...range, to: e.target.value })} aria-label="لحد" />
        </>}
      </div>
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : <AuditTable list={d.data.list} onOpen={(r) => setOpen(r.bookingId)} />}
      {open && <AuditForm id={open} approver={approver} onClose={() => setOpen(null)} onDone={() => d.reload()} />}
    </>
  )
}

function AuditForm({ id, approver, onClose, onDone }: { id: string; approver: boolean; onClose: () => void; onDone: () => void }) {
  const d = useLoad(() => api<Detail>('/finance/audits/' + id), [id])
  const [f, setF] = useState<{ verdict: string; kind: string; received: number | ''; note: string } | null>(null)
  const [inv, setInv] = useState('')
  const r = d.data
  const cur = f ?? (r ? { verdict: r.verdict ?? 'match', kind: r.kind ?? 'normal', received: r.received ?? r.expected, note: r.note ?? '' } : null)
  const run = async (p: Promise<unknown>, ok: string) => {
    try {
      await p
      toast(ok)
      d.reload()
      setF(null)
      onDone()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  return (
    <Modal title={r ? 'تدقيق ' + r.code : 'تدقيق'} onClose={onClose}>
      <ErrorBox error={d.error} />
      {!r || !cur ? <Loading /> : (
        <div className="stack print-area">
          {/* FINANCE ١.٣: ورقة التدقيق المطبوعة بترويسة الشركة ورقم الحجز وتاريخ الطبع */}
          <div className="spread print-only" style={{ borderBottom: '2px solid currentColor', paddingBottom: 8 }}><b style={{ fontSize: '1.2rem' }}>شركة الأماني</b><span>تدقيق الحجز {r.code}<br />طُبع {fmtDateTime(new Date().toISOString())}</span></div>
          <div><b>{r.customer}</b> · الليدر {r.leader ?? '—'} · {r.doneAt ? 'انجز ' + fmtDateTime(r.doneAt) : 'انعاد فتحه — بالشغل'}{r.bookingInvoice && <> · ورق الحجز: <code>{r.bookingInvoice}</code></>}</div>
          <table className="table">
            <thead><tr><th>الخدمة</th><th>البند</th><th>الكمية</th><th>المبلغ</th></tr></thead>
            <tbody>{r.lines.map((l, i) => <tr key={i}><td>{l.service}</td><td>{l.item}</td><td>{l.qty}</td><td>{money(l.total)}</td></tr>)}</tbody>
            <tfoot><tr><td colSpan={3}><b>المتوقع</b></td><td><b>{money(r.expected)}</b></td></tr></tfoot>
          </table>
          <LeaderReport id={id} />
          {r.status !== 'approved' ? (
            <form className="stack no-print" onSubmit={(e) => { e.preventDefault(); run(put('/finance/audits/' + id, { ...cur, received: Number(cur.received) }), 'انحفظ التدقيق') }}>
              <div className="grid2">
                <Field label="الحكم"><select className="input" value={cur.verdict} onChange={(e) => setF({ ...cur, verdict: e.target.value })}>{Object.entries(VERDICT).map(([k, [v]]) => <option key={k} value={k}>{v}</option>)}</select></Field>
                <Field label="النوع"><select className="input" value={cur.kind} onChange={(e) => setF({ ...cur, kind: e.target.value, received: e.target.value === 'free' ? 0 : cur.received })}>{Object.entries(KIND).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
                <Field label="المبلغ اللي دخل فعلاً" hint={cur.kind === 'credit' ? 'الباقي يصير آجل على الزبون بعد الاعتماد' : undefined}>
                  <input className="input" type="number" min={0} disabled={cur.kind === 'free'} value={cur.received} onChange={(e) => setF({ ...cur, received: e.target.value === '' ? '' : Number(e.target.value) })} />
                </Field>
                <Field label={cur.verdict !== 'match' || cur.kind === 'free' ? 'الملاحظة (إجبارية)' : 'ملاحظة'}><input className="input" value={cur.note} onChange={(e) => setF({ ...cur, note: e.target.value })} /></Field>
              </div>
              <div className="actions"><button className="btn primary">{r.verdict ? 'حفظ التعديل' : 'حفظ التدقيق'}</button></div>
            </form>
          ) : <div className="badge ok">✓ معتمد {r.approvedInvoice ? '— فاتورة ' + r.approvedInvoice : ''}</div>}
          {/* مراجعة الهجوم C27: اللي دقق ما يعتمد */}
          {approver && r.status === 'audited' && r.verdict === 'match' && r.selfAudited && <div className="hint no-print">انت دققت هالحجز — الاعتماد من شخص ثاني</div>}
          {approver && r.status === 'audited' && r.verdict === 'match' && !r.selfAudited && (
            <form className="row no-print" onSubmit={(e) => { e.preventDefault(); run(post('/finance/audits/' + id + '/approve', { invoiceNo: inv }), 'انعتمد') }}>
              {r.kind === 'normal' && !r.bookingInvoice && <input className="input" style={{ maxWidth: 200 }} placeholder="رقم الفاتورة" value={inv} onChange={(e) => setInv(e.target.value)} aria-label="رقم الفاتورة" />}
              <button className="btn primary">اعتماد</button>
            </form>
          )}
          {approver && r.status === 'approved' && <div className="no-print"><button className="btn danger sm" onClick={async () => {
            const reason = await askInput('سحب الاعتماد', 'السبب (إجباري — ما يمحي شي)')
            if (reason) run(post('/finance/audits/' + id + '/withdraw', { reason }), 'انسحب الاعتماد')
          }}>سحب الاعتماد</button></div>}
          {r.versions.length > 0 && <details open><summary>السجل (ما ينمحي)</summary>
            <ul>{r.versions.map((v) => <li key={v.version}>{fmtDateTime(v.at)} — {v.by}: <b>{ACTION[v.action]}</b> · {VERDICT[v.verdict]?.[0]} · {KIND[v.kind]} · مستلم {money(v.received)}{v.invoiceNo ? ' · فاتورة ' + v.invoiceNo : ''}{v.note ? ' · ' + v.note : ''}{v.reason ? ' · السبب: ' + v.reason : ''}</li>)}</ul>
          </details>}
          <div className="no-print"><button className="btn ghost sm" onClick={() => window.print()}>🖨️ طباعة</button></div>
        </div>
      )}
    </Modal>
  )
}

// «صندوق بلاغات التدقيق» (١.٤): المراقبة تشوف كل غير المطابق وخطأ السعر ويا اسم الليدر.
export function FinanceMonitor() {
  const d = useLoad(() => api<{ list: Row[] }>('/finance/monitor'), [])
  const [open, setOpen] = useState<string | null>(null)
  return (
    <>
      <PageHead title="بلاغات التدقيق" sub="غير المطابق وخطأ السعر من كل المحاسبين، ويا اسم الليدر." />
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : <AuditTable list={d.data.list} onOpen={(r) => setOpen(r.bookingId)} />}
      {open && <MonitorView id={open} onClose={() => setOpen(null)} />}
    </>
  )
}

// مراجعة الهجوم L39: «فتح» بالصندوق — تفاصيل البلاغ وتقرير الليدر، قراءة بس (مسار المراقبة، مو مسار التدقيق)
function MonitorView({ id, onClose }: { id: string; onClose: () => void }) {
  const d = useLoad(() => api<Detail>('/finance/monitor/' + id), [id])
  const r = d.data
  return (
    <Modal title={r ? 'بلاغ ' + r.code : 'بلاغ'} onClose={onClose}>
      <ErrorBox error={d.error} />
      {!r ? !d.error && <Loading /> : (
        <div className="stack">
          <div><b>{r.customer}</b> · الليدر {r.leader ?? '—'} · {r.doneAt ? 'انجز ' + fmtDateTime(r.doneAt) : 'انعاد فتحه — بالشغل'}{r.bookingInvoice && <> · ورق الحجز: <code>{r.bookingInvoice}</code></>}</div>
          <div>{r.verdict && <span className={'badge ' + VERDICT[r.verdict][1]}>{VERDICT[r.verdict][0]}</span>} المتوقع {money(r.expected)} · المستلم {money(r.received)} · {r.auditedBy ?? '—'}{r.note && <div className="hint">{r.note}</div>}</div>
          <table className="table">
            <thead><tr><th>الخدمة</th><th>البند</th><th>الكمية</th><th>المبلغ</th></tr></thead>
            <tbody>{r.lines.map((l, i) => <tr key={i}><td>{l.service}</td><td>{l.item}</td><td>{l.qty}</td><td>{money(l.total)}</td></tr>)}</tbody>
          </table>
          <LeaderReport id={id} base="/finance/monitor/" />
          {r.versions.length > 0 && <details><summary>السجل (ما ينمحي)</summary>
            <ul>{r.versions.map((v) => <li key={v.version}>{fmtDateTime(v.at)} — {v.by}: <b>{ACTION[v.action]}</b> · {VERDICT[v.verdict]?.[0]} · {KIND[v.kind]} · مستلم {money(v.received)}{v.note ? ' · ' + v.note : ''}{v.reason ? ' · السبب: ' + v.reason : ''}</li>)}</ul>
          </details>}
        </div>
      )}
    </Modal>
  )
}

// «الآجل» (٢): المفتوح وباقيه وعمره، والدفعات (جزئية أو كاملة)، والإلغاء بسبب.
// FINANCE ١.٤: «المحاسب يشوف تقارير العمل حتى يطابق» — تقرير الليدر ومراحله وصور «بعد الشغل»، تنفتح وقت الحاجة
function LeaderReport({ id, base = '/finance/audits/' }: { id: string; base?: '/finance/audits/' | '/finance/monitor/' }) {
  const [open, setOpen] = useState(false)
  const f = useLoad(() => (open ? api<FieldInfo>(base + id + '/field') : Promise.resolve(null)), [id, open, base])
  return (
    <details className="no-print" onToggle={(e) => setOpen((e.target as HTMLDetailsElement).open)}>
      <summary>📋 تقرير الليدر والصور</summary>
      <ErrorBox error={f.error} />
      {open && (!f.data ? !f.error && <Loading /> : <FieldView f={f.data} photoBase={'/api/v1' + base + id + '/photos/'} />)}
    </details>
  )
}

export function Credits() {
  const [status, setStatus] = useState('open')
  const d = useLoad(() => api<{ list: Credit[] }>('/finance/credits?status=' + status), [status])
  const [open, setOpen] = useState<string | null>(null)
  const total = d.data?.list.reduce((t, c) => t + c.remaining, 0) ?? 0
  return (
    <>
      <PageHead title="الآجل" sub="ينفتح من اعتماد تدقيق «آجل» بالباقي. الدفعة ما تعبر الباقي، والتسديد الكامل يسكّره." />
      <div className="row" role="tablist" style={{ marginBottom: 8 }}>
        {[['open', 'المفتوح'], ['paid', 'المسدد'], ['all', 'الكل']].map(([k, v]) => <button key={k} className={'btn sm' + (status === k ? ' primary' : '')} onClick={() => setStatus(k)}>{v}</button>)}
        {status === 'open' && d.data && <span className="hint">مجموع الباقي: <b>{money(total)}</b></span>}
        <a className="btn ghost sm" href={'/api/v1/finance/credits/export?status=' + status} download>⬇ إكسل</a>
      </div>
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.list.length === 0 ? <div className="card empty">ماكو آجل</div> : (
        <table className="table">
          <thead><tr><th>الحجز</th><th>الزبون</th><th>المبلغ</th><th>الباقي</th><th>العمر</th><th /></tr></thead>
          <tbody>{d.data.list.map((c) => (
            <tr key={c.id}>
              <td><code>{c.booking}</code></td><td>{c.customer}<div className="hint" dir="ltr">{c.phone}</div></td><td>{money(c.amount)}</td><td><b>{money(c.remaining)}</b></td>
              <td>{c.ageDays} يوم {c.overdue && <span className="badge danger">متأخر</span>}</td>
              <td><button className="btn sm" onClick={() => setOpen(c.id)}>الدفعات</button></td>
            </tr>
          ))}</tbody>
        </table>
      )}
      {open && <CreditDetail id={open} onClose={() => setOpen(null)} onChange={d.reload} />}
    </>
  )
}

function CreditDetail({ id, onClose, onChange }: { id: string; onClose: () => void; onChange: () => void }) {
  const d = useLoad(() => api<Credit>('/finance/credits/' + id), [id])
  const [f, setF] = useState({ amount: 0, paidOn: today(), note: '' })
  const [busy, setBusy] = useState(false) // مراجعة الهجوم C1: ضغطتين ما يطلعن طلبين
  const run = async (p: () => Promise<unknown>, ok: string) => {
    if (busy) return
    setBusy(true)
    try {
      await p()
      toast(ok)
      d.reload()
      onChange()
    } catch (e) {
      toast(errMsg(e), true)
    } finally {
      setBusy(false)
    }
  }
  const c = d.data
  return (
    <Modal title={c ? 'آجل ' + c.booking + ' — ' + c.customer : 'آجل'} onClose={onClose}>
      <ErrorBox error={d.error} />
      {!c ? <Loading /> : (
        <div className="stack">
          <div>المبلغ {money(c.amount)} · المدفوع {money(c.paid)} · <b>الباقي {money(c.remaining)}</b></div>
          <ul>{c.payments?.map((p) => (
            <li key={p.id} className="spread"><span>{fmtDate(p.paidOn)} — {money(p.amount)} {p.status === 'cancelled' && <span className="badge">ملغية: {p.reason}</span>} <span className="hint">{p.by}{p.note ? ' · ' + p.note : ''}</span></span>
              {p.status === 'active' && <button className="btn ghost sm" onClick={async () => {
                const reason = await askInput('إلغاء الدفعة', 'السبب')
                if (reason) run(() => post('/finance/credit-payments/' + p.id + '/cancel', { reason }), 'انلغت')
              }} disabled={busy}>إلغاء</button>}</li>
          ))}</ul>
          {c.status === 'open' && c.remaining > 0 && <form className="row" onSubmit={(e) => { e.preventDefault(); run(() => post('/finance/credits/' + id + '/payments', f), 'انسجلت الدفعة') }}>
            <input className="input" style={{ width: 140 }} type="number" min={1} max={c.remaining} placeholder="المبلغ" value={f.amount || ''} onChange={(e) => setF({ ...f, amount: Number(e.target.value) })} aria-label="المبلغ" />
            <input className="input" style={{ width: 160 }} type="date" max={today()} value={f.paidOn} onChange={(e) => setF({ ...f, paidOn: e.target.value })} aria-label="تاريخ الدفعة" />
            <input className="input" placeholder="ملاحظة" value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} aria-label="ملاحظة" />
            <button className="btn primary" disabled={busy || f.amount <= 0 || f.amount > c.remaining}>+ دفعة</button>
          </form>}
        </div>
      )}
    </Modal>
  )
}

// «الإيراد» (٦.١): المقبوض فعلاً بس — الحجوزات المعتمدة + دفعات الآجل + دفعات المشاريع المؤكدة. والحجوزات حسب المنسق اللي ثبّتها (٦.٢).
export function Revenue() {
  const first = today().slice(0, 8) + '01'
  const [range, setRange] = useState({ from: first, to: today() })
  const d = useLoad(() => api<{ bookings: number; credit: number; projects: number; total: number; byCoordinator: { name: string; amount: number; bookings: number }[] }>(
    '/finance/revenue?from=' + range.from + '&to=' + range.to), [range.from, range.to])
  const r = d.data
  return (
    <>
      <PageHead title="الإيراد" sub="المقبوض فعلاً بس. الملغي واللي بالانتظار ما ينحسب أبداً." />
      <div className="row" style={{ marginBottom: 8 }}>
        <input className="input" type="date" style={{ maxWidth: 160 }} value={range.from} onChange={(e) => setRange({ ...range, from: e.target.value })} aria-label="من" />
        <input className="input" type="date" style={{ maxWidth: 160 }} value={range.to} onChange={(e) => setRange({ ...range, to: e.target.value })} aria-label="لحد" />
      </div>
      <ErrorBox error={d.error} />
      {!r ? <Loading /> : (
        <div className="stack">
          <div className="grid2">
            {[['المجموع', r.total], ['الحجوزات', r.bookings], ['دفعات الآجل', r.credit], ['دفعات المشاريع', r.projects]].map(([k, v]) => (
              <div key={k as string} className="card"><div className="hint">{k}</div><div style={{ fontSize: 22, fontWeight: 700 }}>{money(v as number)}</div></div>
            ))}
          </div>
          <h2>الحجوزات حسب المنسق</h2>
          {r.byCoordinator.length === 0 ? <div className="card empty">ماكو</div> : (
            <table className="table"><thead><tr><th>المنسق</th><th>الحجوزات</th><th>المبلغ</th></tr></thead>
              <tbody>{r.byCoordinator.map((c) => <tr key={c.name}><td>{c.name}</td><td>{c.bookings}</td><td>{money(c.amount)}</td></tr>)}</tbody></table>
          )}
        </div>
      )}
    </>
  )
}
