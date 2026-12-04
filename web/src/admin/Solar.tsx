import { useEffect, useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Field, Loading, Modal, PageHead, fmtDateTime } from '../ui/kit'
import { toast } from '../ui/toast'
import { money } from './Finance'

// الطاقة الشمسية — المرحلة أ: الاستفسار (rules/SOLAR.md، مسودة ت٥٧).

type Tier = { tier: 'economy' | 'mid' | 'high'; min: number; max: number }
type Estimate = { minKw: number; maxKw: number; tiers: Tier[] }
type Dev = { type: string; count: number; condition?: string }
type Inquiry = {
  id: string; number: number; customerName: string; phone: string; area: string | null; note: string | null
  intake: { houseArea?: number; roofArea?: number; houseType?: string; roofObstacles?: boolean; obstaclesNote?: string; usage?: string; appliances?: Dev[] }
  estMinKw: number | null; estMaxKw: number | null; estTiers: Tier[]; siteVisitAt: string | null; answeredAt: string | null; createdBy: string; createdAt: string
  techId: string | null; tech: string | null; techOutcome: string | null; techNote: string | null; techAt: string | null; quoteGiven: boolean | null; quoteAmount: number | null
  verifiedBy: string | null; verifiedAt: string | null; qReached: boolean | null; qTechCalled: string | null; qIntent: string | null; qGotQuote: string | null; qQuoteFair: string | null; qNote: string | null
  stage: 'new' | 'tech_done' | 'closed'; overdue: boolean; mismatch: boolean
}

const TIER: Record<Tier['tier'], string> = { economy: 'اقتصادي', mid: 'وسط', high: 'غالي' }
const USAGE: Record<string, string> = { day_night: 'ليل ونهار', night: 'ليل', day: 'نهار' }
const OUTCOME: Record<string, string> = { just_asking: 'بس يستفسر', wants_install: 'يريد ينصب', no_answer: 'ما رد', not_interested: 'ما مهتم' }
const YN: Record<string, string> = { yes: 'اي', no: 'لا', unsure: 'ما متأكد' }
const STAGE: Record<Inquiry['stage'], [string, string]> = { new: ['ينتظر التقني', 'warn'], tech_done: ['ينتظر الجودة', 'primary'], closed: ['مسكّر', 'ok'] }

function EstimateBox({ e }: { e: { minKw: number | null; maxKw: number | null; tiers: Tier[] } }) {
  if (!e.maxKw) return <div className="hint">ضيف الأجهزة حتى يطلع التقدير.</div>
  return (
    <div className="calc">
      <div className="total"><span>الحجم التقريبي</span><b dir="ltr">{e.minKw}–{e.maxKw} kW</b></div>
      {e.tiers.length === 0 ? <div><span>الأسعار</span><b>ماكو جدول أسعار — تنضاف من الإعدادات</b></div>
        : e.tiers.map((t) => <div key={t.tier}><span>{TIER[t.tier]}</span><b>{t.min === t.max ? money(t.min) : money(t.min) + ' – ' + money(t.max)}</b></div>)}
    </div>
  )
}

