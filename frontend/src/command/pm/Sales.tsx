import { Fragment, useMemo, useState } from 'react'
import { Badge, Empty, ErrorBox, Field, Kpi, Loading, Modal, PageHead } from '../kit'
import { api, askText, errMsg, fmtDate, money, post, put, short, toast, today, useLoad } from '../kitlib'
import { PAY_METHOD, RES_ST, UNIT_KIND, UNIT_ST, type Detail, type Installment, type DueRow, type Sale, type SaleUnit, type SalesDetail, type SalesRow } from './types'

// بيع وحدات المشروع بالأقساط (المرحلة و): خريطة الوحدات بحالتها، الحجز بعربون، عقد البيع بخطة أقساط
// (بتاريخ أو عند إكمال مرحلة من الجدول)، سندات القبض، والتسليم. كل حساب (المستحق، المتأخر، العمولة) من الخادم.

const n = (s: string) => Number(String(s).replace(/,/g, '')) || 0
const nul = (s: string) => (s.trim() ? s.trim() : null)
const UNIT_TONE: Record<string, 'ok' | 'warn' | 'info' | ''> = { available: 'ok', reserved: 'warn', sold: 'info', delivered: '' }

async function act(path: string, body: unknown, ok: string, reload: () => void) {
  try { await post(path, body); toast(ok); reload() } catch (e) { toast(errMsg(e), true) }
}

function addMonths(iso: string, k: number) {
  const [y, m, d] = iso.split('-').map(Number)
  const t = new Date(Date.UTC(y, m - 1 + k, 1))
  const last = new Date(Date.UTC(t.getUTCFullYear(), t.getUTCMonth() + 1, 0)).getUTCDate()
  t.setUTCDate(Math.min(d, last))
  return t.toISOString().slice(0, 10)
}

