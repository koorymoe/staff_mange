import { useCallback, useEffect, useState } from 'react'
import { api, ApiError } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { useSession } from '../lib/session'
import { Badge, Empty, ErrorBox, Field, Loading, PageHead, Stat, today } from '../ui/kit'
import { SaveButton } from '../ui/buttons'
import { toast } from '../ui/toast'
import { FieldView, ORIGIN_AR, STAGE_AR, STAGES, type FieldInfo } from '../ui/bookingField'
import { CHANGED, flush, isQueued, keep, queued, queuePhoto, queueReport, queueStage, type Item } from '../ui/fieldQueue'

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

// C13: فشل الاتصال نفسه (مو رد السيرفر) = رسالة عربية بدل «Failed to fetch»
const OFFLINE = 'ماكو اتصال بالسيرفر — تأكد من النت'
const net = <T,>(p: Promise<T>) => p.catch((e: unknown) => {
  throw e instanceof ApiError ? e : new Error(OFFLINE)
})
const nowISO = () => new Date().toISOString().replace(/\.\d+Z$/, 'Z')

// localNext (C13) المرحلة الجاية بعد اللي بالجهاز — نفس حساب السيرفر: بالترتيب، وبعد إعادة الفتح «إنجاز» بس.
function localNext(next: string, round: number, staged: string[]): string {
  let n = next
  for (const st of staged) {
    if (st !== n) continue
    n = round > 1 ? '' : (STAGES[STAGES.indexOf(st as (typeof STAGES)[number]) + 1] ?? '')
  }
  return n
}

// «حجوزاتي» للكادر (قواعد الحجوزات ٤، ٨.٢): الليدر يضغط المراحل بالترتيب، يصوّر، ويكتب التقرير — حتى بلا نت.
export default function MyBookings() {
  const me = useSession().me.id
  const [ver, setVer] = useState(0)
  const list = useLoad(() => net(api<Booking[]>('/me/bookings')), [ver])
  const rows = keep(me, 'list', list.data) // C13: بلا نت تبقى آخر نسخة
  const [open, setOpen] = useState<string | null>(null)
  const reload = useCallback(() => setVer((v) => v + 1), [])
  const sync = useCallback(async () => {
    const r = await flush(me)
    r.errors.forEach((m) => toast(m, true))
    if (r.sent || r.errors.length) reload()
  }, [me, reload])
  useEffect(() => {
    const first = window.setTimeout(sync, 0)
    window.addEventListener('online', sync)
    // C6: السيرفر چان واگف (مو النت) — محاولة كل دقيقة لحد ما يخلص الطابور
    const t = window.setInterval(() => { if (queued(me).length) sync() }, 60000)
    return () => { window.clearTimeout(first); window.removeEventListener('online', sync); window.clearInterval(t) }
  }, [sync, me])
  const all = rows ?? []
  const day = today()
  // لون خط البطاقة = حالتها (تنعرف من نظرة): بالشغل أزرق، منجز أخضر، مسكّر رمادي
  const tone = (st: string) => (st === 'in_progress' ? 'is-info' : st === 'done' ? 'is-ok' : st === 'closed' ? 'is-muted' : 'is-info')
  const badge = (st: string) => (st === 'in_progress' ? 'primary' : st === 'done' ? 'ok' : '')
  return (
    <>
      <PageHead title="حجوزاتي" sub="الحجوزات اللي إنت بكادرها. الليدر يسجّل المراحل — تنحفظ بالجهاز إذا ماكو نت وترتفع وحدها." />
      {rows && all.length > 0 && (
        <div className="stats">
          <Stat tone="blue" icon="📅" label="اليوم" value={all.filter((b) => b.appointment === day).length} />
          <Stat icon="🛠️" label="بالشغل هسه" value={all.filter((b) => b.status === 'in_progress').length} />
          <Stat tone="green" icon="✅" label="مثبّتة جاية" value={all.filter((b) => b.status === 'confirmed').length} />
        </div>
      )}
      <RouteOfDay />
      {list.error && rows ? <div className="alert warn">{OFFLINE} — هاي آخر نسخة انحملت، وضغطاتك تنحفظ بالجهاز</div> : <ErrorBox error={list.error} />}
      {!rows ? (list.error ? null : <Loading />) : all.length === 0 ? <Empty icon="🗓️" title="ماكو حجوزات إلك هسه" reason="الحجز يطلع هنا من ينحطّ اسمك بكادره." /> : (
        <div className="stack">{all.map((b) => (
          <div key={b.id} className={'card ' + tone(b.status)}>
            <button className="booking-head" onClick={() => setOpen(open === b.id ? null : b.id)} aria-expanded={open === b.id}>
              <span className="spread">
                <span className="code">{b.code}</span>
                <Badge tone={badge(b.status)}>{STATUS[b.status] ?? b.status}</Badge>
              </span>
              <h2>{b.customer}</h2>
              <span className="meta">🕘 {b.appointment === day ? 'اليوم' : b.appointment} {b.start ?? SHIFT[b.shift ?? '']}{b.duration ? ' · ' + b.duration + ' دقيقة' : ''}</span>
              <span className="meta">📍 {b.address || 'بلا عنوان'}</span>
            </button>
            {open === b.id && <One id={b.id} ver={ver} onChange={reload} />}
          </div>
        ))}</div>
      )}
    </>
  )
}

