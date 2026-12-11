import { useEffect, useMemo, useState } from 'react'
import Modal from '../ui/Modal'
import { askInput } from '../ui/dialogs'
import { notify } from '../ui/notify'
import { useSession, isAdminOrOwner } from '../session'
import { matches } from '../utils/search'
import {
  stockApi, fmtQty, STOCK_KIND_LABELS, STOCK_TARGET_LABELS,
  type StockBalance, type StockLocation, type StockMove, type StockMoveInput, type StockPick,
} from '../stock'

// ═══ 📦 المخزن بالرصيد (المرحلة ٧ — 12-11، قواعد INVENTORY ٢ في البناء الجديد) ═══
// الرصيد يُحسب من الحركات فقط، والحركة لا تُعدَّل ولا تُحذف (التصحيح بتسوية بسبب)،
// والرصيد لا ينزل تحت الصفر في أي موقع. المواقع تُضاف من هنا وتُوقف بسبب.

const inp = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-brand-500'
type Tab = 'balances' | 'moves' | 'locations'

function MoveForm({ locations, onSaved, onClose }: {
  locations: StockLocation[]
  onSaved: () => void
  onClose: () => void
}) {
  const active = locations.filter((l) => l.active)
  const [products, setProducts] = useState<StockPick[]>([])
  const [people, setPeople] = useState<StockPick[]>([])
  const [q, setQ] = useState('')
  const [f, setF] = useState<StockMoveInput>({ kind: 'receive', productId: '', locationId: active[0]?.id ?? '', qty: 1 })
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const set = <K extends keyof StockMoveInput>(k: K, v: StockMoveInput[K]) => setF((p) => ({ ...p, [k]: v }))

  useEffect(() => {
    let alive = true
    stockApi.products().then((r) => { if (alive) setProducts(r) }).catch(() => {})
    stockApi.people().then((r) => { if (alive) setPeople(r) }).catch(() => {})
    return () => { alive = false }
  }, [])

  const shown = useMemo(() => {
    const list = q.trim() ? products.filter((p) => matches([p.name, p.model], q)) : products
    return list.slice(0, 200)
  }, [products, q])

  const save = async () => {
    if (!f.productId) return setErr('اختر المادة')
    if (!f.locationId) return setErr('اختر الموقع')
    setBusy(true); setErr(null)
    try {
      await stockApi.move(f)
      notify('سُجّلت الحركة', 'success')
      onSaved()
    } catch (e) {
      setErr(e instanceof Error ? e.message : 'تعذر التسجيل')
    } finally { setBusy(false) }
  }

  return (
    <Modal title={<>➕ حركة مخزن</>} onClose={onClose} size="lg" busy={busy}>
      <div className="grid gap-3 sm:grid-cols-2">
        <label className="sm:col-span-2 text-sm">نوع الحركة
          <select className={inp} value={f.kind} onChange={(e) => set('kind', e.target.value as StockMoveInput['kind'])}>
            <option value="receive">📥 استلام (دخول مواد)</option>
            <option value="issue">📤 صرف (لحجز أو مشروع أو موظف)</option>
            <option value="return">↩️ إرجاع إلى المخزن</option>
            <option value="transfer">🔀 نقل بين موقعين</option>
            <option value="adjust">⚖️ تسوية جرد (بسبب)</option>
          </select>
        </label>
        <label className="sm:col-span-2 text-sm">المادة
          <input className={inp} placeholder="ابحث بالاسم أو الموديل…" value={q} onChange={(e) => setQ(e.target.value)} />
          <select className={`${inp} mt-1`} size={5} value={f.productId} onChange={(e) => set('productId', e.target.value)}>
            {shown.map((p) => <option key={p.id} value={p.id}>{p.name}{p.model ? ` — ${p.model}` : ''}{p.unit ? ` (${p.unit})` : ''}</option>)}
          </select>
        </label>
        <label className="text-sm">{f.kind === 'transfer' ? 'من موقع' : 'الموقع'}
          <select className={inp} value={f.locationId} onChange={(e) => set('locationId', e.target.value)}>
            {active.map((l) => <option key={l.id} value={l.id}>{l.name}</option>)}
          </select>
        </label>
        {f.kind === 'transfer' && (
          <label className="text-sm">إلى موقع
            <select className={inp} value={f.toLocationId ?? ''} onChange={(e) => set('toLocationId', e.target.value)}>
              <option value="">— اختر —</option>
              {active.filter((l) => l.id !== f.locationId).map((l) => <option key={l.id} value={l.id}>{l.name}</option>)}
            </select>
          </label>
        )}
        <label className="text-sm">{f.kind === 'adjust' ? 'الكمية (موجبة للزيادة، سالبة للنقص)' : 'الكمية'}
          <input className={inp} type="number" step="0.01" value={f.qty} onChange={(e) => set('qty', Number(e.target.value))} />
        </label>
        {f.kind === 'receive' && (
          <label className="text-sm">كلفة الوحدة بالدينار (اختياري)
            <input className={inp} type="number" min={0} value={f.unitCost ?? ''} onChange={(e) => set('unitCost', e.target.value === '' ? null : Math.round(Number(e.target.value)))} />
          </label>
        )}
        {f.kind === 'issue' && (
          <>
            <label className="text-sm">يُصرف لـ
              <select className={inp} value={f.target ?? ''} onChange={(e) => set('target', e.target.value)}>
                <option value="">— اختر —</option>
                {Object.entries(STOCK_TARGET_LABELS).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
              </select>
            </label>
            {f.target === 'booking' && (
              <label className="text-sm">رقم الحجز
                <input className={inp} placeholder="مثال: BK-1234" value={f.bookingId ?? ''} onChange={(e) => set('bookingId', e.target.value)} />
              </label>
            )}
            {f.target === 'employee' && (
              <label className="text-sm">الموظف
                <select className={inp} value={f.employeeId ?? ''} onChange={(e) => set('employeeId', e.target.value)}>
                  <option value="">— اختر —</option>
                  {people.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
                </select>
              </label>
            )}
          </>
        )}
        <label className="text-sm">{f.kind === 'issue' && (f.target === 'project' || f.target === 'other') ? 'المشروع أو الجهة' : 'مرجع (اختياري)'}
          <input className={inp} value={f.ref ?? ''} onChange={(e) => set('ref', e.target.value)} />
        </label>
        <label className="sm:col-span-2 text-sm">{f.kind === 'adjust' ? 'سبب التسوية (إلزامي)' : 'ملاحظة (اختياري)'}
          <textarea className={inp} rows={2} value={f.reason ?? ''} onChange={(e) => set('reason', e.target.value)} />
        </label>
      </div>
      {err && <p className="mt-3 rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700">{err}</p>}
      <div className="mt-4 flex justify-end gap-2">
        <button className="rounded-lg border border-slate-300 px-4 py-2 text-sm" onClick={onClose} disabled={busy}>إلغاء</button>
        <button className="rounded-lg bg-brand-600 px-4 py-2 text-sm font-bold text-white disabled:opacity-50" onClick={save} disabled={busy}>تسجيل الحركة</button>
      </div>
    </Modal>
  )
}

export default function StockPage() {
  const { employee, permissions } = useSession()
  const boss = isAdminOrOwner(employee)
  const canMove = boss || permissions.includes('stock_move')
  const canManage = boss || permissions.includes('stock_manage')

  const [tab, setTab] = useState<Tab>('balances')
  const [locations, setLocations] = useState<StockLocation[]>([])
  const [balances, setBalances] = useState<StockBalance[]>([])
  const [moves, setMoves] = useState<StockMove[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [reload, setReload] = useState(0)
  const [q, setQ] = useState('')
  const [onlyBelow, setOnlyBelow] = useState(false)
  const [moving, setMoving] = useState(false)

  useEffect(() => {
    let alive = true
    Promise.all([stockApi.locations(), stockApi.balances(), stockApi.moves()])
      .then(([l, b, m]) => { if (!alive) return; setLocations(l); setBalances(b); setMoves(m); setError(null) })
      .catch((e) => { if (alive) setError(e instanceof Error ? e.message : 'تعذر جلب المخزن') })
      .finally(() => { if (alive) setLoading(false) })
    return () => { alive = false }
  }, [reload])

  const refresh = () => { setLoading(true); setReload((n) => n + 1) }
  const activeLocs = locations.filter((l) => l.active)
  const belowCount = balances.filter((b) => b.below).length
  const rows = useMemo(() => balances.filter((b) =>
    (!onlyBelow || b.below) && (!q.trim() || matches([b.name, b.model], q))), [balances, q, onlyBelow])

  const setMin = async (b: StockBalance) => {
    const v = await askInput(`الحد الأدنى لـ«${b.name}» (صفر = بلا حد)`, String(b.minQty))
    if (v === null) return
    const n = Number(v)
    if (!Number.isFinite(n) || n < 0) return notify('اكتب رقماً صفراً أو أكبر')
    try { await stockApi.setMinimum(b.productId, n); refresh() } catch (e) { notify(e instanceof Error ? e.message : 'تعذر الحفظ') }
  }
  const addLocation = async () => {
    const name = await askInput('اسم الموقع الجديد (مثال: مخزن الطاقة الشمسية)')
    if (!name) return
    try { await stockApi.createLocation(name); refresh() } catch (e) { notify(e instanceof Error ? e.message : 'تعذر الإضافة') }
  }
  const renameLocation = async (l: StockLocation) => {
    const name = await askInput('الاسم الجديد للموقع', l.name)
    if (!name || name === l.name) return
    try { await stockApi.renameLocation(l.id, name); refresh() } catch (e) { notify(e instanceof Error ? e.message : 'تعذر الحفظ') }
  }
  const toggleLocation = async (l: StockLocation) => {
    let reason = ''
    if (l.active) {
      const r = await askInput(`سبب إيقاف «${l.name}»`, '', { multiline: true })
      if (!r) return
      reason = r
    }
    try { await stockApi.setLocationActive(l.id, !l.active, reason); refresh() } catch (e) { notify(e instanceof Error ? e.message : 'تعذر الحفظ') }
  }

  const tabBtn = (t: Tab, label: string) => (
    <button key={t} onClick={() => setTab(t)}
      className={`rounded-lg px-4 py-2 text-sm font-bold ${tab === t ? 'bg-brand-600 text-white' : 'bg-white text-slate-700 border border-slate-200'}`}>{label}</button>
  )

  return (
    <div className="space-y-4" dir="rtl">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-2xl font-extrabold text-slate-900">📦 المخزن</h1>
          <p className="text-sm text-slate-500">الرصيد يُحسب من الحركات فقط، ولا تُعدَّل الحركة ولا تُحذف — التصحيح بتسوية بسبب.</p>
        </div>
        {canMove && activeLocs.length > 0 && (
          <button className="rounded-xl bg-brand-600 px-4 py-2 text-sm font-bold text-white" onClick={() => setMoving(true)}>➕ حركة</button>
        )}
      </div>

      <div className="flex flex-wrap gap-2">
        {tabBtn('balances', `الرصيد${belowCount ? ` · ${belowCount} تحت الحد` : ''}`)}
        {tabBtn('moves', 'الحركات')}
        {tabBtn('locations', `المواقع (${activeLocs.length})`)}
      </div>

      {error && <p className="rounded-lg bg-red-50 px-3 py-2 text-sm text-red-700">{error}</p>}
      {loading && <p className="text-sm text-slate-500">جارٍ التحميل…</p>}

      {!loading && tab === 'balances' && (
        <div className="space-y-3">
          <div className="flex flex-wrap items-center gap-3">
            <input className={`${inp} max-w-xs`} placeholder="ابحث عن مادة…" value={q} onChange={(e) => setQ(e.target.value)} />
            <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={onlyBelow} onChange={(e) => setOnlyBelow(e.target.checked)} /> تحت الحد الأدنى فقط</label>
          </div>
          {rows.length === 0 ? (
            <p className="rounded-xl border border-dashed border-slate-300 p-6 text-center text-sm text-slate-500">لا رصيد بعد. سجّل أول «📥 استلام» لتظهر المادة هنا.</p>
          ) : (
            <div className="overflow-x-auto rounded-xl border border-slate-200 bg-white">
              <table className="min-w-full text-sm">
                <thead className="bg-slate-50 text-slate-600">
                  <tr>
                    <th className="px-3 py-2 text-right">المادة</th>
                    {activeLocs.map((l) => <th key={l.id} className="px-3 py-2 text-center">{l.name}</th>)}
                    <th className="px-3 py-2 text-center">المجموع</th>
                    <th className="px-3 py-2 text-center">الحد الأدنى</th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((b) => (
                    <tr key={b.productId} className={`border-t border-slate-100 ${b.below ? 'bg-red-50' : ''}`}>
                      <td className="px-3 py-2">
                        <div className="font-bold text-slate-800">{b.name}</div>
                        <div className="text-xs text-slate-500">{[b.model, b.unit].filter(Boolean).join(' · ')}</div>
                      </td>
                      {activeLocs.map((l) => <td key={l.id} className="px-3 py-2 text-center tabular-nums">{b.byLocation[l.id] ? fmtQty(b.byLocation[l.id]) : '—'}</td>)}
                      <td className="px-3 py-2 text-center font-bold tabular-nums">{fmtQty(b.total)}</td>
                      <td className="px-3 py-2 text-center">
                        {canManage
                          ? <button className="rounded-md border border-slate-200 px-2 py-0.5 tabular-nums hover:bg-slate-50" onClick={() => setMin(b)}>{b.minQty ? fmtQty(b.minQty) : 'حدّد'}</button>
                          : <span className="tabular-nums">{b.minQty ? fmtQty(b.minQty) : '—'}</span>}
                        {b.below && <span className="mr-2 rounded-full bg-red-100 px-2 py-0.5 text-xs font-bold text-red-700">تحت الحد</span>}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}

      {!loading && tab === 'moves' && (
        moves.length === 0 ? (
          <p className="rounded-xl border border-dashed border-slate-300 p-6 text-center text-sm text-slate-500">لا حركات بعد.</p>
        ) : (
          <div className="overflow-x-auto rounded-xl border border-slate-200 bg-white">
            <table className="min-w-full text-sm">
              <thead className="bg-slate-50 text-slate-600">
                <tr>
                  <th className="px-3 py-2 text-right">الوقت</th>
                  <th className="px-3 py-2 text-right">الحركة</th>
                  <th className="px-3 py-2 text-right">المادة</th>
                  <th className="px-3 py-2 text-right">الموقع</th>
                  <th className="px-3 py-2 text-center">الكمية</th>
                  <th className="px-3 py-2 text-right">لمن / المرجع</th>
                  <th className="px-3 py-2 text-right">بواسطة</th>
                </tr>
              </thead>
              <tbody>
                {moves.map((m) => (
                  <tr key={m.id} className="border-t border-slate-100">
                    <td className="px-3 py-2 whitespace-nowrap tabular-nums text-slate-500">{m.at}</td>
                    <td className="px-3 py-2 whitespace-nowrap">{STOCK_KIND_LABELS[m.kind] ?? m.kind}</td>
                    <td className="px-3 py-2">{m.product}</td>
                    <td className="px-3 py-2">{m.location}</td>
                    <td className={`px-3 py-2 text-center font-bold tabular-nums ${m.qty < 0 ? 'text-red-700' : 'text-emerald-700'}`}>{m.qty > 0 ? '+' : ''}{fmtQty(m.qty)}</td>
                    <td className="px-3 py-2 text-slate-600">
                      {[m.target ? STOCK_TARGET_LABELS[m.target] : null, m.booking, m.employee, m.ref, m.unitCost != null ? `الوحدة ${m.unitCost.toLocaleString('en-US')} د.ع` : null, m.reason]
                        .filter(Boolean).join(' · ') || '—'}
                    </td>
                    <td className="px-3 py-2">{m.by}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )
      )}

      {!loading && tab === 'locations' && (
        <div className="space-y-3">
          {canManage && <button className="rounded-lg border border-slate-300 bg-white px-4 py-2 text-sm font-bold" onClick={addLocation}>➕ موقع جديد</button>}
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
            {locations.map((l) => (
              <div key={l.id} className={`rounded-xl border p-4 ${l.active ? 'border-slate-200 bg-white' : 'border-slate-200 bg-slate-50 opacity-70'}`}>
                <div className="flex items-center justify-between gap-2">
                  <h3 className="font-bold text-slate-800">{l.name}</h3>
                  <span className={`rounded-full px-2 py-0.5 text-xs font-bold ${l.active ? 'bg-emerald-100 text-emerald-700' : 'bg-slate-200 text-slate-600'}`}>{l.active ? 'فعّال' : 'موقوف'}</span>
                </div>
                <p className="mt-1 text-sm text-slate-500">{l.products} مادة فيها رصيد · أُضيف {l.createdAt}</p>
                {!l.active && l.reason && <p className="mt-1 text-xs text-slate-500">سبب الإيقاف: {l.reason}</p>}
                {canManage && (
                  <div className="mt-3 flex gap-2">
                    <button className="rounded-md border border-slate-200 px-3 py-1 text-xs" onClick={() => renameLocation(l)}>✏️ تعديل الاسم</button>
                    <button className="rounded-md border border-slate-200 px-3 py-1 text-xs" onClick={() => toggleLocation(l)}>{l.active ? '⏸️ إيقاف بسبب' : '▶️ إعادة تفعيل'}</button>
                  </div>
                )}
              </div>
            ))}
          </div>
        </div>
      )}

      {moving && <MoveForm locations={locations} onClose={() => setMoving(false)} onSaved={() => { setMoving(false); refresh() }} />}
    </div>
  )
}
