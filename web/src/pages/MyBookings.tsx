import { useCallback, useEffect, useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { useSession } from '../lib/session'
import { ErrorBox, Field, Loading, PageHead, today } from '../ui/kit'
import { toast } from '../ui/toast'
import { FieldView, ORIGIN_AR, STAGE_AR, type FieldInfo } from '../ui/bookingField'
import { flush, pending, queuePhoto, queueStage } from '../ui/fieldQueue'

type Booking = {
  id: string; code: string; customer: string; phone: string; address: string; status: string; appointment: string | null; shift: string | null; start: string | null; duration: number | null
  notes: string | null; deviceCount: number | null; vehicleType: string | null; lat?: number; lng?: number
  crew?: { accountId: string; name: string; role: string }[]; lines?: { service: string; name: string; qty: number; removed: boolean }[]; field?: FieldInfo
}
const SHIFT: Record<string, string> = { morning: 'صباحي', evening: 'مسائي' }
const STATUS: Record<string, string> = { confirmed: 'مثبّت', in_progress: 'بالشغل', done: 'منجز', closed: 'مسكّر' }

// موقع الجهاز (اختياري — إذا الفني ما سمح، الضغطة تنسجل بلاه).
function here(): Promise<{ lat?: number; lng?: number; accuracy?: number }> {
  return new Promise((resolve) => {
    if (!navigator.geolocation) return resolve({})
    navigator.geolocation.getCurrentPosition(
      (p) => resolve({ lat: p.coords.latitude, lng: p.coords.longitude, accuracy: Math.round(p.coords.accuracy) }),
      () => resolve({}), { enableHighAccuracy: true, timeout: 8000, maximumAge: 60000 })
  })
}

// «حجوزاتي» للكادر (قواعد الحجوزات ٤، ٨.٢): الليدر يضغط المراحل بالترتيب، يصوّر، ويكتب التقرير — حتى بلا نت.
export default function MyBookings() {
  const list = useLoad(() => api<Booking[]>('/me/bookings'), [])
  const [open, setOpen] = useState<string | null>(null)
  const sync = useCallback(async () => {
    const errs = await flush()
    errs.forEach((m) => toast(m, true))
  }, [])
  useEffect(() => {
    sync()
    window.addEventListener('online', sync)
    return () => window.removeEventListener('online', sync)
  }, [sync])
  return (
    <>
      <PageHead title="حجوزاتي" sub="الحجوزات اللي إنت بكادرها. الليدر يسجل المراحل — تنحفظ بالجهاز إذا ماكو نت وترتفع بوقتها." />
      <RouteOfDay />
      <ErrorBox error={list.error} />
      {!list.data ? <Loading /> : list.data.length === 0 ? <div className="card empty">ماكو حجوزات إلك هسه</div> : (
        <div className="stack">{list.data.map((b) => (
          <div key={b.id} className="card">
            <button className="btn ghost" style={{ width: '100%', justifyContent: 'space-between' }} onClick={() => setOpen(open === b.id ? null : b.id)} aria-expanded={open === b.id}>
              <span><b>{b.code}</b> — {b.customer}</span>
              <span className="badge">{STATUS[b.status] ?? b.status}</span>
            </button>
            <div className="hint">📅 {b.appointment} {b.start ?? SHIFT[b.shift ?? '']}{b.duration ? ' (' + b.duration + ' دقيقة)' : ''} · {b.address || 'بلا عنوان'}</div>
            {open === b.id && <One id={b.id} onChange={() => list.reload()} />}
          </div>
        ))}</div>
      )}
    </>
  )
}

function One({ id, onChange }: { id: string; onChange: () => void }) {
  const s = useSession()
  const d = useLoad(() => api<Booking>('/me/bookings/' + id), [id])
  const [waiting, setWaiting] = useState(0)
  const [origin, setOrigin] = useState('company')
  const [rep, setRep] = useState({ outcome: 'complete', stopReason: '', problems: '', extraRequests: '', siteCleaned: false, customerInformed: false })
  const refresh = useCallback(async () => {
    setWaiting(await pending(id))
    d.reload()
    onChange()
  }, [id, d, onChange])
  const b = d.data
  const f = b?.field
  const leader = b?.crew?.some((m) => m.role === 'leader' && m.accountId === s.me.id)
  const press = async () => {
    if (!f?.next) return
    const body: Record<string, unknown> = { stage: f.next, at: new Date().toISOString().replace(/\.\d+Z$/, 'Z'), ...(await here()) }
    if (f.next === 'departed') body.origin = origin
    queueStage(id, body) // ٤.٣ أول شي بالجهاز
    const errs = await flush()
    errs.forEach((m) => toast(m, true))
    if (!errs.length) toast(navigator.onLine ? 'انسجلت «' + STAGE_AR[f.next] + '»' : 'انحفظت بالجهاز — ترتفع لما يرجع النت')
    refresh()
  }
  const addPhotos = async (files: FileList | null) => {
    if (!files) return
    for (const file of Array.from(files)) await queuePhoto(id, file, new Date().toISOString().replace(/\.\d+Z$/, 'Z'))
    const errs = await flush()
    errs.forEach((m) => toast(m, true))
    refresh()
  }
  const sendReport = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/me/bookings/' + id + '/report', rep)
      toast('انحفظ التقرير')
      refresh()
    } catch (err) {
      toast(errMsg(err), true)
    }
  }
  if (!b || !f) return <Loading />
  return (
    <div className="stack" style={{ marginTop: 12 }}>
      <div>
        <a href={'tel:' + b.phone} dir="ltr">📞 {b.phone}</a>
        {b.lat != null && <> · <a href={'https://maps.google.com/?q=' + b.lat + ',' + b.lng} target="_blank" rel="noreferrer">🗺️ الخريطة</a></>}
      </div>
      <div className="hint">{b.lines?.filter((l) => !l.removed).map((l) => l.service + ': ' + l.name + ' × ' + l.qty).join(' · ')}{b.deviceCount ? ' · ' + b.deviceCount + ' جهاز، ' + b.vehicleType : ''}</div>
      {b.notes && <div className="hint">{b.notes}</div>}
      <div className="hint">الكادر: {b.crew?.map((m) => m.name + (m.role === 'leader' ? ' (ليدر)' : '')).join('، ')}</div>
      {waiting > 0 && <div className="badge warn">{waiting} بالجهاز تنتظر النت</div>}
      <FieldView f={f} photoBase={'/api/v1/me/bookings/' + id + '/photos/'} />
      {leader && f.next && (
        <div className="row">
          {f.next === 'departed' && (
            <select className="input" style={{ maxWidth: 180 }} value={origin} onChange={(e) => setOrigin(e.target.value)} aria-label="منين انطلقتوا">
              {Object.entries(ORIGIN_AR).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
            </select>
          )}
          <button className="btn primary" onClick={press}>{STAGE_AR[f.next]} ✓</button>
        </div>
      )}
      {leader && b.status === 'in_progress' && (
        <>
          <Field label={'صور «بعد الشغل» (أقل شي ' + f.minPhotos + ')'}>
            <input className="input" type="file" accept="image/*" capture="environment" multiple onChange={(e) => addPhotos(e.target.files)} />
          </Field>
          <form className="card stack" style={{ margin: 0 }} onSubmit={sendReport}>
            <b>تقرير العمل</b>
            <div className="row">
              <label className="row"><input type="radio" checked={rep.outcome === 'complete'} onChange={() => setRep({ ...rep, outcome: 'complete' })} /> مكتمل</label>
              <label className="row"><input type="radio" checked={rep.outcome === 'stopped'} onChange={() => setRep({ ...rep, outcome: 'stopped' })} /> متوقف</label>
            </div>
            {rep.outcome === 'stopped' && <Field label="سبب التوقف"><input className="input" value={rep.stopReason} onChange={(e) => setRep({ ...rep, stopReason: e.target.value })} /></Field>}
            <Field label="الأحداث والمشاكل"><textarea className="input" rows={2} value={rep.problems} onChange={(e) => setRep({ ...rep, problems: e.target.value })} /></Field>
            <Field label="طلبات إضافية من الزبون"><textarea className="input" rows={2} value={rep.extraRequests} onChange={(e) => setRep({ ...rep, extraRequests: e.target.value })} /></Field>
            <label className="row"><input type="checkbox" checked={rep.siteCleaned} onChange={(e) => setRep({ ...rep, siteCleaned: e.target.checked })} /> نظّفنا المكان</label>
            <label className="row"><input type="checkbox" checked={rep.customerInformed} onChange={(e) => setRep({ ...rep, customerInformed: e.target.checked })} /> عرّفنا الزبون بالشغل</label>
            <div className="actions"><button className="btn">{f.report ? 'تحديث التقرير' : 'حفظ التقرير'}</button></div>
          </form>
        </>
      )}
    </div>
  )
}