function One({ id, ver, onChange }: { id: string; ver: number; onChange: () => void }) {
  const s = useSession()
  const me = s.me.id
  const d = useLoad(() => net(api<Booking>('/me/bookings/' + id)), [id, ver])
  const b = keep(me, 'one:' + id, d.data)
  // الحركات اللي بعدها بالجهاز (تتحدث ويا كل تغيير بالطابور)
  const [q, setQ] = useState<Item[]>(() => queued(me, id))
  useEffect(() => {
    const on = () => setQ(queued(me, id))
    window.addEventListener(CHANGED, on)
    window.addEventListener('storage', on) // تبويب ثاني
    return () => { window.removeEventListener(CHANGED, on); window.removeEventListener('storage', on) }
  }, [me, id])
  const [busy, setBusy] = useState(false)
  const [origin, setOrigin] = useState('company')
  const [rep, setRep] = useState({ outcome: 'complete', stopReason: '', problems: '', extraRequests: '', siteCleaned: false, customerInformed: false })
  const f = b?.field
  const leader = b?.crew?.some((m) => m.role === 'leader' && m.accountId === me)
  // C13: الحالة والمرحلة الجاية والصور والتقرير = اللي بالسيرفر + اللي بالجهاز
  const staged = q.flatMap((x) => (x.kind === 'stage' ? [x.body.stage] : []))
  const next = f ? localNext(f.next, f.round, staged) : ''
  const status = staged.includes('finished') ? 'done' : staged.includes('started') ? 'in_progress' : b?.status
  const photosNow = (f?.photos.filter((p) => p.round === f.round).length ?? 0) + q.filter((x) => x.kind === 'photo').length
  const hasReport = !!f?.report || q.some((x) => x.kind === 'report')
  // run يحفظ بالجهاز ويحاول يرفع: يرجع true إذا ارتفعت هسه، false إذا بقت بالجهاز، null إذا السيرفر رفضها
  const run = async (seq: number) => {
    const r = await flush(me)
    r.errors.forEach((m) => toast(m, true))
    if (r.sent || r.errors.length) onChange()
    return isQueued(seq) ? false : r.errors.length ? null : true
  }
  const press = async () => {
    if (!f || !next || busy) return
    if (next === 'finished') { // ٥.١ نفس فحص السيرفر — حتى بلا نت ما ينحفظ «إنجاز» راح ينرفض
      const missing: string[] = []
      if (photosNow < f.minPhotos) missing.push('صور «بعد الشغل» (' + photosNow + ' من ' + f.minPhotos + ')')
      if (!hasReport) missing.push('تقرير العمل')
      if (missing.length) return toast('قبل «إنجاز» ناقص: ' + missing.join(' و'), true)
    }
    setBusy(true)
    try {
      const body: { stage: string; at: string } & Record<string, unknown> = { stage: next, at: nowISO(), ...(await here()) }
      if (next === 'departed') body.origin = origin
      const ok = await run(queueStage(me, id, body)) // ٤.٣ أول شي بالجهاز
      if (ok === true) toast('انسجلت «' + STAGE_AR[next] + '»')
      else if (ok === false) toast('انحفظت «' + STAGE_AR[next] + '» بالجهاز — ترتفع لما يرجع النت')
    } finally {
      setBusy(false)
    }
  }
  const addPhotos = async (input: HTMLInputElement) => {
    const files = Array.from(input.files ?? [])
    input.value = '' // نفس الصورة تنختار مرة ثانية
    if (!files.length) return
    let last = 0
    try {
      for (const file of files) last = await queuePhoto(me, id, file, nowISO())
    } catch {
      toast('ما گدرنا نحفظ الصورة بالجهاز — جرّب مرة ثانية', true)
    }
    if (!last) return
    const ok = await run(last)
    if (ok === true) toast('ارتفعت الصور')
    else if (ok === false) toast('انحفظت الصور بالجهاز — ترتفع لما يرجع النت')
  }
  const sendReport = async (e: React.FormEvent) => {
    e.preventDefault()
    const ok = await run(queueReport(me, id, rep)) // C13: التقرير مثل المراحل — بالجهاز أول
    if (ok === true) toast('انحفظ التقرير')
    else if (ok === false) toast('انحفظ التقرير بالجهاز — يرتفع لما يرجع النت')
  }
  if (!b || !f) return d.error ? <ErrorBox error={d.error} /> : <Loading />
  // المراحل بهالجولة: المنجزة ✓، والجاية هي «هسه»
  const doneNow = new Set([...f.stages.filter((x) => x.round === f.round).map((x) => x.stage), ...staged])
  const maps = b.lat != null ? 'https://maps.google.com/?q=' + b.lat + ',' + b.lng : null
  return (
    <div className="stack mt-3">
      <div className="steps" style={{ ['--n' as string]: STAGES.length }} aria-label="مراحل الشغل">
        {STAGES.map((st, i) => {
          const cls = doneNow.has(st) ? 'done' : st === next ? 'now' : ''
          return <div key={st} className={'step ' + cls}><i>{cls === 'done' ? '✓' : i + 1}</i><span>{STAGE_AR[st]}</span></div>
        })}
      </div>
      {d.error && <div className="alert warn">{OFFLINE} — هاي آخر نسخة انحملت</div>}
      {q.length > 0 && <div className="alert warn">{q.length} حركة محفوظة بالجهاز — ترتفع لما يرجع النت</div>}
      {leader && next && (
        <div className="stack gap-2">
          {next === 'departed' && (
            <Field label="منين انطلقتوا"><select className="input" value={origin} onChange={(e) => setOrigin(e.target.value)}>
              {Object.entries(ORIGIN_AR).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
            </select></Field>
          )}
          <button className="btn primary lg block" onClick={press} disabled={busy}>سجّل «{STAGE_AR[next]}» ✓</button>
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
      {leader && status === 'in_progress' && (
        <>
          {/* قبول 12-08: زر كاميرا عربي بدل «Choose Files / No file chosen» الإنگليزي */}
          <div className="row">
            <span>صور «بعد الشغل»: {photosNow} من أقل شي {f.minPhotos}</span>
            <label className="btn soft">📷 صوّر أو اختار صور<input type="file" accept="image/*" capture="environment" multiple hidden onChange={(e) => addPhotos(e.currentTarget)} /></label>
          </div>
          <form className="card flat stack mt-0" style={{ background: 'var(--surface-2)' }} onSubmit={sendReport}>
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
            <SaveButton className="block">{hasReport ? 'تحديث التقرير' : 'حفظ التقرير'}</SaveButton>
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
    <>
      <div className="filters">
        <Field label="اليوم"><input className="input" type="date" value={day} onChange={(e) => setDay(e.target.value)} /></Field>
        <button type="button" className="btn" onClick={() => setShow(true)}>🗺️ رتّب مسار اليوم</button>
        {maps && <a className="btn" href={maps} target="_blank" rel="noreferrer">افتح المسار بالخرائط</a>}
      </div>
      {show && (!r.data ? <Loading /> : r.data.ordered.length + r.data.noLocation.length === 0 ? (
        <Empty icon="🗺️" title="ماكو حجوزات بهاليوم" reason="المسار ينرتب من حجوزاتك بهاليوم — غيّر اليوم من فوگ." />
      ) : (
        <div className="card flat mb-4">
          <ol className="stack mt-0 mb-0">
            {r.data.ordered.map((b) => <li key={b.id}><b>{b.start}</b> {b.code} — {b.customer} · {b.address}{b.fromPrev != null && <span className="hint"> · {b.fromPrev < 1000 ? b.fromPrev + ' م' : (b.fromPrev / 1000).toFixed(1) + ' كم'} من اللي قبله</span>}</li>)}
            {r.data.noLocation.map((b) => <li key={b.id} className="hint">{b.start} {b.code} — {b.customer} (بلا موقع)</li>)}
          </ol>
        </div>
      ))}
    </>
  )
}