export function SalesSheet({ x }: { x: Detail }) {
  const d = useLoad(() => api<SalesDetail>('/pm/projects/' + x.project.id + '/sales'), [x.project.id])
  const [unit, setUnit] = useState<SaleUnit | 'new' | null>(null)
  const [reserve, setReserve] = useState<SaleUnit | null>(null)
  const [sell, setSell] = useState<SaleUnit | null>(null)
  const [pay, setPay] = useState<{ sale: Sale; inst: Installment } | null>(null)
  const [openSale, setOpenSale] = useState<string | null>(null)
  const [transfer, setTransfer] = useState<Sale | null>(null)
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const s = d.data
  const t = s.totals
  const reload = d.reload
  const blocks = [...new Set(s.units.map((u) => u.block ?? ''))]

  const cancelRes = async (u: SaleUnit) => {
    const r = await askText('إلغاء حجز ' + u.code + ' (' + u.resBuyer + ') — السبب، وشصار بالعربون؟')
    if (r) act('/pm/reservations/' + u.resId + '/cancel', { reason: r }, 'أُلغي الحجز', reload)
  }
  const archive = async (u: SaleUnit) => {
    const r = await askText('إزالة الوحدة ' + u.code + ' من البيع — السبب؟')
    if (r) act('/pm/units/' + u.id + '/archive', { reason: r }, 'أُزيلت', reload)
  }
  const deliver = async (sl: Sale) => {
    const r = await askText('تسليم ' + sl.unitCode + ' إلى ' + sl.buyerName + ' اليوم — ملاحظة الاستلام (النواقص إن وجدت):', 'استلم بلا ملاحظات', { multiline: true })
    if (r) act('/pm/sales/' + sl.id + '/deliver', { on: today(), note: r }, 'سُجّل التسليم', reload)
  }
  const cancelSale = async (sl: Sale) => {
    const r = await askText('فسخ عقد ' + sl.code + ' — السبب؟ (السندات تبقى بالسجل، والإرجاع للمشتري يتسجل بالحسابات)')
    if (r) act('/pm/sales/' + sl.id + '/cancel', { reason: r }, 'انفسخ العقد والوحدة رجعت متاحة', reload)
  }
  const payCommission = (sl: Sale) => act('/pm/sales/' + sl.id + '/commission', {}, 'صُرفت العمولة وسُجّلت كلفة', reload)
  const voidReceipt = async (id: string) => {
    const r = await askText('إلغاء سند القبض — السبب؟')
    if (r) act('/pm/receipts/' + id + '/void', { reason: r }, 'أُلغي السند', reload)
  }

  return (
    <div className="stack">
      <div className="pm-kpis">
        <Kpi k="الوحدات" v={t.units ?? 0} h={`متاحة ${t.available ?? 0} · محجوزة ${t.reserved ?? 0} · مبيوعة ${(t.sold ?? 0) + (t.delivered ?? 0)}`} />
        <Kpi k="قيمة المبيعات" v={short(t.salesValue)} h={'المتاح للبيع بالسعر الأساسي ' + short(t.availableValue)} />
        <Kpi k="المقبوض" v={short(t.collected)} h={t.salesValue ? Math.round(((t.collected ?? 0) / t.salesValue) * 100) + '% من المبيعات' : '—'} tone="good" />
        <Kpi k="الباقي على المشترين" v={short(t.remaining)} />
        <Kpi k="المتأخر" v={short(t.overdue)} h="أقساط فات موعدها أو اكتملت مرحلتها" tone={t.overdue ? 'bad' : ''} />
        <Kpi k="عمولات الوسطاء" v={short(t.commission)} />
      </div>

      <div className="spread">
        <h3 style={{ margin: 0 }}>خريطة الوحدات</h3>
        <button className="btn primary" onClick={() => setUnit('new')}>＋ وحدة</button>
      </div>
      {s.units.length === 0 ? <Empty icon="🏘️" title="لا توجد وحدات للبيع" reason="أضف شقق المشروع وبيوته ومحلاته بسعرها الأساسي، ثم احجز وبِع بالأقساط — ويمكنك ربط الأقساط بمراحل الإنشاء." /> : blocks.map((b) => (
        <div key={b} className="stack" style={{ gap: 6 }}>
          {blocks.length > 1 && <div className="hint">{b ? 'بلوك ' + b : 'بلا بلوك'}</div>}
          <div className="sale-grid">
            {s.units.filter((u) => (u.block ?? '') === b).map((u) => (
              <div key={u.id} className={'sale-unit ' + u.status}>
                <div className="spread"><b>{u.code}</b><Badge tone={UNIT_TONE[u.status]}>{UNIT_ST[u.status]}</Badge></div>
                <div className="hint">{UNIT_KIND[u.kind]}{u.floor != null ? ' · ط' + u.floor : ''}{u.area ? ' · ' + u.area + 'م²' : ''}{u.rooms != null ? ' · ' + u.rooms + ' غرف' : ''}{u.facing ? ' · ' + u.facing : ''}</div>
                <div className="num" style={{ fontWeight: 800 }}>{money(u.salePrice ?? u.basePrice)}</div>
                {u.status === 'reserved' && <div className="hint">{u.resBuyer} · عربون {short(u.resDeposit)} · حتى {fmtDate(u.resExpires)}</div>}
                {(u.status === 'sold' || u.status === 'delivered') && <div className="hint">{u.saleBuyer}</div>}
                {u.openPunch > 0 && <div style={{ color: '#f472b6', fontSize: 12 }}>⚠ {u.openPunch} نقص مفتوح بسجل الموقع</div>}
                <div className="row" style={{ gap: 4, flexWrap: 'wrap' }}>
                  {u.status === 'available' && <><button className="btn sm primary" onClick={() => setSell(u)}>بيع</button><button className="btn sm" onClick={() => setReserve(u)}>حجز</button></>}
                  {u.status === 'reserved' && <><button className="btn sm primary" onClick={() => setSell(u)}>حوّل لبيع</button><button className="btn sm ghost" onClick={() => cancelRes(u)}>إلغاء الحجز</button></>}
                  {(u.status === 'sold' || u.status === 'delivered') && <button className="btn sm" onClick={() => setOpenSale(u.saleId)}>العقد</button>}
                  <button className="btn sm ghost" onClick={() => setUnit(u)}>تعديل</button>
                  {u.status === 'available' && <button className="btn sm ghost" onClick={() => archive(u)}>إزالة</button>}
                </div>
              </div>
            ))}
          </div>
        </div>
      ))}

      <h3 style={{ margin: '8px 0 0' }}>عقود البيع</h3>
      {s.sales.length === 0 ? <Empty icon="🤝" title="لا توجد عقود بيع بعد" /> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>العقد</th><th>المشتري</th><th>السعر</th><th>المقبوض</th><th>المتأخر</th><th>الحالة</th><th /></tr></thead>
            <tbody>{s.sales.map((sl) => (
              <Fragment key={sl.id}>
                <tr>
                  <td><b>{sl.code}</b> · {sl.unitCode}<div className="hint">{fmtDate(sl.saleDate)}{sl.brokerName ? ' · وسيط ' + sl.brokerName + ' ' + sl.brokerPct + '%' : ''}</div>
                    {sl.commission > 0 && <div className="hint" style={{ color: sl.brokerPaidAt ? '#67e8f9' : sl.commissionDue ? '#f472b6' : undefined }}>
                      عمولة {short(sl.commission)} · {sl.brokerPaidAt ? 'منصرفة' : sl.commissionDue ? 'مستحقة الآن' : 'تستحق عند ' + sl.brokerDuePct + '% تحصيل'}</div>}
                    {sl.transfers.length > 0 && <div className="hint">تنازل {sl.transfers.length} مرة · أول مشتري {sl.transfers[0].fromName}</div>}</td>
                  <td>{sl.buyerName}{sl.buyerPhone && <div className="hint num">{sl.buyerPhone}</div>}</td>
                  <td className="num">{money(sl.price, false)}</td>
                  <td className="num">{money(sl.collected, false)}<div className="hint">{Math.round((sl.collected / sl.price) * 100)}%</div></td>
                  <td className="num" style={{ color: sl.overdue ? '#e0245e' : undefined }}>{sl.overdue ? money(sl.overdue, false) : '—'}</td>
                  <td>{sl.status === 'cancelled' ? <Badge tone="danger">مفسوخ</Badge> : sl.deliveredOn ? <Badge>مسلّمة {fmtDate(sl.deliveredOn)}</Badge> : <Badge tone="info">قيد السداد</Badge>}
                    {sl.cancelReason && <div className="hint">{sl.cancelReason}</div>}</td>
                  <td><div className="row" style={{ gap: 4 }}>
                    <button className="btn sm" onClick={() => setOpenSale(openSale === sl.id ? null : sl.id)}>{openSale === sl.id ? 'سكّر' : 'الأقساط'}</button>
                    {sl.commissionDue && <button className="btn sm primary" onClick={() => payCommission(sl)}>اصرف العمولة</button>}
                    {sl.status === 'active' && !sl.deliveredOn && <button className="btn sm success" onClick={() => deliver(sl)}>تسليم</button>}
                    {sl.status === 'active' && <button className="btn sm" onClick={() => setTransfer(sl)}>تنازل</button>}
                    {sl.status === 'active' && !sl.deliveredOn && <button className="btn sm ghost" onClick={() => cancelSale(sl)}>فسخ</button>}
                  </div></td>
                </tr>
                {openSale === sl.id && (
                  <tr><td colSpan={7} style={{ background: 'rgba(255,255,255,0.025)' }}>
                    {sl.transfers.map((tr) => (
                      <div key={tr.id} className="hint" style={{ padding: '4px 8px' }}>🔁 {fmtDate(tr.transferredOn)}: {tr.fromName} ← تنازل إلى ← {tr.toName} · رسم {money(tr.fee)}{tr.note ? ' · ' + tr.note : ''} — سجّله {tr.createdByName}</div>
                    ))}
                    <table className="table">
                      <thead><tr><th>#</th><th>القسط</th><th>يستحق</th><th>المبلغ</th><th>المقبوض</th><th>السندات</th><th /></tr></thead>
                      <tbody>{sl.installments.map((i) => {
                        const left = i.amount - i.paid
                        return (
                          <tr key={i.id}>
                            <td className="num">{i.seq}</td>
                            <td>{i.label}</td>
                            <td>{i.dueDate ? fmtDate(i.dueDate) : <span className="hint">عند إكمال «{i.taskName}» ({i.taskProgress}%)</span>}
                              {i.lateDays > 0 && left > 0 && <div style={{ color: '#e0245e', fontSize: 12 }}>متأخر {i.lateDays} يوم</div>}</td>
                            <td className="num">{money(i.amount, false)}</td>
                            <td className="num">{left <= 0 ? <Badge tone="ok">مسدد</Badge> : money(i.paid, false)}</td>
                            <td>{i.receipts.map((r) => (
                              <div key={r.id} className="hint" style={{ textDecoration: r.voidedAt ? 'line-through' : undefined }}>
                                {fmtDate(r.paidOn)} · {short(r.amount)} · {PAY_METHOD[r.method]}{r.note ? ' · ' + r.note : ''}
                                {!r.voidedAt && sl.status === 'active' && <button className="btn sm ghost" style={{ marginInlineStart: 4 }} onClick={() => voidReceipt(r.id)}>إلغاء</button>}
                              </div>
                            ))}</td>
                            <td>{sl.status === 'active' && left > 0 && <button className="btn sm primary" onClick={() => setPay({ sale: sl, inst: i })}>قبض</button>}</td>
                          </tr>
                        )
                      })}</tbody>
                    </table>
                  </td></tr>
                )}
              </Fragment>
            ))}</tbody>
          </table>
        </div>
      )}

      {s.reservations.length > 0 && (
        <>
          <h3 style={{ margin: '8px 0 0' }}>سجل الحجوزات</h3>
          <div className="card table-wrap" style={{ padding: 0 }}>
            <table className="table">
              <thead><tr><th>الوحدة</th><th>الحاجز</th><th>العربون</th><th>حتى</th><th>الحالة</th><th>سجّله</th></tr></thead>
              <tbody>{s.reservations.map((r) => (
                <tr key={r.id}>
                  <td><b>{r.unitCode}</b></td><td>{r.buyerName}{r.buyerPhone && <div className="hint num">{r.buyerPhone}</div>}</td>
                  <td className="num">{money(r.deposit, false)}</td><td>{fmtDate(r.expiresOn)}</td>
                  <td><Badge tone={r.status === 'active' ? 'warn' : r.status === 'converted' ? 'ok' : ''}>{RES_ST[r.status]}</Badge>{r.closeNote && <div className="hint">{r.closeNote}</div>}</td>
                  <td>{r.createdByName}<div className="hint">{fmtDate(r.createdOn)}</div></td>
                </tr>
              ))}</tbody>
            </table>
          </div>
        </>
      )}

      {unit && <UnitModal pid={x.project.id} unit={unit === 'new' ? undefined : unit} onClose={() => setUnit(null)} onSaved={() => { setUnit(null); reload() }} />}
      {reserve && <ReserveModal unit={reserve} onClose={() => setReserve(null)} onSaved={() => { setReserve(null); reload() }} />}
      {sell && <SellModal x={x} unit={sell} onClose={() => setSell(null)} onSaved={() => { setSell(null); reload() }} />}
      {transfer && <TransferModal sale={transfer} onClose={() => setTransfer(null)} onSaved={() => { setTransfer(null); reload() }} />}
      {pay && <PayModal sale={pay.sale} inst={pay.inst} onClose={() => setPay(null)} onSaved={() => { setPay(null); reload() }} />}
    </div>
  )
}