// ═══ «استفسار طاقة شمسية» — أي موظف بالصلاحية ═══
export function SolarIntake() {
  const names = useLoad(() => api<{ list: string[] }>('/me/solar/appliances'), [])
  const mine = useLoad(() => api<{ list: Inquiry[] }>('/me/solar/inquiries'), [])
  const [f, setF] = useState({ customerName: '', phone: '', area: '', note: '', houseArea: '', roofArea: '', houseType: '', usage: '', obstacles: false, obstaclesNote: '', end: 'tech' as 'tech' | 'answered' | 'visit', visit: '' })
  const [devs, setDevs] = useState<Record<string, number>>({})
  const [est, setEst] = useState<Estimate | null>(null)
  const [busy, setBusy] = useState(false)
  const appliances = Object.entries(devs).filter(([, n]) => n > 0).map(([type, count]) => ({ type, count }))
  const key = JSON.stringify(appliances)
  useEffect(() => {
    let alive = true
    const t = setTimeout(() => {
      post<Estimate>('/me/solar/estimate', { appliances: JSON.parse(key) }).then((e) => alive && setEst(e)).catch(() => undefined)
    }, 250)
    return () => { alive = false; clearTimeout(t) }
  }, [key])
  const num = (v: string) => (v.trim() === '' ? undefined : Number(v))
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      await post('/me/solar/inquiries', {
        customerName: f.customerName, phone: f.phone, area: f.area, note: f.note, answered: f.end === 'answered',
        siteVisitAt: f.end === 'visit' && f.visit ? new Date(f.visit).toISOString() : '',
        intake: { houseArea: num(f.houseArea), roofArea: num(f.roofArea), houseType: f.houseType, usage: f.usage, roofObstacles: f.obstacles, obstaclesNote: f.obstaclesNote, appliances },
      })
      toast(f.end === 'visit' ? 'انسجل — وصل للتقنيين كموعد كشف' : f.end === 'answered' ? 'انسجل — يروح لأبو الجودة يتأكد' : 'انسجل — التقنيين يتصلون خلال 24 ساعة')
      setF({ ...f, customerName: '', phone: '', area: '', note: '', houseArea: '', roofArea: '', obstaclesNote: '', visit: '' })
      setDevs({})
      mine.reload()
    } catch (er) {
      toast(errMsg(er), true)
    } finally {
      setBusy(false)
    }
  }
  return (
    <>
      <PageHead title="☀️ استفسار طاقة شمسية" sub="اسأل الزبون بالمكالمة، والنظام يطلعلك حجم المنظومة وسعرها التقريبي." />
      <form className="stack" onSubmit={save}>
        <section className="card" style={{ margin: 0 }}>
          <h3 style={{ marginTop: 0 }}>👤 الزبون</h3>
          <div className="grid2">
            <Field label="الاسم"><input className="input" value={f.customerName} onChange={(e) => setF({ ...f, customerName: e.target.value })} /></Field>
            <Field label="الهاتف"><input className="input" dir="ltr" inputMode="tel" placeholder="07xxxxxxxxx" value={f.phone} onChange={(e) => setF({ ...f, phone: e.target.value })} /></Field>
            <Field label="المنطقة"><input className="input" value={f.area} onChange={(e) => setF({ ...f, area: e.target.value })} /></Field>
          </div>
        </section>
        <section className="card" style={{ margin: 0 }}>
          <h3 style={{ marginTop: 0 }}>🏠 البيت والسطح</h3>
          <div className="grid2">
            <Field label="مساحة البيت (م²)"><input className="input" type="number" min={0} value={f.houseArea} onChange={(e) => setF({ ...f, houseArea: e.target.value })} /></Field>
            <Field label="مساحة السطح (م²)"><input className="input" type="number" min={0} value={f.roofArea} onChange={(e) => setF({ ...f, roofArea: e.target.value })} /></Field>
            <Field label="نوع البيت"><input className="input" placeholder="بيت، شقة، محل…" value={f.houseType} onChange={(e) => setF({ ...f, houseType: e.target.value })} /></Field>
            <Field label="الاستعمال"><div className="seg" role="radiogroup" aria-label="الاستعمال" style={{ width: '100%' }}>
              {Object.entries(USAGE).map(([k, v]) => <button key={k} type="button" role="radio" aria-checked={f.usage === k} className={f.usage === k ? 'on' : ''} onClick={() => setF({ ...f, usage: k })}>{v}</button>)}
            </div></Field>
          </div>
          <label className="check"><input type="checkbox" checked={f.obstacles} onChange={(e) => setF({ ...f, obstacles: e.target.checked })} /><span>بالسطح عوائق (خزانات، ظل…)</span></label>
          {f.obstacles && <Field label="شنو العوائق"><input className="input" value={f.obstaclesNote} onChange={(e) => setF({ ...f, obstaclesNote: e.target.value })} /></Field>}
        </section>
        <section className="card" style={{ margin: 0 }}>
          <h3 style={{ marginTop: 0 }}>🔌 الأجهزة وعددها</h3>
          {names.data?.list.length === 0 && <div className="hint">جدول الأجهزة فاضي — يضيفه صاحب إعدادات الطاقة الشمسية.</div>}
          <div className="checklist">{names.data?.list.map((n) => (
            <div key={n}>
              <span>{n}</span>
              <span className="stepper">
                <button type="button" disabled={!devs[n]} onClick={() => setDevs({ ...devs, [n]: Math.max(0, (devs[n] ?? 0) - 1) })} aria-label={'نقّص ' + n}>−</button>
                <output>{devs[n] ?? 0}</output>
                <button type="button" onClick={() => setDevs({ ...devs, [n]: Math.min(100, (devs[n] ?? 0) + 1) })} aria-label={'زيد ' + n}>+</button>
              </span>
            </div>
          ))}</div>
        </section>
        <section className="card is-info" style={{ margin: 0 }}>
          <h3 style={{ marginTop: 0 }}>💡 التقدير التقريبي</h3>
          {est ? <EstimateBox e={est} /> : <Loading />}
          <div className="hint" style={{ marginTop: 6 }}>تقريبي للزبون — السعر الحقيقي بعد الكشف.</div>
        </section>
        <section className="card" style={{ margin: 0 }}>
          <h3 style={{ marginTop: 0 }}>📞 شنو صار بالمكالمة؟</h3>
          <div className="seg" role="radiogroup" aria-label="نهاية المكالمة" style={{ width: '100%' }}>
            <button type="button" role="radio" aria-checked={f.end === 'tech'} className={f.end === 'tech' ? 'on' : ''} onClick={() => setF({ ...f, end: 'tech' })}>يحتاج تقني</button>
            <button type="button" role="radio" aria-checked={f.end === 'visit'} className={f.end === 'visit' ? 'on' : ''} onClick={() => setF({ ...f, end: 'visit' })}>يريد كشف</button>
            <button type="button" role="radio" aria-checked={f.end === 'answered'} className={f.end === 'answered' ? 'on' : ''} onClick={() => setF({ ...f, end: 'answered' })}>جاوبته — يستفسر بس</button>
          </div>
          {f.end === 'visit' && <Field label="موعد الكشف"><input className="input" type="datetime-local" value={f.visit} onChange={(e) => setF({ ...f, visit: e.target.value })} /></Field>}
          <Field label="ملاحظة"><textarea className="input" rows={2} value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} /></Field>
          <div className="actions"><button className="btn primary lg block" disabled={busy || !f.customerName || !f.phone || (f.end === 'visit' && !f.visit)}>تسجيل الاستفسار</button></div>
        </section>
      </form>
      {mine.data && mine.data.list.length > 0 && <>
        <h2 style={{ margin: '20px 0 10px' }}>استفساراتي</h2>
        <div className="items">{mine.data.list.map((x) => (
          <div key={x.id} className={'card is-' + STAGE[x.stage][1]} style={{ margin: 0 }}>
            <div className="spread"><b>#{x.number} — {x.customerName}</b><span className={'badge ' + STAGE[x.stage][1]}>{STAGE[x.stage][0]}</span></div>
            <div className="hint">{fmtDateTime(x.createdAt)}{x.estMaxKw ? ' · ' + x.estMinKw + '–' + x.estMaxKw + ' kW' : ''}{x.techOutcome ? ' · التقني: ' + OUTCOME[x.techOutcome] : ''}</div>
          </div>
        ))}</div>
      </>}
    </>
  )
}

