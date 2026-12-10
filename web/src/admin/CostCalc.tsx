import { useEffect, useState } from 'react'
import { api, errMsg, post, put } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { useSession } from '../lib/session'
import { Empty, ErrorBox, Field, Loading, Modal, PageHead, Tabs } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { CustomerBox, Formulas, type CustomerPrice } from './PricingFormulas'

// «حساب الكلفة» القديم (CostCalcPage، نقل 12-10): تبويب كلفة الشبكات وكلفة الكاميرات. الحساب بالسيرفر وما ينحفظ.
type Bracket = { upTo: number; unitPrice: number }
type Item = { id: string; label: string; unit: string; mode: 'flat' | 'tiered' | 'bracket'; basePrice: number; includedQty: number; extraPerUnit: number; brackets: Bracket[]; note: string | null; sortOrder: number; active: boolean; reason: string | null }
type NetRes = { lines: { itemId: string; label: string; unit: string; quantity: number; unitPrice: number; basePart: number; extraQty: number; extraPart: number; total: number }[]; subtotal: number; discount: number; final: number; customer: CustomerPrice | null }
type CamRow = { normalCableMeters: string; vipCableMeters: string; heightAbove3m: boolean }
type CamRes = { rows: { index: number; base: number; placeMult: number; systemMult: number; heightMult: number; total: number }[]; cameraCount: number; cameras: number; extras: number; discount: number; final: number; note: string; customer: CustomerPrice | null }

const num = (v: number) => v.toLocaleString('en-US')
const describe = (it: Item) => it.mode === 'tiered' ? `لحد ${num(it.includedQty)} ${it.unit} ← ${num(it.basePrice)}، وكل ${it.unit} زايد ${num(it.extraPerUnit)}`
  : it.mode === 'bracket' ? it.brackets.map((b) => (b.upTo > 0 ? `لحد ${num(b.upTo)}` : 'وأكثر') + ` ← ${num(b.unitPrice)} لل${it.unit}`).join(' • ')
    : `${num(it.basePrice)} لل${it.unit} الواحد`

export default function CostCalc() {
  const can = useSession().can
  const [tab, setTab] = useState<'cost' | 'network' | 'camera' | 'prices' | 'formulas'>('cost')
  return (
    <>
      <PageHead variant="banner" icon={false} title="🧮 حساب الكلفة" sub="اختار شنو تريد تحسب. الحساب بالسيرفر — نفس الرقم لكل واحد يفتح الاستمارة، وما ينحفظ شي." />
      <Tabs label="الحاسبات" value={tab} onChange={setTab} items={[
        { key: 'cost', label: '🧮 حساب الكلفة' }, { key: 'network', label: '🌐 كلفة الشبكات' }, { key: 'camera', label: '📷 كلفة الكاميرات' },
        ...(can('costcalc.prices') ? [{ key: 'prices' as const, label: '⚙️ أسعار الشبكات' }] : []),
        ...(can('costcalc.formulas') ? [{ key: 'formulas' as const, label: '🧾 معادلات التسعير' }] : [])]} />
      {tab === 'cost' && <General />}
      {tab === 'network' && <Network />}
      {tab === 'camera' && <Camera />}
      {tab === 'prices' && <Prices />}
      {tab === 'formulas' && <Formulas />}
    </>
  )
}

