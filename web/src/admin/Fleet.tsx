import { useState } from 'react'
import { api, post, put, upload, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { useSession } from '../lib/session'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, Tabs, fmtDate, fmtDateTime } from '../ui/kit'
import { AddButton, CancelButton, EditButton, RejectButton, SaveButton, WarnButton } from '../ui/buttons'
import { askInput, askNumber } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { money } from './Finance'
import { IncidentCards, IncidentForm, IncidentsTab, PartsTab, RateTripForm, ReservationCards, ReservationsTab, ReserveForm, type Incident, type Reservation } from './FleetB'

// سيارات الشركة (`docs/rules/FLEET.md` — مسودة، ت٣٤).

type Alert = { level: string; what: string }
type Vehicle = { id: string; name: string; plate: string; model: string | null; year: number | null; fuel: string | null; odometer: number; active: boolean; onTrip: string | null; ratedToday: number | null; alerts: Alert[] | null; maintenanceOverdue: boolean; replaceSuggestion?: string | null }
type Trip = { id: string; code: string; vehicleId: string; vehicle: string; plate: string; driver: string; purpose: string; destination: string; startKm: number; endKm: number | null; distance: number | null; status: string; override: string | null; startedAt: string; endedAt: string | null; driverId: string; reservation: string | null; rating: number | null }
type Log = { id: string; vehicle: string; kind: string; kindAr: string; cost: number; odometer: number | null; liters: number | null; station: string | null; receiptNo: string | null; hasReceipt: boolean; nextOn: string | null; nextKm: number | null; note: string | null; anomaly: boolean; by: string; at: string; voidReason: string | null }
type Item = { code: string; label: string; weight: number }
type Rating = { vehicleId: string; vehicle: string; plate: string; scores: Record<string, number>; score: number | null; fault: string | null; by: string | null }

const km = (n: number | null | undefined) => (n == null ? '—' : n.toLocaleString('en-US') + ' كم')

const tabItems = (tabs: [string, string][]) => tabs.map(([k, v]) => ({ key: k, label: v }))

function TripTable({ list, onEnd, onCancel, onRate }: { list: Trip[]; onEnd?: (t: Trip) => void; onCancel?: (t: Trip) => void; onRate?: (t: Trip) => void }) {
  return (
    <div className="table-wrap"><table className="table">
      <thead><tr><th>المشوار</th><th>السيارة</th><th>السوّاق</th><th>الغرض والوجهة</th><th>العداد</th><th>المسافة</th><th>البداية</th>{onEnd && <th></th>}</tr></thead>
      <tbody>{list.map((t) => (
        <tr key={t.id}>
          <td><code>{t.code}</code>{t.override && <div className="badge warn" title={t.override}>بدأ رغم الصيانة</div>}{t.reservation ? <div className="badge ok">📅 {t.reservation}</div> : <div className="badge">بلا حجز</div>}</td>
          <td>{t.vehicle}<div className="hint">{t.plate}</div></td><td>{t.driver}</td>
          <td>{t.purpose}<div className="hint">{t.destination}</div></td>
          <td dir="ltr">{t.startKm}{t.endKm != null && ' → ' + t.endKm}</td>
          <td>{t.status === 'cancelled' ? <span className="badge">ملغي</span> : t.distance != null ? km(t.distance) : <span className="badge warn">مفتوح</span>}</td>
          <td>{fmtDateTime(t.startedAt)}</td>
          {onEnd && <td className="row">{t.status === 'open' && <button className="btn sm primary" onClick={() => onEnd(t)}>إنهاء</button>}
            {t.status === 'open' && onCancel && <RejectButton sm onClick={() => onCancel(t)}>✕ إلغاء المشوار</RejectButton>}
            {t.status === 'done' && (t.rating != null ? <Badge tone="primary">★ {t.rating.toFixed(1)}</Badge> : onRate && <button className="btn soft sm" onClick={() => onRate(t)}>★ تقييم</button>)}</td>}
        </tr>
      ))}</tbody>
    </table></div>
  )
}

async function endTrip(path: string, t: Trip, done: () => void) {
  const v = await askNumber('إنهاء ' + t.code + ' — ' + t.vehicle, 'عداد النهاية (بدا ' + t.startKm + ')', { min: t.startKm })
  if (v == null) return
  try { await post(path, { endKm: v }); toast('انتهى المشوار'); done() } catch (e) { toast(errMsg(e), true) }
}

