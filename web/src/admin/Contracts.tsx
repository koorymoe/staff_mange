import { useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { api, post, put, errMsg } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, Tabs, fmtDate, fmtDateTime, today, type Tone } from '../ui/kit'
import { AddButton, CancelButton, SaveButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

type Line = { item: string; qty: number }
type Visit = { dueDate: string; status: 'pending' | 'booked' | 'failed'; bookingId: string | null; bookingCode: string | null; bookingStatus: string | null; error: string | null; at: string; settledAt: string | null }
type Contract = {
  id: string; code: string; customerId: string; customerCode: string; customer: string; phone: string; kindId: string; kind: string
  services: { serviceId: string; lines: Line[] }[]; serviceNames: string; deviceCount: number | null; vehicleType: string | null
  intervalMonths: number; nextVisit: string; opensOn: string; notes: string | null; active: boolean; stopReason: string | null
  createdBy: string; createdAt: string; last: Visit | null; visits?: Visit[]
}
type Svc = { id: string; nameAr: string; requiresDevices: boolean; items: { code: string; nameAr: string; unitLabel: string; current: boolean }[] }
type Opts = { kinds: { id: string; nameAr: string }[]; services: Svc[] }
type Cust = { id: string; code: string; name: string; phone: string }

const VISIT: Record<Visit['status'], [string, Tone]> = { pending: ['ينفتح هسه', 'warn'], booked: ['انحجز', 'ok'], failed: ['ما انفتح', 'danger'] }
const every = (n: number) => (n === 1 ? 'كل شهر' : n === 2 ? 'كل شهرين' : n <= 10 ? 'كل ' + n + ' أشهر' : 'كل ' + n + ' شهر')

// عقود الصيانة الدورية (rules/MAINTENANCE.md): قبل الموعد بأسبوع ينفتح حجز الزيارة لحاله.
export default function Contracts() {
  const s = useSession()
  const [params, setParams] = useSearchParams()
  const [stopped, setStopped] = useState(false)
  const [q, setQ] = useState('')
  const list = useLoad(() => api<Contract[]>('/contracts?q=' + encodeURIComponent(q) + (stopped ? '&stopped=1' : '')), [q, stopped])
  const [editing, setEditing] = useState<Contract | 'new' | null>(null)
  const open = params.get('open')
  const canManage = s.can('contracts.manage')
  return (
    <>
      <PageHead title="عقود الصيانة" sub="زبون عنده زيارة كل كم شهر: قبل موعدها بأسبوع النظام يفتح الحجز لحاله ويوصل للمنسّقين — دخل ثابت ما يعتمد على ذاكرة أحد.">
        {canManage && <AddButton what="عقد صيانة" onClick={() => setEditing('new')} />}
      </PageHead>
      <Tabs label="العقود" value={stopped ? 'stopped' : 'active'} onChange={(k) => setStopped(k === 'stopped')} items={[{ key: 'active', label: '🔄 الشغّالة' }, { key: 'stopped', label: '⏸️ الموقوفة' }]} />
      <div className="filters">
        <label className="field search"><span>بحث</span><input className="input" placeholder="🔍 رقم العقد، الزبون، هاتفه" value={q} onChange={(e) => setQ(e.target.value)} /></label>
      </div>
      <ErrorBox error={list.error} />
      {!list.data ? !list.error && <Loading /> : list.data.length === 0 ? <Empty title={stopped ? 'ماكو عقود موقوفة' : 'ماكو عقود صيانة بعد'} reason={q ? 'ماكو عقد يطابق البحث — امسحه وجرّب.' : stopped ? 'كل العقود شغّالة.' : 'سجّل عقد لزبون عنده زيارة دورية — حجزها ينفتح لحاله.'} /> : (
        <div className="items">{list.data.map((c) => {
          const soon = c.active && c.opensOn <= today()
          return (
            <button key={c.id} type="button" className={'card reqcard is-' + (!c.active ? 'muted' : c.last?.status === 'failed' ? 'danger' : soon ? 'warn' : 'info')} onClick={() => setParams({ open: c.id })}>
              <div className="spread"><code>{c.code}</code><Badge tone="primary">{every(c.intervalMonths)}</Badge></div>
              <b>{c.customer}</b>
              <div className="hint">{c.serviceNames}</div>
              {c.active ? (
                <div className="spread"><span>الزيارة الجاية: <b>{fmtDate(c.nextVisit)}</b></span><span className="hint">حجزها ينفتح {fmtDate(c.opensOn)}</span></div>
              ) : <div className="hint">موقوف: {c.stopReason}</div>}
              {c.last && <div className="row"><Badge tone={VISIT[c.last.status][1]}>آخر زيارة: {VISIT[c.last.status][0]}</Badge>{c.last.bookingCode && <code>{c.last.bookingCode}</code>}{c.last.error && <span className="hint" style={{ color: 'var(--danger-ink)' }}>{c.last.error}</span>}</div>}
            </button>
          )
        })}</div>
      )}
      {open && <Detail id={open} onClose={() => setParams({})} onEdit={(c) => { setParams({}); setEditing(c) }} onChanged={list.reload} />}
      {editing && <Edit c={editing === 'new' ? null : editing} onClose={() => setEditing(null)} onDone={() => { setEditing(null); list.reload() }} />}
    </>
  )
}

function Detail({ id, onClose, onEdit, onChanged }: { id: string; onClose: () => void; onEdit: (c: Contract) => void; onChanged: () => void }) {
  const s = useSession()
  const d = useLoad(() => api<Contract>('/contracts/' + id), [id])
  const run = async (p: Promise<unknown>, ok: string) => {
    try {
      await p
      toast(ok)
      d.reload()
      onChanged()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const stop = async () => {
    const reason = await askInput('إيقاف العقد', 'السبب (ما ينفتح إله حجز بعدها)')
    if (reason) run(post('/contracts/' + id + '/stop', { reason }), 'انوقف')
  }
  const resume = async () => {
    const next = await askInput('إرجاع العقد', 'موعد الزيارة الجاية (مثل ' + today() + ')', 10)
    if (next) run(post('/contracts/' + id + '/resume', { nextVisit: next.trim() }), 'رجع يشتغل')
  }
  const c = d.data
  return (
    <Modal title={c ? 'عقد ' + c.code : 'العقد'} onClose={onClose}>
      <ErrorBox error={d.error} />
      {!c ? !d.error && <Loading /> : (
        <div className="stack">
          <div className="row">{c.active ? <Badge tone="ok">شغّال</Badge> : <Badge>موقوف</Badge>}<Badge tone="primary">{every(c.intervalMonths)}</Badge><Badge>{c.kind}</Badge></div>
          <dl className="facts">
            <dt>الزبون</dt><dd>{c.customerCode} — {c.customer} · <a href={'tel:' + c.phone} dir="ltr">{c.phone}</a></dd>
            <dt>الزيارة</dt><dd>{c.serviceNames}{c.deviceCount ? ' · ' + c.deviceCount + ' جهاز (' + c.vehicleType + ')' : ''}</dd>
            {c.active && <><dt>الجاية</dt><dd><b>{fmtDate(c.nextVisit)}</b> — حجزها ينفتح {fmtDate(c.opensOn)}</dd></>}
            {!c.active && <><dt>سبب الإيقاف</dt><dd>{c.stopReason}</dd></>}
            {c.notes && <><dt>ملاحظات</dt><dd>{c.notes}</dd></>}
            <dt>سجّله</dt><dd>{c.createdBy} · {fmtDateTime(c.createdAt)}</dd>
          </dl>
          {s.can('contracts.manage') && (
            <div className="actions">
              {c.active && <button className="btn sm soft" onClick={() => onEdit(c)}>✏️ تعديل</button>}
              {c.active ? <button className="btn del" onClick={stop}>⏹ إيقاف</button> : <button className="btn soft sm" onClick={resume}>▶ إرجاع</button>}
            </div>
          )}
          <h3 className="mt-2">الزيارات</h3>
          {c.visits?.length ? (
            <ul className="list-rows">{c.visits.map((v) => (
              <li key={v.dueDate}>
                <span><b>{fmtDate(v.dueDate)}</b>{v.bookingCode && <> · <code>{v.bookingCode}</code></>}{v.error && <span className="hint" style={{ display: 'block', color: 'var(--danger-ink)' }}>{v.error}</span>}</span>
                <Badge tone={VISIT[v.status][1]}>{VISIT[v.status][0]}</Badge>
              </li>
            ))}</ul>
          ) : <Empty bare title="بعد ما انفتحت زيارة" reason="حجز الزيارة ينفتح لحاله قبل موعدها بأسبوع." />}
        </div>
      )}
    </Modal>
  )
}

function Edit({ c, onClose, onDone }: { c: Contract | null; onClose: () => void; onDone: () => void }) {
  const opts = useLoad(() => api<Opts>('/contracts-options'), [])
  const [cq, setCq] = useState('')
  const found = useLoad(() => (!c && cq.trim().length >= 2 ? api<Cust[]>('/contracts-customers?q=' + encodeURIComponent(cq)) : Promise.resolve([] as Cust[])), [cq, c])
  const [cust, setCust] = useState<Cust | null>(c ? { id: c.customerId, code: c.customerCode, name: c.customer, phone: c.phone } : null)
  const [kind, setKind] = useState(c?.kindId ?? '')
  const [interval, setInterval] = useState(c?.intervalMonths ?? 6)
  const [next, setNext] = useState(c?.nextVisit ?? '')
  const [notes, setNotes] = useState(c?.notes ?? '')
  const [devices, setDevices] = useState(c?.deviceCount ?? 1)
  const [vehicle, setVehicle] = useState(c?.vehicleType ?? '')
  const [qty, setQty] = useState<Record<string, number>>(() => {
    const m: Record<string, number> = {}
    c?.services.forEach((sv) => sv.lines.forEach((l) => { m[sv.serviceId + ':' + l.item] = l.qty }))
    return m
  })
  const [busy, setBusy] = useState(false)
  const chosen = (opts.data?.services ?? []).map((sv) => ({ s: sv, lines: sv.items.filter((it) => (qty[sv.id + ':' + it.code] ?? 0) > 0).map((it) => ({ item: it.code, qty: qty[sv.id + ':' + it.code] })) })).filter((x) => x.lines.length > 0)
  const needDevices = chosen.some((x) => x.s.requiresDevices)
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!cust) return
    setBusy(true)
    try {
      const body = { customerId: cust.id, kindId: kind, intervalMonths: interval, nextVisit: next, notes, services: chosen.map((x) => ({ serviceId: x.s.id, lines: x.lines })), ...(needDevices ? { deviceCount: devices, vehicleType: vehicle } : {}) }
      if (c) await put('/contracts/' + c.id, body)
      else await post('/contracts', body)
      toast(c ? 'انحفظ التعديل' : 'انسجل العقد — حجز أول زيارة ينفتح قبلها بأسبوع')
      onDone()
    } catch (err) {
      toast(errMsg(err), true)
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal title={c ? 'تعديل العقد ' + c.code : 'عقد صيانة جديد'} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <ErrorBox error={opts.error} />
        {cust ? (
          <div className="row">الزبون: <b>{cust.name}</b> <span dir="ltr">{cust.phone}</span> {!c && <button type="button" className="btn soft sm" onClick={() => setCust(null)}>تغيير</button>}</div>
        ) : (
          <Field label="الزبون" hint="بحث بالاسم أو الهاتف أو الكود">
            <input className="input" placeholder="بحث عن زبون" value={cq} onChange={(e) => setCq(e.target.value)} autoFocus />
            <div className="stack">{found.data?.map((x) => (
              <button type="button" key={x.id} className="btn ghost sm" style={{ justifyContent: 'flex-start' }} onClick={() => setCust(x)}>{x.code} — {x.name} <span dir="ltr">{x.phone}</span></button>
            ))}</div>
          </Field>
        )}
        <div className="grid2">
          <Field label="كل كم شهر">
            <select className="input" value={interval} onChange={(e) => setInterval(Number(e.target.value))}>
              {Array.from({ length: 24 }, (_, i) => i + 1).map((n) => <option key={n} value={n}>{every(n)}</option>)}
            </select>
          </Field>
          <Field label="الزيارة الجاية" hint="حجزها ينفتح قبلها بأسبوع"><input className="input" type="date" min={today()} value={next} onChange={(e) => setNext(e.target.value)} /></Field>
          <Field label="نوع الحجز">
            <select className="input" value={kind} onChange={(e) => setKind(e.target.value)}>
              <option value="">— اختار —</option>
              {opts.data?.kinds.map((k) => <option key={k.id} value={k.id}>{k.nameAr}</option>)}
            </select>
          </Field>
        </div>
        <Field label="شنو يتسوّى بكل زيارة" hint="السعر يتثبت بسعر يوم فتح الحجز">
          <div className="stack">{opts.data?.services.map((sv) => (
            <div key={sv.id}><b>{sv.nameAr}</b>
              <div className="row">{sv.items.filter((it) => it.current).map((it) => (
                <label key={it.code} className="row">{it.nameAr}
                  <input className="input" style={{ width: 80 }} type="number" min={0} step="any" value={qty[sv.id + ':' + it.code] ?? 0}
                    onChange={(e) => setQty({ ...qty, [sv.id + ':' + it.code]: Number(e.target.value) })} aria-label={sv.nameAr + ' ' + it.nameAr} />
                  {it.unitLabel}
                </label>
              ))}</div>
            </div>
          ))}</div>
        </Field>
        {needDevices && (
          <div className="grid2">
            <Field label="عدد الأجهزة"><input className="input" type="number" min={1} value={devices} onChange={(e) => setDevices(Number(e.target.value))} /></Field>
            <Field label="نوع المركبة"><input className="input" value={vehicle} onChange={(e) => setVehicle(e.target.value)} /></Field>
          </div>
        )}
        <Field label="ملاحظات العقد" hint="تنكتب بكل حجز زيارة"><textarea className="input" rows={2} maxLength={1000} value={notes} onChange={(e) => setNotes(e.target.value)} /></Field>
        <div className="actions"><SaveButton busy={busy} disabled={!cust || !kind || !next || chosen.length === 0 || (needDevices && vehicle.trim().length < 2)}>{c ? 'حفظ' : 'تسجيل العقد'}</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}
