import { useState } from 'react'
import { api, post, upload, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Field, Loading, Modal, fmtDateTime } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { money } from './Finance'

// السيارات — المرحلة ب (FLEET.md ٢.١ الحجز، ٢.٧ تقييم المشوار، ٤.٣ الأعطال والحوادث — ت٥٥).

export type Reservation = {
  id: string; code: string; vehicleId: string; vehicle: string; plate: string; requesterId: string; requester: string; purpose: string
  from: string; to: string; status: 'pending' | 'approved' | 'rejected' | 'cancelled'; reason: string | null; decidedBy: string | null; decidedAt: string | null
}
export type Incident = {
  id: string; code: string; vehicleId: string; vehicle: string; plate: string; kind: 'fault' | 'damage' | 'accident'; description: string; place: string | null
  driver: string | null; witnesses: string | null; policeReport: string | null; status: 'open' | 'resolved'; repairCost: number | null; resolution: string | null
  reportedBy: string; reportedAt: string; resolvedAt: string | null; photos: string[]
}
type Car = { id: string; name: string; plate: string; active: boolean }

const RSV: Record<Reservation['status'], [string, string]> = { pending: ['بانتظار الموافقة', 'warn'], approved: ['✓ موافق', 'ok'], rejected: ['مرفوض', 'danger'], cancelled: ['ملغي', ''] }
export const INC: Record<Incident['kind'], string> = { fault: '🔧 عطل', damage: '🩹 ضرر', accident: '🚨 حادث' }

const run = async (p: Promise<unknown>, ok: string, done: () => void) => {
  try {
    await p
    toast(ok)
    done()
  } catch (e) {
    toast(errMsg(e), true)
  }
}

export function ReservationCards({ list, manage, mine, onChange }: { list: Reservation[]; manage?: boolean; mine?: boolean; onChange: () => void }) {
  const reject = async (r: Reservation) => {
    const reason = await askInput('رفض ' + r.code, 'السبب (يوصل للموظف)')
    if (reason) run(post('/fleet/reservations/' + r.id + '/decide', { approve: false, reason }), 'انرفض', onChange)
  }
  const cancel = async (r: Reservation) => {
    const reason = await askInput('إلغاء ' + r.code, 'السبب')
    if (reason) run(post((mine ? '/me/fleet/reservations/' : '/fleet/reservations/') + r.id + '/cancel', { reason }), 'انلغى', onChange)
  }
  if (list.length === 0) return <div className="card empty">ماكو حجوزات</div>
  return (
    <div className="items">{list.map((r) => (
      <div key={r.id} className={'card is-' + (r.status === 'pending' ? 'warn' : r.status === 'approved' ? 'ok' : 'muted')} style={{ margin: 0 }}>
        <div className="spread"><code>{r.code}</code><span className={'badge ' + RSV[r.status][1]}>{RSV[r.status][0]}</span></div>
        <b style={{ marginTop: 6, display: 'block' }}>🚗 {r.vehicle} <span className="hint">{r.plate}</span></b>
        <dl className="facts" style={{ marginTop: 6 }}>
          {!mine && <><dt>منو</dt><dd>{r.requester}</dd></>}
          <dt>الغرض</dt><dd>{r.purpose}</dd>
          <dt>من</dt><dd>{fmtDateTime(r.from)}</dd>
          <dt>لحد</dt><dd>{fmtDateTime(r.to)}</dd>
          {r.reason && <><dt>السبب</dt><dd>{r.reason}</dd></>}
        </dl>
        <div className="actions">
          {manage && r.status === 'pending' && <>
            <button className="btn primary" onClick={() => run(post('/fleet/reservations/' + r.id + '/decide', { approve: true }), 'انوافق', onChange)}>✓ موافقة</button>
            <button className="btn danger" onClick={() => reject(r)}>✕ رفض</button>
          </>}
          {(r.status === 'pending' || r.status === 'approved') && (mine ? new Date(r.from) > new Date() : manage && new Date(r.to) > new Date()) &&
            <button className="btn" onClick={() => cancel(r)}>إلغاء الحجز</button>}
        </div>
      </div>
    ))}</div>
  )
}

