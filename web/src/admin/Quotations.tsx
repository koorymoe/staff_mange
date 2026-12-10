import { useRef, useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Field, Loading, Modal, PageHead, fmtDate, fmtDateTime, useDialogKeys } from '../ui/kit'
import { ApproveButton, CancelButton, DeleteButton, EditButton, RejectButton, SaveButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { CustomerPick, type PickedCustomer } from '../ui/CustomerPick'
import { QuoteTotal } from '../ui/PriceCalc'
import { LineIcon } from '../ui/LineIcon'
import { useSession } from '../lib/session'
import QuotationProfile from './QuotationProfile'

type Summary = {
  id: string; code: string; customer: string; customerId: string; phone: string; owner: string; status: string; version: number; total: number; subtotal: number; discount: number
  validUntil: string | null; booking: string | null; reason?: string | null; createdAt: string; updatedAt: string
}
type LineIn = { kind: 'service' | 'product' | 'manual'; serviceId?: string; item?: string; qty: number; description?: string; unitLabel?: string; unitPrice?: number; productId?: string }
type Product = { id: string; nameAr: string; model: string | null; unitLabel: string; defaultPrice: number }
type Line = { kind: string; serviceId: string | null; item: string | null; productId: string | null; description: string; unitLabel: string | null; qty: number; unitPrice: number; total: number }
type Sums = { subtotal: number; discount: number; discountPct: number; taxPct: number; tax: number; total: number }
type Version = {
  number: number; state: string; discount: { kind: string; value: number }; sums: Sums; words: string; terms: string | null; notes: string | null
  pricedOn: string | null; validUntil: string | null; issuedAt: string | null; issuedBy: string | null; lines: Line[]
}
type Detail = Summary & { level: number; versions: Version[]; events: { kind: string; from: string | null; to: string | null; version: number | null; reason: string | null; by: string | null; at: string }[] }
type Print = Version & { company: string; code: string; customer: string; contact: string | null; phone: string; address: string; owner: string }
type Svc = { id: string; nameAr: string; items: { code: string; nameAr: string; unitLabel: string | null; current: unknown }[] }
type Customer = PickedCustomer
type Opt = { id: string; nameAr: string }

// قواعد العروض ٣.١: حالة وحدة
const STATUS: Record<string, [string, string]> = {
  draft: ['مسودة', ''], pending: ['بانتظار موافقة الخصم', 'warn'], issued: ['مُصدَر', 'primary'], accepted: ['مقبول', 'ok'],
  rejected: ['مرفوض', 'danger'], expired: ['منتهي', 'warn'], withdrawn: ['مسحوب', 'danger'],
}
const money = (n: number) => n.toLocaleString('en-US') + ' د.ع'
const badge = (s: string) => <span className={'badge ' + (STATUS[s]?.[1] ?? '')}>{STATUS[s]?.[0] ?? s}</span>

// (12-09) «نفس القديم بالضبط»: رأس كحلي وذهبي، بحث بإطار كحلي، جدول qt-* بأيقونات الخط، كبسولات الحالة،
// والصلاحية تحت التاريخ — نفس QuotationsPage بالقديم. الإضافة: فلتر الحالة (v2 عنده حالات أكثر).
// ماكو زر حذف (ممنوع بالنظام الجديد) — السحب بسبب من داخل العرض.
const ST_CLS: Record<string, string> = { draft: 'qt-st-new', pending: 'qt-st-new', issued: 'qt-st-sent', accepted: 'qt-st-ok', rejected: 'qt-st-no', expired: 'qt-st-no', withdrawn: 'qt-st-no' }
const num = (n: number) => n.toLocaleString('en-US')
const todayBaghdad = () => new Date().toLocaleDateString('en-CA', { timeZone: 'Asia/Baghdad' })

function ValidityBadge({ q }: { q: Summary }) {
  if (!q.validUntil || q.status !== 'issued') return null
  const day = q.validUntil.slice(0, 10)
  const left = Math.round((new Date(day).getTime() - new Date(todayBaghdad()).getTime()) / 86400000)
  const d = day.split('-').reverse().join('-')
  const [txt, cls] = left < 0 ? ['⌛ منتهي', 'qt-valid-bad'] : left <= 2 ? [`⏳ ينتهي ${left === 0 ? 'اليوم' : `خلال ${left} يوم`}`, 'qt-valid-warn'] : [<>صالح لغاية:<br />{d}</>, '']
  return <span className={`qt-valid ${cls}`}>{txt}</span>
}

export default function Quotations() {
  const s = useSession()
  const [status, setStatus] = useState('')
  const [q, setQ] = useState('')
  const [page, setPage] = useState(0)
  const params = new URLSearchParams(location.search)
  const [open, setOpen] = useState<string | null>(() => params.get('open'))
  const [profile, setProfile] = useState<string | null>(() => params.get('profile'))
  const [editing, setEditing] = useState<{ id?: string; customer?: Customer; v?: Version } | null>(null)
  const list = useLoad(() => api<{ list: Summary[]; level: number }>('/quotations?status=' + status + '&q=' + encodeURIComponent(q) + '&offset=' + page * 50), [status, q, page])
  const showProfile = (id: string | null) => {
    history.replaceState(null, '', id ? '?profile=' + id : location.pathname)
    setProfile(id)
  }
  const edit = async (id: string) => {
    try {
      const d = await api<Detail>('/quotations/' + id)
      if (d.status === 'draft') setEditing({ id: d.id, v: d.versions[0] })
      else { toast('العرض مُصدَر — التعديل يصير بنسخة جديدة من داخل العرض'); setOpen(id) }
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  if (profile) return <QuotationProfile id={profile} onBack={() => { showProfile(null); list.reload() }} />
  const rows = list.data?.list ?? []
  return (
    <div className="qt-page">
      <PageHead variant="banner" icon={false} title="عروض الأسعار" sub={list.data?.level === 2 ? 'إدارة ومتابعة عروض الأسعار — كل عروض الشركة' : 'إدارة ومتابعة عروض الأسعار — العروض اللي سويتها'}>
        {s.can('quotations.settings') && <a className="qt-btn-ghost" href={`${import.meta.env.BASE_URL}admin/quotation-settings`}>⚙️ الشروط الافتراضية</a>}
        <button type="button" className="qt-btn-gold" onClick={() => setEditing({})}>+ عرض سعر جديد</button>
      </PageHead>
      <div className="qt-search">
        <input type="text" value={q} onChange={(e) => { setQ(e.target.value); setPage(0) }} placeholder="ابحث باسم الزبون أو الهاتف أو رقم العرض..." />
        <select value={status} onChange={(e) => { setStatus(e.target.value); setPage(0) }} aria-label="الحالة">
          <option value="">كل الحالات</option>
          {Object.entries(STATUS).map(([k, [v]]) => <option key={k} value={k}>{v}</option>)}
        </select>
      </div>
      <ErrorBox error={list.error} />
      {!list.data ? <Loading /> : (
        <div className="qt-wrap">
          <table className="qt-table">
            <thead>
              <tr className="qt-head">
                {([['hash', 'رقم العرض'], ['user', 'اسم الزبون'], ['layers', 'المنشئ'], ['sigma', 'المجموع'], ['percent', 'الخصم'], ['db', 'الصافي'], ['pulse', 'الحالة'], ['cal', 'التاريخ'], ['gear', 'اجراءات']] as const).map(([i, h], k) => (
                  <th key={h} className="qt-th" style={{ textAlign: k < 3 ? 'right' : 'center' }}><span className="qt-th-in"><LineIcon n={i} />{h}</span></th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((x) => (
                <tr key={x.id} className="qt-row">
                  <td className="qt-td"><span className="qt-code" dir="ltr">{x.code}</span>{x.version > 1 && <span className="qt-valid">نسخة {x.version}</span>}</td>
                  <td className="qt-td qt-name">{x.customer}<span className="qt-valid" dir="ltr" style={{ textAlign: 'right' }}>{x.phone}</span></td>
                  <td className="qt-td qt-proj">{x.owner}</td>
                  <td className="qt-td qt-c"><span className="qt-money qt-tot">{num(x.subtotal)}<small>د.ع</small></span></td>
                  <td className="qt-td qt-c"><span className="qt-disc">{num(x.discount)} د.ع</span></td>
                  <td className="qt-td qt-c"><span className="qt-money qt-net">{num(x.total)}<small>د.ع</small></span></td>
                  <td className="qt-td qt-c"><span className={'qt-st ' + (ST_CLS[x.status] ?? '')}><i />{STATUS[x.status]?.[0] ?? x.status}</span>{x.booking && <span className="qt-valid">حجز {x.booking}</span>}</td>
                  <td className="qt-td qt-c">
                    <span className="qt-date"><LineIcon n="cal" />{x.createdAt.slice(0, 10).replace(/-/g, '/')}</span>
                    <ValidityBadge q={x} />
                  </td>
                  <td className="qt-td">
                    <div className="qt-acts">
                      <button type="button" title="معاينة" aria-label="معاينة" onClick={() => setOpen(x.id)} className="qt-act qt-eye"><LineIcon n="eye" /></button>
                      <button type="button" title="بروشور عرض السعر الأولي" aria-label="بروشور عرض السعر الأولي" onClick={() => showProfile(x.id)} className="qt-act qt-eye"><LineIcon n="layers" /></button>
                      <button type="button" title="النسخ القديمة" aria-label="النسخ القديمة" onClick={() => setOpen(x.id)} className="qt-act qt-hist"><LineIcon n="copy" /></button>
                      <button type="button" title="تعديل" aria-label="تعديل" onClick={() => edit(x.id)} className="qt-act qt-pen"><LineIcon n="edit" /></button>
                    </div>
                  </td>
                </tr>
              ))}
              {rows.length === 0 && (
                <tr><td colSpan={9}><Empty icon="🧾" title={q || status ? 'لا توجد نتائج مطابقة' : 'لا توجد عروض أسعار بعد'} reason={q || status ? 'ماكو عرض يطابق البحث أو الحالة — غيّرهم وجرّب.' : '«+ عرض سعر جديد» يسوي أول عرض سعر.'} /></td></tr>
              )}
            </tbody>
          </table>
          {(page > 0 || rows.length === 50) && (
            <div className="qt-pager">
              <button type="button" disabled={page <= 0} onClick={() => setPage(page - 1)}>→ السابقة</button>
              <span>صفحة {page + 1} · {rows.length} عرض بهاي الصفحة</span>
              <button type="button" disabled={rows.length < 50} onClick={() => setPage(page + 1)}>التالية ←</button>
            </div>
          )}
        </div>
      )}
      {editing && <Editor init={editing} onClose={() => setEditing(null)} onDone={(id) => { setEditing(null); list.reload(); setOpen(id) }} />}
      {open && !editing && <View id={open} onClose={() => { setOpen(null); list.reload() }} onEdit={(d) => setEditing({ id: d.id, v: d.versions[0] })} onProfile={(id) => { setOpen(null); showProfile(id) }} />}
    </div>
  )
}

// ═══ المسودة: الخدمات من الكتالوج (السعر ثابت)، والمنتج واليدوي بسعر يكتبه الموظف ═══
function Editor({ init, onClose, onDone }: { init: { id?: string; customer?: Customer; v?: Version }; onClose: () => void; onDone: (id: string) => void }) {
  const svcs = useLoad(() => api<Svc[]>('/services'), [])
  const prods = useLoad(() => api<{ list: Product[] }>('/stock/catalog'), [])
  const terms = useLoad(() => api<{ id: string; name: string; body: string; isDefault: boolean }[]>('/quotations/terms'), [])
  const [cust, setCust] = useState<Customer | null>(init.customer ?? null)
  const [lines, setLines] = useState<LineIn[]>(() => init.v?.lines.map((l) => ({
    kind: l.kind as LineIn['kind'], serviceId: l.serviceId ?? undefined, item: l.item ?? undefined, productId: l.productId ?? undefined, qty: l.qty, description: l.description, unitLabel: l.unitLabel ?? '', unitPrice: l.unitPrice,
  })) ?? [])
  const [dKind, setDKind] = useState(init.v?.discount.kind ?? '')
  const [dValue, setDValue] = useState(init.v?.discount.value ?? 0)
  const [termsText, setTermsText] = useState<string | null>(init.v ? init.v.terms ?? '' : null)
  const [notes, setNotes] = useState(init.v?.notes ?? '')
  const [busy, setBusy] = useState(false)
  const set = (i: number, p: Partial<LineIn>) => setLines(lines.map((l, j) => (j === i ? { ...l, ...p } : l)))
  const body = () => ({ lines, discount: { kind: dKind, value: dKind ? dValue : 0 }, terms: termsText ?? undefined, notes })
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      if (init.id) {
        await put('/quotations/' + init.id + '/draft', body())
        toast('انحفظت المسودة')
        onDone(init.id)
      } else {
        const r = await post<{ id: string; code: string }>('/quotations', { customerId: cust?.id, ...body() })
        toast('انسجل ' + r.code + ' (مسودة)')
        onDone(r.id)
      }
    } catch (err) {
      toast(errMsg(err), true)
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal title={init.id ? 'تعديل المسودة' : 'عرض سعر جديد'} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <ErrorBox error={svcs.error ?? terms.error ?? prods.error} />
        {!init.id && (cust ? (
          <div className="row">الزبون: <b>{cust.name}</b> <span dir="ltr">{cust.phone}</span> <button type="button" className="btn soft sm" onClick={() => setCust(null)}>تغيير</button></div>
        ) : (
          <CustomerPick via="/quotations/customers" onPick={setCust} />
        ))}
        <b>البنود</b>
        {lines.map((l, i) => (
          <div key={i} className="card row mt-0" style={{ alignItems: 'flex-end' }}>
            <Field label="النوع">
              <select className="input" value={l.kind} onChange={(e) => set(i, { kind: e.target.value as LineIn['kind'] })}>
                <option value="service">خدمة (سعر الكتالوج)</option><option value="product">منتج</option><option value="manual">يدوي</option>
              </select>
            </Field>
            {l.kind === 'service' ? (
              <Field label="الخدمة والبند">
                <select className="input" value={(l.serviceId ?? '') + '|' + (l.item ?? '')} onChange={(e) => { const [s, it] = e.target.value.split('|'); set(i, { serviceId: s, item: it }) }}>
                  <option value="|">— اختار —</option>
                  {svcs.data?.flatMap((s) => s.items.filter((it) => it.current).map((it) => <option key={s.id + it.code} value={s.id + '|' + it.code}>{s.nameAr} — {it.nameAr}</option>))}
                </select>
              </Field>
            ) : (
              <>
                {l.kind === 'product' && (
                  <Field label="من الكتالوج" hint="الوصف والوحدة منه — السعر تكتبه">
                    <select className="input" value={l.productId ?? ''} onChange={(e) => {
                      const p = prods.data?.list.find((x) => x.id === e.target.value)
                      set(i, p ? { productId: p.id, description: p.nameAr + (p.model ? ' (' + p.model + ')' : ''), unitLabel: p.unitLabel, unitPrice: l.unitPrice || p.defaultPrice } : { productId: undefined })
                    }}>
                      <option value="">— بلا (وصف حر) —</option>
                      {prods.data?.list.map((p) => <option key={p.id} value={p.id}>{p.nameAr}{p.model ? ' — ' + p.model : ''}</option>)}
                    </select>
                  </Field>
                )}
                <Field label="الوصف"><input className="input" value={l.description ?? ''} onChange={(e) => set(i, { description: e.target.value })} /></Field>
                <Field label="الوحدة"><input className="input" style={{ width: 80 }} value={l.unitLabel ?? ''} onChange={(e) => set(i, { unitLabel: e.target.value })} /></Field>
                <Field label="سعر الوحدة"><input className="input" style={{ width: 120 }} type="number" min={0} value={l.unitPrice ?? 0} onChange={(e) => set(i, { unitPrice: Number(e.target.value) })} /></Field>
              </>
            )}
            <Field label="الكمية"><input className="input" style={{ width: 80 }} type="number" min={0} step="any" value={l.qty} onChange={(e) => set(i, { qty: Number(e.target.value) })} /></Field>
            <DeleteButton label="🗑️ شيل البند" ok="شيل" confirm={'تشيل البند ' + (i + 1) + '؟'} onConfirm={() => setLines(lines.filter((_, j) => j !== i))} />
          </div>
        ))}
        <QuoteTotal label="المجموع قبل الخصم (بأسعار اليوم)" groups={lines.filter((l) => l.kind === 'service').map((l) => ({ serviceId: l.serviceId ?? '', lines: [{ item: l.item ?? '', qty: l.qty }] }))}
          extra={lines.filter((l) => l.kind !== 'service').reduce((t, l) => t + Math.round((l.unitPrice ?? 0) * l.qty), 0)} />
        <div className="row">
          <button type="button" className="btn soft sm" onClick={() => setLines([...lines, { kind: 'service', qty: 1 }])}>+ خدمة</button>
          <button type="button" className="btn soft sm" onClick={() => setLines([...lines, { kind: 'product', qty: 1, unitPrice: 0, description: '' }])}>+ منتج</button>
          <button type="button" className="btn soft sm" onClick={() => setLines([...lines, { kind: 'manual', qty: 1, unitPrice: 0, description: '' }])}>+ بند يدوي</button>
        </div>
        <div className="grid2">
          <Field label="الخصم" hint="لحد حد الإعدادات يمشي، وفوگه الإصدار ينتظر موافقة">
            <div className="row">
              <select className="input" style={{ maxWidth: 120 }} value={dKind} onChange={(e) => setDKind(e.target.value)}><option value="">بلا</option><option value="pct">نسبة ٪</option><option value="amount">مبلغ</option></select>
              {dKind && <input className="input" style={{ maxWidth: 140 }} type="number" min={0} value={dValue} onChange={(e) => setDValue(Number(e.target.value))} />}
            </div>
          </Field>
          <Field label="ملاحظات"><input className="input" value={notes} onChange={(e) => setNotes(e.target.value)} /></Field>
        </div>
        <Field label="الشروط والأحكام" hint={termsText === null ? 'الجديد ياخذ القالب الافتراضي' : 'تتثبت ويا النسخة لما تنصدر'}>
          {termsText === null ? (
            <div className="row">{terms.data?.map((t) => <button type="button" key={t.id} className="btn soft sm" onClick={() => setTermsText(t.body)}>{t.name}{t.isDefault ? ' (افتراضي)' : ''}</button>)}
              <span className="hint">أو اتركها للافتراضي</span></div>
          ) : <textarea className="input" rows={4} value={termsText} onChange={(e) => setTermsText(e.target.value)} />}
        </Field>
        <div className="actions"><SaveButton busy={busy} disabled={(!init.id && !cust) || lines.length === 0}>حفظ المسودة</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function View({ id, onClose, onEdit, onProfile }: { id: string; onClose: () => void; onEdit: (d: Detail) => void; onProfile: (id: string) => void }) {
  const d = useLoad(() => api<Detail>('/quotations/' + id), [id])
  const [printing, setPrinting] = useState<number | null>(null)
  const [booking, setBooking] = useState(false)
  const run = async (p: Promise<unknown>, ok: string) => {
    try {
      await p
      toast(ok)
      d.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const withReason = async (title: string, path: string, ok: string) => {
    const reason = await askInput(title, 'السبب')
    if (reason) run(post('/quotations/' + id + path, { reason }), ok)
  }
  const x = d.data
  const manage = (x?.level ?? 0) >= 1
  const cur = x?.versions[0]
  return (
    <Modal title={x ? 'عرض ' + x.code : 'عرض'} onClose={onClose}>
      <ErrorBox error={d.error} />
      {!x || !cur ? <Loading /> : (
        <div className="stack">
          <div className="row">{badge(x.status)} <b>{x.customer}</b> <span dir="ltr">{x.phone}</span> <span className="hint">· {x.owner}</span></div>
          {x.reason && <div className="hint">السبب: {x.reason}</div>}
          <Lines v={cur} />
          <div className="row">
            <button type="button" className="btn soft" onClick={() => onProfile(x.id)}>📘 بروشور العرض الأولي</button>
            {x.status === 'draft' && <EditButton onClick={() => onEdit(x)}>✏️ تعديل المسودة</EditButton>}
            {x.status === 'draft' && <button className="btn primary" onClick={async () => {
              try {
                const r = await post<{ result: string }>('/quotations/' + id + '/issue')
                toast(r.result === 'pending' ? 'الخصم فوگ الحد — انرفع للموافقة' : 'انصدر')
                d.reload()
              } catch (e) {
                toast(errMsg(e), true)
              }
            }}>📤 إصدار</button>}
            {manage && (x.status === 'issued' || x.status === 'expired') && <button className="btn" onClick={() => run(post('/quotations/' + id + '/revise'), 'نسخة جديدة (مسودة)')}>🔄 {x.status === 'expired' ? 'تجديد بأسعار اليوم' : 'نسخة جديدة'}</button>}
            {manage && x.status === 'issued' && <ApproveButton onClick={() => run(post('/quotations/' + id + '/accept'), 'انقبل')}>✓ الزبون قبل</ApproveButton>}
            {manage && x.status === 'issued' && <RejectButton onClick={() => withReason('رفض ' + x.code, '/reject', 'انرفض')}>✕ الزبون رفض</RejectButton>}
            {manage && (x.status === 'draft' || x.status === 'issued') && <DeleteButton label="⏹ سحب" ok="سحب" confirm={'سحب ' + x.code} reason="السبب" onConfirm={(reason) => reason && run(post('/quotations/' + id + '/withdraw', { reason }), 'انسحب')} />}
            {manage && x.status === 'accepted' && !x.booking && <button className="btn primary" onClick={() => setBooking(true)}>📅 تحويل لحجز</button>}
          </div>
          {booking && <ToBooking id={id} v={x.versions.filter((v) => v.state === 'issued').sort((a, b) => b.number - a.number)[0]} onDone={() => { setBooking(false); d.reload() }} />}
          <h3>النسخ</h3>
          <ul className="stack">{x.versions.map((v) => (
            <li key={v.number}>
              <b>v{v.number}</b> — {v.state === 'issued' ? 'مُصدَرة ' + fmtDate(v.issuedAt) + ' (صالحة لـ' + v.validUntil + ')' : v.state === 'pending' ? 'بانتظار موافقة الخصم' : 'مسودة'} · {money(v.sums.total)}
              {v.state === 'issued' && <button className="btn soft sm" onClick={() => setPrinting(v.number)}>🖨️ طباعة</button>}
            </li>
          ))}</ul>
          <h3>السجل</h3>
          <ul className="stack">{x.events.map((e, i) => (
            <li key={i} className="hint">{fmtDateTime(e.at)} · {e.to ? (STATUS[e.to]?.[0] ?? e.to) : e.kind}{e.version ? ' (v' + e.version + ')' : ''}{e.reason ? ' — ' + e.reason : ''}{e.by ? ' · ' + e.by : ''}</li>
          ))}</ul>
        </div>
      )}
      {printing && <PrintView id={id} n={printing} onClose={() => setPrinting(null)} />}
    </Modal>
  )
}

function Lines({ v }: { v: Version }) {
  return (
    <table className="table">
      <thead><tr><th>#</th><th>البند</th><th>الكمية</th><th>سعر الوحدة</th><th>المبلغ</th></tr></thead>
      <tbody>{v.lines.map((l, i) => (
        <tr key={i}><td>{i + 1}</td><td>{l.description}{l.kind !== 'service' && <span className="hint"> ({l.kind === 'product' ? 'منتج' : 'يدوي'})</span>}</td>
          <td>{l.qty} {l.unitLabel ?? ''}</td><td>{money(l.unitPrice)}</td><td>{money(l.total)}</td></tr>
      ))}</tbody>
      <tfoot>
        <tr><td colSpan={4}>المجموع</td><td>{money(v.sums.subtotal)}</td></tr>
        {v.sums.discount > 0 && <tr><td colSpan={4}>الخصم ({v.sums.discountPct}٪)</td><td>− {money(v.sums.discount)}</td></tr>}
        {v.sums.tax > 0 && <tr><td colSpan={4}>الضريبة ({v.sums.taxPct}٪)</td><td>{money(v.sums.tax)}</td></tr>}
        <tr><td colSpan={4}><b>الصافي</b></td><td><b>{money(v.sums.total)}</b></td></tr>
        <tr><td colSpan={5} className="hint">{v.words} فقط لا غير</td></tr>
      </tfoot>
    </table>
  )
}

function ToBooking({ id, v, onDone }: { id: string; v?: Version; onDone: () => void }) {
  // ٤.٢ الحجز ياخذ بنود الخدمات بس — الخصم والضريبة والبنود الحرة ما تنتقل، فنبيّن الفرق قبل، وينكتب بملاحظات الحجز للمحاسب
  const svc = v?.lines.filter((l) => l.kind === 'service').reduce((t, l) => t + l.total, 0) ?? 0
  const extra = v?.lines.filter((l) => l.kind !== 'service') ?? []
  const gap = v && (v.sums.total !== svc || extra.length > 0)
  const kinds = useLoad(() => api<Opt[]>('/settings/lists/booking_kinds'), [])
  const [kind, setKind] = useState('')
  const [devices, setDevices] = useState(0)
  const [vehicle, setVehicle] = useState('')
  const go = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      const r = await post<{ code: string }>('/quotations/' + id + '/booking', { kindId: kind, ...(devices > 0 ? { deviceCount: devices, vehicleType: vehicle } : {}) })
      toast('انسجل الحجز ' + r.code + ' بنفس بنود الخدمات وأسعارها')
      onDone()
    } catch (err) {
      toast(errMsg(err), true)
    }
  }
  return (
    <form className="card row" onSubmit={go} style={{ alignItems: 'flex-end' }}>
      {gap && v && (
        <div className="alert warn" style={{ display: 'block', width: '100%' }}>
          الحجز ياخذ بنود الخدمات بس: <b>{money(svc)}</b> — والمتفق بالعرض <b>{money(v.sums.total)}</b>
          {v.sums.discount > 0 && <> · خصم {money(v.sums.discount)}</>}{v.sums.tax > 0 && <> · ضريبة {money(v.sums.tax)}</>}
          {extra.length > 0 && <> · بنود ما تنتقل: {extra.map((l) => l.description).join('، ')}</>}
          <div className="hint">الفرق ينكتب بملاحظات الحجز حتى المحاسب يطابق على المتفق.</div>
        </div>
      )}
      <Field label="نوع الحجز"><select className="input" value={kind} onChange={(e) => setKind(e.target.value)}><option value="">— اختار —</option>{kinds.data?.map((k) => <option key={k.id} value={k.id}>{k.nameAr}</option>)}</select></Field>
      <Field label="عدد الأجهزة (إذا الخدمة تطلبه)"><input className="input" style={{ width: 90 }} type="number" min={0} value={devices} onChange={(e) => setDevices(Number(e.target.value))} /></Field>
      {devices > 0 && <Field label="نوع المركبة"><input className="input" value={vehicle} onChange={(e) => setVehicle(e.target.value)} /></Field>}
      <SaveButton disabled={!kind}>سجّل الحجز</SaveButton>
    </form>
  )
}

// ٥.٢ المطبوع الرسمي — النسخة المُصدَرة بس. «طباعة» تفتح طباعة المتصفح (حفظ كـPDF).
function PrintView({ id, n, onClose }: { id: string; n: number; onClose: () => void }) {
  const p = useLoad(() => api<Print>('/quotations/' + id + '/print/' + n), [id, n])
  const ref = useRef<HTMLDivElement>(null)
  const onKey = useDialogKeys(ref, onClose)
  return (
    <div className="overlay print-host" onClick={onClose}>
      <div ref={ref} className="modal" role="dialog" aria-modal aria-label="طباعة العرض" tabIndex={-1} onKeyDown={onKey} style={{ maxWidth: 820, width: '100%' }} onClick={(e) => e.stopPropagation()}>
        <div className="spread no-print"><button className="btn primary" onClick={() => window.print()}>🖨️ طباعة / PDF</button><button type="button" className="modal-x" onClick={onClose} aria-label="سد">×</button></div>
        <ErrorBox error={p.error} />
        {!p.data ? <Loading /> : (
          <div className="print-area stack">
            <div className="spread"><h2 style={{ margin: 0 }}>{p.data.company}</h2><div><b>عرض سعر {p.data.code}</b> — النسخة {p.data.number}</div></div>
            <div className="spread">
              <div>السيد/ة: <b>{p.data.customer}</b>{p.data.contact && ' (' + p.data.contact + ')'} · <span dir="ltr">{p.data.phone}</span>{p.data.address && <div className="hint">{p.data.address}</div>}</div>
              <div className="hint">التاريخ: {fmtDate(p.data.issuedAt)} · صالح لغاية {p.data.validUntil}</div>
            </div>
            <Lines v={p.data} />
            {p.data.notes && <div>ملاحظات: {p.data.notes}</div>}
            {p.data.terms && <div><b>الشروط والأحكام</b><div style={{ whiteSpace: 'pre-wrap' }}>{p.data.terms}</div></div>}
            <div className="spread" style={{ marginTop: 32 }}>
              <div>توقيع الزبون: ____________</div>
              <div>عن {p.data.company}: ____________<div className="hint">{p.data.owner}</div></div>
            </div>
          </div>
        )}
      </div>
    </div>
  )
}
