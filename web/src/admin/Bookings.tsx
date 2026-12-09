import { useState } from 'react'
import { useUrlFilters } from '../lib/useUrlFilters'
import { api, post, put, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { useSession } from '../lib/session'
import { Empty, ErrorBox, Field, Loading, Modal, PageHead, fmtDateTime, today } from '../ui/kit'
import { CancelButton, DetailsButton, SaveButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { OpenBookingsWarning } from '../ui/CustomerBookings'
import { FieldView, type FieldInfo } from '../ui/bookingField'
import { AddressPicker, type Address } from '../ui/AddressPicker'
import { CustomerPick, type PickedCustomer } from '../ui/CustomerPick'
import { QuoteTotal } from '../ui/PriceCalc'

type Ref = { id: string; code: string; status: string; at: string }
type Line = { id: string; serviceId: string; service: string; item: string; name: string; qty: number; total: number; removed: boolean; reason?: string | null }
type Member = { accountId: string; name: string; role: 'leader' | 'helper' }
type Ev = { kind: string; from: string | null; to: string | null; data: Record<string, unknown>; reason: string | null; by: string | null; at: string }
type Booking = {
  id: string; code: string; customerId: string; customer: string; customerCode: string; phone: string; kind: string; urgent: boolean; source: string
  address: string; notes: string | null; deviceCount: number | null; vehicleType: string | null; status: string; holder: string
  appointment: string | null; shift: string | null; start: string | null; duration: number | null; suggestedDuration?: number; cancelReason?: string | null; duplicateOf?: string | null; returnOf?: string | null; returnDecided: boolean
  total: number; leader: string | null; createdAt: string
  lines?: Line[]; crew?: Member[]; events?: Ev[]; possibleReturns?: Ref[]; pendingRequest?: string | null
  field?: FieldInfo; lat?: number; lng?: number; doneAt?: string; invoiceNo?: string | null; resolution?: 'phone' | 'finance' | null
}
type Customer = PickedCustomer
type Svc = { id: string; nameAr: string; requiresDevices: boolean; items: { code: string; nameAr: string; unitLabel: string | null; current: unknown }[] }
type Opt = { id: string; nameAr: string }
type CrewOpt = { id: string; name: string; busy: string | null; onLeave: boolean; skillsNeed: number; missing: string[] | null }
type Follow = Booking & { reason: string; since: string | null; responsible: string | null; attempts?: number; due?: string | null }
export type Lead = {
  id: string; code: string; partner: string; name: string; phone: string; services: string[]; serviceIds: string[]; governorate: string; address: string
  notes: string | null; status: string; createdAt: string; customerId: string | null; customerName: string | null
}
// قواعد الحجوزات ١.٤ و٧: القوائم تنحسب من الحالة بمكان واحد
const TABS: [string, string][] = [['', 'الكل'], ['late', 'المتأخرات'], ['sla', 'وقت الالتزام'], ['paperwork', 'الورق الناقص'], ['waiting', 'بانتظار الزبون'], ['technicians', 'عند التقنيين'], ['projects', 'مرحّل للمشاريع']]
// (12-09) «نفس القديم»: كل خيار بأيقونته فوگ اسمه، وتحت الخيارات عنوان المرحلة ووصفها والخطوة الجاية — مثل BookingsHub
const HEAD: Record<string, [string, string, string]> = {
  '': ['📋', 'كل الحجوزات', 'كل حجز بحالة وحدة، وكل تغيير ينكتب بقصته. ابحث برقم الحجز أو الزبون، أو اختار حالة.'],
  late: ['⏰', 'المتأخرات', 'مثبّت وما طلعوله الكادر بيوم موعده، أو جديد صارله يومين وما تثبّت. الخطوة الجاية: تواصل ويا الليدر أو الزبون وثبّت.'],
  sla: ['⏳', 'وقت الالتزام', 'حجوزات مفتوحة قرب أو فات وقت الالتزام بخدماتها. الخطوة الجاية: خلّصها قبل ما يفوت الوقت.'],
  paperwork: ['📄', 'الورق الناقص', 'حجوزات منجزة وناقصها الورق (الفاتورة). الخطوة الجاية: المسؤول يكمّل الورق حتى تتسكّر.'],
  waiting: ['🤔', 'بانتظار الزبون', 'حجوزات واقفة على رد الزبون، ويا سبب الانتظار. الخطوة الجاية: تابع الزبون وثبّت أو ألغِ بسبب.'],
  technicians: ['🛠️', 'عند التقنيين', 'حجوزات محوّلة لقسم التقنيين وبعدها ما انجزت. الخطوة الجاية: التقنيين يحددون كادر أو زيارة.'],
  projects: ['↗️', 'مرحّل للمشاريع', 'حجوزات انرحّلت لإدارة المشاريع (الأحدث أول). المشروع نفسه ينفتح من قائمة الاستلام بتطبيق المشاريع.'],
  leads: ['📘', 'طلبات البروشور', 'طلبات وصلت من البروشور والشركاء. الخطوة الجاية: تواصل ويا الزبون وسجّل حجز.'],
}
// مراجعة الهجوم C8: «طلبات البروشور» (GET /bookings/leads) لحامل bookings.manage بس — الشوف وحده ما يناديها
const LEADS: [string, string] = ['leads', 'طلبات البروشور']

// قواعد الحجوزات ١.١: حالة وحدة — الألوان والأسماء بمكان واحد
export const STATUS: Record<string, [string, string]> = {
  new: ['جديد', 'primary'], waiting: ['بانتظار الزبون', 'warn'], confirmed: ['مثبّت', 'ok'], in_progress: ['بالشغل', 'primary'],
  done: ['منجز', 'ok'], closed: ['مسكّر', ''], cancelled: ['ملغي', 'danger'],
}
const SHIFT: Record<string, string> = { morning: 'صباحي', evening: 'مسائي' }
const end = (start: string, dur: number) => {
  const [h, m] = start.split(':').map(Number)
  const t = h * 60 + m + dur
  return String(Math.floor(t / 60) % 24).padStart(2, '0') + ':' + String(t % 60).padStart(2, '0')
}
// الموعد: اليوم والساعة والمدة (قواعد الحجوزات ٣.١ — التعارض بالوقت، دازاي 12-03)
const when = (b: { appointment: string | null; start: string | null; duration: number | null }) =>
  b.appointment ? b.appointment + (b.start ? ' ' + b.start + (b.duration ? '–' + end(b.start, b.duration) : '') : '') : '—'
const EVENT: Record<string, string> = {
  created: 'انسجل', status: 'تغيّرت الحالة', crew: 'تبدّل الكادر', postpone: 'تأجّل', postpone_requested: 'طلب تأجيل (بموافقة)', postpone_rejected: 'انرفض التأجيل',
  lines_added: 'انضافت بنود', line_removed: 'انشال بند', return: 'الرجعة', duplicate_requested: 'طلب «مكرر» (بموافقة)', duplicate_rejected: 'انرفض «مكرر»',
  stage: 'مرحلة', photo: 'صورة بعد الشغل', report: 'تقرير العمل', location: 'موقع الزبون', transfer: 'تحويل للتقنيين', tech_crew: 'التقنيين: يحتاج كادر', tech_visit: 'التقنيين: زيارة تقنية',
}
const PAGE = 100 // نفس حد السيرفر (bookings.List)
const money = (n: number) => n.toLocaleString('en-US') + ' د.ع'
const badge = (s: string) => <span className={'badge ' + (STATUS[s]?.[1] ?? '')}>{STATUS[s]?.[0] ?? s}</span>

export default function Bookings() {
  const s = useSession()
  const [filters, setFilter] = useUrlFilters(['status', 'q'] as const)
  const { status, q } = filters
  const [open, setOpen] = useState<string | null>(() => new URLSearchParams(location.search).get('open'))
  const [creating, setCreating] = useState(false)
  const manage = s.can('bookings.manage')
  const tabs = manage ? [...TABS, LEADS] : TABS
  const [tab, setTab] = useState(() => (manage && new URLSearchParams(location.search).get('leads') ? 'leads' : ''))
  // قبول 12-08: السيرفر يرجّع 100 بالصفحة (offset) — «السابق / اللي بعده» مثل الزبائن، والأقدم ما يضيع ورا البحث
  const [offset, setOffset] = useState(0)
  const list = useLoad(() => (tab ? Promise.resolve([] as Booking[]) : api<Booking[]>('/bookings?status=' + status + '&q=' + encodeURIComponent(q) + '&offset=' + offset)), [status, q, tab, offset])
  return (
    <>
      <div className="bk-tabs" role="tablist" aria-label="قوائم الحجوزات">
        {manage && <button type="button" className="bk-tab" onClick={() => setCreating(true)}><i>+</i>حجز جديد</button>}
        {tabs.map(([k, v]) => (
          <button key={k} type="button" role="tab" aria-selected={tab === k} className={'bk-tab' + (tab === k ? ' on' : '')} onClick={() => setTab(k)}><i>{HEAD[k]?.[0]}</i>{v}</button>
        ))}
      </div>
      <PageHead variant="stage" icon={HEAD[tab]?.[0] ?? false} title={tab ? HEAD[tab]?.[1] ?? '' : 'الحجوزات'} sub={HEAD[tab]?.[2]} />
      {tab === 'leads' && manage ? <Leads onOpen={setOpen} /> : tab ? <FollowList list={tab} onOpen={setOpen} /> : (<>
      <div className="bk-search">
        <input placeholder="بحث برقم الحجز، اسم الزبون، كود الزبون، أو رقم الهاتف.." aria-label="بحث" value={q} onChange={(e) => { setFilter('q', e.target.value); setOffset(0) }} />
        <select aria-label="الحالة" value={status} onChange={(e) => { setFilter('status', e.target.value); setOffset(0) }}>
            <option value="">كل الحالات</option>
            {Object.entries(STATUS).map(([k, [v]]) => <option key={k} value={k}>{v}</option>)}
          </select>
      </div>
      <ErrorBox error={list.error} />
      {!list.data ? <Loading /> : list.data.length === 0 && offset === 0 ? <Empty title="ماكو حجوزات" reason={q || status ? 'ماكو حجز يطابق البحث أو الحالة — امسح الفلتر.' : 'أول حجز يتسجل يطلع هنا.'} /> : (<>
        <div className="table-wrap">
          <table className="table">
            <thead><tr><th>الحجز</th><th>الزبون</th><th>النوع</th><th>الحالة</th><th>الموعد</th><th>الليدر</th><th>المبلغ</th><th /></tr></thead>
            <tbody>{list.data.map((b) => (
              <tr key={b.id} style={{ cursor: 'pointer' }} onClick={() => setOpen(b.id)}>
                <td><code style={{ whiteSpace: 'nowrap' }}>{b.code}</code> {b.urgent && <span className="badge danger">مستعجل</span>}</td>
                <td>{b.customer}<div className="hint" dir="ltr">{b.phone}</div></td>
                <td>{b.kind}</td>
                <td>{badge(b.status)}</td>
                <td style={{ whiteSpace: 'nowrap' }}>{when(b)}</td>
                <td>{b.leader ?? '—'}</td>
                <td style={{ whiteSpace: 'nowrap' }}>{money(b.total)}</td>
                <td><DetailsButton open={open === b.id} onClick={(e) => { e.stopPropagation(); setOpen(b.id) }} /></td>
              </tr>
            ))}</tbody>
          </table>
        </div>
        <div className="row mt-2">
          <span className="hint">{list.data.length ? 'الحجوزات ' + (offset + 1) + '–' + (offset + list.data.length) + ' (الأحدث أول)' : 'ماكو حجوزات بعد هنا'}</span>
          <button className="btn sm" disabled={offset === 0} onClick={() => setOffset(Math.max(0, offset - PAGE))}>السابق</button>
          <button className="btn sm" disabled={list.data.length < PAGE} onClick={() => setOffset(offset + PAGE)}>اللي بعده</button>
        </div>
      </>)}
      </>)}
      {creating && <NewBooking onClose={() => setCreating(false)} onDone={(id) => { setCreating(false); list.reload(); setOpen(id) }} />}
      {open && <Detail id={open} onClose={() => { setOpen(null); list.reload() }} />}
    </>
  )
}

// BOOKINGS ٢.٣ «تغيير البنود بعدين (زيادة جهاز) ينحسب بسعر يوم التغيير» — خدمة وحدة بكل مرة.
function AddLines({ bookingId, onClose }: { bookingId: string; onClose: (saved: boolean) => void }) {
  const svcs = useLoad(() => api<Svc[]>('/services'), [])
  const [svc, setSvc] = useState('')
  const [qty, setQty] = useState<Record<string, number>>({})
  const [busy, setBusy] = useState(false)
  const s = svcs.data?.find((x) => x.id === svc)
  const lines = s ? s.items.filter((it) => (qty[it.code] ?? 0) > 0).map((it) => ({ item: it.code, qty: qty[it.code] })) : []
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try { await post('/bookings/' + bookingId + '/lines', { serviceId: svc, lines }); toast('انضاف — بسعر اليوم'); onClose(true) } catch (er) { toast(errMsg(er), true) } finally { setBusy(false) }
  }
  return (
    <Modal title="إضافة بند للحجز" onClose={() => onClose(false)}>
      <form className="stack" onSubmit={save}>
        <Field label="الخدمة">
          <select className="input" value={svc} onChange={(e) => { setSvc(e.target.value); setQty({}) }}>
            <option value="">— اختار —</option>
            {svcs.data?.map((x) => <option key={x.id} value={x.id}>{x.nameAr}</option>)}
          </select>
        </Field>
        {s && (
          <Field label="الكميات" hint="السعر يتثبت بسعر اليوم">
            <div className="row" style={{ flexWrap: 'wrap' }}>{s.items.filter((it) => it.current).map((it) => (
              <label key={it.code} className="row">{it.nameAr}
                <input className="input" style={{ width: 80 }} type="number" min={0} step="any" value={qty[it.code] ?? 0} onChange={(e) => setQty({ ...qty, [it.code]: Number(e.target.value) })} aria-label={it.nameAr} />
                {it.unitLabel}
              </label>
            ))}</div>
            <QuoteTotal groups={[{ serviceId: svc, lines }]} label="سعر البنود الجديدة اليوم" />
          </Field>
        )}
        <div className="actions"><SaveButton busy={busy} disabled={!svc || lines.length === 0}>إضافة</SaveButton><CancelButton onClick={() => onClose(false)} /></div>
      </form>
    </Modal>
  )
}

function NewBooking({ onClose, onDone, lead }: { onClose: () => void; onDone: (id: string) => void; lead?: Lead }) {
  const kinds = useLoad(() => api<Opt[]>('/settings/lists/booking_kinds'), [])
  const svcs = useLoad(() => api<Svc[]>('/services'), [])
  const [cust, setCust] = useState<Customer | null>(lead?.customerId ? { id: lead.customerId, code: '', name: lead.customerName ?? '', phone: lead.phone } : null)
  const [kind, setKind] = useState('')
  const [urgent, setUrgent] = useState(false)
  const [notes, setNotes] = useState('')
  const [qty, setQty] = useState<Record<string, number>>({}) // serviceId:itemCode → qty
  const [devices, setDevices] = useState(1)
  const [vehicle, setVehicle] = useState('')
  const [busy, setBusy] = useState(false)
  // BOOKINGS ١.٢: العنوان عنوان الزبون، إلا إذا الشغل بمكان ثاني (فرع، بيت ثاني…)
  const [other, setOther] = useState(false)
  const [addr, setAddr] = useState<Address>({ governorateCode: '', districtCode: '', subdistrictCode: '', localityId: '', text: '' })
  const chosen = (svcs.data ?? []).map((s) => ({ s, lines: s.items.filter((it) => (qty[s.id + ':' + it.code] ?? 0) > 0).map((it) => ({ item: it.code, qty: qty[s.id + ':' + it.code] })) })).filter((x) => x.lines.length > 0)
  const needDevices = chosen.some((x) => x.s.requiresDevices)
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!cust) return
    setBusy(true)
    try {
      const r = await post<{ id: string; code: string; existing: boolean; possibleReturns: Ref[] }>(lead ? '/bookings/leads/' + lead.id + '/convert' : '/bookings', {
        customerId: cust.id, kindId: kind, urgent, notes, services: chosen.map((x) => ({ serviceId: x.s.id, lines: x.lines })),
        ...(needDevices ? { deviceCount: devices, vehicleType: vehicle } : {}),
        ...(other ? { address: addr } : {}),
      })
      toast(r.existing ? 'نفس الحجز انسجل قبل دقيقتين: ' + r.code : 'انسجل ' + r.code + (r.possibleReturns.length ? ' — شوف «محتمل رجعة»' : ''))
      onDone(r.id)
    } catch (err) {
      toast(errMsg(err), true)
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal title={lead ? 'تحويل طلب البروشور ' + lead.code : 'حجز جديد'} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        {lead && <div className="card mt-0">من «{lead.partner}»: <b>{lead.name}</b> <span dir="ltr">{lead.phone}</span> · {lead.services.join('، ')} · {lead.governorate}، {lead.address}{lead.notes && <div className="hint">{lead.notes}</div>}
          <div className="hint">اتصل بالزبون، وإذا جديد ضيفه من «الزبائن» باسمه الرباعي، وبعدين اختاره هنا.</div></div>}
        <ErrorBox error={kinds.error ?? svcs.error} />
        {cust ? (
          <>
            <div className="row">الزبون: <b>{cust.name}</b> <span dir="ltr">{cust.phone}</span> <button type="button" className="btn soft sm" onClick={() => setCust(null)}>تغيير</button></div>
            <OpenBookingsWarning customerId={cust.id} />
          </>
        ) : (
          <CustomerPick via="/bookings/customers" initial={lead?.phone} onPick={setCust} />
        )}
        <div className="grid2">
          <Field label="نوع الحجز" hint={kinds.data?.length === 0 ? 'القائمة فاضية — تنضاف من «القوائم المرجعية»' : undefined}>
            <select className="input" value={kind} onChange={(e) => setKind(e.target.value)}>
              <option value="">— اختار —</option>
              {kinds.data?.map((k) => <option key={k.id} value={k.id}>{k.nameAr}</option>)}
            </select>
          </Field>
          <label className="row"><input type="checkbox" checked={urgent} onChange={(e) => setUrgent(e.target.checked)} /> مستعجل</label>
        </div>
        <Field label="الخدمات وكمياتها" hint="السعر يتثبت بسعر اليوم">
          <div className="stack">{svcs.data?.map((s) => (
            <div key={s.id}><b>{s.nameAr}</b>
              <div className="row">{s.items.filter((it) => it.current).map((it) => (
                <label key={it.code} className="row">{it.nameAr}
                  <input className="input" style={{ width: 80 }} type="number" min={0} step="any" value={qty[s.id + ':' + it.code] ?? 0}
                    onChange={(e) => setQty({ ...qty, [s.id + ':' + it.code]: Number(e.target.value) })} aria-label={s.nameAr + ' ' + it.nameAr} />
                  {it.unitLabel}
                </label>
              ))}</div>
            </div>
          ))}</div>
          <QuoteTotal groups={chosen.map((x) => ({ serviceId: x.s.id, lines: x.lines }))} />
        </Field>
        {needDevices && (
          <div className="grid2">
            <Field label="عدد الأجهزة"><input className="input" type="number" min={1} value={devices} onChange={(e) => setDevices(Number(e.target.value))} /></Field>
            <Field label="نوع المركبة"><input className="input" value={vehicle} onChange={(e) => setVehicle(e.target.value)} /></Field>
          </div>
        )}
        <Field label="ملاحظات"><textarea className="input" rows={2} value={notes} onChange={(e) => setNotes(e.target.value)} /></Field>
        <label className="row"><input type="checkbox" checked={other} onChange={(e) => setOther(e.target.checked)} /> الشغل بعنوان غير عنوان الزبون</label>
        {other ? <AddressPicker value={addr} onChange={setAddr} /> : <div className="hint">العنوان: عنوان الزبون.</div>}
        <div className="actions"><SaveButton busy={busy} disabled={!cust || !kind || chosen.length === 0 || (needDevices && vehicle.trim().length < 2) || (other && addr.text.trim().length < 3)}>تسجيل</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function Detail({ id, onClose }: { id: string; onClose: () => void }) {
  const s = useSession()
  const d = useLoad(() => api<Booking>('/bookings/' + id), [id])
  const [planning, setPlanning] = useState<'confirm' | 'crew' | 'postpone' | null>(null)
  const [adding, setAdding] = useState(false)
  const run = async (p: Promise<unknown>, ok: string) => {
    try {
      await p
      toast(ok)
      d.reload()
      return true
    } catch (e) {
      toast(errMsg(e), true)
      return false
    }
  }
  const withReason = async (title: string, path: string, ok: string, extra: object = {}) => {
    const reason = await askInput(title, 'السبب')
    if (reason) run(post('/bookings/' + id + path, { reason, ...extra }), ok)
  }
  const b = d.data
  const manage = s.can('bookings.manage')
  const coord = s.can('bookings.coordinate')
  // المرحّل للمشاريع طلع من دورة الحجز — السيرفر يرفض أي كتابة عليه، فما نبيّن أزرارها
  const open = b && b.holder !== 'projects'
  const live = open && ['new', 'waiting', 'confirmed'].includes(b.status)
  return (
    <Modal title={b ? 'حجز ' + b.code : 'حجز'} onClose={onClose}>
      <ErrorBox error={d.error} />
      {!b ? <Loading /> : (
        <div className="stack">
          <div className="row">{badge(b.status)}{b.holder === 'technicians' && <span className="badge primary">عند التقنيين</span>}{b.holder === 'projects' && <span className="badge primary">مرحّل للمشاريع</span>}{b.urgent && <span className="badge danger">مستعجل</span>}{b.pendingRequest && <span className="badge warn">{b.pendingRequest === 'postpone' ? 'تأجيل' : '«مكرر»'} بانتظار الموافقة</span>}</div>
          <div>
            <b>{b.customer}</b> ({b.customerCode}) <span dir="ltr">{b.phone}</span>
            <div className="hint">{b.kind} · {b.address || 'بلا عنوان'}{b.deviceCount ? ' · ' + b.deviceCount + ' جهاز، ' + b.vehicleType : ''}</div>
            {b.notes && <div className="hint">{b.notes}</div>}
            {b.appointment && <div>📅 {when(b)} ({SHIFT[b.shift ?? '']}) · الكادر: {b.crew?.map((m) => m.name + (m.role === 'leader' ? ' (ليدر)' : '')).join('، ') || '—'}</div>}
            {b.cancelReason && <div className="hint">سبب الإلغاء: {b.cancelReason}</div>}
            {b.returnOf && <div className="hint">رجعة على {b.returnOf}</div>}
            {b.invoiceNo && <div className="hint">الفاتورة: {b.invoiceNo}</div>}
            {b.status === 'closed' && b.resolution === 'phone' && <div className="hint">تسكّر بالتلفون (ما انشغل) — ما ينعاد فتحه؛ إذا يحتاج شغل سجّل حجز جديد</div>}
            {b.status === 'closed' && b.resolution === 'finance' && <div className="hint">تسكّر باعتماد الحسابات (آجل أو مجاني — بلا رقم فاتورة)</div>}
            {b.lat != null ? <a className="hint" href={'https://maps.google.com/?q=' + b.lat + ',' + b.lng} target="_blank" rel="noreferrer">🗺️ موقع الزبون</a> : <span className="hint">بلا موقع على الخريطة</span>}
          </div>
          {manage && open && !b.returnDecided && (b.possibleReturns?.length ?? 0) > 0 && (
            <div className="card is-warn">
              <b>محتمل رجعة</b> — نفس الزبون والخدمة خلال 30 يوم:
              <div className="row">{b.possibleReturns!.map((r) => (
                <button key={r.id} className="btn sm" onClick={() => run(post('/bookings/' + id + '/return', { of: r.id }), 'انسجلت رجعة')}>رجعة على {r.code}</button>
              ))}<button className="btn soft sm" onClick={() => run(post('/bookings/' + id + '/return', {}), 'مو رجعة')}>مو رجعة</button></div>
            </div>
          )}
          <table className="table">
            <thead><tr><th>البند</th><th>الكمية</th><th>المبلغ</th><th /></tr></thead>
            <tbody>{b.lines?.map((l) => (
              <tr key={l.id} className={l.removed ? 'inactive' : ''}>
                <td>{l.service} — {l.name}{l.removed && <div className="hint">منشال: {l.reason}</div>}</td><td>{l.qty}</td><td>{money(l.total)}</td>
                <td>{manage && live && !l.removed && <button className="btn del" onClick={async () => {
                  const reason = await askInput('شيل «' + l.name + '»', 'السبب')
                  if (reason) run(post('/bookings/lines/' + l.id + '/remove', { reason }), 'انشال')
                }}>🗑️ شيل</button>}</td>
              </tr>
            ))}</tbody>
            <tfoot><tr><td colSpan={2}><b>المجموع</b></td><td><b>{money(b.total)}</b></td><td>{manage && live && <button className="btn soft sm" onClick={() => setAdding(true)}>+ بند</button>}</td></tr></tfoot>
          </table>
          {adding && <AddLines bookingId={id} onClose={(saved) => { setAdding(false); if (saved) d.reload() }} />}
          <div className="row">
            {coord && open && (b.status === 'new' || b.status === 'waiting') && <button className="btn primary" onClick={() => setPlanning('confirm')}>تثبيت</button>}
            {coord && open && b.status === 'confirmed' && !b.pendingRequest && <button className="btn" onClick={() => setPlanning('postpone')}>تأجيل</button>}
            {coord && open && b.status === 'confirmed' && <button className="btn" onClick={() => setPlanning('crew')}>تبديل الكادر</button>}
            {manage && open && (b.status === 'new' || b.status === 'confirmed') && <button className="btn" onClick={() => withReason('بانتظار الزبون', '/wait', 'بانتظار الزبون')}>بانتظار الزبون</button>}
            {manage && open && b.status === 'waiting' && <button className="btn" onClick={() => run(post('/bookings/' + id + '/replied', {}), 'رجع')}>الزبون رد</button>}
            {manage && live && !b.pendingRequest && <button className="btn" onClick={async () => {
              const code = await askInput('رقم الحجز الأصلي', 'مثلاً BK-000012', 4)
              if (!code) return
              const found = await api<Booking[]>('/bookings?q=' + encodeURIComponent(code)).catch(() => [] as Booking[])
              const orig = found.find((x) => x.code.toLowerCase() === code.trim().toLowerCase())
              if (!orig) return toast('ما لگيت الحجز ' + code, true)
              withReason('«مكرر» من ' + orig.code, '/duplicate', 'انرفع للموافقة', { original: orig.id })
            }}>مكرر…</button>}
            {manage && live && b.holder === 'bookings' && <button className="btn" onClick={() => withReason('ترحيل ' + b.code + ' للتقنيين', '/transfer', 'انرحّل', { to: 'technicians' })}>ترحيل للتقنيين</button>}
            {manage && live && b.holder === 'bookings' && <button className="btn" onClick={() => withReason('تحويل ' + b.code + ' للمشاريع', '/transfer', 'انحوّل للمشاريع', { to: 'projects' })}>تحويل للمشاريع</button>}
            {b.holder === 'projects' && <span className="badge">↗️ محوّل للمشاريع</span>}
            {manage && live && <button className="btn danger-soft" onClick={() => withReason('إلغاء ' + b.code, '/cancel', 'انلغى')}>✕ إلغاء الحجز</button>}
            {manage && live && <button className="btn" onClick={async () => {
              const v = await askInput('موقع الزبون', 'خط العرض، خط الطول (مثلاً 33.31, 44.36) — من الخريطة', 5)
              const m = v?.match(/(-?\d+(?:\.\d+)?)\s*[,،]\s*(-?\d+(?:\.\d+)?)/)
              if (v && !m) return toast('اكتب الرقمين بينهم فارزة', true)
              if (m) run(post('/bookings/' + id + '/location', { lat: Number(m[1]), lng: Number(m[2]) }), 'انحفظ الموقع')
            }}>📍 الموقع</button>}
            {manage && b.status === 'done' && <button className="btn primary" onClick={async () => {
              const no = await askInput('الورق كامل — ' + b.code, 'رقم الفاتورة', 1)
              if (no) run(post('/bookings/' + id + '/paperwork', { invoiceNo: no }), 'انسكّر')
            }}>الورق كامل</button>}
            {/* المسكّر بالتلفون ما ينعاد فتحه (السيرفر يرفض) — فالزر ما يطلع */}
            {s.can('bookings.reopen') && (b.status === 'done' || (b.status === 'closed' && b.resolution !== 'phone')) && <button className="btn" onClick={() => withReason('إعادة فتح ' + b.code, '/reopen', 'انفتح من جديد')}>إعادة فتح</button>}
          </div>
          {planning && <Plan booking={b} mode={planning} onClose={() => setPlanning(null)} onDone={() => { setPlanning(null); d.reload() }} />}
          {b.field && (b.field.stages.length > 0 || b.status === 'confirmed') && (<><h3>الميدان</h3><FieldView f={b.field} photoBase={'/api/v1/bookings/' + id + '/photos/'} /></>)}
          <h3>قصة الحجز</h3>
          <ul className="stack">{b.events?.map((e, i) => (
            <li key={i}>
              <span className="hint">{fmtDateTime(e.at)}</span> · {EVENT[e.kind] ?? e.kind}
              {e.to && <> ← {STATUS[e.to]?.[0] ?? e.to}</>}
              {e.kind === 'postpone' && <> {String(e.data.from)} ← {String(e.data.to)}</>}
              {e.kind === 'stage' && <> «{({ received: 'استلام', materials: 'المواد', departed: 'انطلاق', arrived: 'وصول', started: 'بدء', finished: 'إنجاز' } as Record<string, string>)[String(e.data.stage)]}»</>}
              {e.reason && <> — {e.reason}</>}
              {e.by && <span className="hint"> ({e.by})</span>}
            </li>
          ))}</ul>
        </div>
      )}
    </Modal>
  )
}

function Plan({ booking, mode, onClose, onDone }: { booking: Booking; mode: 'confirm' | 'crew' | 'postpone'; onClose: () => void; onDone: () => void }) {
  const [date, setDate] = useState(mode === 'confirm' ? today() : booking.appointment ?? today())
  const [start, setStart] = useState(booking.start ?? '09:00')
  const [duration, setDuration] = useState(booking.duration ?? booking.suggestedDuration ?? 60)
  const [leader, setLeader] = useState(booking.crew?.find((m) => m.role === 'leader')?.accountId ?? '')
  const [helpers, setHelpers] = useState<string[]>(booking.crew?.filter((m) => m.role === 'helper').map((m) => m.accountId) ?? [])
  const [reason, setReason] = useState('')
  const raw = useLoad(() => (mode === 'postpone' ? Promise.resolve([] as CrewOpt[]) : api<CrewOpt[]>('/bookings/crew-options?date=' + date + '&start=' + start + '&duration=' + duration + '&booking=' + booking.id)), [date, start, duration, mode, booking.id])
  const mine = new Set(booking.crew?.map((m) => m.accountId))
  const blocked = (o: CrewOpt) => o.onLeave || (!!o.busy && !mine.has(o.id))
  // BOOKINGS ٣.٣: اللي عنده كل مهارات خدمات الحجز يطلع أول بـ⭐ — اقتراح، مو إجبار
  const gaps = (o: CrewOpt) => o.missing?.length ?? 0
  const opts = { ...raw, data: raw.data && [...raw.data].sort((a, b) => Number(blocked(a)) - Number(blocked(b)) || gaps(a) - gaps(b)) }
  const label = (o: CrewOpt) => (o.skillsNeed > 0 && gaps(o) === 0 ? '⭐ ' : '') + o.name + (o.onLeave ? ' — بإجازة' : o.busy && !mine.has(o.id) ? ' — عنده ' + o.busy : gaps(o) > 0 ? ' — ينقصه: ' + o.missing!.join('، ') : '')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      if (mode === 'confirm') await post('/bookings/' + booking.id + '/confirm', { date, start, duration, leader, helpers })
      else if (mode === 'crew') await put('/bookings/' + booking.id + '/crew', { leader, helpers, reason })
      else {
        const r = await post<{ result: string }>('/bookings/' + booking.id + '/postpone', { date, start, duration, reason })
        if (r.result === 'pending') toast('أكثر من 3 أيام — انرفع لرئيس الوحدة')
      }
      toast('انحفظ')
      onDone()
    } catch (err) {
      toast(errMsg(err), true)
    }
  }
  return (
    <form className="card stack" onSubmit={save}>
      <b>{mode === 'confirm' ? 'تثبيت' : mode === 'crew' ? 'تبديل الكادر' : 'تأجيل'}</b>
      {mode !== 'crew' && (
        <div className="grid2">
          <Field label="اليوم" hint={mode === 'postpone' ? 'لحد 3 أيام مباشر، أكثر بموافقة الرئيس' : undefined}><input className="input" type="date" min={today()} value={date} onChange={(e) => setDate(e.target.value)} /></Field>
          <Field label="ساعة البداية"><input className="input" type="time" step={900} value={start} onChange={(e) => setStart(e.target.value)} /></Field>
          <Field label="المدة (دقائق)" hint={'من خدمات الحجز: ' + (booking.suggestedDuration ?? 60) + ' — ينتهي ' + end(start, duration)}>
            <input className="input" type="number" min={15} max={720} step={15} value={duration} onChange={(e) => setDuration(Number(e.target.value))} />
          </Field>
        </div>
      )}
      {mode !== 'postpone' && (
        <>
          <ErrorBox error={opts.error} />
          {(opts.data?.[0]?.skillsNeed ?? 0) > 0 && <div className="hint">⭐ = عنده كل مهارات خدمات الحجز (من «مهارات الفنيين»). اقتراح بس — تكدر تختار غيره.</div>}
          <Field label="الليدر">
            <select className="input" value={leader} onChange={(e) => { setLeader(e.target.value); setHelpers(helpers.filter((h) => h !== e.target.value)) }}>
              <option value="">— اختار —</option>
              {opts.data?.map((o) => <option key={o.id} value={o.id} disabled={blocked(o)}>{label(o)}</option>)}
            </select>
          </Field>
          <Field label="المساعدين">
            <div className="row">{opts.data?.filter((o) => o.id !== leader).map((o) => (
              <label key={o.id} className={'badge' + (blocked(o) ? ' inactive' : '')}>
                <input type="checkbox" disabled={blocked(o)} checked={helpers.includes(o.id)} onChange={(e) => setHelpers(e.target.checked ? [...helpers, o.id] : helpers.filter((h) => h !== o.id))} /> {label(o)}
              </label>
            ))}</div>
          </Field>
        </>
      )}
      {mode !== 'confirm' && <Field label="السبب"><input className="input" value={reason} onChange={(e) => setReason(e.target.value)} /></Field>}
      <div className="actions"><SaveButton disabled={(mode !== 'postpone' && !leader) || (mode !== 'confirm' && reason.trim().length < 3)} /><CancelButton onClick={onClose} /></div>
    </form>
  )
}