// ═══ «مشاويري» — الموظف: يبدي وينهي، ويسجّل الوقود بوصل ═══
export function MyTrips() {
  const d = useLoad(() => api<{ list: Trip[] }>('/me/trips'), [])
  const rs = useLoad(() => api<{ list: Reservation[] }>('/me/fleet/reservations'), [])
  const inc = useLoad(() => api<{ list: Incident[] }>('/me/fleet/incidents'), [])
  const [form, setForm] = useState<'' | 'trip' | 'fuel' | 'reserve' | 'incident'>('')
  return (
    <>
      <PageHead title="مشاويري" sub="احجز السيارة مسبقاً، وكل طلعة تبدي بالعداد وتنتهي بالعداد. التعبئة بصورة الوصل، والعطل بلّغ عنه فوراً.">
        <WarnButton onClick={() => setForm('incident')}>🚨 عطل أو حادث</WarnButton>
        <button className="btn" onClick={() => setForm('fuel')}>⛽ تعبئة</button>
        <button className="btn" onClick={() => setForm('reserve')}>📅 حجز سيارة</button>
        <AddButton what="مشوار" onClick={() => setForm('trip')} />
      </PageHead>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.length === 0 ? <Empty title="ما عندك مشاوير" reason="كل طلعة بسيارة الشركة تبدي بـ«إضافة مشوار» بعداد البداية." /> :
        <TripTable list={d.data.list} onEnd={(t) => endTrip('/me/trips/' + t.id + '/end', t, d.reload)} />}
      {rs.data && rs.data.list.length > 0 && <><h2 className="mt-6 mb-3">📅 حجوزاتي</h2><ReservationCards list={rs.data.list} mine onChange={rs.reload} /></>}
      {inc.data && inc.data.list.length > 0 && <><h2 className="mt-6 mb-3">🚨 بلاغاتي</h2><IncidentCards list={inc.data.list} photoBase="/me/fleet/incidents/" onChange={inc.reload} /></>}
      {form === 'trip' && <TripForm path="/me/trips" onClose={() => setForm('')} onDone={d.reload} />}
      {form === 'fuel' && <FuelForm onClose={() => setForm('')} />}
      {form === 'reserve' && <ReserveForm onClose={() => setForm('')} onDone={rs.reload} />}
      {form === 'incident' && <IncidentForm path="/me/fleet/incidents" onClose={() => setForm('')} onDone={inc.reload} />}
    </>
  )
}

