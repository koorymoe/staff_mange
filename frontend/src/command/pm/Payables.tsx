import { useState } from 'react'
import { Badge, Empty, ErrorBox, Field, Kpi, Loading, Modal, PageHead } from '../kit'
import { api, askText, errMsg, fmtDate, money, post, toast, today, useLoad, type Tone } from '../kitlib'
import { COST_CAT, type Party, type Portfolio } from './types'

// ═══ 🧾 فواتير الموردين ودفعاتهم (الموجة الثانية ٣٨) ═══
// الفاتورة: على أمر شراء (بحدود المستلم، وكلفتها من صرف المواد) أو على مشروع بفئة كلفة (كل دفعة تُكتب
// كلفة على المشروع) أو عامة للشركة. الدفعة لا تتجاوز الباقي. كل القواعد بالخادم، والشاشة تعرض فقط.

type Payment = { id: string; code: string; paidOn: string; amount: number; method: string; reference: string | null; note: string | null; createdByName: string; voidedAt: string | null; voidReason: string | null }
type Invoice = {
  id: string; code: string; partyId: string; party: string; invoiceNo: string; invoiceDate: string; dueDate: string
  projectId: string | null; projectName: string | null; purchaseOrderId: string | null; poCode: string | null; category: string | null
  description: string; amount: number; paid: number; balance: number; lateDays: number | null; note: string | null
  createdByName: string; voidedAt: string | null; voidReason: string | null; payments: Payment[]
}
type Aging = { partyId: string; party: string; phone: string | null; notDue: number; d30: number; d60: number; d90: number; over90: number; total: number; certsDue: number; invoices: number; oldestDue: string | null }
type Summary = { open: number; overdue: number; due7: number; paidMon: number; certsDue: number }
type PO = { id: string; code: string; partyId: string; projectId: string | null; received: number; invoiced: number }
type Data = { invoices: Invoice[]; aging: Aging[]; summary: Summary; pos: PO[]; today: string }

const METHOD: Record<string, string> = { cash: 'نقداً', transfer: 'حوالة', cheque: 'صك' }
const nul = (s: string) => (s.trim() ? s.trim() : null)

function state(i: Invoice): { label: string; tone: Tone | '' } {
  if (i.voidedAt) return { label: 'ملغاة', tone: '' }
  if (i.balance <= 0) return { label: 'مدفوعة', tone: 'ok' }
  if (i.lateDays != null) return { label: 'متأخرة ' + i.lateDays + ' يوماً', tone: 'danger' }
  return { label: i.paid > 0 ? 'مدفوعة جزئياً' : 'بانتظار الدفع', tone: i.paid > 0 ? 'info' : 'warn' }
}

