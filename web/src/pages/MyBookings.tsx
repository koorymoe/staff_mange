import { useCallback, useEffect, useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { useSession } from '../lib/session'
import { ErrorBox, Field, Loading, PageHead, today } from '../ui/kit'
import { toast } from '../ui/toast'
import { FieldView, ORIGIN_AR, STAGE_AR, STAGES, type FieldInfo } from '../ui/bookingField'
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
  const all = list.data ?? []
  const day = today()
  // لون خط البطاقة = حالتها (تنعرف من نظرة): بالشغل أزرق، منجز أخضر، مسكّر رمادي
  const tone = (st: string) => (st === 'in_progress' ? 'is-info' : st === 'done' ? 'is-ok' : st === 'closed' ? 'is-muted' : 'is-info')
  const badge = (st: string) => (st === 'in_progress' ? 'primary' : st === 'done' ? 'ok' : '')
  return (
    <>
      <PageHead title="حجوزاتي" sub="الحجوزات اللي إنت بكادرها. الليدر يسجّل المراحل — تنحفظ بالجهاز إذا ماكو نت وترتفع وحدها." />
      {list.data && all.length > 0 && (
        <div className="stats">
          <div className="stat primary"><b>{all.filter((b) => b.appointment === day).length}</b><span>اليوم</span></div>
          <div className="stat"><b>{all.filter((b) => b.status === 'in_progress').length}</b><span>بالشغل هسه</span></div>
          <div className="stat ok"><b>{all.filter((b) => b.status === 'confirmed').length}</b><span>مثبّتة جاية</span></div>
        </div>
      )}
      <RouteOfDay />
      <ErrorBox error={list.error} />
      {!list.data ? <Loading /> : all.length === 0 ? <div className="card empty">ماكو حجوزات إلك هسه</div> : (
        <div className="stack">{all.map((b) => (
          <div key={b.id} className={'card ' + tone(b.status)}>
            <button className="booking-head" onClick={() => setOpen(open === b.id ? null : b.id)} aria-expanded={open === b.id}>
              <span className="spread" style={{ width: '100%' }}>
                <span className="code">{b.code}</span>
                <span className={'badge ' + badge(b.status)}>{STATUS[b.status] ?? b.status}</span>
              </span>
              <h2>{b.customer}</h2>
              <span className="meta">🕘 {b.appointment === day ? 'اليوم' : b.appointment} {b.start ?? SHIFT[b.shift ?? '']}{b.duration ? ' · ' + b.duration + ' دقيقة' : ''}</span>
              <span className="meta">📍 {b.address || 'بلا عنوان'}</span>
            </button>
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
  // المراحل بهالجولة: المنجزة ✓، والجاية هي «هسه»
  const doneNow = new Set(f.stages.filter((x) => x.round === f.round).map((x) => x.stage))
  const maps = b.lat != null ? 'https://maps.google.com/?q=' + b.lat + ',' + b.lng : null
  return (
    <div className="stack" style={{ marginTop: 14 }}>
      <div className="steps" style={{ ['--n' as string]: STAGES.length }} aria-label="مراحل الشغل">
        {STAGES.map((st, i) => {
          const cls = doneNow.has(st) ? 'done' : st === f.next ? 'now' : ''
          return <div key={st} className={'step ' + cls}><i>{cls === 'done' ? '✓' : i + 1}</i><span>{STAGE_AR[st]}</span></div>
        })}
      </div>
      {waiting > 0 && <div className="alert warn">{waiting} حركة محفوظة بالجهاز — ترتفع لما يرجع النت</div>}
      {leader && f.next && (
        <div className="stack" style={{ gap: 8 }}>
          {f.next === 'departed' && (
            <select className="input" value={origin} onChange={(e) => setOrigin(e.target.value)} aria-label="منين انطلقتوا">
              {Object.entries(ORIGIN_AR).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
            </select>
          )}
          <button className="btn primary lg block" onClick={press}>سجّل «{STAGE_AR[f.next]}» ✓</button>
        </div>
      )}
      <div className="grid2" style={{ gridTemplateColumns: maps ? '1fr 1fr' : '1fr' }}>
        <a className="btn" href={'tel:' + b.phone}>📞 اتصال <span dir="ltr" className="hint">{b.phone}</span></a>
        {maps && <a className="btn" href={maps} target="_blank" rel="noreferrer">🧭 الطريق</a>}
      </div>
      <dl className="facts">
        {!!b.lines?.some((l) => !l.removed) && <><dt>الشغل</dt><dd>{b.lines!.filter((l) => !l.removed).map((l) => l.service + ': ' + l.name + ' × ' + l.qty).join(' · ')}</dd></>}
        {!!b.deviceCount && <><dt>الأجهزة</dt><dd>{b.deviceCount} جهاز، {b.vehicleType}</dd></>}
        {b.notes && <><dt>ملاحظات</dt><dd>{b.notes}</dd></>}
        <dt>الكادر</dt><dd>{b.crew?.map((m) => m.name + (m.role === 'leader' ? ' (ليدر)' : '')).join('، ')}</dd>
      </dl>
      <details className="more">
        <summary>سجل المراحل والصور</summary>
        <FieldView f={f} photoBase={'/api/v1/me/bookings/' + id + '/photos/'} />
      </details>
      {leader && b.status === 'in_progress' && (
        <>
          <Field label={'صور «بعد الشغل» (أقل شي ' + f.minPhotos + ')'}>
            <input className="input" type="file" accept="image/*" capture="environment" multiple onChange={(e) => addPhotos(e.target.files)} />
          </Field>
          <form className="card flat stack" style={{ margin: 0, background: 'var(--surface-2)' }} onSubmit={sendReport}>
            <h3>📝 تقرير العمل</h3>
            <div className="seg" role="radiogroup" aria-label="نتيجة الشغل">
              <button type="button" className={rep.outcome === 'complete' ? 'on' : ''} onClick={() => setRep({ ...rep, outcome: 'complete' })}>✓ مكتمل</button>
              <button type="button" className={rep.outcome === 'stopped' ? 'on' : ''} onClick={() => setRep({ ...rep, outcome: 'stopped' })}>⏸ متوقف</button>
            </div>
            {rep.outcome === 'stopped' && <Field label="سبب التوقف"><input className="input" value={rep.stopReason} onChange={(e) => setRep({ ...rep, stopReason: e.target.value })} /></Field>}
            <Field label="الأحداث والمشاكل"><textarea className="input" rows={2} value={rep.problems} onChange={(e) => setRep({ ...rep, problems: e.target.value })} /></Field>
            <Field label="طلبات إضافية من الزبون"><textarea className="input" rows={2} value={rep.extraRequests} onChange={(e) => setRep({ ...rep, extraRequests: e.target.value })} /></Field>
            <label className="check"><input type="checkbox" checked={rep.siteCleaned} onChange={(e) => setRep({ ...rep, siteCleaned: e.target.checked })} /> نظّفنا المكان</label>
            <label className="check"><input type="checkbox" checked={rep.customerInformed} onChange={(e) => setRep({ ...rep, customerInformed: e.target.checked })} /> عرّفنا الزبون بالشغل</label>
            <button className="btn primary block">{f.report ? 'تحديث التقرير' : 'حفظ التقرير'}</button>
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
    <div className="card flat" style={{ marginBottom: 16, padding: 12 }}>
      <div className="row" style={{ flexWrap: 'nowrap' }}>
        <input className="input" type="date" style={{ flex: 1, minWidth: 0 }} value={day} onChange={(e) => setDay(e.target.value)} aria-label="اليوم" />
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