function TripForm({ path, manager, onClose, onDone }: { path: string; manager?: boolean; onClose: () => void; onDone: () => void }) {
  const cars = useLoad(() => api<{ list: Vehicle[] }>(manager ? '/fleet/vehicles' : '/fleet/available'), [])
  const people = useLoad(() => manager ? api<{ list: { id: string; name: string }[] }>('/fleet/drivers') : Promise.resolve({ list: [] }), [])
  const [f, setF] = useState({ vehicleId: '', driverId: '', purpose: '', destination: '', startKm: '', override: '' })
  const [err, setErr] = useState('')
  const car = cars.data?.list.find((c) => c.id === f.vehicleId)
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try { await post(path, { ...f, startKm: Number(f.startKm) }); toast('بدا المشوار'); onDone(); onClose() } catch (er) { setErr(errMsg(er)) }
  }
  return (
    <Modal title="مشوار جديد" onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="السيارة"><select className="input" value={f.vehicleId} onChange={(e) => { const c = cars.data?.list.find((x) => x.id === e.target.value); setF({ ...f, vehicleId: e.target.value, startKm: c ? String(c.odometer) : '' }) }}>
          <option value="">—</option>
          {cars.data?.list.filter((c) => c.active).map((c) => <option key={c.id} value={c.id} disabled={!!c.onTrip}>{c.name} ({c.plate}){c.onTrip ? ' — بمشوار ويا ' + c.onTrip : ''}{c.maintenanceOverdue ? ' ⚠️ صيانتها فايتة' : ''}</option>)}
        </select></Field>
        {manager && <Field label="السوّاق"><select className="input" value={f.driverId} onChange={(e) => setF({ ...f, driverId: e.target.value })}>
          <option value="">—</option>{people.data?.list.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
        </select></Field>}
        <div className="grid2">
          <Field label="الغرض"><input className="input" value={f.purpose} onChange={(e) => setF({ ...f, purpose: e.target.value })} /></Field>
          <Field label="الوجهة"><input className="input" value={f.destination} onChange={(e) => setF({ ...f, destination: e.target.value })} /></Field>
        </div>
        <Field label="عداد البداية" hint={car ? 'عداد السيارة ' + car.odometer + ' — ما يكون أقل' : undefined}><input className="input" type="number" dir="ltr" value={f.startKm} onChange={(e) => setF({ ...f, startKm: e.target.value })} /></Field>
        {manager && car?.maintenanceOverdue && <Field label="سبب البدء رغم الصيانة الفايتة"><input className="input" value={f.override} onChange={(e) => setF({ ...f, override: e.target.value })} /></Field>}
        <ErrorBox error={err} />
        <div className="actions"><SaveButton>▶ بدء المشوار</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function FuelForm({ onClose }: { onClose: () => void }) {
  const cars = useLoad(() => api<{ list: Vehicle[] }>('/fleet/available'), [])
  const [f, setF] = useState({ vehicleId: '', cost: '', liters: '', odometer: '', station: '', receiptNo: '' })
  const [file, setFile] = useState<File | null>(null)
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!file) return setErr('صورة الوصل إجبارية')
    const fd = new FormData()
    Object.entries(f).forEach(([k, v]) => v && fd.append(k, v))
    fd.append('receipt', file)
    try { await upload('/me/fuel', fd); toast('انسجلت التعبئة'); onClose() } catch (er) { setErr(errMsg(er)) }
  }
  return (
    <Modal title="تعبئة وقود" onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="السيارة"><select className="input" value={f.vehicleId} onChange={(e) => setF({ ...f, vehicleId: e.target.value })}>
          <option value="">—</option>{cars.data?.list.map((c) => <option key={c.id} value={c.id}>{c.name} ({c.plate})</option>)}
        </select></Field>
        <div className="grid2">
          <Field label="المبلغ (د.ع)"><input className="input" type="number" min={0} value={f.cost} onChange={(e) => setF({ ...f, cost: e.target.value })} /></Field>
          <Field label="اللترات"><input className="input" type="number" min={0} step="0.1" value={f.liters} onChange={(e) => setF({ ...f, liters: e.target.value })} /></Field>
          <Field label="العداد (اختياري)"><input className="input" type="number" dir="ltr" value={f.odometer} onChange={(e) => setF({ ...f, odometer: e.target.value })} /></Field>
          <Field label="المحطة"><input className="input" value={f.station} onChange={(e) => setF({ ...f, station: e.target.value })} /></Field>
          <Field label="رقم الوصل"><input className="input" dir="ltr" value={f.receiptNo} onChange={(e) => setF({ ...f, receiptNo: e.target.value })} /></Field>
          <Field label="صورة الوصل"><input className="input" type="file" accept="image/*,application/pdf" onChange={(e) => setFile(e.target.files?.[0] ?? null)} /></Field>
        </div>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton>تسجيل</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

// ═══ «السيارات» — إداري السيارات والمراقب (fleet.monitor للقراءة، fleet.manage للتعديل) ═══
export default function Fleet() {
  const s = useSession()
  const manage = s.can('fleet.manage')
  const [tab, setTab] = useState(new URLSearchParams(location.search).get('tab') ?? 'vehicles')
  return (
    <>
      <PageHead title="السيارات" sub="الورق والصيانة تنبّه قبل 30 يوم أو 2000 كم. التقييم اليومي لكل سيارة فعّالة." />
      <Tabs label="السيارات" value={tab} onChange={setTab} items={tabItems([['vehicles', 'السيارات'], ['trips', 'المشاوير'], ['reservations', '📅 الحجوزات'], ['incidents', '🚨 الأعطال'], ['parts', '🛞 القطع'], ['logs', 'السجل'], ['ratings', 'تقييم اليوم'], ['drivers', '🪪 السوّاق']])} />
      {tab === 'vehicles' && <VehiclesTab manage={manage} />}
      {tab === 'trips' && <TripsTab manage={manage} />}
      {tab === 'reservations' && <ReservationsTab manage={manage} />}
      {tab === 'incidents' && <IncidentsTab manage={manage} />}
      {tab === 'parts' && <PartsTab manage={manage} />}
      {tab === 'logs' && <LogsTab manage={manage} />}
      {tab === 'ratings' && <RatingsTab manage={manage} />}
      {tab === 'drivers' && <DriversTab manage={manage} />}
    </>
  )
}

function VehiclesTab({ manage }: { manage: boolean }) {
  const [all, setAll] = useState(false)
  const d = useLoad(() => api<{ list: Vehicle[] }>('/fleet/vehicles' + (all ? '?all=1' : '')), [all])
  const [form, setForm] = useState<'' | 'add' | Vehicle>('')
  const [doc, setDoc] = useState<Vehicle | null>(null)
  // «إدارة المركبات» القديمة (12-10): قائمة السيارات بجهة، وتفاصيل المختارة بالجهة الثانية
  const [pick, setPick] = useState<string | null>(null)
  const sel = d.data?.list.find((v) => v.id === pick) ?? null
  const fixOdo = async (v: Vehicle) => {
    const val = await askNumber('تصحيح عداد ' + v.name + ' (هسه ' + v.odometer + ')', 'العداد الصحيح', { min: 0, max: 3000000 })
    if (val == null) return
    const reason = await askInput('سبب التصحيح', 'السبب (ينسجل)')
    if (!reason) return
    try { await post('/fleet/vehicles/' + v.id + '/odometer', { odometer: val, reason }); toast('انصحح'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  const stop = async (v: Vehicle) => {
    const reason = await askInput('إيقاف ' + v.name, 'السبب (ما تنحذف)')
    if (!reason) return
    try { await post('/fleet/vehicles/' + v.id + '/deactivate', { reason }); toast('توقفت'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <>
      <div className="spread mb-3">
        <label className="check"><input type="checkbox" checked={all} onChange={(e) => setAll(e.target.checked)} /><span>ويا المتوقفة</span></label>
        {manage && <AddButton what="سيارة" onClick={() => setForm('add')} />}
      </div>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.length === 0 ? <Empty title="ماكو سيارات" reason={all ? 'ماكو سيارة مسجّلة بعد.' : 'ماكو سيارة فعّالة — شوف «ويا المتوقفة» أو ضيف سيارة.'} /> : (
        <div className="pp-split fl-split">
          <aside className="card fl-list">
            <h3>السيارات ({d.data.list.length})</h3>
            {d.data.list.map((v) => (
              <button key={v.id} type="button" className={'fl-row' + (pick === v.id ? ' on' : '') + (v.active ? '' : ' inactive')} onClick={() => setPick(v.id)}>
                <b>{v.name}</b>
                <small dir="ltr">{v.plate}</small>
                {((v.alerts ?? []).length > 0 || v.maintenanceOverdue) && <i className="fl-dot" title="بيها تنبيه" />}
              </button>
            ))}
          </aside>
          <section className="card pp-detail">
            {!sel ? <Empty bare icon="🚗" title="اختر سيارة لعرض سجلاتها" reason="اختار سيارة من القائمة حتى تشوف عدادها وحالتها وتنبيهاتها." /> : (
              <div className="stack">
                <div className="spread"><h2>{sel.name} {!sel.active && <Badge>متوقفة</Badge>}</h2>{sel.onTrip ? <Badge tone="warn">بمشوار ويا {sel.onTrip}</Badge> : <Badge tone="ok">بالكراج</Badge>}</div>
                <dl className="pp-info">
                  <dt>الرقم</dt><dd dir="ltr">{sel.plate}</dd>
                  <dt>الموديل</dt><dd>{sel.model ?? '—'}{sel.year ? ' ' + sel.year : ''}</dd>
                  <dt>الوقود</dt><dd>{sel.fuel ?? '—'}</dd>
                  <dt>العداد</dt><dd dir="ltr">{km(sel.odometer)}</dd>
                  <dt>تقييم اليوم</dt><dd>{sel.ratedToday != null ? sel.ratedToday + '٪' : 'ما انقيّمت'}</dd>
                </dl>
                <div>{(sel.alerts ?? []).length === 0 && !sel.replaceSuggestion ? <span className="hint">ماكو تنبيهات.</span> : (sel.alerts ?? []).map((a, i) => <div key={i} className={'badge ' + (a.level === 'danger' ? 'danger' : 'warn')}>{a.what}</div>)}
                  {sel.replaceSuggestion && <div className="badge danger">💡 مقترح استبدالها: {sel.replaceSuggestion}</div>}</div>
                {manage && sel.active && <div className="row">
                  <EditButton onClick={() => setForm(sel)} />
                  <button className="btn soft sm" onClick={() => setDoc(sel)}>📄 ورقة</button>
                  <button className="btn soft sm" onClick={() => fixOdo(sel)}>🔢 العداد</button>
                  <button className="btn del" onClick={() => stop(sel)}>⏹ إيقاف</button>
                </div>}
              </div>
            )}
          </section>
        </div>
      )}
      {form && <VehicleForm v={form === 'add' ? null : form} onClose={() => setForm('')} onDone={d.reload} />}
      {doc && <DocForm v={doc} onClose={() => setDoc(null)} onDone={d.reload} />}
    </>
  )
}

function VehicleForm({ v, onClose, onDone }: { v: Vehicle | null; onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ name: v?.name ?? '', plate: v?.plate ?? '', model: v?.model ?? '', year: v?.year ? String(v.year) : '', fuel: v?.fuel ?? '', odometer: '0' })
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    const body = { name: f.name, plate: f.plate, model: f.model, year: f.year ? Number(f.year) : null, fuel: f.fuel, odometer: Number(f.odometer) }
    try { if (v) await put('/fleet/vehicles/' + v.id, body); else await post('/fleet/vehicles', body); toast('انحفظت'); onDone(); onClose() } catch (er) { setErr(errMsg(er)) }
  }
  return (
    <Modal title={v ? 'تعديل ' + v.name : 'سيارة جديدة'} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <div className="grid2">
          <Field label="الاسم"><input className="input" value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} /></Field>
          <Field label="الرقم" hint={v ? 'ما يتغير' : undefined}><input className="input" value={f.plate} disabled={!!v} onChange={(e) => setF({ ...f, plate: e.target.value })} /></Field>
          <Field label="الموديل"><input className="input" value={f.model} onChange={(e) => setF({ ...f, model: e.target.value })} /></Field>
          <Field label="السنة"><input className="input" type="number" value={f.year} onChange={(e) => setF({ ...f, year: e.target.value })} /></Field>
          <Field label="الوقود"><select className="input" value={f.fuel} onChange={(e) => setF({ ...f, fuel: e.target.value })}>
            <option value="">—</option><option value="petrol">بنزين</option><option value="diesel">ديزل</option><option value="hybrid">هايبرد</option><option value="electric">كهرباء</option><option value="gas">غاز</option>
          </select></Field>
          {!v && <Field label="العداد الحالي"><input className="input" type="number" dir="ltr" value={f.odometer} onChange={(e) => setF({ ...f, odometer: e.target.value })} /></Field>}
        </div>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton /><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function DocForm({ v, onClose, onDone }: { v: Vehicle; onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ kind: 'insurance', label: '', expiresOn: '', note: '' })
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try { await post('/fleet/vehicles/' + v.id + '/documents', f); toast('انسجلت'); onDone(); onClose() } catch (er) { setErr(errMsg(er)) }
  }
  return (
    <Modal title={'ورقة — ' + v.name} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <p className="hint">الورقة الجديدة من نفس النوع تغطي القديمة (القديمة تبقى تاريخ).</p>
        <div className="grid2">
          <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => setF({ ...f, kind: e.target.value })}>
            <option value="insurance">التأمين</option><option value="registration">السنوية</option><option value="inspection">الفحص الدوري</option><option value="other">غيرها</option>
          </select></Field>
          <Field label="تنتهي"><input className="input" type="date" value={f.expiresOn} onChange={(e) => setF({ ...f, expiresOn: e.target.value })} /></Field>
          <Field label="الاسم (اختياري)"><input className="input" value={f.label} onChange={(e) => setF({ ...f, label: e.target.value })} /></Field>
          <Field label="ملاحظة"><input className="input" value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} /></Field>
        </div>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton>تسجيل</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function TripsTab({ manage }: { manage: boolean }) {
  const [open, setOpen] = useState(true)
  const d = useLoad(() => api<{ list: Trip[] }>('/fleet/trips' + (open ? '?open=1' : '')), [open])
  const [form, setForm] = useState(false)
  const [rating, setRating] = useState<Trip | null>(null)
  return (
    <>
      <div className="spread">
        <Tabs label="المشاوير" value={open ? 'open' : 'all'} onChange={(t) => setOpen(t === 'open')} items={tabItems([['open', 'المفتوحة'], ['all', 'آخر 500']])} />
        {manage && <AddButton what="مشوار لسوّاق" onClick={() => setForm(true)} />}
      </div>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.length === 0 ? <Empty title={open ? 'ماكو مشاوير مفتوحة' : 'ماكو مشاوير'} reason={open ? 'كل السيارات بالكراج هسه.' : 'ما انسجل مشوار بعد.'} /> :
        <TripTable list={d.data.list} onEnd={manage ? (t) => endTrip('/fleet/trips/' + t.id + '/end', t, d.reload) : undefined}
          onCancel={manage ? async (t) => {
            const reason = await askInput('إلغاء ' + t.code, 'السبب (المشوار انفتح غلط)')
            if (!reason) return
            try { await post('/fleet/trips/' + t.id + '/cancel', { reason }); toast('انلغى'); d.reload() } catch (e) { toast(errMsg(e), true) }
          } : undefined} onRate={manage ? setRating : undefined} />}
      {form && <TripForm path="/fleet/trips" manager onClose={() => setForm(false)} onDone={d.reload} />}
      {rating && <RateTripForm trip={rating} onClose={() => setRating(null)} onDone={d.reload} />}
    </>
  )
}

function LogsTab({ manage }: { manage: boolean }) {
  const [kind, setKind] = useState('')
  const d = useLoad(() => api<{ list: Log[] }>('/fleet/logs?kind=' + kind), [kind])
  const [form, setForm] = useState(false)
  const voidLog = async (l: Log) => {
    const reason = await askInput('إلغاء سجل ' + l.kindAr + ' — ' + l.vehicle, 'السبب')
    if (!reason) return
    try { await post('/fleet/logs/' + l.id + '/void', { reason }); toast('انلغى'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <>
      <div className="spread">
        <Tabs label="نوع السجل" value={kind} onChange={setKind} items={tabItems([['', 'الكل'], ['fuel', 'وقود'], ['oil', 'زيت'], ['maintenance', 'صيانة'], ['cleaning', 'تنظيف']])} />
        {manage && <AddButton what="زيت / صيانة / تنظيف" onClick={() => setForm(true)} />}
      </div>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.length === 0 ? <Empty title="ماكو سجلات" reason={kind ? 'ماكو سجل من هالنوع — اختار «الكل».' : 'التعبئة والزيت والصيانة والتنظيف ينكتبون هنا.'} /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>السيارة</th><th>النوع</th><th>الكلفة</th><th>التفاصيل</th><th>الجاي</th><th>منو ومتى</th>{manage && <th></th>}</tr></thead>
          <tbody>{d.data.list.map((l) => (
            <tr key={l.id} className={l.voidReason ? 'inactive' : ''}>
              <td>{l.vehicle}</td>
              <td>{l.kindAr} {l.anomaly && <Badge tone="danger">أعلى من المعدل</Badge>}{l.voidReason && <div><Badge>ملغي: {l.voidReason}</Badge></div>}</td>
              <td>{money(l.cost)}</td>
              <td className="hint">{l.liters != null && l.liters + ' لتر · '}{l.odometer != null && km(l.odometer) + ' · '}{l.station}{l.receiptNo && ' · وصل ' + l.receiptNo}{l.hasReceipt && <> · <a href={'/api/v1/fleet/logs/' + l.id + '/receipt'} target="_blank" rel="noreferrer">الوصل</a></>}{l.note && <div>{l.note}</div>}</td>
              <td>{l.nextOn ? fmtDate(l.nextOn) : ''}{l.nextKm != null && <div dir="ltr">{km(l.nextKm)}</div>}</td>
              <td>{l.by}<div className="hint">{fmtDateTime(l.at)}</div></td>
              {manage && <td>{!l.voidReason && <RejectButton sm onClick={() => voidLog(l)}>✕ إلغاء السجل</RejectButton>}</td>}
            </tr>
          ))}</tbody>
        </table></div>
      )}
      {form && <LogForm onClose={() => setForm(false)} onDone={d.reload} />}
    </>
  )
}

function LogForm({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const cars = useLoad(() => api<{ list: Vehicle[] }>('/fleet/vehicles'), [])
  const [f, setF] = useState({ vehicleId: '', kind: 'oil', cost: '', odometer: '', nextOn: '', nextKm: '', note: '' })
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    const n = (v: string) => (v ? Number(v) : null)
    try {
      await post('/fleet/logs', { vehicleId: f.vehicleId, kind: f.kind, cost: Number(f.cost), odometer: n(f.odometer), nextOn: f.nextOn, nextKm: n(f.nextKm), note: f.note })
      toast('انسجل'); onDone(); onClose()
    } catch (er) { setErr(errMsg(er)) }
  }
  const due = f.kind === 'oil' || f.kind === 'maintenance'
  return (
    <Modal title="سجل سيارة" onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <div className="grid2">
          <Field label="السيارة"><select className="input" value={f.vehicleId} onChange={(e) => setF({ ...f, vehicleId: e.target.value })}>
            <option value="">—</option>{cars.data?.list.map((c) => <option key={c.id} value={c.id}>{c.name} ({km(c.odometer)})</option>)}
          </select></Field>
          <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => setF({ ...f, kind: e.target.value })}>
            <option value="oil">تبديل زيت</option><option value="maintenance">صيانة</option><option value="cleaning">تنظيف</option>
          </select></Field>
          <Field label="الكلفة (د.ع)"><input className="input" type="number" min={0} value={f.cost} onChange={(e) => setF({ ...f, cost: e.target.value })} /></Field>
          <Field label="العداد"><input className="input" type="number" dir="ltr" value={f.odometer} onChange={(e) => setF({ ...f, odometer: e.target.value })} /></Field>
          {due && <Field label="الموعد الجاي (تاريخ)"><input className="input" type="date" value={f.nextOn} onChange={(e) => setF({ ...f, nextOn: e.target.value })} /></Field>}
          {due && <Field label="أو الكم الجاي"><input className="input" type="number" dir="ltr" value={f.nextKm} onChange={(e) => setF({ ...f, nextKm: e.target.value })} /></Field>}
        </div>
        <Field label="ملاحظة"><input className="input" value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} /></Field>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton>تسجيل</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function RatingsTab({ manage }: { manage: boolean }) {
  const d = useLoad(() => api<{ list: Rating[]; items: Item[] }>('/fleet/ratings'), [])
  const [edit, setEdit] = useState<Rating | null>(null)
  return (
    <>
      <p className="hint">كل بند من 0 لـ4 بوزنه (الأعطال الفنية 25). الفارغ ما ينحسب. يتعدل بنفس اليوم بس.</p>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>السيارة</th><th>النتيجة</th><th>العطل</th><th>منو</th>{manage && <th></th>}</tr></thead>
          <tbody>{d.data.list.map((r) => (
            <tr key={r.vehicleId}>
              <td>{r.vehicle}<div className="hint">{r.plate}</div></td>
              <td>{r.score != null ? <b>{r.score}٪</b> : <Badge tone="warn">ما انقيّمت</Badge>}</td>
              <td className="hint">{r.fault ?? '—'}</td><td>{r.by ?? '—'}</td>
              {manage && <td>{r.score != null ? <EditButton onClick={() => setEdit(r)} /> : <button className="btn soft sm" onClick={() => setEdit(r)}>★ تقييم</button>}</td>}
            </tr>
          ))}</tbody>
        </table></div>
      )}
      {edit && d.data && <RateForm r={edit} items={d.data.items} onClose={() => setEdit(null)} onDone={d.reload} />}
    </>
  )
}