export function ReserveForm({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const cars = useLoad(() => api<{ list: Car[] }>('/fleet/available'), [])
  const [f, setF] = useState({ vehicleId: '', purpose: '', from: '', to: '' })
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!f.from || !f.to) return setErr('حدد من ولحد')
    try {
      await post('/me/fleet/reservations', { ...f, from: new Date(f.from).toISOString(), to: new Date(f.to).toISOString() })
      toast('انرفع الطلب — ينتظر موافقة إداري السيارات')
      onDone()
      onClose()
    } catch (er) {
      setErr(errMsg(er))
    }
  }
  return (
    <Modal title="📅 حجز سيارة" onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="السيارة"><select className="input" value={f.vehicleId} onChange={(e) => setF({ ...f, vehicleId: e.target.value })}>
          <option value="">—</option>{cars.data?.list.filter((c) => c.active).map((c) => <option key={c.id} value={c.id}>{c.name} ({c.plate})</option>)}
        </select></Field>
        <Field label="الغرض"><input className="input" value={f.purpose} onChange={(e) => setF({ ...f, purpose: e.target.value })} /></Field>
        <div className="grid2">
          <Field label="من"><input className="input" type="datetime-local" value={f.from} onChange={(e) => setF({ ...f, from: e.target.value })} /></Field>
          <Field label="لحد"><input className="input" type="datetime-local" value={f.to} onChange={(e) => setF({ ...f, to: e.target.value })} /></Field>
        </div>
        <div className="hint">الحجز ما يتداخل ويا حجز ثاني على نفس السيارة. المشوار اللي تبديه بوقته ينربط بيه لحاله.</div>
        <ErrorBox error={err} />
        <div className="actions"><button className="btn primary lg">إرسال الطلب</button></div>
      </form>
    </Modal>
  )
}

export function IncidentForm({ path, onClose, onDone }: { path: string; onClose: () => void; onDone: () => void }) {
  const cars = useLoad(() => api<{ list: Car[] }>('/fleet/available'), [])
  const [f, setF] = useState({ vehicleId: '', kind: 'fault', description: '', place: '', witnesses: '', policeReport: '' })
  const [photos, setPhotos] = useState<File[]>([])
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    const fd = new FormData()
    Object.entries(f).forEach(([k, v]) => v && fd.append(k, v))
    photos.slice(0, 5).forEach((p) => fd.append('photos', p))
    try {
      await upload(path, fd)
      toast(f.kind === 'damage' ? 'انسجل' : 'انسجل — السيارة صارت «بالصيانة» لحد ما يتسكّر')
      onDone()
      onClose()
    } catch (er) {
      setErr(errMsg(er))
    }
  }
  return (
    <Modal title="🚨 بلاغ عطل أو حادث" onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="السيارة"><select className="input" value={f.vehicleId} onChange={(e) => setF({ ...f, vehicleId: e.target.value })}>
          <option value="">—</option>{cars.data?.list.filter((c) => c.active).map((c) => <option key={c.id} value={c.id}>{c.name} ({c.plate})</option>)}
        </select></Field>
        <div className="seg" role="radiogroup" aria-label="النوع" style={{ width: '100%' }}>
          {(Object.keys(INC) as Incident['kind'][]).map((k) => <button key={k} type="button" role="radio" aria-checked={f.kind === k} className={f.kind === k ? 'on' : ''} onClick={() => setF({ ...f, kind: k })}>{INC[k]}</button>)}
        </div>
        <Field label="شنو صار"><textarea className="input" rows={3} value={f.description} onChange={(e) => setF({ ...f, description: e.target.value })} /></Field>
        {f.kind === 'accident' && <div className="grid2">
          <Field label="المكان"><input className="input" value={f.place} onChange={(e) => setF({ ...f, place: e.target.value })} /></Field>
          <Field label="رقم محضر الشرطة (إذا اكو)"><input className="input" dir="ltr" value={f.policeReport} onChange={(e) => setF({ ...f, policeReport: e.target.value })} /></Field>
          <Field label="الحاضرين"><input className="input" value={f.witnesses} onChange={(e) => setF({ ...f, witnesses: e.target.value })} /></Field>
        </div>}
        <Field label="صور (لحد 5)"><input className="input" type="file" accept="image/*" capture="environment" multiple onChange={(e) => setPhotos(Array.from(e.target.files ?? []))} /></Field>
        {f.kind !== 'damage' && <div className="alert warn">العطل والحادث المفتوح يخلّي السيارة «بالصيانة» — ما ينبدي بيها مشوار إلا بإذن إداري السيارات.</div>}
        <ErrorBox error={err} />
        <div className="actions"><button className="btn primary lg">إرسال البلاغ</button></div>
      </form>
    </Modal>
  )
}