type RouteData = { ordered: (Booking & { fromPrev: number | null })[]; noLocation: Booking[]; start: { companyLat: number; companyLng: number } | null }

// ٧.٥ «رتّب مسار اليوم»: بساعة البداية ويا البعد بين المحطات، ورابط خرائط للمسار كله.
function RouteOfDay() {
  const [day, setDay] = useState(today())
  const [show, setShow] = useState(false)
  const r = useLoad(() => (show ? api<RouteData>('/me/bookings/route?date=' + day) : Promise.resolve(null)), [show, day])
  const maps = r.data && r.data.ordered.length > 0
    ? 'https://www.google.com/maps/dir/' + [...(r.data.start ? [r.data.start.companyLat + ',' + r.data.start.companyLng] : []), ...r.data.ordered.map((b) => b.lat + ',' + b.lng)].join('/')
    : null
  return (
    <div className="card" style={{ marginBottom: 16 }}>
      <div className="row">
        <input className="input" type="date" style={{ maxWidth: 180 }} value={day} onChange={(e) => setDay(e.target.value)} aria-label="اليوم" />
        <button className="btn" onClick={() => setShow(true)}>🗺️ رتّب مسار اليوم</button>
        {maps && <a className="btn sm" href={maps} target="_blank" rel="noreferrer">افتح المسار بالخرائط</a>}
      </div>
      {show && (!r.data ? <Loading /> : (
        <ol className="stack" style={{ marginTop: 8 }}>
          {r.data.ordered.map((b) => <li key={b.id}><b>{b.start}</b> {b.code} — {b.customer} · {b.address}{b.fromPrev != null && <span className="hint"> · {b.fromPrev < 1000 ? b.fromPrev + ' م' : (b.fromPrev / 1000).toFixed(1) + ' كم'} من اللي قبله</span>}</li>)}
          {r.data.noLocation.map((b) => <li key={b.id} className="hint">{b.start} {b.code} — {b.customer} (بلا موقع)</li>)}
          {r.data.ordered.length + r.data.noLocation.length === 0 && <div className="hint">ماكو حجوزات بهاليوم</div>}
        </ol>
      ))}
    </div>
  )
}