function RateForm({ r, items, onClose, onDone }: { r: Rating; items: Item[]; onClose: () => void; onDone: () => void }) {
  const [sc, setSc] = useState<Record<string, number>>(r.scores)
  const [fault, setFault] = useState(r.fault ?? '')
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try { await put('/fleet/ratings/' + r.vehicleId, { scores: sc, fault }); toast('انحفظ'); onDone(); onClose() } catch (er) { setErr(errMsg(er)) }
  }
  return (
    <Modal title={'تقييم اليوم — ' + r.vehicle} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        {items.map((it) => (
          <div key={it.code} className="spread">
            <span>{it.label} <span className="hint">({it.weight})</span></span>
            <span className="row">{[0, 1, 2, 3, 4].map((n) => <button key={n} type="button" className={'btn sm' + (sc[it.code] === n ? ' primary' : '')} onClick={() => setSc({ ...sc, [it.code]: n })}>{n}</button>)}
              <button type="button" className="btn sm ghost" onClick={() => { const x = { ...sc }; delete x[it.code]; setSc(x) }}>—</button></span>
          </div>
        ))}
        <Field label="وصف العطل (إذا أكو)"><input className="input" value={fault} onChange={(e) => setFault(e.target.value)} /></Field>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton /><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

// ═══ ١.٤ السوّاق المخوّل (قبول النظام — assets): الإجازة وانتهاؤها والتعهد والسيارات المسموحة ═══
type Driver = { id: string; accountId: string; name: string; licenseNo: string; licenseExpiry: string; daysLeft: number; pledgeOn: string | null; allVehicles: boolean; vehicleIds: string[]; vehicles: string[]; active: boolean; reason: string | null; status: 'ok' | 'expiring' | 'expired' | 'revoked'; by: string; at: string }
const DRV_STATUS: Record<Driver['status'], [string, 'ok' | 'warn' | 'danger' | '']> = { ok: ['ساري', 'ok'], expiring: ['تخلص قريب', 'warn'], expired: ['منتهية', 'danger'], revoked: ['التخويل مسحوب', ''] }

function DriversTab({ manage }: { manage: boolean }) {
  const d = useLoad(() => api<{ list: Driver[] }>('/fleet/authorized'), [])
  const [form, setForm] = useState<'' | 'add' | Driver>('')
  const revoke = async (x: Driver) => {
    const reason = await askInput('سحب تخويل ' + x.name, 'السبب (ينسجل — التخويل ما ينحذف)', 3)
    if (!reason) return
    try {
      await post('/fleet/authorized', { accountId: x.accountId, licenseNo: x.licenseNo, licenseExpiry: x.licenseExpiry.slice(0, 10), pledgeOn: x.pledgeOn ?? '', allVehicles: x.allVehicles, vehicleIds: x.vehicleIds, active: false, reason })
      toast('انسحب التخويل')
      d.reload()
    } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <>
      <div className="spread mb-3">
        <span className="hint">مشوار بإجازة منتهية أو بسيارة مو مسموحة يوصل للمراقب كتنبيه (ما يوقف الشغل). الإجازة المنتهية واللي تخلص خلال 30 يوم تنبّه.</span>
        {manage && <AddButton what="تخويل سوّاق" onClick={() => setForm('add')} />}
      </div>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.length === 0 ? <Empty icon="🪪" title="ماكو سوّاق مخوّل مسجّل" reason={manage ? '«+ تخويل سوّاق» يسجّل إجازته وتعهده والسيارات المسموحة إله.' : 'إداري السيارات يسجّل السوّاق المخوّلين.'} /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>السوّاق</th><th>الإجازة</th><th>التعهد</th><th>السيارات المسموحة</th><th>الحالة</th>{manage && <th></th>}</tr></thead>
          <tbody>{d.data.list.map((x) => (
            <tr key={x.id}>
              <td><b>{x.name}</b><div className="hint">{x.by} · {fmtDate(x.at)}</div></td>
              <td><span dir="ltr">{x.licenseNo}</span><div className="hint">تنتهي {fmtDate(x.licenseExpiry)}{x.active && (x.daysLeft < 0 ? ' — من ' + -x.daysLeft + ' يوم' : ' — باقي ' + x.daysLeft + ' يوم')}</div></td>
              <td>{x.pledgeOn ? <>✓ {fmtDate(x.pledgeOn)}</> : <Badge tone="warn">ما وقّع</Badge>}</td>
              <td>{x.allVehicles ? 'كل السيارات' : x.vehicles.join('، ') || '—'}</td>
              <td><Badge tone={DRV_STATUS[x.status][1]}>{DRV_STATUS[x.status][0]}</Badge>{x.reason && <div className="hint">{x.reason}</div>}</td>
              {manage && <td className="row"><EditButton onClick={() => setForm(x)} />{x.active && <button className="btn del" onClick={() => revoke(x)}>⏹ سحب</button>}</td>}
            </tr>
          ))}</tbody>
        </table></div>
      )}
      {form && <DriverForm x={form === 'add' ? null : form} onClose={() => setForm('')} onDone={d.reload} />}
    </>
  )
}

