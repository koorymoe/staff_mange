import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Field, Loading, Modal, PageHead, Stat, Tabs, fmtDateTime } from '../ui/kit'
import { CancelButton, DeleteButton, DetailsButton, RejectButton, SaveButton, WarnButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { STATUS_BADGE, money, type MDetail, type MLine, type MReq } from '../pages/MyPurchasing'
import { AlertTable, thisMonth, type PAlert } from './PurchaseMonitor'

type Opt = { id: string; nameAr: string; kind?: string; rating?: number | null }
type Config = { twoQuoteLimit: number; approveLimit: number; pctOverStandard: number; pctSupplierRaise: number; pctBias: number }
const TABS: [string, string][] = [['open', 'المفتوحة'], ['new', 'بانتظار التوفير'], ['approval', 'بانتظار الموافقة'], ['buying', 'جاري التوفير'], ['done', 'تم التوفير'], ['rejected', 'مرفوضة']]
const RATE: [keyof Rating, string][] = [['price', 'السعر'], ['quality', 'الجودة'], ['speed', 'السرعة'], ['commitment', 'الالتزام'], ['dealing', 'التعامل']]
type Rating = { price: number; quality: number; speed: number; commitment: number; dealing: number }

// «المشتريات» (قواعد المخزن ٣): التسعير ← الموافقة قبل الشراء ← «تم» لكل مادة بالسعر الفعلي والتقييم.
export default function Purchasing() {
  const s = useSession()
  const [tab, setTab] = useState(() => (new URLSearchParams(location.search).get('alerts') ? 'alerts' : 'open'))
  const d = useLoad(() => (tab === 'alerts' ? Promise.resolve({ list: [] as MReq[] }) : api<{ list: MReq[] }>('/purchasing/requests?status=' + tab)), [tab])
  const mine = useLoad(() => api<{ list: PAlert[] }>('/purchasing/my-alerts?open=1'), [])
  const justify = async (a: PAlert) => {
    const text = await askInput('تبرير — ' + a.kindAr, 'ليش؟ (يوصل لرئيس سلاسل التوريد والمراقبة — بلا عقوبة)', 5)
    if (!text) return
    try {
      await post('/purchasing/alerts/' + a.id + '/justify', { justification: text })
      toast('انحفظ التبرير')
      mine.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const [open, setOpen] = useState<string | null>(() => new URLSearchParams(location.search).get('id'))
  const [settings, setSettings] = useState(false)
  // قبول النظام (assets) — OUTPUTS ٥: بطاقات الإحصائيات فوگ (لصاحب «تقرير المشتريات» بس — غيره ما ينادي المسار)
  const canReport = s.can('purchasing.reports')
  const stats = useLoad(() => canReport ? api<{ spend: number; prevSpend: number; changePct: number | null; couldSave: number; openNow: number; alerts: number; unjustified: number }>('/purchasing/report?month=' + thisMonth()) : Promise.resolve(null), [canReport])
  const st = stats.data
  return (
    <>
      <PageHead title="المشتريات" sub="سعّر كل مادة ← الموافقة (فوگ الحد ترفع) ← اشتري ← «تم» بالسعر الفعلي. فوگ حد العرضين لازم عرض مورد ثاني.">
        {s.can('purchasing.settings') && <button className="btn" onClick={() => setSettings(true)}>⚙️ الحدود والنسب</button>}
      </PageHead>
      {st && <div className="stats mb-3">
        <Stat tone="blue" icon="💰" label="مصروف الشهر" value={money(st.spend)} hint={'الشهر السابق ' + money(st.prevSpend) + (st.changePct != null ? ' · ' + (st.changePct > 0 ? '+' : '') + st.changePct + '٪' : '')} to="/admin/purchase-report" />
        <Stat tone="slate" icon="⏳" label="مفتوحة هسه" value={String(st.openNow)} hint="بانتظار التوفير أو الموافقة أو جاري" onClick={() => setTab('open')} />
        <Stat tone="amber" icon="💡" label="چان ممكن نوفّر" value={money(st.couldSave)} hint="هالشهر — أغلى من الستاندرد + اختيار الأغلى" to="/admin/purchase-report" />
        <Stat tone="red" icon="🔔" label="تنبيهات الرقابة" value={String(st.alerts)} hint={'بلا تبرير ' + st.unjustified} />
      </div>}
      <ErrorBox error={d.error} />
      <Tabs label="طلبات المواد" value={tab} onChange={setTab} items={[...TABS.map(([key, label]) => ({ key, label })), { key: 'alerts', label: 'تنبيهاتي', count: mine.data?.list.length || null }]} />
      {tab === 'alerts' ? (!mine.data ? <Loading /> : mine.data.list.length === 0 ? <Empty icon="👌" title="ماكو تنبيهات تنتظر تبرير" reason="مشترياتك ضمن الستاندرد، أو كتبت تبرير لكل تنبيه." /> : <AlertTable list={mine.data.list} onJustify={justify} />)
        : !d.data ? <Loading /> : d.data.list.length === 0 ? <Empty icon="🛒" title="ماكو طلبات" reason="ماكو طلب مواد بهالحالة — جرّب تبويب ثاني." /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>الرقم</th><th>الطالب</th><th>النوع</th><th>المواد</th><th>المبلغ</th><th>الحالة</th><th>من</th><th /></tr></thead>
          <tbody>{d.data.list.map((r) => (
            <tr key={r.id}>
              <td><code>{r.code}</code>{r.source === 'tools' && <div className="hint">من العُدد</div>}</td><td>{r.requester}</td>
              <td>{r.kind === 'customer' ? <>للزبون <code>{r.booking}</code><div className="hint">{r.customer}</div></> : r.kind === 'project' ? <>للمشروع <code>{r.project}</code></> : 'احتياج'}</td>
              <td>{r.linesDone}/{r.lines}</td><td>{money(r.total)}</td>
              <td><span className={'badge ' + (STATUS_BADGE[r.status] ?? '')}>{r.statusAr}</span></td><td>{fmtDateTime(r.createdAt)}</td>
              <td><DetailsButton onClick={() => setOpen(r.id)} /></td>
            </tr>
          ))}</tbody>
        </table></div>
      )}
      {open && <Detail id={open} onClose={() => setOpen(null)} onChange={d.reload} />}
      {settings && <Settings onClose={() => setSettings(false)} />}
    </>
  )
}

function Detail({ id, onClose, onChange }: { id: string; onClose: () => void; onChange: () => void }) {
  const d = useLoad(() => api<MDetail>('/purchasing/requests/' + id), [id])
  const sups = useLoad(() => api<{ list: Opt[] }>('/purchasing/supplier-options'), [])
  const locs = useLoad(() => api<{ list: Opt[] }>('/purchasing/locations'), [])
  const [doing, setDoing] = useState<MLine | null>(null)
  const run = async (p: Promise<unknown>, ok: string, after?: () => void) => {
    try {
      await p
      toast(ok)
      d.reload()
      onChange()
      after?.()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const r = d.data
  return (
    <Modal title={r ? 'طلب ' + r.code : 'طلب'} onClose={onClose}>
      <ErrorBox error={d.error ?? sups.error ?? locs.error} />
      {!r || !sups.data ? <Loading /> : (
        <div className="stack">
          <div className="spread">
            <div><span className={'badge ' + (STATUS_BADGE[r.status] ?? '')}>{r.statusAr}</span> {r.requester}{r.booking && <> · الحجز <code>{r.booking}</code> — {r.customer}</>}</div>
            {r.status === 'new' && <RejectButton sm onClick={async () => {
              const reason = await askInput('رفض ' + r.code, 'السبب')
              if (reason) run(post('/purchasing/requests/' + id + '/reject', { reason }), 'انرفض', onClose)
            }} />}
            {r.status === 'buying' && <span className="row">
              {!r.items.some((l) => l.done) && <WarnButton sm onClick={async () => {
                const reason = await askInput('إرجاع ' + r.code + ' للتسعير', 'السبب (السعر تغيّر، المورد ما عنده…)')
                if (reason) run(post('/purchasing/requests/' + id + '/reprice', { reason }), 'رجع للتسعير', d.reload)
              }}>↩ إرجاع للتسعير</WarnButton>}
              {r.items.some((l) => l.done) && <button className="btn soft sm" onClick={async () => {
                const reason = await askInput('تسكير ' + r.code + ' باللي تم', 'ليش الباقي ما يتوفر')
                if (reason) run(post('/purchasing/requests/' + id + '/close-rest', { reason }), 'تسكّر باللي تم', onClose)
              }}>🔒 تسكير باللي تم</button>}
            </span>}
          </div>
          {r.note && <div className="hint">{r.note}</div>}
          {r.status === 'new' ? <PriceForm r={r} sups={sups.data.list} onSave={(b) => run(post('/purchasing/requests/' + id + '/price', b), 'انرفع للموافقة')} /> : (
            <div className="table-wrap"><table className="table">
              <thead><tr><th>المادة</th><th>الكمية</th><th>المورد والسعر</th><th>توفّر</th><th /></tr></thead>
              <tbody>{r.items.map((l) => (
                <tr key={l.id}>
                  <td>{l.description}{!l.productId && <span className="hint"> (نص حر)</span>}</td><td>{l.qty} {l.unitLabel ?? ''}</td>
                  <td>{l.supplier} · {money(l.unitPrice)}</td>
                  <td>{l.done ? <>✓ {l.providedQty} بـ{money(l.providedPrice)}<div className="hint">{l.providedSupplier}{l.location ? ' ← ' + l.location : ''}</div></> : '—'}</td>
                  <td>{r.status === 'buying' && !l.done && <button className="btn sm primary" onClick={() => setDoing(l)}>✓ تم</button>}</td>
                </tr>
              ))}</tbody>
            </table></div>
          )}
          {r.total != null && <div>المجموع المسعَّر: <b>{money(r.total)}</b>{r.justification && <div className="hint">التبرير: {r.justification}</div>}</div>}
          {r.quotes.length > 0 && <details><summary>العروض ({r.quotes.length})</summary>
            <ul>{r.quotes.map((q, i) => <li key={i}>جولة {q.round}: {q.supplier} — {money(q.total)} {q.chosen ? '✓ مختار' : ''}{q.note ? ' · ' + q.note : ''}</li>)}</ul>
          </details>}
          <details><summary>السجل</summary>
            <ul>{r.events.map((e, i) => <li key={i}>{fmtDateTime(e.at)} — {e.by ?? 'النظام'}: {e.kind === 'line_done' ? 'تم ' + e.note : (e.to ?? '') + (e.note ? ' · ' + e.note : '')}</li>)}</ul>
          </details>
          {doing && <DoneForm line={doing} rated={r.rated} sups={sups.data.list} locs={locs.data?.list ?? []} onClose={() => setDoing(null)}
            onSave={(b) => run(post('/purchasing/requests/' + id + '/lines/' + doing.id + '/done', b), 'تم', () => setDoing(null))} />}
        </div>
      )}
    </Modal>
  )
}

function PriceForm({ r, sups, onSave }: { r: MDetail; sups: Opt[]; onSave: (b: object) => void }) {
  const [lines, setLines] = useState(() => r.items.map((l) => ({ lineId: l.id, supplierId: l.supplierId ?? '', unitPrice: l.unitPrice ?? 0, qty: l.qty, d: l.description })))
  const [quotes, setQuotes] = useState<{ supplierId: string; total: number; note: string }[]>([])
  const [just, setJust] = useState(r.justification ?? '')
  const total = lines.reduce((s, l) => s + Math.round(l.unitPrice * l.qty), 0)
  return (
    <form className="stack" onSubmit={(e) => { e.preventDefault(); onSave({ lines: lines.map(({ lineId, supplierId, unitPrice }) => ({ lineId, supplierId, unitPrice })), quotes, justification: just }) }}>
      <b>التسعير{r.round > 0 ? ' (جولة ' + (r.round + 1) + ')' : ''}</b>
      {lines.map((l, i) => (
        <div key={l.lineId} className="row" style={{ alignItems: 'flex-end' }}>
          <span style={{ minWidth: 160 }}>{l.d} × {l.qty}</span>
          <Field label="المورد"><select className="input" value={l.supplierId} onChange={(e) => setLines(lines.map((x, j) => (j === i ? { ...x, supplierId: e.target.value } : x)))}>
            <option value="">—</option>{sups.map((s) => <option key={s.id} value={s.id}>{s.nameAr}</option>)}
          </select></Field>
          <Field label="سعر الوحدة"><input className="input" style={{ width: 120 }} type="number" min={0} value={l.unitPrice} onChange={(e) => setLines(lines.map((x, j) => (j === i ? { ...x, unitPrice: Number(e.target.value) } : x)))} /></Field>
        </div>
      ))}
      <div>المجموع: <b>{money(total)}</b></div>
      <b>عروض موردين ثانيين (على الطلب كله)</b>
      {quotes.map((q, i) => (
        <div key={i} className="row" style={{ alignItems: 'flex-end' }}>
          <Field label="المورد"><select className="input" value={q.supplierId} onChange={(e) => setQuotes(quotes.map((x, j) => (j === i ? { ...x, supplierId: e.target.value } : x)))}>
            <option value="">—</option>{sups.map((s) => <option key={s.id} value={s.id}>{s.nameAr}</option>)}
          </select></Field>
          <Field label="مجموع عرضه"><input className="input" style={{ width: 140 }} type="number" min={0} value={q.total} onChange={(e) => setQuotes(quotes.map((x, j) => (j === i ? { ...x, total: Number(e.target.value) } : x)))} /></Field>
          <Field label="ملاحظة"><input className="input" value={q.note} onChange={(e) => setQuotes(quotes.map((x, j) => (j === i ? { ...x, note: e.target.value } : x)))} /></Field>
          <DeleteButton label="🗑️ شيل" ok="شيل" confirm="تشيل عرض هالمورد؟" onConfirm={() => setQuotes(quotes.filter((_, j) => j !== i))} />
        </div>
      ))}
      <div><button type="button" className="btn soft sm" onClick={() => setQuotes([...quotes, { supplierId: '', total: 0, note: '' }])}>+ عرض مورد ثاني</button></div>
      {quotes.some((q) => q.total > 0 && q.total < total) && <Field label="ليش اخترت الأغلى؟" hint="اكو عرض أرخص — التبرير إجباري ويوصل للرقابة"><input className="input" value={just} onChange={(e) => setJust(e.target.value)} /></Field>}
      <div className="actions"><SaveButton disabled={lines.some((l) => !l.supplierId)}>رفع للموافقة</SaveButton></div>
    </form>
  )
}

function DoneForm({ line, rated, sups, locs, onClose, onSave }: { line: MLine; rated: string[]; sups: Opt[]; locs: Opt[]; onClose: () => void; onSave: (b: object) => void }) {
  const [f, setF] = useState({ qty: line.qty, unitPrice: line.unitPrice ?? 0, supplierId: line.supplierId ?? '', locationId: locs[0]?.id ?? '' })
  const [rate, setRate] = useState<Rating>({ price: 0, quality: 0, speed: 0, commitment: 0, dealing: 0 })
  const needRate = !rated.includes(f.supplierId)
  return (
    <Modal title={'تم — ' + line.description} onClose={onClose}>
      <form className="stack" onSubmit={(e) => { e.preventDefault(); onSave({ ...f, locationId: line.productId ? f.locationId : '', rating: needRate ? rate : undefined }) }}>
        <div className="hint">«تم» بس بعد ما تتوفر فعلاً. {line.productId ? 'تدخل المخزن بالموقع اللي تختاره (وللزبون تنصرف للحجز).' : 'نص حر — ما تدخل المخزن.'}</div>
        <div className="grid2">
          <Field label={'توفّر (من ' + line.qty + ')'}><input className="input" type="number" min={0} max={line.qty} step="any" value={f.qty} onChange={(e) => setF({ ...f, qty: Number(e.target.value) })} /></Field>
          <Field label="سعر الوحدة الفعلي"><input className="input" type="number" min={0} value={f.unitPrice} onChange={(e) => setF({ ...f, unitPrice: Number(e.target.value) })} /></Field>
          <Field label="المورد"><select className="input" value={f.supplierId} onChange={(e) => setF({ ...f, supplierId: e.target.value })}>{sups.map((s) => <option key={s.id} value={s.id}>{s.nameAr}</option>)}</select></Field>
          {line.productId && <Field label="يدخل موقع"><select className="input" value={f.locationId} onChange={(e) => setF({ ...f, locationId: e.target.value })}>{locs.map((l) => <option key={l.id} value={l.id}>{l.nameAr}</option>)}</select></Field>}
        </div>
        {needRate && <div className="card stack">
          <b>تقييم المورد (إجباري)</b>
          {RATE.map(([k, label]) => (
            <div key={k} className="row" role="radiogroup" aria-label={label}><span style={{ minWidth: 80 }}>{label}</span>
              {[1, 2, 3, 4, 5].map((n) => <button key={n} type="button" className={'btn sm' + (rate[k] >= n ? ' primary' : ' ghost')} aria-pressed={rate[k] === n} onClick={() => setRate({ ...rate, [k]: n })}>★</button>)}
            </div>
          ))}
        </div>}
        <div className="actions"><SaveButton disabled={!f.qty || !f.supplierId || (needRate && Object.values(rate).some((v) => v === 0))}>✓ تم</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function Settings({ onClose }: { onClose: () => void }) {
  const d = useLoad(() => api<Config>('/purchasing/settings'), [])
  const [f, setF] = useState<Config | null>(null)
  const c = f ?? d.data
  const fields: [keyof Config, string, string][] = [
    ['twoQuoteLimit', 'حد العرضين (دينار)', 'فوگه لازم عرض مورد ثاني'], ['approveLimit', 'حد موافقة سلاسل التوريد (دينار)', 'فوگه ترفع للإدارة'],
    ['pctOverStandard', 'أغلى من الستاندرد بـ٪', 'تنبيه'], ['pctSupplierRaise', 'المورد رفع سعره ٪', 'تنبيه'], ['pctBias', 'الميل لمورد ٪', 'من مشتريات الشخص آخر 90 يوم'],
  ]
  return (
    <Modal title="حدود المشتريات ونسب الرقابة" onClose={onClose}>
      <ErrorBox error={d.error} />
      {!c ? <Loading /> : (
        <form className="stack" onSubmit={async (e) => {
          e.preventDefault()
          try {
            await put('/purchasing/settings', c)
            toast('انحفظت')
            onClose()
          } catch (err) {
            toast(errMsg(err), true)
          }
        }}>
          {fields.map(([k, label, hint]) => <Field key={k} label={label} hint={hint}><input className="input" type="number" min={0} value={c[k]} onChange={(e) => setF({ ...c, [k]: Number(e.target.value) })} /></Field>)}
          <div className="actions"><SaveButton /><CancelButton onClick={onClose} /></div>
        </form>
      )}
    </Modal>
  )
}