// ═══ «استفسارات الطاقة الشمسية» — التقني (solar.tech) وأبو الجودة (solar.verify) ═══
export function SolarAdmin({ mode }: { mode: 'tech' | 'verify' }) {
  const d = useLoad(() => api<{ list: Inquiry[] }>(mode === 'tech' ? '/solar/inquiries' : '/solar/verify'), [mode])
  const [stage, setStage] = useState<'open' | 'all'>('open')
  const [act, setAct] = useState<Inquiry | null>(null)
  const list = d.data?.list.filter((x) => stage === 'all' || x.stage !== 'closed') ?? []
  return (
    <>
      <PageHead title={mode === 'tech' ? '☀️ استفسارات الطاقة الشمسية' : '⭐ تأكيد استفسارات الطاقة الشمسية'}
        sub={mode === 'tech' ? 'استلم الاستفسار واتصل بالزبون خلال 24 ساعة، وسجّل شنو صار.' : 'اتصل بالزبون وتأكد: اتصل بيه التقني؟ انطوه عرض مناسب؟'} />
      <div className="row" role="tablist">
        <button role="tab" aria-selected={stage === 'open'} className={'btn' + (stage === 'open' ? ' primary' : '')} onClick={() => setStage('open')}>المفتوحة</button>
        <button role="tab" aria-selected={stage === 'all'} className={'btn' + (stage === 'all' ? ' primary' : '')} onClick={() => setStage('all')}>الكل (90 يوم)</button>
      </div>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : list.length === 0 ? <div className="card empty">ماكو استفسارات</div> : (
        <div className="items">{list.map((x) => (
          <div key={x.id} className={'card is-' + (x.mismatch || x.overdue ? 'danger' : STAGE[x.stage][1])} style={{ margin: 0 }}>
            <div className="spread"><code>#{x.number}</code><span className="row" style={{ gap: 6 }}>{x.overdue && <span className="badge danger">⏰ فاتت 24 ساعة</span>}{x.mismatch && <span className="badge danger">🚩 مفارقة</span>}<span className={'badge ' + STAGE[x.stage][1]}>{STAGE[x.stage][0]}</span></span></div>
            <h3 style={{ margin: '8px 0 2px' }}>{x.customerName}</h3>
            <a href={'tel:' + x.phone} dir="ltr" style={{ fontWeight: 700 }}>📞 {x.phone}</a>
            <dl className="facts" style={{ marginTop: 8 }}>
              {x.area && <><dt>المنطقة</dt><dd>{x.area}</dd></>}
              {x.siteVisitAt && <><dt>كشف</dt><dd>📅 {fmtDateTime(x.siteVisitAt)}</dd></>}
              {x.answeredAt && !x.siteVisitAt && <><dt>المكالمة</dt><dd>جاوبه الموظف — بس يستفسر</dd></>}
              {x.intake.usage && <><dt>الاستعمال</dt><dd>{USAGE[x.intake.usage]}</dd></>}
              {x.intake.appliances?.length ? <><dt>الأجهزة</dt><dd>{x.intake.appliances.map((a) => a.type + ' × ' + a.count).join('، ')}</dd></> : null}
              {x.estMaxKw ? <><dt>التقدير</dt><dd dir="ltr" style={{ textAlign: 'start' }}>{x.estMinKw}–{x.estMaxKw} kW</dd></> : null}
              <dt>سجّله</dt><dd>{x.createdBy} · {fmtDateTime(x.createdAt)}</dd>
              {x.tech && <><dt>التقني</dt><dd>{x.tech}{x.techOutcome && ' — ' + OUTCOME[x.techOutcome]}{x.quoteAmount != null && ' · عرض ' + money(x.quoteAmount)}</dd></>}
              {x.techNote && <><dt>حچيه</dt><dd>{x.techNote}</dd></>}
              {x.verifiedAt && <><dt>الجودة</dt><dd>{x.verifiedBy}: {x.qReached ? 'اتصل بيه التقني؟ ' + YN[x.qTechCalled ?? ''] + ' · ' + OUTCOME[x.qIntent ?? ''] + ' · العرض مناسب؟ ' + YN[x.qQuoteFair ?? ''] : 'ما وصل للزبون'}{x.qNote && ' — ' + x.qNote}</dd></>}
            </dl>
            <div className="actions">
              {mode === 'tech' && x.stage === 'new' && !x.techId && <button className="btn" onClick={() => post('/solar/inquiries/' + x.id + '/claim', {}).then(() => { toast('صار عليك'); d.reload() }, (e) => toast(errMsg(e), true))}>✋ آخذه</button>}
              {mode === 'tech' && x.stage === 'new' && <button className="btn primary" onClick={() => setAct(x)}>📞 سجّل الاتصال</button>}
              {mode === 'verify' && x.stage !== 'closed' && <button className="btn primary" onClick={() => setAct(x)}>⭐ اتصلت بالزبون</button>}
            </div>
          </div>
        ))}</div>
      )}
      {act && mode === 'tech' && <TechForm x={act} onClose={() => setAct(null)} onDone={d.reload} />}
      {act && mode === 'verify' && <VerifyForm x={act} onClose={() => setAct(null)} onDone={d.reload} />}
    </>
  )
}

