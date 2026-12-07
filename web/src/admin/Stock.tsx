import { useState } from 'react'
import { api, post, put, upload, errMsg } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, Tabs, fmtDateTime } from '../ui/kit'
import { AddButton, CancelButton, EditButton, SaveButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

type Location = { id: string; code: string; nameAr: string; unitCode: string | null; unit: string | null; active: boolean; reason?: string | null }
type Product = {
  id: string; code: string; nameAr: string; model: string | null; unitLabel: string; categoryId: string | null; category: string | null; specs: string | null
  imageId: string | null; defaultPrice: number; minQty: number; active: boolean; reason?: string | null; total: number; byLocation?: Record<string, number>; belowMin: boolean
}
type Move = { id: number; product: string; location: string; qty: number; kind: string; kindAr: string; target: string | null; booking: string | null; account: string | null; ref: string | null; unitCost: number | null; reason: string | null; by: string; at: string }
type Opt = { id: string; nameAr: string }

const KINDS: Record<string, string> = { receive: 'استلام', issue: 'صرف', return: 'إرجاع', transfer: 'نقل', adjust: 'تسوية' }
const TARGETS: Record<string, string> = { booking: 'حجز', project: 'مشروع', employee: 'موظف', other: 'غيره' }
const num = (n: number) => n.toLocaleString('ar-IQ-u-nu-latn')

// «المخزن» (قواعد المخزن ٢): المنتجات والمواد، الرصيد من الحركات بكل موقع، والحد الأدنى.
export default function Stock() {
  const s = useSession()
  const manage = s.can('stock.products')
  // مراجعة الهجوم C10: «حركة» (POST /stock/moves) لحامل stock.move بس — الشوف وحده قراءة
  const canMove = s.can('stock.move')
  const [q, setQ] = useState(() => new URLSearchParams(location.search).get('q') ?? '')
  const [tab, setTab] = useState<'balance' | 'moves' | 'locations'>('balance')
  const prods = useLoad(() => api<{ list: Product[] }>('/stock/products?all=' + (manage ? '1' : '0') + '&q=' + encodeURIComponent(q)), [q])
  const locs = useLoad(() => api<{ list: Location[] }>('/stock/locations?all=1'), [])
  const [moving, setMoving] = useState<Product | null>(null)
  const [editing, setEditing] = useState<Product | 'new' | null>(null)
  const [history, setHistory] = useState('')
  const run = async (p: Promise<unknown>, ok: string, after?: () => void) => {
    try {
      await p
      toast(ok)
      prods.reload()
      locs.reload()
      after?.()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const active = (kind: 'products' | 'locations', id: string, name: string, on: boolean) => async () => {
    if (on) return run(post('/stock/' + kind + '/' + id + '/active', { active: true }), 'رجع')
    const reason = await askInput('إيقاف «' + name + '»', 'السبب')
    if (reason) run(post('/stock/' + kind + '/' + id + '/active', { active: false, reason }), 'انوقف')
  }
  const liveLocs = locs.data?.list.filter((l) => l.active) ?? []
  return (
    <>
      <PageHead title="المخزن" sub="الرصيد من الحركات بس — ما ينكتب باليد وما ينزل تحت الصفر بأي موقع. تگدر تتحرك بمواقع وحدتك.">
        {manage && <AddButton what="منتج / مادة" onClick={() => setEditing('new')} />}
      </PageHead>
      <ErrorBox error={prods.error ?? locs.error} />
      <Tabs label="المخزن" value={tab} onChange={setTab} items={[{ key: 'balance', label: 'الرصيد' }, { key: 'moves', label: 'الحركات' }, { key: 'locations', label: 'المواقع' }]} />

      {tab === 'balance' && (
        <>
          <div className="filters">
            <label className="field search"><span>بحث</span><input className="input" placeholder="🔍 الاسم، الرمز، الموديل" value={q} onChange={(e) => setQ(e.target.value)} /></label>
          </div>
          {!prods.data || !locs.data ? <Loading /> : prods.data.list.length === 0 ? <Empty icon="📦" title="ماكو منتجات" reason={q ? 'ماكو منتج يطابق البحث — امسحه وجرّب.' : manage ? '«+ إضافة منتج / مادة» يسجّل أول منتج.' : 'ما انضاف منتج للمخزن بعد.'} /> : (
            <div className="table-wrap"><table className="table">
              <thead><tr><th>المنتج</th><th>المجموع</th>{liveLocs.map((l) => <th key={l.id}>{l.nameAr}</th>)}<th>الحد</th><th /></tr></thead>
              <tbody>{prods.data.list.map((p) => (
                <tr key={p.id} className={p.active ? '' : 'inactive'}>
                  <td>{p.nameAr} <code>{p.code}</code>{p.model && <div className="hint">{p.model}{p.category ? ' · ' + p.category : ''}</div>}</td>
                  <td><b>{num(p.total)}</b> {p.unitLabel} {p.belowMin && <Badge tone="danger">تحت الحد</Badge>}</td>
                  {liveLocs.map((l) => <td key={l.id}>{num(p.byLocation?.[l.id] ?? 0)}</td>)}
                  <td>{p.minQty ? num(p.minQty) : '—'}</td>
                  <td><div className="row">
                    {canMove && <button className="btn sm primary" onClick={() => setMoving(p)}>⇄ حركة</button>}
                    <button className="btn soft sm" onClick={() => { setHistory(p.id); setTab('moves') }}>📜 السجل</button>
                    {manage && <EditButton onClick={() => setEditing(p)} />}
                    {manage && <button className={p.active ? 'btn del' : 'btn sm soft'} onClick={active('products', p.id, p.nameAr, !p.active)}>{p.active ? '⏹ إيقاف' : '▶ إرجاع'}</button>}
                  </div></td>
                </tr>
              ))}</tbody>
            </table></div>
          )}
        </>
      )}

      {tab === 'moves' && <Moves product={history} products={prods.data?.list ?? []} onPick={setHistory} />}
      {tab === 'locations' && locs.data && <Locations list={locs.data.list} manage={manage} run={run} active={active} />}

      {moving && canMove && <MoveForm p={moving} locs={liveLocs} onClose={() => setMoving(null)} onSave={(b) => run(post('/stock/moves', b), 'انسجلت الحركة', () => setMoving(null))} />}
      {editing && <ProductForm p={editing === 'new' ? null : editing} onClose={() => setEditing(null)} run={run} />}
    </>
  )
}

function Moves({ product, products, onPick }: { product: string; products: Product[]; onPick: (id: string) => void }) {
  const m = useLoad(() => api<{ list: Move[] }>('/stock/moves?product=' + product), [product])
  return (
    <>
      <div className="filters">
        <Field label="المنتج">
          <select className="input" value={product} onChange={(e) => onPick(e.target.value)}>
            <option value="">كل المنتجات (آخر 300)</option>{products.map((p) => <option key={p.id} value={p.id}>{p.nameAr}</option>)}
          </select>
        </Field>
      </div>
      <ErrorBox error={m.error} />
      {!m.data ? <Loading /> : m.data.list.length === 0 ? <Empty icon="📜" title="ماكو حركات" reason={product ? 'هالمنتج ما تحرّك بعد.' : 'ما انسجلت أي حركة بالمخزن بعد.'} /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>الوقت</th><th>المنتج</th><th>الموقع</th><th>الحركة</th><th>الكمية</th><th>لـ / المرجع</th><th>منو</th></tr></thead>
          <tbody>{m.data.list.map((x) => (
            <tr key={x.id}>
              <td>{fmtDateTime(x.at)}</td><td>{x.product}</td><td>{x.location}</td><td>{x.kindAr}</td>
              <td dir="ltr" style={{ color: x.qty < 0 ? 'var(--danger)' : undefined }}>{x.qty > 0 ? '+' : ''}{num(x.qty)}</td>
              <td>{x.target && TARGETS[x.target] + ': '}{x.booking ?? x.account ?? ''}{x.ref ? ' ' + x.ref : ''}{x.reason && <div className="hint">{x.reason}</div>}{x.unitCost != null && <div className="hint">كلفة الوحدة {num(x.unitCost)}</div>}</td>
              <td>{x.by}</td>
            </tr>
          ))}</tbody>
        </table></div>
      )}
    </>
  )
}

function MoveForm({ p, locs, onClose, onSave }: { p: Product; locs: Location[]; onClose: () => void; onSave: (b: object) => void }) {
  const [f, setF] = useState({ kind: 'receive', locationId: locs[0]?.id ?? '', toLocationId: '', qty: 1, target: 'booking', bookingId: '', accountId: '', ref: '', projectCode: '', unitCost: '', reason: '' })
  const set = (x: Partial<typeof f>) => setF({ ...f, ...x })
  const people = useLoad(() => (f.kind === 'issue' && f.target === 'employee' ? api<{ list: { id: string; name: string }[] }>('/stock/people') : Promise.resolve({ list: [] })), [f.kind, f.target])
  return (
    <Modal title={'حركة — ' + p.nameAr} onClose={onClose}>
      <form className="stack" onSubmit={(e) => {
        e.preventDefault()
        onSave({ ...f, productId: p.id, qty: Number(f.qty), unitCost: f.kind === 'receive' && f.unitCost !== '' ? Number(f.unitCost) : null })
      }}>
        <div className="grid2">
          <Field label="الحركة"><select className="input" value={f.kind} onChange={(e) => set({ kind: e.target.value })}>{Object.entries(KINDS).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
          <Field label={f.kind === 'transfer' ? 'من موقع' : 'الموقع'}>
            <select className="input" value={f.locationId} onChange={(e) => set({ locationId: e.target.value })}>{locs.map((l) => <option key={l.id} value={l.id}>{l.nameAr} ({num(p.byLocation?.[l.id] ?? 0)})</option>)}</select>
          </Field>
          {f.kind === 'transfer' && <Field label="إلى موقع">
            <select className="input" value={f.toLocationId} onChange={(e) => set({ toLocationId: e.target.value })}><option value="">— اختار —</option>{locs.filter((l) => l.id !== f.locationId).map((l) => <option key={l.id} value={l.id}>{l.nameAr}</option>)}</select>
          </Field>}
          <Field label={'الكمية (' + p.unitLabel + ')'} hint={f.kind === 'adjust' ? 'موجب يزيد، سالب ينقص' : undefined}>
            <input className="input" type="number" step="any" min={f.kind === 'adjust' ? undefined : 0} value={f.qty} onChange={(e) => set({ qty: Number(e.target.value) })} />
          </Field>
          {f.kind === 'receive' && <Field label="كلفة الوحدة" hint="اختياري — من الفاتورة"><input className="input" type="number" min={0} value={f.unitCost} onChange={(e) => set({ unitCost: e.target.value })} /></Field>}
          {f.kind === 'issue' && <Field label="الصرف لـ"><select className="input" value={f.target} onChange={(e) => set({ target: e.target.value })}>{Object.entries(TARGETS).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>}
          {f.kind === 'issue' && f.target === 'booking' && <Field label="رقم الحجز (المعرّف)"><input className="input" dir="ltr" value={f.bookingId} onChange={(e) => set({ bookingId: e.target.value.trim() })} /></Field>}
          {f.kind === 'issue' && f.target === 'employee' && <Field label="الموظف">
            <select className="input" value={f.accountId} onChange={(e) => set({ accountId: e.target.value })}><option value="">— اختار —</option>{people.data?.list.map((x) => <option key={x.id} value={x.id}>{x.name}</option>)}</select>
          </Field>}
          {f.kind === 'issue' && f.target === 'project'
            ? <Field label="رقم المشروع"><input className="input" dir="ltr" placeholder="PRJ-2026-0001" value={f.projectCode} onChange={(e) => set({ projectCode: e.target.value.trim() })} /></Field>
            : <Field label={f.kind === 'issue' && f.target === 'other' ? 'الجهة' : 'المرجع'} hint="فاتورة، طلب، …"><input className="input" value={f.ref} onChange={(e) => set({ ref: e.target.value })} /></Field>}
          {f.kind === 'adjust' && <Field label="السبب"><input className="input" value={f.reason} onChange={(e) => set({ reason: e.target.value })} placeholder="مثلاً: جرد آخر الشهر" /></Field>}
        </div>
        <div className="actions"><SaveButton disabled={!f.locationId || !f.qty}>تسجيل</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function ProductForm({ p, onClose, run }: { p: Product | null; onClose: () => void; run: (x: Promise<unknown>, ok: string, after?: () => void) => void }) {
  const cats = useLoad(() => api<Opt[]>('/settings/lists/product_categories'), [])
  const [f, setF] = useState({ code: p?.code ?? '', nameAr: p?.nameAr ?? '', model: p?.model ?? '', unitLabel: p?.unitLabel ?? 'قطعة', categoryId: p?.categoryId ?? '', specs: p?.specs ?? '', defaultPrice: p?.defaultPrice ?? 0, minQty: p?.minQty ?? 0 })
  const set = (x: Partial<typeof f>) => setF({ ...f, ...x })
  return (
    <Modal title={p ? 'تعديل ' + p.nameAr : 'منتج / مادة جديدة'} onClose={onClose}>
      <form className="stack" onSubmit={(e) => {
        e.preventDefault()
        run(p ? put('/stock/products/' + p.id, f) : post('/stock/products', f), 'انحفظ', onClose)
      }}>
        <ErrorBox error={cats.error} />
        <div className="grid2">
          <Field label="الرمز (ثابت)"><input className="input" dir="ltr" disabled={!!p} value={f.code} onChange={(e) => set({ code: e.target.value })} /></Field>
          <Field label="الاسم"><input className="input" value={f.nameAr} onChange={(e) => set({ nameAr: e.target.value })} /></Field>
          <Field label="الموديل"><input className="input" dir="ltr" value={f.model} onChange={(e) => set({ model: e.target.value })} /></Field>
          <Field label="الوحدة"><input className="input" value={f.unitLabel} onChange={(e) => set({ unitLabel: e.target.value })} /></Field>
          <Field label="الصنف"><select className="input" value={f.categoryId} onChange={(e) => set({ categoryId: e.target.value })}><option value="">—</option>{cats.data?.map((c) => <option key={c.id} value={c.id}>{c.nameAr}</option>)}</select></Field>
          <Field label="السعر الافتراضي" hint="يقترحه بعرض السعر — يتعدل هناك"><input className="input" type="number" min={0} value={f.defaultPrice} onChange={(e) => set({ defaultPrice: Number(e.target.value) })} /></Field>
          <Field label="الحد الأدنى" hint="تحته يوصل تنبيه للمخزن"><input className="input" type="number" min={0} step="any" value={f.minQty} onChange={(e) => set({ minQty: Number(e.target.value) })} /></Field>
        </div>
        <Field label="المواصفات"><textarea className="input" rows={3} value={f.specs} onChange={(e) => set({ specs: e.target.value })} /></Field>
        {p && <div className="row">
          {p.imageId && <img src={'/api/v1/stock/products/' + p.id + '/image'} alt={'صورة ' + p.nameAr} style={{ maxWidth: 120, borderRadius: 8 }} />}
          <label className="btn soft sm">📷 {p.imageId ? 'تغيير الصورة' : 'صورة'}
            <input type="file" accept="image/*" hidden onChange={(e) => {
              const file = e.target.files?.[0]
              if (!file) return
              const fd = new FormData()
              fd.append('image', file)
              run(upload('/stock/products/' + p.id + '/image', fd), 'انرفعت الصورة', onClose)
            }} /></label>
        </div>}
        <div className="actions"><SaveButton disabled={(!p && !f.code) || f.nameAr.trim().length < 2} /><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function Locations({ list, manage, run, active }: {
  list: Location[]; manage: boolean; run: (x: Promise<unknown>, ok: string, after?: () => void) => void
  active: (k: 'products' | 'locations', id: string, name: string, on: boolean) => () => void
}) {
  const [f, setF] = useState({ code: '', nameAr: '', unitCode: '' })
  return (
    <div className="stack">
      {manage && <form className="card row" style={{ alignItems: 'flex-end' }} onSubmit={(e) => { e.preventDefault(); run(post('/stock/locations', f), 'انضاف الموقع', () => setF({ code: '', nameAr: '', unitCode: '' })) }}>
        <Field label="الرمز (ثابت)"><input className="input" dir="ltr" value={f.code} onChange={(e) => setF({ ...f, code: e.target.value })} /></Field>
        <Field label="الاسم"><input className="input" value={f.nameAr} onChange={(e) => setF({ ...f, nameAr: e.target.value })} /></Field>
        <Field label="رمز الوحدة" hint="فاضي = بس اللي نطاقه الشركة كلها"><input className="input" dir="ltr" value={f.unitCode} onChange={(e) => setF({ ...f, unitCode: e.target.value })} /></Field>
        <AddButton type="submit" what="موقع" disabled={!f.code || f.nameAr.trim().length < 2} />
      </form>}
      {list.length === 0 ? <Empty icon="📍" title="ماكو مواقع" reason="الموقع (مخزن، سيارة، فرع) لازم قبل أي حركة." /> : <div className="table-wrap"><table className="table">
        <thead><tr><th>الموقع</th><th>الوحدة</th><th /></tr></thead>
        <tbody>{list.map((l) => (
          <tr key={l.id} className={l.active ? '' : 'inactive'}>
            <td>{l.nameAr} <code>{l.code}</code></td>
            <td>{l.unit ?? (l.unitCode ? <Badge tone="warn">{l.unitCode} — مو بالهيكل الفعال</Badge> : 'الشركة كلها')}</td>
            <td>{manage && <div className="row">
              <EditButton onClick={async () => {
                const unitCode = await askInput('وحدة «' + l.nameAr + '»', 'رمز الوحدة (فاضي = الشركة كلها)', 0)
                if (unitCode !== null) run(put('/stock/locations/' + l.id, { nameAr: l.nameAr, unitCode: unitCode.trim() }), 'تغيّرت')
              }}>✏️ الوحدة</EditButton>
              <button className={l.active ? 'btn del' : 'btn sm soft'} onClick={active('locations', l.id, l.nameAr, !l.active)}>{l.active ? '⏹ إيقاف' : '▶ إرجاع'}</button>
            </div>}</td>
          </tr>
        ))}</tbody>
      </table></div>}
    </div>
  )
}