export function IncidentCards({ list, manage, photoBase, onChange }: { list: Incident[]; manage?: boolean; photoBase: string; onChange: () => void }) {
  const resolve = async (x: Incident) => {
    const cost = await askInput('تسكير ' + x.code + ' — الكلفة', 'كلفة التصليح بالدينار (0 إذا ماكو)', 1)
    if (cost == null) return
    const resolution = await askInput('تسكير ' + x.code, 'شنو انسوّى')
    if (resolution) run(post('/fleet/incidents/' + x.id + '/resolve', { cost: cost.replace(/[^\d]/g, ''), resolution }), 'تسكّر — السيارة رجعت', onChange)
  }
  if (list.length === 0) return <div className="card empty">ماكو أعطال</div>
  return (
    <div className="items">{list.map((x) => (
      <div key={x.id} className={'card is-' + (x.status === 'resolved' ? 'ok' : x.kind === 'damage' ? 'warn' : 'danger')} style={{ margin: 0 }}>
        <div className="spread"><code>{x.code}</code><span className={'badge ' + (x.status === 'open' ? 'danger' : 'ok')}>{x.status === 'open' ? 'مفتوح' : '✓ محلول'}</span></div>
        <b style={{ marginTop: 6, display: 'block' }}>{INC[x.kind]} — {x.vehicle} <span className="hint">{x.plate}</span></b>
        <div style={{ margin: '6px 0' }}>{x.description}</div>
        <dl className="facts">
          {x.place && <><dt>المكان</dt><dd>{x.place}</dd></>}
          {x.policeReport && <><dt>المحضر</dt><dd dir="ltr">{x.policeReport}</dd></>}
          {x.witnesses && <><dt>الحاضرين</dt><dd>{x.witnesses}</dd></>}
          <dt>بلّغ</dt><dd>{x.reportedBy} · {fmtDateTime(x.reportedAt)}</dd>
          {x.status === 'resolved' && <><dt>التصليح</dt><dd>{money(x.repairCost)} — {x.resolution}</dd></>}
        </dl>
        {x.photos.length > 0 && <div className="row" style={{ marginTop: 8 }}>{x.photos.map((p, i) => <a key={p} className="btn sm" href={'/api/v1' + photoBase + x.id + '/photos/' + p} target="_blank" rel="noreferrer">📷 {i + 1}</a>)}</div>}
        {manage && x.status === 'open' && <div className="actions"><button className="btn primary" onClick={() => resolve(x)}>✓ تصلّحت — سكّره</button></div>}
      </div>
    ))}</div>
  )
}

export function ReservationsTab({ manage }: { manage: boolean }) {
  const d = useLoad(() => api<{ list: Reservation[] }>('/fleet/reservations'), [])
  return <><ErrorBox error={d.error} />{!d.data ? !d.error && <Loading /> : <ReservationCards list={d.data.list} manage={manage} onChange={d.reload} />}</>
}

export function IncidentsTab({ manage }: { manage: boolean }) {
  const d = useLoad(() => api<{ list: Incident[] }>('/fleet/incidents'), [])
  const [form, setForm] = useState(false)
  return (
    <>
      {manage && <div className="actions" style={{ marginTop: 0, marginBottom: 10 }}><button className="btn primary" onClick={() => setForm(true)}>🚨 بلاغ عطل أو حادث</button></div>}
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : <IncidentCards list={d.data.list} manage={manage} photoBase="/fleet/incidents/" onChange={d.reload} />}
      {form && <IncidentForm path="/fleet/incidents" onClose={() => setForm(false)} onDone={d.reload} />}
    </>
  )
}

// RateTrip (٢.٧) أربع بنود 1–5 — مرة وحدة.
export function RateTripForm({ trip, onClose, onDone }: { trip: { id: string; code: string; driver: string }; onClose: () => void; onDone: () => void }) {
  const items: [string, string][] = [['commitment', 'الالتزام'], ['care', 'العناية بالسيارة'], ['driving', 'السياقة'], ['cleanliness', 'النظافة']]
  const [v, setV] = useState<Record<string, number>>({ commitment: 0, care: 0, driving: 0, cleanliness: 0 })
  const [note, setNote] = useState('')
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try { await post('/fleet/trips/' + trip.id + '/rate', { ...v, note }); toast('انقيّم'); onDone(); onClose() } catch (er) { setErr(errMsg(er)) }
  }
  return (
    <Modal title={'تقييم ' + trip.code + ' — ' + trip.driver} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        {items.map(([k, l]) => (
          <div key={k} className="spread">
            <span>{l}</span>
            <span className="row" style={{ gap: 4 }} role="radiogroup" aria-label={l}>{[1, 2, 3, 4, 5].map((n) => (
              <button key={n} type="button" role="radio" aria-checked={v[k] === n} className={'btn sm' + (v[k] >= n ? ' primary' : '')} onClick={() => setV({ ...v, [k]: n })}>★</button>
            ))}</span>
          </div>
        ))}
        <Field label="ملاحظة (اختياري)"><input className="input" value={note} onChange={(e) => setNote(e.target.value)} /></Field>
        <div className="hint">التقييم مرة وحدة وما يتعدل.</div>
        <ErrorBox error={err} />
        <div className="actions"><button className="btn primary" disabled={Object.values(v).some((x) => x < 1)}>حفظ التقييم</button></div>
      </form>
    </Modal>
  )
}