function Choice({ label, opts, v, set }: { label: string; opts: Record<string, string>; v: string; set: (v: string) => void }) {
  return (
    <Field label={label}><div className="seg" role="radiogroup" aria-label={label} style={{ width: '100%' }}>
      {Object.entries(opts).map(([k, l]) => <button key={k} type="button" role="radio" aria-checked={v === k} className={v === k ? 'on' : ''} onClick={() => set(k)}>{l}</button>)}
    </div></Field>
  )
}

function TechForm({ x, onClose, onDone }: { x: Inquiry; onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ outcome: '', note: '', quoteGiven: false, quoteAmount: '' })
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/solar/inquiries/' + x.id + '/contact', { outcome: f.outcome, note: f.note, quoteGiven: f.quoteGiven, quoteAmount: f.quoteGiven && f.quoteAmount ? Number(f.quoteAmount) : null })
      toast('انسجل — يروح لأبو الجودة')
      onDone()
      onClose()
    } catch (er) {
      setErr(errMsg(er))
    }
  }
  return (
    <Modal title={'اتصال #' + x.number + ' — ' + x.customerName} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Choice label="النتيجة" opts={OUTCOME} v={f.outcome} set={(v) => setF({ ...f, outcome: v })} />
        <Field label="شنو حچيتوا"><textarea className="input" rows={3} value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} /></Field>
        <label className="check"><input type="checkbox" checked={f.quoteGiven} onChange={(e) => setF({ ...f, quoteGiven: e.target.checked })} /><span>انطيته عرض سعر</span></label>
        {f.quoteGiven && <Field label="مبلغ العرض (د.ع)"><input className="input" type="number" min={0} value={f.quoteAmount} onChange={(e) => setF({ ...f, quoteAmount: e.target.value })} /></Field>}
        <ErrorBox error={err} />
        <div className="actions"><button className="btn primary" disabled={!f.outcome}>حفظ</button></div>
      </form>
    </Modal>
  )
}