function FollowList({ list, onOpen }: { list: string; onOpen: (id: string) => void }) {
  const d = useLoad(() => api<Follow[]>('/bookings/follow/' + list), [list])
  return (
    <>
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.length === 0 ? <Empty icon="👌" title="ماكو شي هنا" reason="كل الحجوزات بهالقائمة متابَعة — ماكو شي يحتاج حركة هسه." /> : (
        <div className="table-wrap">
          <table className="table">
            <thead><tr><th>الحجز</th><th>الزبون</th><th>شنو</th><th>{list === 'sla' ? 'وقت الالتزام' : 'من متى'}</th><th>المسؤول</th>{list === 'waiting' && <th>المحاولات</th>}<th /></tr></thead>
            <tbody>{d.data.map((f) => (
              <tr key={f.id}>
                <td><code style={{ whiteSpace: 'nowrap' }}>{f.code}</code> {badge(f.status)}</td>
                <td>{f.customer}<div className="hint" dir="ltr">{f.phone}</div></td>
                <td>{f.reason}{f.appointment && <div className="hint">📅 {when(f)}</div>}</td>
                <td>{fmtDateTime(f.since)}</td>
                <td>{f.responsible ?? '—'}</td>
                {list === 'waiting' && <td>{f.attempts}</td>}
                <td><DetailsButton onClick={() => onOpen(f.id)} /></td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
    </>
  )
}

function Leads({ onOpen }: { onOpen: (id: string) => void }) {
  const d = useLoad(() => api<Lead[]>('/bookings/leads'), [])
  const [converting, setConverting] = useState<Lead | null>(null)
  const dismiss = async (l: Lead) => {
    const reason = await askInput('رفض ' + l.code, 'السبب (مثلاً: رقم غلط، مو مهتم)')
    if (!reason) return
    try {
      await post('/bookings/leads/' + l.id + '/dismiss', { reason })
      toast('انرفض')
      d.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  return (
    <>
      <div className="hint mb-2">طلبات البروشور توصل باسم وهاتف بس. اتصل، كمّل الزبون، وحوّلها لحجز «جديد» بمصدر «بروشور».</div>
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.length === 0 ? <Empty title="ماكو طلبات مفتوحة" reason="طلبات البروشور توصل من مواقع الشركاء — كل اللي وصل انحوّل أو انرفض." /> : (
        <div className="stack">{d.data.map((l) => (
          <div key={l.id} className="card spread">
            <div>
              <b>{l.code}</b> · {l.name} <a href={'tel:' + l.phone} dir="ltr">{l.phone}</a> {l.customerName && <span className="badge ok">زبون: {l.customerName}</span>}
              <div className="hint">{l.services.join('، ')} · {l.governorate}، {l.address} · {l.partner} · {fmtDateTime(l.createdAt)}</div>
              {l.notes && <div className="hint">{l.notes}</div>}
            </div>
            <div className="row">
              <button className="btn primary sm" onClick={() => setConverting(l)}>تحويل لحجز</button>
              <button className="btn sm danger-soft" onClick={() => dismiss(l)}>✕ رفض</button>
            </div>
          </div>
        ))}</div>
      )}
      {converting && <NewBooking lead={converting} onClose={() => setConverting(null)} onDone={(id) => { setConverting(null); d.reload(); onOpen(id) }} />}
    </>
  )
}