function InvoiceModal({ pid, pos, onClose, onSaved }: { pid?: string; pos: PO[]; onClose: () => void; onSaved: () => void }) {
  const parties = useLoad(() => api<Party[]>('/pm/parties'), [])
  const projects = useLoad(() => (pid ? Promise.resolve(null) : api<Portfolio>('/pm/portfolio')), [pid])
  const [f, setF] = useState({ partyId: '', invoiceNo: '', invoiceDate: today(), dueDate: '', link: pid ? 'project' : 'po', poId: '', projectId: pid ?? '', category: 'transport', description: '', amount: '', note: '' })
  const [err, setErr] = useState<string | null>(null)
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const myPos = pos.filter((p) => p.partyId === f.partyId)
  const po = myPos.find((p) => p.id === f.poId)
  const save = async () => {
    try {
      await post('/pm/supplier-invoices', {
        partyId: f.partyId, invoiceNo: f.invoiceNo, invoiceDate: f.invoiceDate, dueDate: nul(f.dueDate), description: f.description, amount: Number(f.amount), note: nul(f.note),
        purchaseOrderId: f.link === 'po' ? nul(f.poId) : null,
        projectId: f.link === 'project' ? nul(f.projectId) : null,
        category: f.link === 'project' ? f.category : null,
      })
      toast('سُجّلت فاتورة المورد'); onSaved()
    } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal size="md" title="فاتورة مورد" onClose={onClose}
      footer={<><button className="btn primary" onClick={save}>حفظ الفاتورة</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <div className="stack">
        {err && <ErrorBox error={err} />}
        <div className="form">
          <Field label="المورد أو المقاول">
            <select className="input" value={f.partyId} onChange={(e) => { set('partyId', e.target.value); set('poId', '') }}>
              <option value="">— اختر —</option>
              {(parties.data ?? []).map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
            </select>
          </Field>
          <Field label="رقم فاتورة المورد" hint="كما هو مكتوب على فاتورته — لا تُسجّل مرتين"><input className="input" value={f.invoiceNo} onChange={(e) => set('invoiceNo', e.target.value)} maxLength={60} /></Field>
          <Field label="تاريخ الفاتورة"><input className="input" type="date" value={f.invoiceDate} max={today()} onChange={(e) => set('invoiceDate', e.target.value)} /></Field>
          <Field label="موعد الدفع" hint="فارغ = نفس تاريخ الفاتورة"><input className="input" type="date" value={f.dueDate} min={f.invoiceDate} onChange={(e) => set('dueDate', e.target.value)} /></Field>
          <div className="field wide" role="radiogroup" aria-label="الفاتورة على">
            <span>الفاتورة على</span>
            <div className="row" style={{ gap: 14, flexWrap: 'wrap' }}>
              <label className="row" style={{ gap: 4 }}><input type="radio" checked={f.link === 'po'} onChange={() => set('link', 'po')} /> أمر شراء</label>
              <label className="row" style={{ gap: 4 }}><input type="radio" checked={f.link === 'project'} onChange={() => set('link', 'project')} /> مشروع (نقل، تأجير، خدمة...)</label>
              {!pid && <label className="row" style={{ gap: 4 }}><input type="radio" checked={f.link === 'general'} onChange={() => set('link', 'general')} /> عامة للشركة</label>}
            </div>
          </div>
          {f.link === 'po' && (
            <Field label="أمر الشراء" hint={po ? 'المستلم ' + money(po.received) + ' · المفوتر ' + money(po.invoiced) + ' · الباقي للفوترة ' + money(po.received - po.invoiced) : f.partyId && !myPos.length ? 'لا يوجد لهذا المورد أمر شراء فيه مستلم غير مفوتر' : 'كلفة المواد تُحسب عند صرفها للمشروع'} wide>
              <select className="input" value={f.poId} onChange={(e) => { set('poId', e.target.value); const p = myPos.find((x) => x.id === e.target.value); if (p) set('amount', String(p.received - p.invoiced)) }}>
                <option value="">— اختر —</option>
                {myPos.map((p) => <option key={p.id} value={p.id}>{p.code} — باقٍ للفوترة {money(p.received - p.invoiced)}</option>)}
              </select>
            </Field>
          )}
          {f.link === 'project' && !pid && (
            <Field label="المشروع">
              <select className="input" value={f.projectId} onChange={(e) => set('projectId', e.target.value)}>
                <option value="">— اختر —</option>
                {(projects.data?.projects ?? []).map((p) => <option key={p.id} value={p.id}>{p.code} {p.name}</option>)}
              </select>
            </Field>
          )}
          {f.link === 'project' && (
            <Field label="فئة الكلفة" hint="كل دفعة تُكتب كلفة فعلية على المشروع بهذه الفئة">
              <select className="input" value={f.category} onChange={(e) => set('category', e.target.value)}>
                {Object.entries(COST_CAT).map(([k, l]) => <option key={k} value={k}>{l}</option>)}
              </select>
            </Field>
          )}
          <Field label="الوصف" wide><input className="input" value={f.description} onChange={(e) => set('description', e.target.value)} maxLength={300} /></Field>
          <Field label="المبلغ (دينار)"><input className="input" inputMode="numeric" value={f.amount} onChange={(e) => set('amount', e.target.value.replace(/[^\d]/g, ''))} /></Field>
          <Field label="ملاحظة"><input className="input" value={f.note} onChange={(e) => set('note', e.target.value)} maxLength={500} /></Field>
        </div>
      </div>
    </Modal>
  )
}

function PayModal({ inv, onClose, onSaved }: { inv: Invoice; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({ paidOn: today(), amount: String(inv.balance), method: 'transfer', reference: '', note: '' })
  const [err, setErr] = useState<string | null>(null)
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const save = async () => {
    try {
      await post('/pm/supplier-invoices/' + inv.id + '/pay', { paidOn: f.paidOn, amount: Number(f.amount), method: f.method, reference: nul(f.reference), note: nul(f.note) })
      toast('سُجّلت الدفعة'); onSaved()
    } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal size="md" title={'دفعة على ' + inv.code + ' · ' + inv.party} onClose={onClose}
      footer={<><button className="btn primary" onClick={save}>تسجيل الدفعة</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <div className="stack">
        {err && <ErrorBox error={err} />}
        <p className="hint" style={{ margin: 0 }}>الفاتورة {money(inv.amount)} · المدفوع {money(inv.paid)} · الباقي <b>{money(inv.balance)}</b>{inv.category && inv.projectName ? ' — تُكتب الدفعة كلفة «' + (COST_CAT[inv.category] ?? inv.category) + '» على ' + inv.projectName : ''}</p>
        <div className="form">
          <Field label="تاريخ الدفع"><input className="input" type="date" value={f.paidOn} min={inv.invoiceDate} max={today()} onChange={(e) => set('paidOn', e.target.value)} /></Field>
          <Field label="المبلغ (دينار)"><input className="input" inputMode="numeric" value={f.amount} onChange={(e) => set('amount', e.target.value.replace(/[^\d]/g, ''))} /></Field>
          <Field label="طريقة الدفع">
            <select className="input" value={f.method} onChange={(e) => set('method', e.target.value)}>{Object.entries(METHOD).map(([k, l]) => <option key={k} value={k}>{l}</option>)}</select>
          </Field>
          <Field label={f.method === 'cheque' ? 'رقم الصك' : 'المرجع'} hint={f.method === 'cheque' ? 'إلزامي للصك' : 'رقم الحوالة أو الوصل (اختياري)'}><input className="input" value={f.reference} onChange={(e) => set('reference', e.target.value)} maxLength={80} /></Field>
          <Field label="ملاحظة" wide><input className="input" value={f.note} onChange={(e) => set('note', e.target.value)} maxLength={500} /></Field>
        </div>
      </div>
    </Modal>
  )
}

type SLine = { date: string; kind: 'invoice' | 'payment'; code: string; ref: string | null; label: string; project: string | null; debit: number; credit: number; balance: number }
type Stmt = { party: { id: string; name: string; phone: string | null }; from: string; to: string; opening: number; lines: SLine[]; debit: number; credit: number; closing: number; certsDue: number; today: string }

/** كشف حساب المورد بورقة A4: رصيد افتتاحي، وفواتير ودفعات برصيد جارٍ. */
function StatementModal({ partyId, onClose }: { partyId: string; onClose: () => void }) {
  const [range, setRange] = useState({ from: '', to: '' })
  const d = useLoad(() => api<Stmt>('/pm/parties/' + partyId + '/statement' + (range.from || range.to ? '?from=' + range.from + '&to=' + range.to : '')), [partyId, range.from, range.to])
  const print = () => { document.body.classList.add('edx-printing'); window.print(); document.body.classList.remove('edx-printing') }
  const st = d.data
  return (
    <Modal size="xl" title={'كشف حساب' + (st ? ' — ' + st.party.name : '')} onClose={onClose}
      footer={<>
        <button className="btn primary" onClick={print} disabled={!st}>🖨 طباعة / PDF</button>
        <label className="row" style={{ gap: 6 }}>من <input className="input" type="date" value={range.from || st?.from || ''} onChange={(e) => setRange((r) => ({ ...r, from: e.target.value }))} /></label>
        <label className="row" style={{ gap: 6 }}>إلى <input className="input" type="date" value={range.to || st?.to || ''} onChange={(e) => setRange((r) => ({ ...r, to: e.target.value }))} /></label>
        <button className="btn" onClick={onClose}>إغلاق</button>
      </>}>
      {!st ? (d.loading ? <Loading /> : <ErrorBox error={d.error} />) : (
        <div className="print-area one-page stack cert-sheet">
          <div className="spread">
            <div>
              <h2 style={{ margin: 0 }}>كشف حساب — {st.party.name}</h2>
              <div className="muted">{st.party.phone ?? ''}</div>
            </div>
            <div style={{ textAlign: 'left' }}>
              <b>من {fmtDate(st.from)} إلى {fmtDate(st.to)}</b>
              <div className="muted">صدر في {fmtDate(st.today)}</div>
            </div>
          </div>
          <table className="table">
            <thead><tr><th>التاريخ</th><th>البيان</th><th>علينا</th><th>دفعنا</th><th>الرصيد</th></tr></thead>
            <tbody>
              <tr><td className="num">{fmtDate(st.from)}</td><td>رصيد سابق</td><td className="num">—</td><td className="num">—</td><td className="num"><b>{money(st.opening, false)}</b></td></tr>
              {st.lines.map((l, i) => (
                <tr key={i}>
                  <td className="num">{fmtDate(l.date)}</td>
                  <td>{l.kind === 'invoice' ? 'فاتورة ' + l.code + (l.ref ? ' (رقم المورد ' + l.ref + ')' : '') + ': ' + l.label : l.code + ' ' + l.label + (l.ref ? ' · ' + l.ref : '')}{l.project && <span className="hint"> · {l.project}</span>}</td>
                  <td className="num">{l.debit ? money(l.debit, false) : '—'}</td>
                  <td className="num">{l.credit ? money(l.credit, false) : '—'}</td>
                  <td className="num">{money(l.balance, false)}</td>
                </tr>
              ))}
              <tr><td></td><td><b>المجموع والرصيد الختامي</b></td><td className="num"><b>{money(st.debit, false)}</b></td><td className="num"><b>{money(st.credit, false)}</b></td><td className="num"><b>{money(st.closing)}</b></td></tr>
            </tbody>
          </table>
          {st.lines.length === 0 && <p className="hint" style={{ margin: 0 }}>لا حركات في هذه المدة.</p>}
          {st.certsDue > 0 && <p className="muted" style={{ margin: 0 }}>وله كذلك مستخلصات باطن معتمدة غير مصروفة بمبلغ {money(st.certsDue)} — خارج هذا الكشف.</p>}
          <div className="cert-sign">
            <div><span>المحاسب</span><b>&nbsp;</b></div>
            <div><span>المورد</span><b>&nbsp;</b></div>
          </div>
        </div>
      )}
    </Modal>
  )
}

function AgingTable({ rows, onParty }: { rows: Aging[]; onParty: (id: string) => void }) {
  if (!rows.length) return null
  const cell = (v: number, bad = false) => <td className="num" style={bad && v > 0 ? { color: 'var(--cmd-crimson)' } : undefined}>{v ? money(v, false) : '—'}</td>
  return (
    <div className="card">
      <b>أعمار المستحق لكل مورد</b>
      <table className="table">
        <thead><tr><th>المورد</th><th>لم يستحق</th><th>متأخر 1–30</th><th>31–60</th><th>61–90</th><th>أكثر من 90</th><th>المجموع</th><th>مستخلصات باطن</th></tr></thead>
        <tbody>{rows.map((a) => (
          <tr key={a.partyId}>
            <td><button className="btn link" onClick={() => onParty(a.partyId)}>{a.party}</button>{a.phone && <span className="hint"> ({a.phone})</span>}{a.invoices ? <div className="hint">{a.invoices} فاتورة · أقدم استحقاق {fmtDate(a.oldestDue)}</div> : null}</td>
            {cell(a.notDue)}{cell(a.d30, true)}{cell(a.d60, true)}{cell(a.d90, true)}{cell(a.over90, true)}
            <td className="num"><b>{money(a.total, false)}</b></td>{cell(a.certsDue)}
          </tr>
        ))}</tbody>
      </table>
    </div>
  )
}

/** الفواتير والدفعات: صفحة كل الموردين، أو تبويب داخل مشروع (pid). */
export function PayablesView({ pid }: { pid?: string }) {
  const d = useLoad(() => api<Data>(pid ? '/pm/projects/' + pid + '/payables' : '/pm/payables'), [pid])
  const [filter, setFilter] = useState<'open' | 'late' | 'all'>('open')
  const [act, setAct] = useState<{ k: 'new' } | { k: 'pay'; i: Invoice } | null>(null)
  const [open, setOpen] = useState<string | null>(null)
  const [stmt, setStmt] = useState<string | null>(null)
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const done = () => { setAct(null); d.reload() }
  const reasoned = async (url: string, msg: string, ok: string) => {
    const why = await askText(msg)
    if (!why) return
    try { await post(url, { reason: why }); toast(ok); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  const { invoices, summary: s, aging, pos } = d.data
  const rows = invoices.filter((i) => filter === 'all' || (!i.voidedAt && i.balance > 0 && (filter === 'open' || i.lateDays != null)))
  return (
    <div className="stack">
      <div className="pm-kpis">
        <Kpi k="الباقي للموردين" v={money(s.open)} tone={s.open ? 'warn' : ''} />
        <Kpi k="منه فات موعده" v={money(s.overdue)} tone={s.overdue ? 'bad' : 'good'} />
        <Kpi k="يستحق خلال 7 أيام" v={money(s.due7)} />
        <Kpi k="المدفوع هذا الشهر" v={money(s.paidMon)} />
        <Kpi k="مستخلصات باطن غير مصروفة" v={money(s.certsDue)} h="تُصرف من «المستخلصات»" />
      </div>
      {!pid && <AgingTable rows={aging} onParty={setStmt} />}
      <div className="spread">
        <div className="row" style={{ gap: 6 }}>
          {([['open', 'غير مدفوعة'], ['late', 'المتأخرة'], ['all', 'الكل (آخر 90 يوماً)']] as const).map(([k, l]) => (
            <button key={k} className={'btn sm' + (filter === k ? ' primary' : '')} onClick={() => setFilter(k)}>{l}</button>
          ))}
        </div>
        <button className="btn sm primary" onClick={() => setAct({ k: 'new' })}>＋ فاتورة مورد</button>
      </div>
      {rows.length === 0 ? <Empty icon="🧾" title={filter === 'all' ? 'لا فواتير موردين' : 'لا فواتير غير مدفوعة'} reason="سجّل فاتورة المورد عند وصولها: على أمر شراء، أو على مشروع بفئة كلفة." /> : (
        <table className="table">
          <thead><tr><th>الفاتورة</th><th>المورد</th><th>على</th><th>الاستحقاق</th><th>المبلغ</th><th>المدفوع</th><th>الباقي</th><th>الحالة</th><th></th></tr></thead>
          <tbody>{rows.flatMap((i) => {
            const st = state(i)
            const live = !i.voidedAt
            const out = [
              <tr key={i.id} style={live ? undefined : { opacity: 0.55 }}>
                <td><button className="btn link" onClick={() => setOpen(open === i.id ? null : i.id)}>{i.code}</button><div className="hint">رقم المورد {i.invoiceNo} · {fmtDate(i.invoiceDate)}</div></td>
                <td><button className="btn link" onClick={() => setStmt(i.partyId)}>{i.party}</button><div className="hint">{i.description}</div></td>
                <td>{i.poCode ? i.poCode : i.category ? COST_CAT[i.category] ?? i.category : 'عامة'}{!pid && i.projectName && <div className="hint">{i.projectName}</div>}</td>
                <td className="num">{fmtDate(i.dueDate)}</td>
                <td className="num">{money(i.amount, false)}</td>
                <td className="num">{i.paid ? money(i.paid, false) : '—'}</td>
                <td className="num"><b>{live && i.balance > 0 ? money(i.balance, false) : '—'}</b></td>
                <td style={{ whiteSpace: 'nowrap' }}><Badge tone={st.tone}>{st.label}</Badge>{i.voidReason && <div className="hint">{i.voidReason}</div>}</td>
                <td className="row" style={{ gap: 4 }}>
                  {live && i.balance > 0 && <button className="btn sm primary" onClick={() => setAct({ k: 'pay', i })}>دفع</button>}
                  {live && i.paid === 0 && <button className="btn sm danger-soft" onClick={() => reasoned('/pm/supplier-invoices/' + i.id + '/void', 'إلغاء ' + i.code + ' (' + i.party + ') — السبب؟', 'أُلغيت ' + i.code)}>إلغاء</button>}
                </td>
              </tr>,
            ]
            if (open === i.id) out.push(
              <tr key={i.id + '-p'}><td colSpan={9}>
                {i.payments.length === 0 ? <span className="hint">لا دفعات بعد.</span> : (
                  <ul style={{ margin: 0 }}>{i.payments.map((p) => (
                    <li key={p.id} style={p.voidedAt ? { opacity: 0.55 } : undefined}>
                      {p.code} · {fmtDate(p.paidOn)} · {money(p.amount)} · {METHOD[p.method]}{p.reference ? ' ' + p.reference : ''} · {p.createdByName}
                      {p.voidedAt ? <span className="hint"> — ملغاة: {p.voidReason}</span> : <> <button className="btn sm ghost" onClick={() => reasoned('/pm/supplier-payments/' + p.id + '/void', 'إلغاء الدفعة ' + p.code + ' — السبب؟', 'أُلغيت الدفعة ' + p.code)}>إلغاء الدفعة</button></>}
                    </li>
                  ))}</ul>
                )}
                {i.note && <div className="hint">ملاحظة: {i.note}</div>}
              </td></tr>,
            )
            return out
          })}</tbody>
        </table>
      )}
      {act?.k === 'new' && <InvoiceModal pid={pid} pos={pos} onClose={() => setAct(null)} onSaved={done} />}
      {stmt && <StatementModal partyId={stmt} onClose={() => setStmt(null)} />}
      {act?.k === 'pay' && <PayModal inv={act.i} onClose={() => setAct(null)} onSaved={done} />}
    </div>
  )
}

export function PayablesPage() {
  return (
    <div className="edx stack">
      <PageHead title="فواتير الموردين" sub="ما على الشركة للموردين والمقاولين: المتأخر أولاً، وأعمار المستحق لكل مورد، والدفعات" />
      <PayablesView />
    </div>
  )
}