function VerifyForm({ x, onClose, onDone }: { x: Inquiry; onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ reached: true, techCalled: '', intent: '', gotQuote: '', quoteFair: '', note: '' })
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/solar/inquiries/' + x.id + '/verify', f)
      toast('تسكّر')
      onDone()
      onClose()
    } catch (er) {
      setErr(errMsg(er))
    }
  }
  return (
    <Modal title={'تأكيد #' + x.number + ' — ' + x.customerName} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Choice label="وصلت للزبون؟" opts={{ yes: 'اي', no: 'لا — ما رد' }} v={f.reached ? 'yes' : 'no'} set={(v) => setF({ ...f, reached: v === 'yes' })} />
        {f.reached && <>
          <Choice label="اتصل بيك التقني؟" opts={YN} v={f.techCalled} set={(v) => setF({ ...f, techCalled: v })} />
          <Choice label="شنو يريد؟" opts={{ just_asking: 'بس يستفسر', wants_install: 'يريد ينصب', not_interested: 'ما مهتم' }} v={f.intent} set={(v) => setF({ ...f, intent: v })} />
          <Choice label="انطوك عرض سعر؟" opts={YN} v={f.gotQuote} set={(v) => setF({ ...f, gotQuote: v })} />
          <Choice label="العرض مناسب للسوق؟" opts={YN} v={f.quoteFair} set={(v) => setF({ ...f, quoteFair: v })} />
        </>}
        <Field label="ملاحظة"><textarea className="input" rows={2} value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} /></Field>
        <ErrorBox error={err} />
        <div className="actions"><button className="btn primary" disabled={f.reached && (!f.techCalled || !f.intent || !f.gotQuote || !f.quoteFair)}>حفظ وتسكير</button></div>
      </form>
    </Modal>
  )
}