function Network() {
  const d = useLoad(() => api<{ list: Item[] }>('/costcalc/network/items'), [])
  const [qty, setQty] = useState<Record<string, string>>({})
  const [discount, setDiscount] = useState('')
  const [res, setRes] = useState<NetRes | null>(null)
  const calc = async () => {
    const lines = Object.entries(qty).filter(([, v]) => Number(v) > 0).map(([itemId, v]) => ({ itemId, quantity: Number(v) }))
    try {
      setRes(await post<NetRes>('/costcalc/network/calc', { lines, discount: Number(discount) || 0 }))
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  if (d.error) return <ErrorBox error={d.error} />
  if (!d.data) return <Loading />
  return (
    <div className="stack">
      <div className="card stack">
        {d.data.list.length === 0 ? <Empty bare icon="🌐" title="ماكو فقرات تسعيرة مفعّلة" reason="المالك يضيف أسعار الشبكات من تبويب «أسعار الشبكات»." /> : d.data.list.map((it) => (
          <div key={it.id} className="cc-row">
            <div><b>{it.label}</b><small>{describe(it)}</small>{it.note && <small className="hint">{it.note}</small>}</div>
            <label className="row"><input className="input" type="number" min={0} placeholder="0" value={qty[it.id] ?? ''} aria-label={'كمية ' + it.label}
              onChange={(e) => setQty((p) => ({ ...p, [it.id]: e.target.value }))} /><span className="hint">{it.unit}</span></label>
          </div>
        ))}
        <div className="cc-row soft"><b>الخصم</b><input className="input" type="number" min={0} value={discount} onChange={(e) => setDiscount(e.target.value)} aria-label="الخصم" /></div>
        <div><button className="btn primary" onClick={calc} disabled={!Object.values(qty).some((v) => Number(v) > 0)}>🧮 احسب</button></div>
      </div>
      {res && <div className="card stack">
        <h3>النتيجة</h3>
        <div className="table-wrap"><table className="table">
          <thead><tr><th>الفقرة</th><th>الكمية</th><th>التفصيل</th><th>المبلغ</th></tr></thead>
          <tbody>{res.lines.map((l) => <tr key={l.itemId}><td>{l.label}</td><td>{num(l.quantity)} {l.unit}</td>
            <td className="hint">{l.extraPart > 0 ? `${num(l.basePart)} مقطوعة + ${num(l.extraQty)} × ${num(l.extraPart / l.extraQty)}` : l.unitPrice > 0 ? `${num(l.quantity)} × ${num(l.unitPrice)}` : 'مقطوعة'}</td><td><b>{num(l.total)}</b></td></tr>)}</tbody>
        </table></div>
        <Totals sub={res.subtotal} discount={res.discount} final={res.final} />
        <CustomerBox c={res.customer} />
      </div>}
    </div>
  )
}

function Totals({ sub, discount, final }: { sub: number; discount: number; final: number }) {
  return (
    <div className="cc-total">
      <span>المجموع: <b>{num(sub)}</b></span>
      {discount > 0 && <span className="danger-text">الخصم: {num(discount)}</span>}
      <strong>المبلغ النهائي: {num(final)} د.ع</strong>
    </div>
  )
}

const EXTRAS: [string, string][] = [['screenLarge43', 'تثبيت شاشة 43 وأكبر (عدد)'], ['screenSmall43', 'تثبيت شاشة أصغر من 43 (عدد)'], ['rack', 'تثبيت راك (عدد)'], ['board', 'تثبيت بورد (عدد)'],
  ['ipCameraChange', 'تغيير أو إضافة IP كاميرا (عدد)'], ['vipInternetMeters', 'مد كيبل انترنيت VIP (متر)'], ['normalInternetMeters', 'مد كيبل انترنيت عادي (متر)'], ['programming', 'البرمجة (مبلغ)'], ['other', 'غيرها (مبلغ)']]

function Camera() {
  const o = useLoad(() => api<{ placeTypes: string[]; systemTypes: string[]; note: string }>('/costcalc/camera/options'), [])
  const [place, setPlace] = useState('')
  const [system, setSystem] = useState('')
  const [rows, setRows] = useState<CamRow[]>([{ normalCableMeters: '', vipCableMeters: '', heightAbove3m: false }])
  const [extras, setExtras] = useState<Record<string, string>>({})
  const [discount, setDiscount] = useState('')
  const [res, setRes] = useState<CamRes | null>(null)
  const set = (i: number, p: Partial<CamRow>) => setRows((r) => r.map((x, k) => (k === i ? { ...x, ...p } : x)))
  const calc = async () => {
    try {
      setRes(await post<CamRes>('/costcalc/camera/calc', {
        placeType: place, systemType: system, discount: Number(discount) || 0,
        rows: rows.map((r) => ({ normalCableMeters: Number(r.normalCableMeters) || 0, vipCableMeters: Number(r.vipCableMeters) || 0, heightAbove3m: r.heightAbove3m })),
        extras: Object.fromEntries(EXTRAS.map(([k]) => [k, Number(extras[k]) || 0])),
      }))
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  if (o.error) return <ErrorBox error={o.error} />
  if (!o.data) return <Loading />
  return (
    <div className="stack">
      <div className="card stack">
        <div className="filters">
          <Field label="نوع المكان"><select className="input" value={place} onChange={(e) => setPlace(e.target.value)}><option value="">اختار…</option>{o.data.placeTypes.map((p) => <option key={p}>{p}</option>)}</select></Field>
          <Field label="نوع المنظومة"><select className="input" value={system} onChange={(e) => setSystem(e.target.value)}><option value="">اختار…</option>{o.data.systemTypes.map((p) => <option key={p}>{p}</option>)}</select></Field>
        </div>
        <div className="table-wrap"><table className="table">
          <thead><tr><th>#</th><th>كيبل عادي (متر)</th><th>كيبل VIP (متر)</th><th>فوگ 3 متر</th><th /></tr></thead>
          <tbody>{rows.map((r, i) => (
            <tr key={i}><td>{i + 1}</td>
              <td><input className="input" type="number" min={0} value={r.normalCableMeters} onChange={(e) => set(i, { normalCableMeters: e.target.value })} aria-label={'كيبل عادي ' + (i + 1)} /></td>
              <td><input className="input" type="number" min={0} value={r.vipCableMeters} onChange={(e) => set(i, { vipCableMeters: e.target.value })} aria-label={'كيبل VIP ' + (i + 1)} /></td>
              <td><input type="checkbox" checked={r.heightAbove3m} onChange={(e) => set(i, { heightAbove3m: e.target.checked })} aria-label={'ارتفاع ' + (i + 1)} /></td>
              <td>{rows.length > 1 && <button className="btn soft sm" onClick={() => setRows(rows.filter((_x, k) => k !== i))}>✕ شيل</button>}</td></tr>
          ))}</tbody>
        </table></div>
        <div><button className="btn soft sm" onClick={() => setRows([...rows, { normalCableMeters: '', vipCableMeters: '', heightAbove3m: false }])}>+ كاميرا</button></div>
        <h3>الأعمال الإضافية</h3>
        <div className="cc-extras">{EXTRAS.map(([k, l]) => <Field key={k} label={l}><input className="input" type="number" min={0} value={extras[k] ?? ''} onChange={(e) => setExtras({ ...extras, [k]: e.target.value })} /></Field>)}
          <Field label="الخصم"><input className="input" type="number" min={0} value={discount} onChange={(e) => setDiscount(e.target.value)} /></Field></div>
        <p className="hint">⚠️ {o.data.note}</p>
        <div><button className="btn primary" onClick={calc} disabled={!place || !system}>🧮 احسب</button></div>
      </div>
      {res && <div className="card stack">
        <h3>النتيجة · {res.cameraCount} كاميرا</h3>
        <div className="table-wrap"><table className="table">
          <thead><tr><th>#</th><th>سعر الأساس</th><th>المكان</th><th>المنظومة</th><th>الارتفاع</th><th>المبلغ</th></tr></thead>
          <tbody>{res.rows.map((r) => <tr key={r.index}><td>{r.index}</td><td>{num(r.base)}</td><td>×{r.placeMult}</td><td>×{r.systemMult}</td><td>×{r.heightMult}</td><td><b>{num(r.total)}</b></td></tr>)}</tbody>
        </table></div>
        <div className="cc-total"><span>الكاميرات: <b>{num(res.cameras)}</b></span><span>الإضافي: <b>{num(res.extras)}</b></span>
          {res.discount > 0 && <span className="danger-text">الخصم: {num(res.discount)}</span>}<strong>المبلغ النهائي: {num(res.final)} د.ع</strong></div>
        <CustomerBox c={res.customer} />
      </div>}
    </div>
  )
}

const MODE: Record<Item['mode'], string> = { flat: 'سعر للوحدة', tiered: 'مقطوع لحد كمية وبعدها زيادة', bracket: 'شرائح جملة' }

function Prices() {
  const d = useLoad(() => api<{ list: Item[] }>('/costcalc/network/prices'), [])
  const [edit, setEdit] = useState<Item | 'new' | null>(null)
  const stop = async (it: Item) => {
    try {
      if (it.active) {
        const reason = await askInput('إيقاف «' + it.label + '»', 'ليش توقف؟')
        if (!reason) return
        await post('/costcalc/network/prices/' + it.id + '/active', { active: false, reason })
      } else await post('/costcalc/network/prices/' + it.id + '/active', { active: true })
      toast('انحفظ')
      d.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  if (d.error) return <ErrorBox error={d.error} />
  if (!d.data) return <Loading />
  return (
    <div className="stack">
      <div className="spread"><p className="hint">الأسعار بالدينار. التعديل ينسجل بالتدقيق ويا السعر القديم، والإيقاف بسبب — ماكو حذف.</p>
        <button className="btn primary" onClick={() => setEdit('new')}>+ فقرة</button></div>
      {d.data.list.length === 0 ? <Empty icon="⚙️" title="ماكو فقرات" reason="«+ فقرة» تضيف أول سعر للحاسبة." /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>الفقرة</th><th>النمط</th><th>التسعيرة</th><th /></tr></thead>
          <tbody>{d.data.list.map((it) => <tr key={it.id} className={it.active ? '' : 'inactive'}><td>{it.label}{!it.active && <div className="hint">موقوفة: {it.reason}</div>}</td><td>{MODE[it.mode]}</td><td className="hint">{describe(it)}</td>
            <td><div className="row">{it.active && <button className="btn soft sm" onClick={() => setEdit(it)}>✏️ تعديل</button>}<button className={it.active ? 'btn del' : 'btn soft sm'} onClick={() => stop(it)}>{it.active ? '⏹ إيقاف' : '▶ إرجاع'}</button></div></td></tr>)}</tbody>
        </table></div>
      )}
      {edit && <PriceForm item={edit === 'new' ? null : edit} onClose={() => setEdit(null)} onDone={() => { setEdit(null); d.reload() }} />}
    </div>
  )
}

function PriceForm({ item, onClose, onDone }: { item: Item | null; onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ label: item?.label ?? '', unit: item?.unit ?? 'قطعة', mode: item?.mode ?? 'flat', basePrice: String(item?.basePrice ?? ''), includedQty: String(item?.includedQty ?? ''),
    extraPerUnit: String(item?.extraPerUnit ?? ''), note: item?.note ?? '', sortOrder: String(item?.sortOrder ?? 0) })
  const [br, setBr] = useState<{ upTo: string; unitPrice: string }[]>(item?.brackets.map((b) => ({ upTo: String(b.upTo), unitPrice: String(b.unitPrice) })) ?? [{ upTo: '', unitPrice: '' }])
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    const body = { label: f.label, unit: f.unit, mode: f.mode, basePrice: Number(f.basePrice) || 0, includedQty: Number(f.includedQty) || 0, extraPerUnit: Number(f.extraPerUnit) || 0,
      brackets: f.mode === 'bracket' ? br.map((b) => ({ upTo: Number(b.upTo) || 0, unitPrice: Number(b.unitPrice) || 0 })) : [], note: f.note, sortOrder: Number(f.sortOrder) || 0 }
    try {
      if (item) await put('/costcalc/network/prices/' + item.id, body)
      else await post('/costcalc/network/prices', body)
      toast('انحفظت')
      onDone()
    } catch (er) {
      toast(errMsg(er), true)
    }
  }
  return (
    <Modal title={item ? 'تعديل «' + item.label + '»' : 'فقرة سعر جديدة'} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="اسم الفقرة"><input className="input" value={f.label} onChange={(e) => setF({ ...f, label: e.target.value })} /></Field>
        <div className="filters">
          <Field label="الوحدة"><input className="input" value={f.unit} onChange={(e) => setF({ ...f, unit: e.target.value })} /></Field>
          <Field label="النمط"><select className="input" value={f.mode} onChange={(e) => setF({ ...f, mode: e.target.value as Item['mode'] })}>{Object.entries(MODE).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        </div>
        {f.mode !== 'bracket' && <Field label={f.mode === 'tiered' ? 'المبلغ المقطوع' : 'سعر الوحدة'}><input className="input" type="number" min={0} value={f.basePrice} onChange={(e) => setF({ ...f, basePrice: e.target.value })} /></Field>}
        {f.mode === 'tiered' && <div className="filters">
          <Field label="الكمية المشمولة"><input className="input" type="number" min={0} value={f.includedQty} onChange={(e) => setF({ ...f, includedQty: e.target.value })} /></Field>
          <Field label="سعر كل وحدة زايدة"><input className="input" type="number" min={0} value={f.extraPerUnit} onChange={(e) => setF({ ...f, extraPerUnit: e.target.value })} /></Field></div>}
        {f.mode === 'bracket' && <div className="stack">{br.map((b, i) => (
          <div key={i} className="row"><Field label="لحد كمية (0 = وأكثر)"><input className="input" type="number" min={0} value={b.upTo} onChange={(e) => setBr(br.map((x, k) => (k === i ? { ...x, upTo: e.target.value } : x)))} /></Field>
            <Field label="سعر الوحدة"><input className="input" type="number" min={0} value={b.unitPrice} onChange={(e) => setBr(br.map((x, k) => (k === i ? { ...x, unitPrice: e.target.value } : x)))} /></Field></div>))}
          <div><button type="button" className="btn soft sm" onClick={() => setBr([...br, { upTo: '', unitPrice: '' }])}>+ شريحة</button></div></div>}
        <Field label="ملاحظة (اختياري)"><input className="input" value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} /></Field>
        <div className="row"><button className="btn primary" disabled={f.label.trim().length < 2}>💾 حفظ</button><button type="button" className="btn" onClick={onClose}>إلغاء</button></div>
      </form>
    </Modal>
  )
}

// ═══ «حساب الكلفة» العام: نفس محرك أسعار الخدمات (POST /services/quote) اللي يحسب بيه الحجز والعرض —
// استفسار زبون، رقم تقريبي بأسعار اليوم، ما ينحفظ. ═══
type SvcItem = { id: string; code: string; nameAr: string; unitLabel: string | null; mode: string; current: unknown | null }
type Svc = { id: string; nameAr: string; category: string; items: SvcItem[] }
type Quote = { serviceId: string; lines: { item: string; name: string; qty: number; total: number }[]; total: number }
const CAT: Record<string, string> = { gps: '📍 جي بي اس', dashcam: '🎥 داش كام', cctv: '📹 كاميرات', solar: '☀️ طاقة شمسية', network: '🌐 شبكات', smart_home: '🏠 بيت ذكي', alarm: '🔥 إنذار', decor: '🎨 ديكور', other: '🔧 غيرها' }

function General() {
  const d = useLoad(() => api<Svc[]>('/services'), [])
  const [picked, setPicked] = useState<string[]>([])
  const [qty, setQty] = useState<Record<string, string>>({})
  const [discount, setDiscount] = useState('')
  const [res, setRes] = useState<Quote[] | null>(null)
  const [busy, setBusy] = useState(false)
  if (d.error) return <ErrorBox error={d.error} />
  if (!d.data) return <Loading />
  const svcs = d.data.filter((x) => x.items.some((i) => i.current))
  const toggle = (id: string) => { setPicked((p) => (p.includes(id) ? p.filter((x) => x !== id) : p.length >= 5 ? p : [...p, id])); setRes(null) }
  const key = (sid: string, code: string) => sid + ':' + code
  const calc = async () => {
    setBusy(true)
    try {
      const groups = picked.map((sid) => ({ serviceId: sid, lines: (svcs.find((x) => x.id === sid)?.items ?? []).filter((i) => Number(qty[key(sid, i.code)]) > 0).map((i) => ({ item: i.code, qty: Number(qty[key(sid, i.code)]) })) })).filter((g) => g.lines.length)
      setRes(await Promise.all(groups.map((g) => post<Quote>('/services/quote', g))))
    } catch (e) {
      toast(errMsg(e), true)
    } finally {
      setBusy(false)
    }
  }
  const sub = res?.reduce((a, q) => a + q.total, 0) ?? 0
  const disc = Math.min(Math.max(Number(discount) || 0, 0), sub)
  const final = sub - disc
  const count = res?.reduce((a, q) => a + q.lines.reduce((b, l) => b + l.qty, 0), 0) ?? 0
  const any = picked.some((sid) => (svcs.find((x) => x.id === sid)?.items ?? []).some((i) => Number(qty[key(sid, i.code)]) > 0))
  return (
    <div className="stack">
      <div className="card stack">
        <h3>1. اختيار نوع العمل <span className="hint">(حتى ٥)</span></h3>
        <p className="hint">اختار خدمة أو أكثر حتى تطلعلك بنودها. الأسعار نفسها اللي ينحسب بيها الحجز وعرض السعر اليوم.</p>
        {svcs.length === 0 ? <Empty bare icon="🧾" title="ماكو خدمات بأسعار سارية" reason="الأسعار تنحط من «الخدمات وأسعارها»." /> : (
          <div className="cc-chips">{svcs.map((x) => (
            <button key={x.id} type="button" className={'cc-chip' + (picked.includes(x.id) ? ' on' : '')} aria-pressed={picked.includes(x.id)} onClick={() => toggle(x.id)}>
              {(CAT[x.category] ?? '🔧').split(' ')[0]} {x.nameAr}</button>
          ))}</div>
        )}
      </div>
      {picked.length > 0 && <div className="card stack">
        <h3>2. إضافة العناصر</h3>
        {picked.map((sid) => {
          const x = svcs.find((v) => v.id === sid)
          if (!x) return null
          return (
            <div key={sid} className="stack">
              <b>{x.nameAr}</b>
              {x.items.filter((i) => i.current).map((i) => (
                <div key={i.id} className="cc-row">
                  <div><b>{i.nameAr}</b></div>
                  <label className="row"><input className="input" type="number" min={0} placeholder="0" value={qty[key(sid, i.code)] ?? ''} aria-label={'كمية ' + i.nameAr}
                    onChange={(e) => { setQty((p) => ({ ...p, [key(sid, i.code)]: e.target.value })); setRes(null) }} /><span className="hint">{i.unitLabel ?? 'قطعة'}</span></label>
                </div>
              ))}
            </div>
          )
        })}
        <div className="cc-row soft"><b>الخصم</b><input className="input" type="number" min={0} value={discount} onChange={(e) => setDiscount(e.target.value)} aria-label="الخصم" /></div>
        <div><button className="btn primary" onClick={calc} disabled={!any || busy}>🧮 احسب الكلفة التقريبية</button></div>
      </div>}
      {res && <div className="card stack">
        <h3>3. ملخص الكلفة التقريبية</h3>
        <div className="table-wrap"><table className="table">
          <thead><tr><th>الخدمة</th><th>البند</th><th>الكمية</th><th>المبلغ</th></tr></thead>
          <tbody>{res.flatMap((q) => q.lines.map((l) => <tr key={q.serviceId + l.item}><td>{svcs.find((x) => x.id === q.serviceId)?.nameAr}</td><td>{l.name}</td><td>{num(l.qty)}</td><td><b>{num(l.total)}</b></td></tr>))}</tbody>
        </table></div>
        <Totals sub={sub} discount={disc} final={final} />
        <GeneralCustomer cost={final} count={count} />
        <p className="hint">رقم تقريبي بأسعار اليوم — ما ينحفظ. الحجز أو عرض السعر هو اللي يثبّت السعر.</p>
      </div>}
    </div>
  )
}

// سعر الزبون لحساب الكلفة العام: المعادلة العامة على المبلغ النهائي (يتحدّث ويا الخصم)
function GeneralCustomer({ cost, count }: { cost: number; count: number }) {
  const [c, setC] = useState<CustomerPrice | null>(null)
  useEffect(() => {
    let live = true
    post<{ customer: CustomerPrice | null }>('/costcalc/price', { cost, count }).then((r) => { if (live) setC(r.customer) }).catch(() => { if (live) setC(null) })
    return () => { live = false }
  }, [cost, count])
  return <CustomerBox c={c} />
}