function useForm<T extends Record<string, string>>(init: T) {
  const [f, setF] = useState(init)
  return [f, (k: keyof T, v: string) => setF((o) => ({ ...o, [k]: v }))] as const
}

function useSubmit(onDone: () => void) {
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const run = async (fn: () => Promise<unknown>, msg = 'تم الحفظ') => {
    setBusy(true); setErr(null)
    try { await fn(); toast(msg); onDone() } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  return { busy, err, run }
}

function UnitModal({ pid, unit, onClose, onSaved }: { pid: string; unit?: SaleUnit; onClose: () => void; onSaved: () => void }) {
  const [f, set] = useForm({
    code: unit?.code ?? '', block: unit?.block ?? '', floor: unit?.floor != null ? String(unit.floor) : '', kind: unit?.kind ?? 'apartment', area: unit?.area != null ? String(unit.area) : '',
    rooms: unit?.rooms != null ? String(unit.rooms) : '', facing: unit?.facing ?? '', basePrice: unit ? String(unit.basePrice) : '', notes: unit?.notes ?? '',
  })
  const s = useSubmit(onSaved)
  const optNum = (v: string) => (v.trim() === '' ? null : n(v))
  const save = () => s.run(() => {
    const body = { code: f.code, block: nul(f.block), floor: optNum(f.floor), kind: f.kind, area: optNum(f.area), rooms: optNum(f.rooms), facing: nul(f.facing), basePrice: n(f.basePrice), notes: nul(f.notes) }
    return unit ? put('/pm/units/' + unit.id, body) : post('/pm/projects/' + pid + '/units', body)
  })
  return (
    <Modal title={unit ? 'الوحدة ' + unit.code : 'وحدة جديدة للبيع'} onClose={onClose}
      footer={<><button className="btn primary" disabled={s.busy} onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={s.err} />
      <div className="form">
        <Field label="رقم الوحدة"><input className="input" value={f.code} onChange={(e) => set('code', e.target.value)} placeholder="A-101" /></Field>
        <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => set('kind', e.target.value)}>{Object.entries(UNIT_KIND).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <Field label="البلوك/العمارة"><input className="input" value={f.block} onChange={(e) => set('block', e.target.value)} /></Field>
        <Field label="الطابق"><input className="input num" inputMode="numeric" value={f.floor} onChange={(e) => set('floor', e.target.value)} /></Field>
        <Field label="المساحة م²"><input className="input num" inputMode="decimal" value={f.area} onChange={(e) => set('area', e.target.value)} /></Field>
        <Field label="الغرف"><input className="input num" inputMode="numeric" value={f.rooms} onChange={(e) => set('rooms', e.target.value)} /></Field>
        <Field label="الواجهة"><input className="input" value={f.facing} onChange={(e) => set('facing', e.target.value)} placeholder="شمالية، على شارع…" /></Field>
        <Field label="السعر الأساسي (د.ع)"><input className="input num" inputMode="numeric" value={f.basePrice} onChange={(e) => set('basePrice', e.target.value)} /></Field>
        <Field label="ملاحظات" wide><textarea className="input" value={f.notes} onChange={(e) => set('notes', e.target.value)} /></Field>
      </div>
    </Modal>
  )
}

function ReserveModal({ unit, onClose, onSaved }: { unit: SaleUnit; onClose: () => void; onSaved: () => void }) {
  const [f, set] = useForm({ buyerName: '', buyerPhone: '', deposit: '', expiresOn: new Date(Date.parse(today()) + 7 * 86400_000).toISOString().slice(0, 10), note: '' })
  const s = useSubmit(onSaved)
  const save = () => s.run(() => post('/pm/units/' + unit.id + '/reserve', { buyerName: f.buyerName, buyerPhone: nul(f.buyerPhone), deposit: n(f.deposit), expiresOn: f.expiresOn, note: nul(f.note) }), 'حُجزت')
  return (
    <Modal title={'حجز الوحدة ' + unit.code} onClose={onClose}
      footer={<><button className="btn primary" disabled={s.busy} onClick={save}>احجز</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={s.err} />
      <div className="form">
        <Field label="اسم الحاجز"><input className="input" value={f.buyerName} onChange={(e) => set('buyerName', e.target.value)} /></Field>
        <Field label="الهاتف"><input className="input num" inputMode="tel" value={f.buyerPhone} onChange={(e) => set('buyerPhone', e.target.value)} /></Field>
        <Field label="العربون (د.ع)" hint="عند تحويله إلى بيع، يُحتسب العربون من أول قسط تلقائياً"><input className="input num" inputMode="numeric" value={f.deposit} onChange={(e) => set('deposit', e.target.value)} /></Field>
        <Field label="الحجز حتى" hint="بعدها تعود الوحدة متاحة تلقائياً (أقصاها 6 أشهر)"><input className="input" type="date" value={f.expiresOn} onChange={(e) => set('expiresOn', e.target.value)} /></Field>
        <Field label="ملاحظة" wide><input className="input" value={f.note} onChange={(e) => set('note', e.target.value)} /></Field>
      </div>
    </Modal>
  )
}

type PlanRow = { label: string; dueKind: 'date' | 'milestone'; dueDate: string; taskId: string; amount: string }

// خطة الدفع: مقدمة + أقساط شهرية + دفعات عند إكمال مراحل + دفعة الاستلام — تتولد وبعدين كل سطر ينعدل.
function SellModal({ x, unit, onClose, onSaved }: { x: Detail; unit: SaleUnit; onClose: () => void; onSaved: () => void }) {
  const [f, set] = useForm({
    buyerName: unit.resBuyer ?? '', buyerPhone: '', price: String(unit.basePrice), saleDate: today(), brokerName: '', brokerPct: '0', brokerDuePct: '30', note: '',
    downPct: '20', months: '12', firstMonth: addMonths(today(), 1), handoverPct: '10',
  })
  const tasks = x.tasks
  const [miles, setMiles] = useState<{ taskId: string; pct: string }[]>([])
  const [rows, setRows] = useState<PlanRow[]>([])
  const s = useSubmit(onSaved)
  const price = n(f.price)
  const sum = rows.reduce((a, r) => a + n(r.amount), 0)

  const generate = () => {
    const out: PlanRow[] = []
    const down = Math.round((price * n(f.downPct)) / 100)
    const hand = Math.round((price * n(f.handoverPct)) / 100)
    if (down > 0) out.push({ label: 'المقدمة', dueKind: 'date', dueDate: f.saleDate, taskId: '', amount: String(down) })
    let milesSum = 0
    for (const m of miles) {
      const a = Math.round((price * n(m.pct)) / 100)
      if (!m.taskId || a <= 0) continue
      milesSum += a
      out.push({ label: 'عند إكمال ' + (tasks.find((t) => t.id === m.taskId)?.name ?? 'مرحلة'), dueKind: 'milestone', dueDate: '', taskId: m.taskId, amount: String(a) })
    }
    const k = Math.max(0, Math.floor(n(f.months)))
    const rest = price - down - hand - milesSum
    if (k > 0 && rest > 0) {
      const each = Math.floor(rest / k)
      for (let i = 0; i < k; i++) {
        out.push({ label: 'قسط شهري ' + (i + 1), dueKind: 'date', dueDate: addMonths(f.firstMonth, i), taskId: '', amount: String(i === k - 1 ? rest - each * (k - 1) : each) })
      }
    }
    if (hand > 0) out.push({ label: 'عند الاستلام', dueKind: 'date', dueDate: x.project.endDate ?? addMonths(f.firstMonth, k), taskId: '', amount: String(hand) })
    // أي فرق تقريب (أو ماكو أقساط شهرية) ينضاف على آخر سطر حتى المجموع = السعر بالضبط
    const got = out.reduce((a, r) => a + n(r.amount), 0)
    if (out.length && got !== price) out[out.length - 1].amount = String(n(out[out.length - 1].amount) + price - got)
    setRows(out)
  }
  const upd = (i: number, k: keyof PlanRow, v: string) => setRows((o) => o.map((r, j) => (j === i ? { ...r, [k]: v } : r)))
  const save = () => s.run(() => post('/pm/units/' + unit.id + '/sell', {
    buyerName: f.buyerName, buyerPhone: nul(f.buyerPhone), customerId: null, price, saleDate: f.saleDate, brokerName: nul(f.brokerName), brokerPct: n(f.brokerPct), brokerDuePct: n(f.brokerDuePct), note: nul(f.note),
    plan: rows.map((r) => ({ label: r.label, dueKind: r.dueKind, dueDate: r.dueKind === 'date' ? r.dueDate : null, taskId: r.dueKind === 'milestone' ? r.taskId : null, amount: n(r.amount) })),
  }), 'انباعت الوحدة')

  return (
    <Modal size="xl" title={'بيع الوحدة ' + unit.code + (unit.status === 'reserved' ? ' (محجوزة لـ' + unit.resBuyer + ')' : '')} onClose={onClose}
      footer={<><button className="btn primary" disabled={s.busy || !rows.length || sum !== price} onClick={save}>ثبّت البيع</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={s.err} />
      <div className="form">
        <Field label="المشتري"><input className="input" value={f.buyerName} onChange={(e) => set('buyerName', e.target.value)} /></Field>
        <Field label="الهاتف"><input className="input num" inputMode="tel" value={f.buyerPhone} onChange={(e) => set('buyerPhone', e.target.value)} /></Field>
        <Field label="سعر البيع (د.ع)" hint={'الأساسي ' + money(unit.basePrice)}><input className="input num" inputMode="numeric" value={f.price} onChange={(e) => set('price', e.target.value)} /></Field>
        <Field label="تاريخ البيع"><input className="input" type="date" value={f.saleDate} onChange={(e) => set('saleDate', e.target.value)} /></Field>
        <Field label="الوسيط"><input className="input" value={f.brokerName} onChange={(e) => set('brokerName', e.target.value)} /></Field>
        <Field label="عمولته %" hint={n(f.brokerPct) > 0 ? '= ' + money(Math.round((price * n(f.brokerPct)) / 100)) : 'من 0 إلى 10'}><input className="input num" inputMode="decimal" value={f.brokerPct} onChange={(e) => set('brokerPct', e.target.value)} /></Field>
        {n(f.brokerPct) > 0 && <Field label="تستحق عند تحصيل %" hint="العمولة ما تنصرف قبل ما المقبوض يوصل هالنسبة من السعر"><input className="input num" inputMode="decimal" value={f.brokerDuePct} onChange={(e) => set('brokerDuePct', e.target.value)} /></Field>}
      </div>
      {unit.status === 'reserved' && <p className="hint">عربون الحجز ({money(unit.resDeposit)}) يُحتسب تلقائياً من أول الأقساط.</p>}

      <div className="card stack" style={{ marginTop: 10 }}>
        <b>مولّد خطة الدفع</b>
        <div className="form">
          <Field label="المقدمة %"><input className="input num" value={f.downPct} onChange={(e) => set('downPct', e.target.value)} /></Field>
          <Field label="عدد الأقساط الشهرية"><input className="input num" value={f.months} onChange={(e) => set('months', e.target.value)} /></Field>
          <Field label="أول قسط شهري"><input className="input" type="date" value={f.firstMonth} onChange={(e) => set('firstMonth', e.target.value)} /></Field>
          <Field label="عند الاستلام %"><input className="input num" value={f.handoverPct} onChange={(e) => set('handoverPct', e.target.value)} /></Field>
        </div>
        {miles.map((m, i) => (
          <div key={i} className="row" style={{ gap: 6 }}>
            <span className="hint">دفعة عند إكمال</span>
            <select className="input" style={{ flex: 1 }} value={m.taskId} onChange={(e) => setMiles((o) => o.map((r, j) => (j === i ? { ...r, taskId: e.target.value } : r)))}>
              <option value="">— مرحلة من الجدول —</option>
              {tasks.map((t) => <option key={t.id} value={t.id}>{t.code} {t.name} ({t.progress}%)</option>)}
            </select>
            <input className="input num" style={{ width: 80 }} value={m.pct} onChange={(e) => setMiles((o) => o.map((r, j) => (j === i ? { ...r, pct: e.target.value } : r)))} />
            <span className="hint">%</span>
            <button className="btn sm ghost" onClick={() => setMiles((o) => o.filter((_, j) => j !== i))}>✕</button>
          </div>
        ))}
        <div className="row" style={{ gap: 6 }}>
          <button className="btn sm" disabled={!tasks.length} onClick={() => setMiles((o) => [...o, { taskId: '', pct: '10' }])}>＋ دفعة مربوطة بمرحلة إنشاء</button>
          {!tasks.length && <span className="hint">(لا توجد مراحل في جدول المشروع بعد)</span>}
          <button className="btn sm primary" onClick={generate}>ولّد الخطة</button>
        </div>
      </div>

      {rows.length > 0 && (
        <div className="table-wrap" style={{ marginTop: 10 }}>
          <table className="table">
            <thead><tr><th>#</th><th>القسط</th><th>يستحق</th><th>المبلغ</th><th /></tr></thead>
            <tbody>{rows.map((r, i) => (
              <tr key={i}>
                <td className="num">{i + 1}</td>
                <td><input className="input" value={r.label} onChange={(e) => upd(i, 'label', e.target.value)} /></td>
                <td>{r.dueKind === 'date'
                  ? <input className="input" type="date" value={r.dueDate} onChange={(e) => upd(i, 'dueDate', e.target.value)} />
                  : <select className="input" value={r.taskId} onChange={(e) => upd(i, 'taskId', e.target.value)}>{tasks.map((t) => <option key={t.id} value={t.id}>عند إكمال {t.name}</option>)}</select>}</td>
                <td><input className="input num" inputMode="numeric" value={r.amount} onChange={(e) => upd(i, 'amount', e.target.value)} /></td>
                <td><button className="btn sm ghost" onClick={() => setRows((o) => o.filter((_, j) => j !== i))}>✕</button></td>
              </tr>
            ))}</tbody>
          </table>
          <div className="spread" style={{ padding: '8px 4px' }}>
            <button className="btn sm" onClick={() => setRows((o) => [...o, { label: 'قسط', dueKind: 'date', dueDate: today(), taskId: '', amount: '0' }])}>＋ سطر</button>
            <span>المجموع <b className="num" style={{ color: sum === price ? '#67e8f9' : '#e0245e' }}>{money(sum)}</b>{sum !== price && <> · الفرق {money(price - sum)}</>}</span>
          </div>
        </div>
      )}
    </Modal>
  )
}

function TransferModal({ sale, onClose, onSaved }: { sale: Sale; onClose: () => void; onSaved: () => void }) {
  const [f, set] = useForm({ toName: '', toPhone: '', fee: '0', on: today(), note: '' })
  const s = useSubmit(onSaved)
  const save = () => s.run(() => post('/pm/sales/' + sale.id + '/transfer', { toName: f.toName, toPhone: nul(f.toPhone), fee: n(f.fee), on: f.on, note: nul(f.note) }), 'سُجّل التنازل')
  return (
    <Modal title={'تنازل عن ' + sale.unitCode + ' — من ' + sale.buyerName} onClose={onClose}
      footer={<><button className="btn primary" disabled={s.busy} onClick={save}>سجّل التنازل</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={s.err} />
      <p className="hint">يبقى العقد والأقساط والمقبوض كما هي، ويتغيّر المشتري فقط. ويحفظ السجل من تنازل لمن.</p>
      <div className="form">
        <Field label="المتنازَل له"><input className="input" value={f.toName} onChange={(e) => set('toName', e.target.value)} /></Field>
        <Field label="هاتفه"><input className="input num" inputMode="tel" value={f.toPhone} onChange={(e) => set('toPhone', e.target.value)} /></Field>
        <Field label="رسم التنازل (د.ع)"><input className="input num" inputMode="numeric" value={f.fee} onChange={(e) => set('fee', e.target.value)} /></Field>
        <Field label="التاريخ"><input className="input" type="date" value={f.on} onChange={(e) => set('on', e.target.value)} /></Field>
        <Field label="ملاحظة" wide><input className="input" value={f.note} onChange={(e) => set('note', e.target.value)} /></Field>
      </div>
    </Modal>
  )
}

function PayModal({ sale, inst, onClose, onSaved }: { sale: Sale; inst: Installment; onClose: () => void; onSaved: () => void }) {
  const left = inst.amount - inst.paid
  const [f, set] = useForm({ amount: String(left), paidOn: today(), method: 'cash', note: '' })
  const s = useSubmit(onSaved)
  const save = () => s.run(() => post('/pm/installments/' + inst.id + '/pay', { amount: n(f.amount), paidOn: f.paidOn, method: f.method, note: nul(f.note) }), 'انقبض')
  return (
    <Modal title={'قبض «' + inst.label + '» — ' + sale.buyerName} onClose={onClose}
      footer={<><button className="btn primary" disabled={s.busy} onClick={save}>سجّل السند</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={s.err} />
      <p className="hint">الباقي من القسط {money(left)}</p>
      <div className="form">
        <Field label="المبلغ (د.ع)"><input className="input num" inputMode="numeric" value={f.amount} onChange={(e) => set('amount', e.target.value)} /></Field>
        <Field label="التاريخ"><input className="input" type="date" value={f.paidOn} onChange={(e) => set('paidOn', e.target.value)} /></Field>
        <Field label="الطريقة"><select className="input" value={f.method} onChange={(e) => set('method', e.target.value)}>{Object.entries(PAY_METHOD).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <Field label="ملاحظة" wide><input className="input" value={f.note} onChange={(e) => set('note', e.target.value)} placeholder="رقم الصك/الحوالة" /></Field>
      </div>
    </Modal>
  )
}

// لوحة مبيعات كل المشاريع (بقسم العقارات).
export function SalesOverviewPage({ onOpen }: { onOpen: (id: string) => void }) {
  const d = useLoad(() => api<SalesRow[]>('/pm/sales'), [])
  const due = useLoad(() => api<DueRow[]>('/pm/sales/due'), [])
  const tot = useMemo(() => (d.data ?? []).reduce((a, r) => ({ v: a.v + r.value, c: a.c + r.collected, o: a.o + r.overdue, d: a.d + r.due30 }), { v: 0, c: 0, o: 0, d: 0 }), [d.data])
  if (d.loading && !d.data) return <Loading />
  return (
    <div className="edx stack">
      <PageHead title="مبيعات وحداتنا" sub="المشاريع العقارية التي فيها وحدات للبيع: المبيوع والمقبوض والمتأخر. البيع والأقساط من داخل المشروع ← تبويب «المبيعات»." />
      <ErrorBox error={d.error} />
      <div className="pm-kpis">
        <Kpi k="قيمة المبيعات" v={short(tot.v)} />
        <Kpi k="المقبوض" v={short(tot.c)} tone="good" />
        <Kpi k="المتأخر" v={short(tot.o)} tone={tot.o ? 'bad' : ''} />
        <Kpi k="يستحق خلال 30 يوم" v={short(tot.d)} tone={tot.d ? 'warn' : ''} />
      </div>
      {(d.data ?? []).length === 0 ? <Empty icon="🏘️" title="لا توجد مشاريع فيها وحدات للبيع" reason="افتح مشروع (يفضّل نوعه «عقاري») ← تبويب «المبيعات» ← أضف الوحدات." /> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>المشروع</th><th>الوحدات</th><th>المبيوع</th><th>المحجوز</th><th>قيمة المبيعات</th><th>المقبوض</th><th>المتأخر</th><th>خلال 30 يوم</th></tr></thead>
            <tbody>{(d.data ?? []).map((r) => (
              <tr key={r.projectId} className="clickable" onClick={() => onOpen(r.projectId)}>
                <td><b>{r.code}</b> {r.name}</td><td className="num">{r.units}</td><td className="num">{r.sold}</td><td className="num">{r.reserved}</td>
                <td className="num">{money(r.value, false)}</td><td className="num">{money(r.collected, false)}</td>
                <td className="num" style={{ color: r.overdue ? '#e0245e' : undefined }}>{r.overdue ? money(r.overdue, false) : '—'}</td>
                <td className="num">{r.due30 ? money(r.due30, false) : '—'}</td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
      <h3 style={{ margin: '8px 0 0' }}>تذكير الأقساط — المتأخر والمستحق خلال 14 يوم</h3>
      <ErrorBox error={due.error} />
      {(due.data ?? []).length === 0 ? <p className="hint">لا توجد أقساط متأخرة ولا مستحقة قريباً.</p> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>يستحق</th><th>المشتري</th><th>الوحدة</th><th>القسط</th><th>الباقي</th></tr></thead>
            <tbody>{(due.data ?? []).map((r, i) => (
              <tr key={i} className="clickable" onClick={() => onOpen(r.projectId)}>
                <td>{fmtDate(r.dueDate)}{r.lateDays > 0 && <div style={{ color: '#e0245e', fontSize: 12 }}>متأخر {r.lateDays} يوم</div>}</td>
                <td>{r.buyerName}{r.buyerPhone && <div className="hint num">{r.buyerPhone}</div>}</td>
                <td>{r.unitCode}<div className="hint">{r.projectCode} · {r.saleCode}</div></td>
                <td>{r.label}</td>
                <td className="num">{money(r.left, false)}</td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
    </div>
  )
}
