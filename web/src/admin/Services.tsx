import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { useSession } from '../lib/session'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, today } from '../ui/kit'
import { AddButton, CancelButton, DeleteButton, EditButton, SaveButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

type Band = { upTo: number; amount: number }
type Params = { amount?: number; bands?: Band[]; minTotal?: number; included?: number; extra?: number }
type Price = { id: string; params: Params; from: string; to: string | null; reason?: string }
type Item = { id: string; code: string; nameAr: string; unitLabel: string | null; mode: string; sortOrder: number; active: boolean; current: Price | null; next?: Price }
type Svc = {
  id: string; code: string; nameAr: string; description: string | null; category: string; slaHours: number; durationMinutes: number; skills: string[]
  requiresDevices: boolean; minPhotos: number; ownerPositionId: string | null; ownerPosition: string | null; sortOrder: number; active: boolean; reason?: string | null; items: Item[]
}
type Opts = { categories: Record<string, string>; modes: Record<string, string>; positions: { id: string; name: string }[] }
type Skill = { id: string; nameAr: string }

const money = (n: number) => n.toLocaleString('en-US') + ' د.ع'
const banded = (m: string) => m === 'tiers' || m === 'steps' || m === 'volume'

function priceText(mode: string, p: Params | undefined, unit: string | null) {
  if (!p) return '—'
  if (mode === 'base_extra') return money(p.amount ?? 0) + ' لحد ' + p.included + ' ' + (unit ?? 'وحدة') + '، وكل زيادة ' + money(p.extra ?? 0)
  if (!banded(mode)) return money(p.amount ?? 0) + (mode === 'per_unit' ? ' / ' + (unit ?? 'وحدة') : '') + (p.minTotal ? ' (أقل شي ' + money(p.minTotal) + ')' : '')
  let prev = 0
  return (p.bands ?? []).map((b) => {
    const r = (b.upTo ? prev + '–' + b.upTo : prev + '+') + ': ' + money(b.amount)
    prev = b.upTo
    return r
  }).join(' · ') + ({ tiers: ' (لكل وحدة بشريحتها)', steps: ' (مبلغ الدرجة كامل)', volume: ' (كل الكمية بسعر شريحتها)' } as Record<string, string>)[mode]
}

// كتالوج الخدمات (قواعد الخدمات): التطوير يدير الخدمات وبنودها، والأسعار بتاريخ سريان للرئيس والنائب.
export default function Services() {
  const s = useSession()
  const canPrice = s.can('services.manage_prices')
  const data = useLoad(() => api<{ services: Svc[]; options: Opts }>('/services/manage'), [])
  const skills = useLoad(() => api<Skill[]>('/settings/lists/skills'), [])
  const [edit, setEdit] = useState<Svc | 'new' | null>(null)
  const [newItem, setNewItem] = useState<Svc | null>(null)
  const [pricing, setPricing] = useState<Item | null>(null)
  const [open, setOpen] = useState<string>('')
  const run = async (p: Promise<unknown>, ok: string) => {
    try {
      await p
      toast(ok)
      data.reload()
      return true
    } catch (e) {
      toast(errMsg(e), true)
      return false
    }
  }
  const toggle = async (path: string, name: string, active: boolean) => {
    if (active) {
      const reason = await askInput('إيقاف «' + name + '»', 'سبب الإيقاف')
      if (reason) run(post(path + '/active', { active: false, reason }), 'انوقف')
    } else run(post(path + '/active', { active: true }), 'رجع فعال')
  }
  const o = data.data?.options
  const skillName = (id: string) => skills.data?.find((k) => k.id === id)?.nameAr ?? '؟'
  return (
    <>
      <PageHead title="الخدمات وأسعارها" sub="الخدمة وإعداداتها وبنود أسعارها. السعر ما يتعدل ولا يرجع للماضي — تحط سعر جديد من تاريخ ويسكّر اللي قبله.">
        <AddButton what="خدمة" onClick={() => setEdit('new')} />
      </PageHead>
      <ErrorBox error={data.error ?? skills.error} />
      {!data.data || !o ? <Loading /> : data.data.services.length === 0 ? <Empty icon="🛠" title="ماكو خدمات بعد" reason="«+ إضافة خدمة» يسوي أول خدمة، وبعدين تضيف بنود أسعارها." /> : (
        <div className="stack">{data.data.services.map((sv) => (
          <div key={sv.id} className={'card' + (sv.active ? '' : ' inactive')}>
            <div className="spread">
              <button className="btn ghost" style={{ fontWeight: 600 }} onClick={() => setOpen(open === sv.id ? '' : sv.id)} aria-expanded={open === sv.id}>
                {open === sv.id ? '▾' : '▸'} {sv.nameAr} <Badge>{o.categories[sv.category]}</Badge>
                {!sv.active && <Badge tone="danger" title={sv.reason ?? ''}>موقوفة</Badge>}
              </button>
              <div className="row">
                <span className="hint">⏱ {sv.slaHours} ساعة · 🛠 {sv.durationMinutes} دقيقة · {sv.items.length} بند</span>
                <EditButton onClick={() => setEdit(sv)} />
                <button className={sv.active ? 'btn del' : 'btn sm soft'} onClick={() => toggle('/services/' + sv.id, sv.nameAr, sv.active)}>{sv.active ? '⏹ إيقاف' : '▶ إرجاع'}</button>
              </div>
            </div>
            {open === sv.id && (
              <div className="stack mt-3">
                <div className="hint">
                  الرمز <code>{sv.code}</code> · المسؤول: {sv.ownerPosition ?? '—'} · المهارات: {sv.skills.length ? sv.skills.map(skillName).join('، ') : '—'}
                  {' · '}{sv.requiresDevices ? 'تحتاج تفاصيل أجهزة' : 'بلا أجهزة'} · أقل صور: {sv.minPhotos}
                  {sv.description && <div>{sv.description}</div>}
                </div>
                <div className="table-wrap">
                  <table className="table">
                    <thead><tr><th>البند</th><th>النمط</th><th>السعر الحالي</th><th>القادم</th><th /></tr></thead>
                    <tbody>{sv.items.map((it) => (
                      <tr key={it.id} className={it.active ? '' : 'inactive'}>
                        <td>{it.nameAr} <code>{it.code}</code></td>
                        <td>{o.modes[it.mode]}{it.unitLabel ? ' (' + it.unitLabel + ')' : ''}</td>
                        <td>{it.current ? priceText(it.mode, it.current.params, it.unitLabel) : <Badge tone="warn">بلا سعر</Badge>}</td>
                        <td>{it.next ? <>من {it.next.from}: {priceText(it.mode, it.next.params, it.unitLabel)}</> : '—'}</td>
                        <td><div className="row">
                          {canPrice && it.active && <button className="btn sm primary" onClick={() => setPricing(it)}>💲 سعر</button>}
                          <EditButton onClick={async () => {
                            const name = await askInput('اسم البند', 'الاسم الجديد', 2)
                            if (name) run(put('/services/items/' + it.id, { nameAr: name, unitLabel: it.unitLabel ?? '', sortOrder: it.sortOrder }), 'انعدل')
                          }} />
                          <button className={it.active ? 'btn del' : 'btn sm soft'} onClick={() => toggle('/services/items/' + it.id, it.nameAr, it.active)}>{it.active ? '⏹ إيقاف' : '▶ إرجاع'}</button>
                        </div></td>
                      </tr>
                    ))}</tbody>
                  </table>
                </div>
                <div><AddButton sm what="بند سعر" onClick={() => setNewItem(sv)} /></div>
              </div>
            )}
          </div>
        ))}</div>
      )}
      {edit && o && <SvcForm sv={edit === 'new' ? null : edit} opts={o} skills={skills.data ?? []} onClose={() => setEdit(null)}
        onSave={async (body) => (await run(edit === 'new' ? post('/services', body) : put('/services/' + edit.id, body), 'انحفظت')) && setEdit(null)} />}
      {newItem && o && <ItemForm opts={o} onClose={() => setNewItem(null)}
        onSave={async (body) => (await run(post('/services/' + newItem.id + '/items', body), 'انضاف البند')) && setNewItem(null)} />}
      {pricing && <PriceForm item={pricing} onClose={() => setPricing(null)}
        onSave={async (body) => (await run(post('/services/items/' + pricing.id + '/prices', body), 'انحفظ السعر')) && setPricing(null)} />}
    </>
  )
}

function SvcForm({ sv, opts, skills, onClose, onSave }: { sv: Svc | null; opts: Opts; skills: Skill[]; onClose: () => void; onSave: (b: object) => void }) {
  const [f, setF] = useState({
    code: sv?.code ?? '', nameAr: sv?.nameAr ?? '', description: sv?.description ?? '', category: sv?.category ?? 'gps', slaHours: sv?.slaHours ?? 48, durationMinutes: sv?.durationMinutes ?? 60,
    skills: sv?.skills ?? [], requiresDevices: sv?.requiresDevices ?? false, minPhotos: sv?.minPhotos ?? 0, ownerPositionId: sv?.ownerPositionId ?? '', sortOrder: sv?.sortOrder ?? 0,
  })
  const set = (p: Partial<typeof f>) => setF({ ...f, ...p })
  return (
    <Modal title={sv ? 'تعديل ' + sv.nameAr : 'خدمة جديدة'} onClose={onClose}>
      <form className="stack" onSubmit={(e) => { e.preventDefault(); onSave(f) }}>
        <div className="grid2">
          {!sv && <Field label="الرمز (ثابت)" hint="إنكليزي صغير وأرقام و_"><input className="input" dir="ltr" value={f.code} onChange={(e) => set({ code: e.target.value })} /></Field>}
          <Field label="الاسم"><input className="input" value={f.nameAr} onChange={(e) => set({ nameAr: e.target.value })} /></Field>
          <Field label="النوع">
            <select className="input" value={f.category} onChange={(e) => set({ category: e.target.value })}>
              {Object.entries(opts.categories).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
            </select>
          </Field>
          <Field label="مدة الشغل التقديرية (دقائق)" hint="الحجز ياخذها افتراضياً، والتعارض بالوقت"><input className="input" type="number" min={15} max={720} step={15} value={f.durationMinutes} onChange={(e) => set({ durationMinutes: Number(e.target.value) })} /></Field>
          <Field label="وقت الالتزام (ساعات)" hint="الافتراضي 48"><input className="input" type="number" min={1} value={f.slaHours} onChange={(e) => set({ slaHours: Number(e.target.value) })} /></Field>
          <Field label="مسؤول الخدمة">
            <select className="input" value={f.ownerPositionId} onChange={(e) => set({ ownerPositionId: e.target.value })}>
              <option value="">— بلا —</option>
              {opts.positions.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
            </select>
          </Field>
          <Field label="أقل عدد صور للإنجاز"><input className="input" type="number" min={0} max={50} value={f.minPhotos} onChange={(e) => set({ minPhotos: Number(e.target.value) })} /></Field>
          <Field label="الترتيب"><input className="input" type="number" min={0} value={f.sortOrder} onChange={(e) => set({ sortOrder: Number(e.target.value) })} /></Field>
          <label className="check"><input type="checkbox" checked={f.requiresDevices} onChange={(e) => set({ requiresDevices: e.target.checked })} /> تحتاج تفاصيل الأجهزة (نوع وسيريال)</label>
        </div>
        <Field label="المهارات المطلوبة" hint={skills.length ? undefined : 'القائمة فاضية — تنضاف من «القوائم المرجعية» ← مهارات الفنيين'}>
          <div className="row">{skills.map((k) => (
            <label key={k.id} className="badge"><input type="checkbox" checked={f.skills.includes(k.id)}
              onChange={(e) => set({ skills: e.target.checked ? [...f.skills, k.id] : f.skills.filter((x) => x !== k.id) })} /> {k.nameAr}</label>
          ))}</div>
        </Field>
        <Field label="الوصف"><textarea className="input" rows={3} value={f.description} onChange={(e) => set({ description: e.target.value })} /></Field>
        <div className="actions"><SaveButton disabled={f.nameAr.trim().length < 2 || (!sv && !f.code)} /><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function ItemForm({ opts, onClose, onSave }: { opts: Opts; onClose: () => void; onSave: (b: object) => void }) {
  const [f, setF] = useState({ code: '', nameAr: '', unitLabel: '', mode: 'fixed', sortOrder: 0 })
  return (
    <Modal title="بند سعر جديد" onClose={onClose}>
      <form className="stack" onSubmit={(e) => { e.preventDefault(); onSave(f) }}>
        <div className="grid2">
          <Field label="الرمز (ثابت)"><input className="input" dir="ltr" value={f.code} onChange={(e) => setF({ ...f, code: e.target.value })} /></Field>
          <Field label="الاسم"><input className="input" value={f.nameAr} onChange={(e) => setF({ ...f, nameAr: e.target.value })} /></Field>
          <Field label="النمط (ثابت)" hint="ثابت: مبلغ واحد · بالوحدة: العدد × السعر · شرائح: كل شريحة بسعرها · درجات: الدرجة بمبلغها كامل · مقطوع + زيادة: مبلغ لحد كمية وبعدها لكل وحدة · حسب الكمية: كل الكمية بسعر شريحتها">
            <select className="input" value={f.mode} onChange={(e) => setF({ ...f, mode: e.target.value })}>
              {Object.entries(opts.modes).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
            </select>
          </Field>
          <Field label="اسم الوحدة" hint="جهاز، متر، لوح…"><input className="input" value={f.unitLabel} onChange={(e) => setF({ ...f, unitLabel: e.target.value })} /></Field>
        </div>
        <div className="actions"><SaveButton disabled={!f.code || f.nameAr.trim().length < 2}>إضافة</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function PriceForm({ item, onClose, onSave }: { item: Item; onClose: () => void; onSave: (b: object) => void }) {
  const cur = item.next?.params ?? item.current?.params
  const [amount, setAmount] = useState(cur?.amount ?? 0)
  const [minTotal, setMinTotal] = useState(cur?.minTotal ?? 0)
  const [bands, setBands] = useState<Band[]>(cur?.bands ?? [{ upTo: 0, amount: 0 }])
  const [included, setIncluded] = useState(cur?.included ?? 0)
  const [extra, setExtra] = useState(cur?.extra ?? 0)
  const [from, setFrom] = useState(today())
  const [reason, setReason] = useState('')
  const history = useLoad(() => api<Price[]>('/services/items/' + item.id + '/prices'), [item.id])
  const b = banded(item.mode)
  const setBand = (i: number, p: Partial<Band>) => setBands(bands.map((x, j) => (j === i ? { ...x, ...p } : x)))
  const params: Params = b ? { bands, minTotal } : item.mode === 'base_extra' ? { amount, included, extra } : { amount, minTotal }
  return (
    <Modal title={'سعر «' + item.nameAr + '»'} onClose={onClose}>
      <form className="stack" onSubmit={(e) => { e.preventDefault(); onSave({ params, from, reason }) }}>
        {!b ? (
          <div className="grid2">
            <Field label={item.mode === 'per_unit' ? 'سعر ال' + (item.unitLabel ?? 'وحدة') : item.mode === 'base_extra' ? 'المبلغ المقطوع' : 'المبلغ'}><input className="input" type="number" min={0} value={amount} onChange={(e) => setAmount(Number(e.target.value))} /></Field>
            {item.mode === 'base_extra' && <>
              <Field label={'الكمية المشمولة (' + (item.unitLabel ?? 'وحدة') + ')'} hint="المبلغ ينحسب كامل حتى لو الشغلة أقل"><input className="input" type="number" min={0} value={included} onChange={(e) => setIncluded(Number(e.target.value))} /></Field>
              <Field label="سعر كل وحدة زيادة"><input className="input" type="number" min={0} value={extra} onChange={(e) => setExtra(Number(e.target.value))} /></Field>
            </>}
            {item.mode === 'per_unit' && <Field label="أقل سعر للبند (اختياري)"><input className="input" type="number" min={0} value={minTotal} onChange={(e) => setMinTotal(Number(e.target.value))} /></Field>}
          </div>
        ) : (
          <div className="stack">
            <div className="hint">{({ tiers: 'كل وحدة تنحسب بسعر شريحتها.', steps: 'الكمية توقع بدرجة، وتاخذ مبلغ الدرجة كامل.', volume: 'الكمية توقع بشريحة، وكلها تنحسب بسعر وحدة الشريحة.' } as Record<string, string>)[item.mode]} آخر سطر «بلا حد» (0).</div>
            {bands.map((x, i) => (
              <div key={i} className="row" style={{ alignItems: 'flex-end' }}>
                <Field label="لحد (العدد)"><input className="input" type="number" min={0} value={x.upTo} disabled={i === bands.length - 1} onChange={(e) => setBand(i, { upTo: Number(e.target.value) })} /></Field>
                <Field label={item.mode === 'steps' ? 'مبلغ الدرجة' : 'سعر الوحدة'}><input className="input" type="number" min={0} value={x.amount} onChange={(e) => setBand(i, { amount: Number(e.target.value) })} /></Field>
                {bands.length > 1 && <DeleteButton label="🗑️ شيل" ok="شيل" confirm={'تشيل الشريحة ' + (i + 1) + '؟'} onConfirm={() => setBands(bands.filter((_, j) => j !== i).map((y, j, a) => (j === a.length - 1 ? { ...y, upTo: 0 } : y)))} />}
              </div>
            ))}
            <div><button type="button" className="btn soft sm" onClick={() => setBands([...bands.slice(0, -1), { ...bands[bands.length - 1], upTo: (bands[bands.length - 2]?.upTo ?? 0) + 1 }, { upTo: 0, amount: 0 }])}>+ سطر</button></div>
          </div>
        )}
        <div className="grid2">
          <Field label="يسري من" hint="اليوم أو بعده — ما يرجع للماضي"><input className="input" type="date" min={today()} value={from} onChange={(e) => setFrom(e.target.value)} /></Field>
          <Field label="السبب"><input className="input" value={reason} onChange={(e) => setReason(e.target.value)} placeholder="مثلاً: تسعيرة 2027" /></Field>
        </div>
        <div className="actions"><SaveButton disabled={reason.trim().length < 3}>حفظ السعر</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
      <h3>السجل</h3>
      {!history.data ? <Loading /> : history.data.length === 0 ? <Empty bare icon="💲" title="ماكو أسعار بعد" reason="البند بلا سعر — ما ينحجز لحد ما تحفظ سعر من فوگ." /> : (
        <ul className="stack">{history.data.map((p) => (
          <li key={p.id}>{p.from} → {p.to ?? 'مفتوح'}: {priceText(item.mode, p.params, item.unitLabel)} <span className="hint">({p.reason})</span></li>
        ))}</ul>
      )}
    </Modal>
  )
}
