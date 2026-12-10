import { useEffect, useState } from 'react'
import { api, post, upload, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Field, Loading, Modal, PageHead, Tabs, fmtDate, today } from '../ui/kit'
import { AddButton, ApproveButton, CancelButton, RejectButton, SaveButton } from '../ui/buttons'
import { askConfirm, askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { money } from './Finance'

// اشتراكات الـGPS (`docs/rules/GPS.md` — مسودة، ت٣٣).

type Device = {
  id: string; code: string; customerId: string; customer: string; phone: string; booking: string | null; kind: string; plan: string; planAr: string
  soldBy: string; note: string | null; status: string; statusAr: string; deviceNo: string | null; sim: string | null
  subStart: string | null; subEnd: string | null; daysLeft: number | null; createdAt: string; files: DevFile[]
  install: { installer: string; installerId: string; installedOn: string; cost: number; note: string | null } | null
}
// ١.٢–١.٣ المستمسكات و٢.٢ الفاتورة: ملفات خاصة — تنفتح لمسؤول الـGPS والمالك بس (وكل فتح ينسجل)
type DevFile = { id: string; kind: string; kindAr: string; by: string; at: string }
type Renewal = { id: string; deviceId: string; device: string; customer: string; plan: string; planAr: string; requestedBy: string; note: string | null; status: string; price: number | null; currentEnd: string | null; newEnd: string | null; reason: string | null; createdAt: string }
type Maint = { id: string; device: string; customer: string; phone: string; description: string; status: string; note: string | null; requestedBy: string; createdAt: string; doneAt: string | null }
type Sim = { id: string; number: string; iccid: string | null; operator: string; status: string; device: string | null; customer: string | null; assignedAt: string | null }
type Expired = Device & { daysSince: number; lastOutcome: string | null; calls: number; simStatus: string | null; stage: string; stageAr: string; nextIn: number | null }
type Price = { id: string; plan: string; planAr: string; amount: number; validFrom: string; validTo: string | null; reason: string; current: boolean; upcoming: boolean }

const PLANS: [string, string][] = [['m3', '3 أشهر'], ['m6', '6 أشهر'], ['y1', 'سنوي']]
const SIM_AR: Record<string, [string, string]> = { available: ['متوفرة', 'ok'], in_use: ['مستعملة', ''], needs_burn: ['تحتاج حرق', 'danger'], burned: ['محروقة', 'warn'] }
const REQ_AR: Record<string, [string, string]> = { pending: ['ينتظر', 'warn'], approved: ['انوافق', 'ok'], rejected: ['انرفض', 'danger'], in_progress: ['قيد العمل', 'warn'], done: ['تم', 'ok'] }
const OUTCOMES: [string, string][] = [['will_renew', 'راح يجدد'], ['will_move', 'راح يحرّك'], ['refused', 'ما يريد يجدد'], ['no_answer', 'ما رد']]

const left = (d: Device) => d.daysLeft == null ? '—' : d.daysLeft < 0 ? <span className="badge danger">منتهي من {-d.daysLeft} يوم</span> : d.daysLeft <= 14 ? <span className="badge warn">باقي {d.daysLeft} يوم</span> : <span>باقي {d.daysLeft} يوم</span>

const ID_KINDS: [string, string][] = [['id_front', 'وجه الهوية/بطاقة السكن'], ['id_back', 'ظهرها']]

// زر اختيار صورة بالعربي (بدل «Choose File» الإنگليزي)
function FilePick({ label, file, onPick }: { label: string; file: File | null; onPick: (f: File | null) => void }) {
  return (
    <div className="row">
      <label className="btn soft sm">📷 {label}<input type="file" accept="image/*,application/pdf" capture="environment" hidden onChange={(e) => onPick(e.currentTarget.files?.[0] ?? null)} /></label>
      <span className="hint">{file ? file.name : 'ما مختار'}</span>
    </div>
  )
}

const sendFile = (path: string, kind: string, file: File) => {
  const fd = new FormData()
  fd.append('kind', kind)
  fd.append('file', file)
  return upload(path, fd)
}

// الملفات بالجدول: المسؤول يفتحها، والبايع يشوف إنها انرفعت بس
function DocsCell({ d, open }: { d: Device; open: boolean }) {
  const latest = new Map<string, DevFile>()
  d.files.forEach((f) => { if (!latest.has(f.kind)) latest.set(f.kind, f) })
  const hasID = latest.has('id_front') || latest.has('id_back')
  return (
    <div className="stack" style={{ gap: 2 }}>
      {[...latest.values()].map((f) => open
        ? <a key={f.id} href={'/api/v1/gps/devices/' + d.id + '/files/' + f.id} target="_blank" rel="noreferrer">📎 {f.kindAr}</a>
        : <span key={f.id} className="hint">✓ {f.kindAr}</span>)}
      {!hasID && <span className="badge warn">ماكو مستمسكات</span>}
    </div>
  )
}

function UploadDoc({ d, path, kinds, onClose, onDone }: { d: Device; path: string; kinds: [string, string][]; onClose: () => void; onDone: () => void }) {
  const [kind, setKind] = useState(kinds[0][0])
  const [file, setFile] = useState<File | null>(null)
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!file) return setErr('اختار الصورة')
    try { await sendFile(path, kind, file); toast('انرفعت'); onDone(); onClose() } catch (er) { setErr(errMsg(er)) }
  }
  return (
    <Modal title={'ملف ' + d.code + ' — ' + d.customer} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="شنو الملف"><select className="input" value={kind} onChange={(e) => setKind(e.target.value)}>{kinds.map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <FilePick label="صوّر أو اختار" file={file} onPick={setFile} />
        <p className="hint">الملف خاص: يفتحه مسؤول الـGPS والمالك بس، وكل فتح ينسجل.</p>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton>رفع</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

const items = (tabs: [string, string][]) => tabs.map(([key, label]) => ({ key, label }))

// ═══ «طلبات الـGPS مالتي» — أي موظف بالصلاحية: يسجّل بيع/تجديد/صيانة باسمه ═══
export function MyGps() {
  const d = useLoad(() => api<{ devices: Device[]; renewals: Renewal[]; maintenance: Maint[] }>('/gps/requests/mine'), [])
  const prices = useLoad(() => api<{ list: Price[] }>('/gps/prices'), [])
  const [form, setForm] = useState<'' | 'device' | 'renewal' | 'maintenance'>('')
  const [doc, setDoc] = useState<Device | null>(null)
  const cur = (prices.data?.list ?? []).filter((p) => p.current)
  return (
    <>
      <PageHead title="طلبات الـGPS مالتي" sub="البيع والتجديد والصيانة تنسجل باسمك، ومسؤول الـGPS يكمّلها.">
        <button className="btn" onClick={() => setForm('renewal')}>🔄 تجديد</button>
        <button className="btn" onClick={() => setForm('maintenance')}>🔧 صيانة</button>
        <AddButton onClick={() => setForm('device')}>+ بيع جهاز</AddButton>
      </PageHead>
      {cur.length > 0 && <div className="hint mb-2">الأسعار اليوم: {cur.map((p) => p.planAr + ' ' + money(p.amount)).join(' · ')}</div>}
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : <>
        <h2>الأجهزة اللي بعتها</h2>
        {d.data.devices.length === 0 ? <Empty title="ما بعت أجهزة بعد" reason="«+ بيع جهاز» من فوگ يسجّل البيع باسمك." /> : <DeviceTable list={d.data.devices} docs="seen" actions={(x) => x.status !== 'cancelled' && <button className="btn sm soft" onClick={() => setDoc(x)}>📎 المستمسك</button>} />}
        <h2>طلبات التجديد</h2>
        {d.data.renewals.length === 0 ? <Empty title="ماكو طلبات تجديد" reason="«🔄 تجديد» من فوگ لزبون اشتراكه گرب يخلص." /> : <RenewalTable list={d.data.renewals} />}
        <h2>طلبات الصيانة</h2>
        {d.data.maintenance.length === 0 ? <Empty title="ماكو طلبات صيانة" reason="«🔧 صيانة» من فوگ إذا جهاز زبون بيه مشكلة." /> : <MaintTable list={d.data.maintenance} />}
      </>}
      {form === 'device' && <DeviceForm onClose={() => setForm('')} onDone={d.reload} />}
      {doc && <UploadDoc d={doc} path={'/gps/requests/devices/' + doc.id + '/files'} kinds={ID_KINDS} onClose={() => setDoc(null)} onDone={d.reload} />}
      {(form === 'renewal' || form === 'maintenance') && <OnDeviceForm kind={form} onClose={() => setForm('')} onDone={d.reload} />}
    </>
  )
}

function DeviceForm({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const [q, setQ] = useState('')
  const [found, setFound] = useState<{ id: string; label: string }[]>([])
  const [cust, setCust] = useState<{ id: string; label: string } | null>(null)
  const [f, setF] = useState({ kind: 'device_sim', plan: 'y1', bookingCode: '', note: '' })
  const [front, setFront] = useState<File | null>(null)
  const [back, setBack] = useState<File | null>(null)
  const [err, setErr] = useState('')
  useEffect(() => {
    if (q.trim().length < 3) return
    const t = setTimeout(() => api<{ id: string; label: string }[]>('/me/complaints/customers?q=' + encodeURIComponent(q)).then(setFound).catch(() => setFound([])), 300)
    return () => clearTimeout(t)
  }, [q])
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!cust) return setErr('اختار الزبون (إذا جديد سجّله بالزبائن أول)')
    try {
      const r = await post<{ id: string }>('/gps/requests/devices', { customerId: cust.id, ...f })
      let failed = ''
      for (const [kind, file] of [['id_front', front], ['id_back', back]] as [string, File | null][]) {
        if (file) await sendFile('/gps/requests/devices/' + r.id + '/files', kind, file).catch((er) => { failed = errMsg(er) })
      }
      toast(failed ? 'انسجل الطلب، بس صورة المستمسك ما انرفعت: ' + failed + ' — ارفعها من «📎 المستمسك»' : 'انسجل — وصل لمسؤول الـGPS', !!failed)
      onDone()
      onClose()
    } catch (er) { setErr(errMsg(er)) }
  }
  return (
    <Modal title="بيع جهاز GPS" onClose={onClose}>
      <form className="stack" onSubmit={save}>
        {cust ? <div className="row"><b>{cust.label}</b><button type="button" className="btn soft sm" onClick={() => setCust(null)}>تغيير</button></div> : (
          <Field label="الزبون" hint="ابحث بالاسم أو الكود أو الهاتف">
            <input className="input" value={q} onChange={(e) => setQ(e.target.value)} autoFocus />
            {q.trim().length >= 3 && found.map((o) => <button key={o.id} type="button" className="btn soft sm" onClick={() => setCust(o)}>{o.label}</button>)}
          </Field>
        )}
        <div className="grid2">
          <Field label="الشراء"><select className="input" value={f.kind} onChange={(e) => setF({ ...f, kind: e.target.value })}><option value="device_sim">جهاز ويا شريحة</option><option value="device_only">جهاز بس</option></select></Field>
          <Field label="الاشتراك"><select className="input" value={f.plan} onChange={(e) => setF({ ...f, plan: e.target.value })}>{PLANS.map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        </div>
        <Field label="صور الهوية أو بطاقة السكن" hint="وجه وظهر — ملف خاص يشوفه مسؤول الـGPS والمالك بس">
          <FilePick label="الوجه" file={front} onPick={setFront} />
          <FilePick label="الظهر" file={back} onPick={setBack} />
        </Field>
        <Field label="رقم حجز التنصيب (اختياري)"><input className="input" dir="ltr" value={f.bookingCode} onChange={(e) => setF({ ...f, bookingCode: e.target.value })} /></Field>
        <Field label="ملاحظة (اختياري)"><textarea className="input" rows={2} value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} /></Field>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton>تسجيل</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function OnDeviceForm({ kind, onClose, onDone }: { kind: 'renewal' | 'maintenance'; onClose: () => void; onDone: () => void }) {
  const [q, setQ] = useState('')
  const [found, setFound] = useState<Device[]>([])
  const [dev, setDev] = useState<Device | null>(null)
  const [plan, setPlan] = useState('y1')
  const [text, setText] = useState('')
  const [err, setErr] = useState('')
  useEffect(() => {
    if (q.trim().length !== 11) return
    const t = setTimeout(() => api<{ list: Device[] }>('/gps/requests/lookup?q=' + encodeURIComponent(q.trim())).then((r) => setFound(r.list)).catch(() => setFound([])), 300)
    return () => clearTimeout(t)
  }, [q])
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!dev) return setErr('اختار الجهاز')
    try {
      if (kind === 'renewal') await post('/gps/requests/renewals', { deviceId: dev.id, plan, note: text })
      else await post('/gps/requests/maintenance', { deviceId: dev.id, description: text })
      toast('انسجل — وصل لمسؤول الـGPS')
      onDone()
      onClose()
    } catch (er) { setErr(errMsg(er)) }
  }
  return (
    <Modal title={kind === 'renewal' ? 'تجديد اشتراك' : 'صيانة جهاز'} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        {dev ? <div className="row"><b>{dev.code} — {dev.customer}</b> <span className="hint">ينتهي {fmtDate(dev.subEnd)}</span><button type="button" className="btn soft sm" onClick={() => setDev(null)}>تغيير</button></div> : (
          <Field label="الجهاز" hint="هاتف الزبون بالضبط (07xxxxxxxxx)">
            <input className="input" dir="ltr" value={q} onChange={(e) => setQ(e.target.value)} autoFocus />
            {found.map((o) => <button key={o.id} type="button" className="btn soft sm" onClick={() => setDev(o)}>{o.code} — {o.customer} ({o.planAr})</button>)}
          </Field>
        )}
        {kind === 'renewal' && <Field label="الاشتراك"><select className="input" value={plan} onChange={(e) => setPlan(e.target.value)}>{PLANS.map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>}
        <Field label={kind === 'renewal' ? 'ملاحظة (اختياري)' : 'شنو المشكلة'}><textarea className="input" rows={3} value={text} onChange={(e) => setText(e.target.value)} /></Field>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton>تسجيل</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function DeviceTable({ list, actions, docs }: { list: Device[]; actions?: (d: Device) => React.ReactNode; docs?: 'open' | 'seen' }) {
  return (
    <div className="table-wrap"><table className="table">
      <thead><tr><th>الجهاز</th><th>الزبون</th><th>الاشتراك</th><th>الحالة</th><th>رقم الجهاز / الشريحة</th><th>ينتهي</th><th>البايع</th>{docs && <th>المستمسكات والفاتورة</th>}{actions && <th></th>}</tr></thead>
      <tbody>{list.map((d) => (
        <tr key={d.id}>
          <td><code>{d.code}</code>{d.booking && <div className="hint">{d.booking}</div>}</td>
          <td>{d.customer}<div className="hint" dir="ltr">{d.phone}</div></td>
          <td>{d.planAr}<div className="hint">{d.kind === 'device_sim' ? 'ويا شريحة' : 'جهاز بس'}</div></td>
          <td><span className={'badge ' + (d.status === 'delivered' ? 'ok' : d.status === 'cancelled' ? 'danger' : 'warn')}>{d.statusAr}</span></td>
          <td dir="ltr">{d.deviceNo ?? '—'}{d.sim && <div className="hint">{d.sim}</div>}</td>
          <td>{d.subEnd ? <>{fmtDate(d.subEnd)}<div>{left(d)}</div></> : '—'}</td>
          <td>{d.soldBy}</td>
          {docs && <td><DocsCell d={d} open={docs === 'open'} /></td>}
          {actions && <td>{actions(d)}</td>}
        </tr>
      ))}</tbody>
    </table></div>
  )
}

function RenewalTable({ list, actions }: { list: Renewal[]; actions?: (r: Renewal) => React.ReactNode }) {
  return (
    <div className="table-wrap"><table className="table">
      <thead><tr><th>الجهاز</th><th>الزبون</th><th>الاشتراك</th><th>منو طلب</th><th>الحالة</th><th>ينتهي هسه</th><th>بعد التجديد</th><th>السعر</th>{actions && <th></th>}</tr></thead>
      <tbody>{list.map((r) => (
        <tr key={r.id}>
          <td><code>{r.device}</code></td><td>{r.customer}</td><td>{r.planAr}</td><td>{r.requestedBy}{r.note && <div className="hint">{r.note}</div>}</td>
          <td><span className={'badge ' + REQ_AR[r.status][1]}>{REQ_AR[r.status][0]}</span>{r.reason && <div className="hint">{r.reason}</div>}</td>
          <td>{fmtDate(r.currentEnd)}</td><td>{fmtDate(r.newEnd)}</td><td>{money(r.price)}</td>
          {actions && <td>{actions(r)}</td>}
        </tr>
      ))}</tbody>
    </table></div>
  )
}

function MaintTable({ list, actions }: { list: Maint[]; actions?: (m: Maint) => React.ReactNode }) {
  return (
    <div className="table-wrap"><table className="table">
      <thead><tr><th>الجهاز</th><th>الزبون</th><th>المشكلة</th><th>منو طلب</th><th>الحالة</th><th>انسجلت</th>{actions && <th></th>}</tr></thead>
      <tbody>{list.map((m) => (
        <tr key={m.id}>
          <td><code>{m.device}</code></td><td>{m.customer}<div className="hint" dir="ltr">{m.phone}</div></td><td>{m.description}{m.note && <div className="hint">↩ {m.note}</div>}</td>
          <td>{m.requestedBy}</td><td><span className={'badge ' + REQ_AR[m.status][1]}>{REQ_AR[m.status][0]}</span></td><td>{fmtDate(m.createdAt)}</td>
          {actions && <td>{actions(m)}</td>}
        </tr>
      ))}</tbody>
    </table></div>
  )
}

// ═══ «الـGPS» — مسؤول الـGPS (gps.manage) ═══
export default function Gps() {
  const qs = new URLSearchParams(location.search)
  const [tab, setTab] = useState(qs.get('tab') ?? 'open')
  return (
    <>
      <PageHead title="الـGPS" sub="كمّل الأجهزة (فحص ← تفعيل ← تسليم)، وافق التجديد، ودير الشرائح والصيانة." />
      <Tabs label="الـGPS" value={tab} onChange={setTab} items={items([['open', 'طلبات الأجهزة'], ['active', 'الشغّالة'], ['expired', 'المنتهية'], ['renewals', 'التجديد'], ['sims', 'الشرائح'], ['maintenance', 'الصيانة']])} />
      {(tab === 'open' || tab === 'active' || tab === 'expired') && <DevicesTab key={tab} which={tab} />}
      {tab === 'renewals' && <RenewalsTab />}
      {tab === 'sims' && <SimsTab />}
      {tab === 'maintenance' && <MaintTab />}
    </>
  )
}

function DevicesTab({ which }: { which: string }) {
  const [q, setQ] = useState('')
  const d = useLoad(() => api<{ list: Device[] }>('/gps/devices?list=' + which + '&q=' + encodeURIComponent(q)), [which, q])
  const [act, setAct] = useState<Device | null>(null)
  const [doc, setDoc] = useState<Device | null>(null)
  const [inst, setInst] = useState<Device | null>(null)
  const cancel = async (x: Device) => {
    const reason = await askInput('إلغاء ' + x.code, 'السبب')
    if (!reason) return
    try { await post('/gps/devices/' + x.id + '/cancel', { reason }); toast('انلغى'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  const next: Record<string, [string, string]> = { new: ['checked', 'انفحص'], checked: ['activated', 'تفعيل'], activated: ['delivered', 'انسلّم'] }
  return (
    <>
      <div className="filters">
        <label className="field search"><span>بحث</span><input className="input" placeholder="🔍 اسم، هاتف، كود، رقم جهاز" value={q} onChange={(e) => setQ(e.target.value)} /></label>
      </div>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.length === 0 ? <Empty title="ماكو أجهزة" reason={q ? 'ماكو جهاز يطابق البحث — امسحه وجرّب.' : which === 'open' ? 'كل طلبات البيع خلصت — الجديد يوصل هنا من «طلبات الـGPS مالتي».' : which === 'active' ? 'ماكو جهاز اشتراكه شغّال هسه.' : 'ماكو اشتراك منتهي.'} /> :
        <DeviceTable list={d.data.list} docs="open" actions={(x) => <div className="row">
          {which === 'open' && next[x.status] && <button className="btn sm primary" onClick={() => setAct(x)}>{next[x.status][1]}</button>}
          {x.status !== 'cancelled' && <button className="btn sm soft" onClick={() => setDoc(x)}>📎 ملف</button>}
          {(x.status === 'activated' || x.status === 'delivered') && <button className="btn sm soft" title={x.install ? `${x.install.installer} · ${fmtDate(x.install.installedOn)}` : 'منو شدّه وشكد كلّف'} onClick={() => setInst(x)}>🔧 {x.install ? 'الشد: ' + money(x.install.cost) : 'سجّل الشد'}</button>}
          {which === 'open' && <RejectButton sm onClick={() => cancel(x)}>✕ إلغاء الطلب</RejectButton>}
        </div>} />}
      {inst && <InstallForm d={inst} onClose={() => setInst(null)} onDone={d.reload} />}
      {act && <AdvanceForm d={act} to={next[act.status][0]} onClose={() => setAct(null)} onDone={d.reload} />}
      {doc && <UploadDoc d={doc} path={'/gps/devices/' + doc.id + '/files'} kinds={doc.status === 'new' ? ID_KINDS : [...ID_KINDS, ['invoice', 'صورة الفاتورة']]} onClose={() => setDoc(null)} onDone={d.reload} />}
    </>
  )
}

function AdvanceForm({ d, to, onClose, onDone }: { d: Device; to: string; onClose: () => void; onDone: () => void }) {
  const sims = useLoad(() => to === 'activated' && d.kind === 'device_sim' ? api<{ list: Sim[] }>('/gps/sims?status=available') : Promise.resolve({ list: [] as Sim[] }), [])
  const [deviceNo, setNo] = useState('')
  const [simId, setSim] = useState('')
  const [invoice, setInvoice] = useState<File | null>(null)
  const [err, setErr] = useState('')
  const hasInvoice = d.files.some((f) => f.kind === 'invoice')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      // ٢.٢ صورة الفاتورة ويا التفعيل/التسليم — ترتفع قبل الخطوة
      if (invoice) await sendFile('/gps/devices/' + d.id + '/files', 'invoice', invoice)
      await post('/gps/devices/' + d.id + '/advance', { to, deviceNo, simId }); toast('تمام'); onDone(); onClose()
    } catch (er) { setErr(errMsg(er)) }
  }
  return (
    <Modal title={d.code + ' — ' + d.customer} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        {to === 'checked' && <p>الجهاز انفحص وصالح؟</p>}
        {to === 'delivered' && <p>الجهاز انسلّم للزبون؟ الاشتراك ({d.planAr}) يبدي من اليوم.</p>}
        {to === 'activated' && <>
          <Field label="رقم الجهاز (IMEI)"><input className="input" dir="ltr" value={deviceNo} onChange={(e) => setNo(e.target.value)} autoFocus /></Field>
          {d.kind === 'device_sim' && <Field label="الشريحة" hint="المتوفرة بس"><select className="input" value={simId} onChange={(e) => setSim(e.target.value)}>
            <option value="">—</option>{sims.data?.list.map((s) => <option key={s.id} value={s.id}>{s.number} ({s.operator})</option>)}
          </select></Field>}
        </>}
        {to !== 'checked' && <Field label="صورة الفاتورة" hint={hasInvoice ? 'الفاتورة مرفوعة — الجديدة تنضاف فوگها' : 'ويا التفعيل أو التسليم'}><FilePick label="صوّر الفاتورة" file={invoice} onPick={setInvoice} /></Field>}
        <ErrorBox error={err} />
        <div className="actions"><SaveButton>تأكيد</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function RenewalsTab() {
  const [status, setStatus] = useState('pending')
  const d = useLoad(() => api<{ list: Renewal[] }>('/gps/renewals?status=' + status), [status])
  const decide = async (r: Renewal, approve: boolean) => {
    let reason = ''
    if (approve) {
      if (!(await askConfirm('توافق تجديد ' + r.device + ' (' + r.planAr + ')؟ السعر ينثبت بسعر اليوم.'))) return
    } else {
      const v = await askInput('رفض تجديد ' + r.device, 'السبب')
      if (!v) return
      reason = v
    }
    try { await post('/gps/renewals/' + r.id + '/decide', { approve, reason }); toast('تمام'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <>
      <Tabs label="حالة التجديد" value={status} onChange={setStatus} items={items([['pending', 'ينتظر'], ['approved', 'انوافق'], ['rejected', 'انرفض']])} />
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.length === 0 ? <Empty title="ماكو طلبات تجديد" reason={status === 'pending' ? 'كل الطلبات انحسمت — الجديد يوصل من الموظفين.' : 'ماكو طلبات بهالحالة.'} /> :
        <RenewalTable list={d.data.list} actions={status !== 'pending' ? undefined : (r) => <div className="row">
          <ApproveButton sm onClick={() => decide(r, true)} />
          <RejectButton sm onClick={() => decide(r, false)} />
        </div>} />}
    </>
  )
}

function SimsTab() {
  const [status, setStatus] = useState('')
  const d = useLoad(() => api<{ list: Sim[] }>('/gps/sims?status=' + status), [status])
  const [add, setAdd] = useState(false)
  const act = async (s: Sim, what: 'burn' | 'release') => {
    let body = {}
    if (what === 'burn') {
      if (!(await askConfirm('تحرق الشريحة ' + s.number + '؟ ما ترجع بعدها.', { danger: true }))) return
    } else {
      const reason = await askInput('إرجاع ' + s.number + ' متوفرة', 'السبب')
      if (!reason) return
      body = { reason }
    }
    try { await post('/gps/sims/' + s.id + '/' + what, body); toast('تمام'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <>
      <div className="spread">
        <Tabs label="حالة الشريحة" value={status} onChange={setStatus} items={items([['', 'الكل'], ['available', 'متوفرة'], ['in_use', 'مستعملة'], ['needs_burn', 'تحتاج حرق'], ['burned', 'محروقة']])} />
        <AddButton what="شريحة" className="mb-4" onClick={() => setAdd(true)} />
      </div>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.length === 0 ? <Empty title="ماكو شرائح" reason={status ? 'ماكو شريحة بهالحالة.' : '«+ إضافة شريحة» يسجّل الشرائح اللي عندك.'} /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>الرقم</th><th>الشبكة</th><th>الحالة</th><th>الجهاز</th><th>الزبون</th><th></th></tr></thead>
          <tbody>{d.data.list.map((s) => (
            <tr key={s.id}>
              <td dir="ltr">{s.number}{s.iccid && <div className="hint">{s.iccid}</div>}</td><td>{s.operator}</td>
              <td><span className={'badge ' + SIM_AR[s.status][1]}>{SIM_AR[s.status][0]}</span></td><td>{s.device ?? '—'}</td><td>{s.customer ?? '—'}</td>
              <td className="row">
                {s.status === 'needs_burn' && <button className="btn del" onClick={() => act(s, 'burn')}>🔥 حرق</button>}
                {(s.status === 'in_use' || s.status === 'needs_burn') && <button className="btn soft sm" onClick={() => act(s, 'release')}>↩ إرجاع متوفرة</button>}
              </td>
            </tr>
          ))}</tbody>
        </table></div>
      )}
      {add && <SimForm onClose={() => setAdd(false)} onDone={d.reload} />}
    </>
  )
}

function SimForm({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ number: '', iccid: '', operator: 'zain' })
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try { await post('/gps/sims', f); toast('انضافت'); onDone(); onClose() } catch (er) { setErr(errMsg(er)) }
  }
  return (
    <Modal title="شريحة جديدة" onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="الرقم" hint="07xxxxxxxxx"><input className="input" dir="ltr" value={f.number} onChange={(e) => setF({ ...f, number: e.target.value })} autoFocus /></Field>
        <Field label="ICCID (اختياري)"><input className="input" dir="ltr" value={f.iccid} onChange={(e) => setF({ ...f, iccid: e.target.value })} /></Field>
        <Field label="الشبكة"><select className="input" value={f.operator} onChange={(e) => setF({ ...f, operator: e.target.value })}>
          <option value="zain">زين</option><option value="asiacell">آسيا</option><option value="korek">كورك</option><option value="other">غيرها</option>
        </select></Field>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton>إضافة</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function MaintTab() {
  const [all, setAll] = useState(false)
  const d = useLoad(() => api<{ list: Maint[] }>('/gps/maintenance?list=' + (all ? 'all' : 'open')), [all])
  const set = async (m: Maint, status: string) => {
    let note = ''
    if (status === 'done') {
      const v = await askInput('تمت صيانة ' + m.device, 'شنو انسوّى')
      if (!v) return
      note = v
    }
    try { await post('/gps/maintenance/' + m.id, { status, note }); toast('تمام'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <>
      <label className="row mb-3"><input type="checkbox" checked={all} onChange={(e) => setAll(e.target.checked)} /> ويا المنجزة</label>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.length === 0 ? <Empty title="ماكو صيانة مفتوحة" reason={all ? 'ما انطلبت صيانة بعد.' : 'كل طلبات الصيانة خلصت — «ويا المنجزة» يطلعهن.'} /> :
        <MaintTable list={d.data.list} actions={(m) => m.status === 'done' ? null : <div className="row">
          {m.status === 'pending' && <button className="btn soft sm" onClick={() => set(m, 'in_progress')}>🔧 قيد العمل</button>}
          {m.status === 'in_progress' && <ApproveButton sm onClick={() => set(m, 'done')}>✓ تم</ApproveButton>}
        </div>} />}
    </>
  )
}

// ═══ «متابعة الـGPS المنتهي» — الجودة (gps.followup) ═══
export function GpsFollowup() {
  const [stage, setStage] = useState('')
  const d = useLoad(() => api<{ list: Expired[] }>('/gps/followup?stage=' + stage), [stage])
  const [call, setCall] = useState<Expired | null>(null)
  return (
    <>
      <PageHead title="متابعة الـGPS المنتهي" sub="بعد 40 يوم من الانتهاء اتصل بالزبون وسجّل النتيجة. «ما يريد» ← بعد 40 يوم ثانية الشريحة تنحرق." />
      <Tabs label="المرحلة" value={stage} onChange={setStage} items={items([['', 'غير المحسوم'], ['call_due', 'مستحق الاتصال'], ['waiting', 'بانتظار المهلة'], ['burn_due', 'تحتاج حرق'], ['grace', 'بالسماح'], ['all', 'الكل']])} />
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.length === 0 ? <Empty title="ماكو اشتراكات بهالمرحلة" reason="الاشتراك المنتهي يوصل هنا لحاله — جرّب تبويب ثاني." /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>الجهاز</th><th>الزبون</th><th>انتهى</th><th>المرحلة</th><th>آخر اتصال</th><th></th></tr></thead>
          <tbody>{d.data.list.map((x) => (
            <tr key={x.id}>
              <td><code>{x.code}</code><div className="hint">{x.planAr}{x.sim && ' · ' + x.sim}</div></td>
              <td>{x.customer}<div dir="ltr"><a href={'tel:' + x.phone}>{x.phone}</a></div></td>
              <td>{fmtDate(x.subEnd)}<div className="hint">من {x.daysSince} يوم</div></td>
              <td><span className={'badge ' + (x.stage === 'call_due' || x.stage === 'burn_due' ? 'danger' : x.stage === 'resolved' ? 'ok' : 'warn')}>{x.stageAr}</span>{x.nextIn != null && <div className="hint">الخطوة الجاية بعد {x.nextIn} يوم</div>}</td>
              <td>{x.lastOutcome ? OUTCOMES.find(([k]) => k === x.lastOutcome)?.[1] : '—'}{x.calls > 0 && <div className="hint">{x.calls} اتصال</div>}</td>
              <td>{(x.stage === 'call_due' || x.stage === 'waiting') && <button className="btn sm primary" onClick={() => setCall(x)}>سجّل اتصال</button>}</td>
            </tr>
          ))}</tbody>
        </table></div>
      )}
      {call && <CallForm x={call} onClose={() => setCall(null)} onDone={d.reload} />}
    </>
  )
}

function CallForm({ x, onClose, onDone }: { x: Expired; onClose: () => void; onDone: () => void }) {
  const [outcome, setOutcome] = useState('')
  const [note, setNote] = useState('')
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try { await post('/gps/followup/' + x.id, { outcome, note }); toast('انسجل'); onDone(); onClose() } catch (er) { setErr(errMsg(er)) }
  }
  return (
    <Modal title={'اتصال — ' + x.customer} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Tabs label="النتيجة" value={outcome} onChange={setOutcome} items={items(OUTCOMES)} />
        <Field label="ملاحظة (اختياري)"><textarea className="input" rows={2} value={note} onChange={(e) => setNote(e.target.value)} /></Field>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton disabled={!outcome}>تسجيل</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

// ═══ «أسعار الـGPS» — بتاريخ سريان (gps.prices) ═══
export function GpsPrices() {
  const d = useLoad(() => api<{ list: Price[] }>('/gps/prices/all'), [])
  const [f, setF] = useState({ plan: 'y1', amount: '', validFrom: today(), reason: '' })
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    setErr('')
    try { await post('/gps/prices', { ...f, amount: Number(f.amount) }); toast('انحفظ'); d.reload(); setF({ ...f, amount: '', reason: '' }) } catch (er) { setErr(errMsg(er)) }
  }
  return (
    <>
      <PageHead title="أسعار اشتراك الـGPS" sub="السعر الجديد يبدي من تاريخ (اليوم أو بعده) ويسكّر القديم. التجديد ياخذ سعر يوم الموافقة وينثبت عليه." />
      <form className="card stack mb-4" onSubmit={save}>
        <div className="grid2">
          <Field label="الاشتراك"><select className="input" value={f.plan} onChange={(e) => setF({ ...f, plan: e.target.value })}>{PLANS.map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
          <Field label="السعر (د.ع)"><input className="input" type="number" min={1} value={f.amount} onChange={(e) => setF({ ...f, amount: e.target.value })} /></Field>
          <Field label="من تاريخ"><input className="input" type="date" value={f.validFrom} onChange={(e) => setF({ ...f, validFrom: e.target.value })} /></Field>
          <Field label="السبب"><input className="input" value={f.reason} onChange={(e) => setF({ ...f, reason: e.target.value })} /></Field>
        </div>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton>حفظ السعر</SaveButton></div>
      </form>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.length === 0 ? <Empty title="ما محدد أسعار بعد" reason="التجديد ما ينوافق بلا سعر — حدّد السعر من فوگ." /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>الاشتراك</th><th>السعر</th><th>من</th><th>لحد</th><th>السبب</th></tr></thead>
          <tbody>{d.data.list.map((p) => <tr key={p.id}><td>{p.planAr}</td><td>{money(p.amount)}</td><td>{fmtDate(p.validFrom)}</td><td>{p.current ? <span className="badge ok">ساري هسه</span> : p.upcoming ? <span className="badge warn">يبدي {fmtDate(p.validFrom)}</span> : fmtDate(p.validTo)}</td><td className="hint">{p.reason}</td></tr>)}</tbody>
        </table></div>
      )}
    </>
  )
}

// تكاليف الشد (نقل من القديم 12-10): منو شدّ الجهاز، بيا يوم، وشكد كلّف — يتصحح بالتدقيق
function InstallForm({ d, onClose, onDone }: { d: Device; onClose: () => void; onDone: () => void }) {
  const people = useLoad(() => api<{ list: { id: string; name: string }[] }>('/gps/installers'), [])
  const [f, setF] = useState({ installerId: d.install?.installerId ?? '', installedOn: d.install?.installedOn.slice(0, 10) ?? today(), cost: d.install ? String(d.install.cost) : '', note: d.install?.note ?? '' })
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/gps/devices/' + d.id + '/install', { ...f, cost: Number(f.cost) })
      toast('انسجل الشد'); onDone(); onClose()
    } catch (er) { setErr(errMsg(er)) }
  }
  return (
    <Modal title={'🔧 الشد — ' + d.code + ' · ' + d.customer} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="منو شدّ الجهاز"><select className="input" value={f.installerId} onChange={(e) => setF({ ...f, installerId: e.target.value })} autoFocus>
          <option value="">—</option>{people.data?.list.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}</select></Field>
        <Field label="يوم الشد"><input className="input" type="date" max={today()} value={f.installedOn} onChange={(e) => setF({ ...f, installedOn: e.target.value })} /></Field>
        <Field label="كلفة الشد (دينار)"><input className="input" type="number" min={0} value={f.cost} onChange={(e) => setF({ ...f, cost: e.target.value })} /></Field>
        <Field label="ملاحظة (اختياري)"><input className="input" value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} /></Field>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton>{d.install ? 'صحّح' : 'سجّل'}</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}