function DriverForm({ x, onClose, onDone }: { x: Driver | null; onClose: () => void; onDone: () => void }) {
  const people = useLoad(() => api<{ list: { id: string; name: string }[] }>('/fleet/drivers'), [])
  const cars = useLoad(() => api<{ list: Vehicle[] }>('/fleet/vehicles'), [])
  const [f, setF] = useState({ accountId: x?.accountId ?? '', licenseNo: x?.licenseNo ?? '', licenseExpiry: x?.licenseExpiry.slice(0, 10) ?? '', pledgeOn: x?.pledgeOn ?? '', allVehicles: x?.allVehicles ?? false, vehicleIds: x?.vehicleIds ?? [] as string[] })
  const [err, setErr] = useState('')
  const toggle = (id: string) => setF({ ...f, vehicleIds: f.vehicleIds.includes(id) ? f.vehicleIds.filter((v) => v !== id) : [...f.vehicleIds, id] })
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try { await post('/fleet/authorized', f); toast('انحفظ التخويل'); onDone(); onClose() } catch (er) { setErr(errMsg(er)) }
  }
  return (
    <Modal title={x ? 'تعديل تخويل ' + x.name : 'تخويل سوّاق'} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        {x ? <b>{x.name}</b> : <Field label="السوّاق"><select className="input" value={f.accountId} onChange={(e) => setF({ ...f, accountId: e.target.value })}>
          <option value="">—</option>{people.data?.list.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
        </select></Field>}
        <div className="grid2">
          <Field label="رقم إجازة السياقة"><input className="input" dir="ltr" value={f.licenseNo} onChange={(e) => setF({ ...f, licenseNo: e.target.value })} /></Field>
          <Field label="تنتهي"><input className="input" type="date" value={f.licenseExpiry} onChange={(e) => setF({ ...f, licenseExpiry: e.target.value })} /></Field>
          <Field label="وقّع التعهد يوم" hint="فاضي = ما وقّع بعد"><input className="input" type="date" value={f.pledgeOn} onChange={(e) => setF({ ...f, pledgeOn: e.target.value })} /></Field>
        </div>
        <label className="check"><input type="checkbox" checked={f.allVehicles} onChange={(e) => setF({ ...f, allVehicles: e.target.checked })} /><span>كل السيارات</span></label>
        {!f.allVehicles && <Field label="السيارات المسموحة"><div className="row">{cars.data?.list.map((c) => (
          <label key={c.id} className="check"><input type="checkbox" checked={f.vehicleIds.includes(c.id)} onChange={() => toggle(c.id)} /><span>{c.name} ({c.plate})</span></label>
        ))}</div></Field>}
        <ErrorBox error={err} />
        <div className="actions"><SaveButton>حفظ</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}