// ═══ الإعدادات (solar.settings) ═══
type App = { name: string; minKw: number; maxKw: number }
type Band = { kw: number; economy: number; mid: number; high: number }
const DEFAULTS = ['ثلاجة', 'مجمدة', 'مبردة', 'مكيف', 'غسالة', 'سخان ماء', 'مضخة ماء', 'تلفزيون', 'إنارة']

export function SolarSettings() {
  const d = useLoad(() => api<{ appliances: App[]; bands: Band[] }>('/solar/settings'), [])
  const [c, setC] = useState<{ appliances: App[]; bands: Band[] } | null>(null)
  const cur = c ?? (d.data ? { appliances: d.data.appliances.length ? d.data.appliances : DEFAULTS.map((name) => ({ name, minKw: 0, maxKw: 0 })), bands: d.data.bands } : null)
  const set = (x: { appliances: App[]; bands: Band[] }) => setC(x)
  const save = async () => {
    if (!cur) return
    try {
      await put('/solar/settings', { appliances: cur.appliances.filter((a) => a.name.trim() && a.maxKw > 0), bands: cur.bands })
      toast('انحفظت')
      setC(null)
      d.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  return (
    <>
      <PageHead title="⚙️ إعدادات الطاقة الشمسية" sub="منها يطلع التقدير التقريبي بالاستفسار: استهلاك كل جهاز، وسعر المنظومة لكل حجم.">
        <button className="btn primary" onClick={save} disabled={!c}>حفظ</button>
      </PageHead>
      <ErrorBox error={d.error} />
      {!cur ? <Loading /> : <div className="stack">
        <section className="card" style={{ margin: 0 }}>
          <h3 style={{ marginTop: 0 }}>🔌 استهلاك الأجهزة (كيلو واط)</h3>
          <div className="table-wrap"><table className="table keep">
            <thead><tr><th>الجهاز</th><th>أقل</th><th>أكثر</th></tr></thead>
            <tbody>{cur.appliances.map((a, i) => (
              <tr key={i}>
                <td><input className="input" value={a.name} onChange={(e) => set({ ...cur, appliances: cur.appliances.map((x, j) => (j === i ? { ...x, name: e.target.value } : x)) })} aria-label="الجهاز" /></td>
                <td><input className="input" type="number" step="any" min={0} value={a.minKw} onChange={(e) => set({ ...cur, appliances: cur.appliances.map((x, j) => (j === i ? { ...x, minKw: Number(e.target.value) } : x)) })} aria-label="أقل" /></td>
                <td><input className="input" type="number" step="any" min={0} value={a.maxKw} onChange={(e) => set({ ...cur, appliances: cur.appliances.map((x, j) => (j === i ? { ...x, maxKw: Number(e.target.value) } : x)) })} aria-label="أكثر" /></td>
              </tr>
            ))}</tbody>
          </table></div>
          <button className="btn sm" style={{ marginTop: 8 }} onClick={() => set({ ...cur, appliances: [...cur.appliances, { name: '', minKw: 0, maxKw: 0 }] })}>+ جهاز</button>
        </section>
        <section className="card" style={{ margin: 0 }}>
          <h3 style={{ marginTop: 0 }}>💰 سعر المنظومة حسب الحجم (د.ع)</h3>
          <div className="table-wrap"><table className="table keep">
            <thead><tr><th>الحجم kW</th><th>اقتصادي</th><th>وسط</th><th>غالي</th></tr></thead>
            <tbody>{cur.bands.map((b, i) => (
              <tr key={i}>{(['kw', 'economy', 'mid', 'high'] as const).map((k) => (
                <td key={k}><input className="input" type="number" step="any" min={0} value={b[k]} onChange={(e) => set({ ...cur, bands: cur.bands.map((x, j) => (j === i ? { ...x, [k]: Number(e.target.value) } : x)) })} aria-label={k} /></td>
              ))}</tr>
            ))}</tbody>
          </table></div>
          <button className="btn sm" style={{ marginTop: 8 }} onClick={() => set({ ...cur, bands: [...cur.bands, { kw: 0, economy: 0, mid: 0, high: 0 }] })}>+ حجم</button>
        </section>
      </div>}
    </>
  )
}
