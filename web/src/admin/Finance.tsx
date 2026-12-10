import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, Stat, Tabs, fmtDate, fmtDateTime, today, type Tone } from '../ui/kit'
import { AddButton, ApproveButton, DetailsButton, RejectButton, SaveButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { FieldView, type FieldInfo } from '../ui/bookingField'
import { LineIcon } from '../ui/LineIcon'

type Row = {
  bookingId: string; code: string; customer: string; leader: string | null; doneAt: string | null; bookingInvoice: string | null; expected: number
  verdict: string | null; verdictAr: string | null; kind: string | null; received: number | null; note: string | null; status: string | null
  approvedInvoice: string | null; auditedBy: string | null; auditedAt: string | null; stale: boolean
  oldCollected: number | null // مستورد من القديم: المستلم هناك (اقتراح)
  systems?: string
}
type Detail = Row & {
  selfAudited: boolean
  lines: { service: string; item: string; qty: number; total: number }[]
  versions: { version: number; action: string; verdict: string; kind: string; expected: number; received: number; note: string | null; invoiceNo: string | null; reason: string | null; by: string; at: string }[]
}
type Credit = { id: string; booking: string; customer: string; phone: string; amount: number; paid: number; remaining: number; status: string; ageDays: number; overdue: boolean; openedAt: string
  payments?: { id: string; amount: number; paidOn: string; note: string | null; status: string; reason: string | null; by: string }[] }

export const money = (n: number | null | undefined) => (n == null ? '—' : n.toLocaleString('en-US') + ' د.ع')
const VERDICT: Record<string, [string, Tone]> = { match: ['مطابق', 'ok'], mismatch: ['غير مطابق', 'danger'], price_error: ['خطأ بالسعر', 'warn'] }
const KIND: Record<string, string> = { normal: 'عادي', credit: 'آجل', free: 'مجاني' }
const ACTION: Record<string, string> = { audit: 'تدقيق', edit: 'تعديل', approve: 'اعتماد', withdraw: 'سحب الاعتماد' }

// نفس جدول «تدقيق الحسابات» القديم: كود، الزبون، الليدر، الانتهاء، المبالغ، حالة التدقيق، والإجراءات بأيقونة.
function AuditTable({ list, onOpen, filtered }: { list: Row[]; onOpen: (r: Row) => void; filtered: boolean }) {
  const pill = (r: Row) =>
    r.status === 'approved' ? ['fn-ok', 'check', '✓ ' + (r.approvedInvoice ?? 'معتمد')]
      : r.verdict ? [r.verdict === 'match' ? 'fn-info' : 'fn-bad', r.verdict === 'match' ? 'check' : 'pulse', VERDICT[r.verdict][0]]
        : ['fn-wait', 'clock', 'بانتظار التدقيق']
  return (
    <div className="qt-wrap">
      <table className="qt-table">
        <thead>
          <tr className="qt-head">
            {([['hash', 'كود'], ['user', 'اسم الزبون'], ['layers', 'الليدر'], ['cal', 'تاريخ الانتهاء'], ['sigma', 'المتوقع'], ['db', 'المستلم'], ['pulse', 'حالة التدقيق'], ['gear', 'الإجراءات']] as const).map(([i, h], k) => (
              <th key={h} className="qt-th" style={{ textAlign: k < 3 ? 'right' : 'center' }}><span className="qt-th-in"><LineIcon n={i} />{h}</span></th>
            ))}
          </tr>
        </thead>
        <tbody>
          {list.map((r) => {
            const [cls, ic, label] = pill(r)
            return (
              <tr key={r.bookingId} className="qt-row">
                <td className="qt-td"><span className="qt-code" dir="ltr">{r.code}</span></td>
                <td className="qt-td qt-name">{r.customer}{r.bookingInvoice && <span className="qt-valid">فاتورة {r.bookingInvoice}</span>}</td>
                <td className="qt-td qt-proj">{r.leader ?? '—'}</td>
                <td className="qt-td qt-c">{r.doneAt ? <span className="qt-date"><LineIcon n="cal" />{fmtDate(r.doneAt)}</span> : <span className="qt-valid qt-valid-warn">انعاد فتحه — بالشغل</span>}</td>
                <td className="qt-td qt-c"><span className="qt-money qt-tot">{r.expected.toLocaleString('en-US')}<small>د.ع</small></span></td>
                <td className="qt-td qt-c">{r.received == null ? '—' : <span className="qt-money qt-net">{r.received.toLocaleString('en-US')}<small>د.ع</small></span>}</td>
                <td className="qt-td qt-c">
                  <span className={'fn-pill ' + cls}><LineIcon n={ic} />{label}</span>
                  {r.kind && r.kind !== 'normal' && <span className="qt-valid">{KIND[r.kind]}</span>}
                  {r.stale && <span className="qt-valid qt-valid-warn">{r.status === 'approved' ? 'انعاد فتحه — اسحب الاعتماد ودققه من جديد' : 'انعاد فتحه — دققه من جديد'}</span>}
                  {r.note && <span className="qt-valid">{r.note}</span>}
                </td>
                <td className="qt-td"><div className="qt-acts"><button type="button" title="تفاصيل وتدقيق" aria-label="تفاصيل وتدقيق" className="qt-act qt-eye" onClick={() => onOpen(r)}><LineIcon n="eye" /></button></div></td>
              </tr>
            )
          })}
          {list.length === 0 && <tr><td colSpan={8}><Empty icon="👌" title={filtered ? 'لا توجد نتائج مطابقة' : 'ماكو حجوزات هنا'} reason={filtered ? 'ماكو حجز يطابق البحث — غيّره وجرّب.' : 'كل شي بهالقائمة مخلّص — الجديد يطلع أول ما ينجز حجز أو ينحفظ تدقيق.'} /></td></tr>}
        </tbody>
      </table>
    </div>
  )
}

// «تدقيق الحسابات» (قواعد الأموال ١) بشكل شاشة القديم: بانر، مربعات العدّ (تفلتر)، بحث، وجدول.
// المنجز بس — الحكم والمستلم، والمطابق ينعتمد برقم فاتورة (إلا الآجل والمجاني).
export default function FinanceAudit() {
  const s = useSession()
  const approver = s.can('finance.approve')
  const [tab, setTab] = useState('todo')
  const [q, setQ] = useState('')
  const [range, setRange] = useState({ from: today(), to: today() })
  const d = useLoad(() => api<{ list: Row[] }>('/finance/audits?list=' + tab + (tab === 'approved' ? '&from=' + range.from + '&to=' + range.to : '')), [tab, range.from, range.to])
  const lists = ['todo', ...(approver ? ['approval'] : []), 'mine', 'approved']
  const counts = useLoad(async () => {
    const out: Record<string, number> = {}
    await Promise.all(lists.map(async (l) => { out[l] = (await api<{ list: Row[] }>('/finance/audits?list=' + l + (l === 'approved' ? '&from=' + range.from + '&to=' + range.to : ''))).list.length }))
    return out
  }, [approver, range.from, range.to, d.data])
  const [open, setOpen] = useState<string | null>(null)
  const tiles: [string, string, string][] = [['todo', 'بانتظار التدقيق', 'amber'], ...(approver ? [['approval', 'بانتظار الاعتماد', 'violet'] as [string, string, string]] : []), ['mine', '🚩 بلاغاتي', 'red'], ['approved', '✓ المعتمد', 'green']]
  const needle = q.trim().toLowerCase()
  const rows = (d.data?.list ?? []).filter((r) => !needle || [r.code, r.customer, r.leader ?? '', r.bookingInvoice ?? ''].some((v) => v.toLowerCase().includes(needle)))
  return (
    <div className="qt-page">
      <PageHead variant="banner" icon={false} title="📊 تدقيق الحسابات" sub="الحجوزات المنجزة بس — المتوقع والمستلم والحكم. غير المطابق وخطأ السعر بملاحظة وتروح للمراقبة، والتعديل ما يمحي الأصل." />
      <div className="fn-tiles">
        {tiles.map(([k, label, tone]) => (
          <button key={k} type="button" className={'fn-tile fn-' + tone + (tab === k ? ' on' : '')} aria-pressed={tab === k} onClick={() => setTab(k)}>
            <b>{counts.data?.[k] ?? '…'}</b>
            <span>{label}</span>
          </button>
        ))}
      </div>
      <div className="qt-search">
        <input type="text" value={q} onChange={(e) => setQ(e.target.value)} placeholder="بحث بكود الحجز، اسم الزبون، الليدر، أو رقم الفاتورة..." />
      </div>
      {tab === 'approved' && (
        <div className="filters">
          <Field label="من"><input className="input" type="date" value={range.from} onChange={(e) => setRange({ ...range, from: e.target.value })} /></Field>
          <Field label="لحد"><input className="input" type="date" value={range.to} onChange={(e) => setRange({ ...range, to: e.target.value })} /></Field>
        </div>
      )}
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : <AuditTable list={rows} filtered={!!needle} onOpen={(r) => setOpen(r.bookingId)} />}
      {open && <AuditForm id={open} approver={approver} onClose={() => setOpen(null)} onDone={() => d.reload()} />}
    </div>
  )
}

// ═══ «🧾 فواتير الليدر» — نقل LeaderInvoicesListPage القديم بشكله (12-10) ═══
// بالجديد «فاتورة الليدر» = الحجز المنجز ببنوده، وتدقيقها واعتمادها نفس «تدقيق الحسابات» — هاي نافذة ثانية على نفس السجل
// (مو نسخة ثانية): كل المنجز بفترة، مربعات الحالات، فلتر الليدر والمنظومة، والعين تفتح نفس شاشة التدقيق.
const INV_TILES: [string, string, string, string][] = [
  ['all', '📚', 'الكل', 'slate'], ['approved', '✔', 'الفواتير المكتملة', 'green'], ['flag', '👁', 'بانتظار تدقيق المراقب', 'violet'],
  ['approval', '⏳', 'بانتظار الاعتماد', 'amber'], ['todo', '🔍', 'بانتظار التدقيق', 'blue'],
]
const invState = (r: Row) => (r.status === 'approved' ? 'approved' : !r.verdict || r.stale ? 'todo' : r.verdict === 'match' ? 'approval' : 'flag')
const INV_PILL: Record<string, [string, string, string]> = {
  approved: ['fn-ok', 'check', 'مكتملة'], flag: ['fn-bad', 'eye', 'بانتظار المراقب'], approval: ['fn-info', 'clock', 'بانتظار الاعتماد'], todo: ['fn-wait', 'clock', 'بانتظار التدقيق'],
}
export function LeaderInvoices() {
  const s = useSession()
  const approver = s.can('finance.approve')
  // القديم يفتح على كل الفواتير — هنا آخر ٩٠ يوم (التاريخ يتغيّر من «من»)
  const [range, setRange] = useState(() => ({ from: new Date(Date.now() - 90 * 864e5).toLocaleDateString('en-CA', { timeZone: 'Asia/Baghdad' }), to: today() }))
  const [tile, setTile] = useState('all')
  const [leader, setLeader] = useState('')
  const [system, setSystem] = useState('')
  const [q, setQ] = useState('')
  const [open, setOpen] = useState<string | null>(null)
  const d = useLoad(() => api<{ list: Row[] }>('/finance/audits?list=all&from=' + range.from + '&to=' + range.to), [range.from, range.to])
  const all = d.data?.list ?? []
  const leaders = [...new Set(all.map((r) => r.leader).filter(Boolean) as string[])].sort()
  const systems = [...new Set(all.flatMap((r) => (r.systems ? r.systems.split('، ') : [])))].sort()
  const needle = q.trim().toLowerCase()
  const base = all.filter((r) => (!leader || r.leader === leader) && (!system || (r.systems ?? '').split('، ').includes(system)) &&
    (!needle || [r.code, r.customer, r.leader ?? '', r.bookingInvoice ?? '', r.approvedInvoice ?? ''].some((v) => v.toLowerCase().includes(needle))))
  const rows = tile === 'all' ? base : base.filter((r) => invState(r) === tile)
  const sum = rows.reduce((n, r) => n + r.expected, 0)
  return (
    <div className="qt-page">
      <PageHead variant="banner" icon={false} title="🧾 فواتير الليدر" sub="الفاتورة تجي أول لـ«بانتظار التدقيق» — تأشّر عليها مطابق أو غير مطابق أو خطأ بالسعر، فتنتقل لـ«بانتظار الاعتماد»، وهناك تقرر تعتمدها برقم الفاتورة أو تتركها." />
      <div className="fn-tiles inv-tiles">
        {INV_TILES.map(([k, ic, label, tone]) => (
          <button key={k} type="button" className={'fn-tile inv-tile fn-' + tone + (tile === k ? ' on' : '')} aria-pressed={tile === k} onClick={() => setTile(k)}>
            <i aria-hidden>{ic}</i>
            <span>{label}</span>
            <b>{k === 'all' ? base.length : base.filter((r) => invState(r) === k).length}</b>
          </button>
        ))}
      </div>
      <p className="inv-hint">ⓘ شغلك هنا: افتح الفاتورة، طابق بيها مبلغها، وأشّر الحكم (مطابق / غير مطابق / خطأ بالسعر). وبعد الحكم تنتقل لـ«بانتظار الاعتماد»{approver ? '، والاعتماد إلك.' : '.'}</p>
      <div className="filters">
        <Field label="كل الليدرز"><select className="input" value={leader} onChange={(e) => setLeader(e.target.value)}><option value="">كل الليدرز</option>{leaders.map((l) => <option key={l}>{l}</option>)}</select></Field>
        <Field label="كل المنظومات"><select className="input" value={system} onChange={(e) => setSystem(e.target.value)}><option value="">كل المنظومات</option>{systems.map((x) => <option key={x}>{x}</option>)}</select></Field>
        <Field label="من"><input className="input" type="date" value={range.from} onChange={(e) => e.target.value && setRange({ ...range, from: e.target.value })} /></Field>
        <Field label="لحد"><input className="input" type="date" value={range.to} onChange={(e) => e.target.value && setRange({ ...range, to: e.target.value })} /></Field>
      </div>
      <p className="inv-sum">العرض: <b>{rows.length}</b> فاتورة من إجمالي {all.length} فاتورة · مجموعها: <b>{money(sum)}</b></p>
      <div className="qt-search"><input type="text" value={q} onChange={(e) => setQ(e.target.value)} placeholder="بحث برقم الفاتورة، كود الحجز، الزبون، أو الليدر..." /></div>
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : (
        <div className="qt-wrap">
          <table className="qt-table">
            <thead>
              <tr className="qt-head">
                {([['hash', 'كود الحجز'], ['db', 'رقم الفاتورة'], ['layers', 'الليدر'], ['user', 'الزبون'], ['gear', 'المنظومات'], ['sigma', 'المجموع الصافي'], ['db', 'المستلم'], ['pulse', 'الحالة'], ['cal', 'التاريخ'], ['eye', 'إجراءات']] as const).map(([i, h], k) => (
                  <th key={h} className="qt-th" style={{ textAlign: k < 5 ? 'right' : 'center' }}><span className="qt-th-in"><LineIcon n={i} />{h}</span></th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((r) => {
                const [cls, ic, label] = INV_PILL[invState(r)]
                return (
                  <tr key={r.bookingId} className="qt-row">
                    <td className="qt-td"><span className="qt-code" dir="ltr">{r.code}</span></td>
                    <td className="qt-td" dir="ltr" style={{ textAlign: 'right' }}>{r.approvedInvoice ?? r.bookingInvoice ?? '—'}</td>
                    <td className="qt-td qt-proj">{r.leader ?? '—'}</td>
                    <td className="qt-td qt-name">{r.customer}</td>
                    <td className="qt-td">{r.systems || '—'}</td>
                    <td className="qt-td qt-c"><span className="qt-money qt-tot">{r.expected.toLocaleString('en-US')}<small>د.ع</small></span></td>
                    <td className="qt-td qt-c">{r.received == null ? '—' : <span className="qt-money qt-net">{r.received.toLocaleString('en-US')}<small>د.ع</small></span>}</td>
                    <td className="qt-td qt-c"><span className={'fn-pill ' + cls}><LineIcon n={ic} />{label}</span>{r.kind && r.kind !== 'normal' && <span className="qt-valid">{KIND[r.kind]}</span>}</td>
                    <td className="qt-td qt-c">{r.doneAt ? <span className="qt-date"><LineIcon n="cal" />{fmtDate(r.doneAt)}</span> : '—'}</td>
                    <td className="qt-td"><div className="qt-acts"><button type="button" title="افتح الفاتورة" aria-label="افتح الفاتورة" className="qt-act qt-eye" onClick={() => setOpen(r.bookingId)}><LineIcon n="eye" /></button></div></td>
                  </tr>
                )
              })}
              {rows.length === 0 && <tr><td colSpan={10}><Empty icon="🧾" title="لا توجد فواتير" reason={all.length ? 'ماكو فاتورة تطابق الفلتر — غيّره وجرّب.' : 'ماكو حجز منجز بهالفترة — غيّر «من» و«لحد».'} /></td></tr>}
            </tbody>
          </table>
        </div>
      )}
      {open && <AuditForm id={open} approver={approver} onClose={() => setOpen(null)} onDone={() => d.reload()} />}
    </div>
  )
}

function AuditForm({ id, approver, onClose, onDone }: { id: string; approver: boolean; onClose: () => void; onDone: () => void }) {
  const d = useLoad(() => api<Detail>('/finance/audits/' + id), [id])
  const [f, setF] = useState<{ verdict: string; kind: string; received: number | ''; note: string } | null>(null)
  const [inv, setInv] = useState('')
  const r = d.data
  const cur = f ?? (r ? { verdict: r.verdict ?? 'match', kind: r.kind ?? 'normal', received: r.received ?? r.oldCollected ?? r.expected, note: r.note ?? '' } : null)
  const run = async (p: Promise<unknown>, ok: string) => {
    try {
      await p
      toast(ok)
      d.reload()
      setF(null)
      onDone()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  return (
    <Modal title={r ? 'تدقيق ' + r.code : 'تدقيق'} onClose={onClose}>
      <ErrorBox error={d.error} />
      {!r || !cur ? <Loading /> : (
        <div className="stack print-area">
          {/* FINANCE ١.٣: ورقة التدقيق المطبوعة بترويسة الشركة ورقم الحجز وتاريخ الطبع */}
          <div className="spread print-only" style={{ borderBottom: '2px solid currentColor', paddingBottom: 8 }}><b style={{ fontSize: '1.2rem' }}>شركة الأماني</b><span>تدقيق الحجز {r.code}<br />طُبع {fmtDateTime(new Date().toISOString())}</span></div>
          <div><b>{r.customer}</b> · الليدر {r.leader ?? '—'} · {r.doneAt ? 'انجز ' + fmtDateTime(r.doneAt) : 'انعاد فتحه — بالشغل'}{r.bookingInvoice && <> · ورق الحجز: <code>{r.bookingInvoice}</code></>}</div>
          <table className="table">
            <thead><tr><th>الخدمة</th><th>البند</th><th>الكمية</th><th>المبلغ</th></tr></thead>
            <tbody>{r.lines.map((l, i) => <tr key={i}><td>{l.service}</td><td>{l.item}</td><td>{l.qty}</td><td>{money(l.total)}</td></tr>)}</tbody>
            <tfoot><tr><td colSpan={3}><b>المتوقع</b></td><td><b>{money(r.expected)}</b></td></tr></tfoot>
          </table>
          <LeaderReport id={id} />
          {r.status !== 'approved' ? (
            <form className="stack no-print" onSubmit={(e) => { e.preventDefault(); run(put('/finance/audits/' + id, { ...cur, received: Number(cur.received) }), 'انحفظ التدقيق') }}>
              <div className="grid2">
                <Field label="الحكم"><select className="input" value={cur.verdict} onChange={(e) => setF({ ...cur, verdict: e.target.value })}>{Object.entries(VERDICT).map(([k, [v]]) => <option key={k} value={k}>{v}</option>)}</select></Field>
                <Field label="النوع"><select className="input" value={cur.kind} onChange={(e) => setF({ ...cur, kind: e.target.value, received: e.target.value === 'free' ? 0 : cur.received })}>{Object.entries(KIND).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
                <Field label="المبلغ اللي دخل فعلاً" hint={cur.kind === 'credit' ? 'الباقي يصير آجل على الزبون بعد الاعتماد' : r.received == null && r.oldCollected != null ? `⚠️ معبّى من النظام القديم (المستلم هناك ${money(r.oldCollected)}) — تأكد منه قبل الحفظ` : undefined}>
                  <input className="input" type="number" min={0} disabled={cur.kind === 'free'} value={cur.received} onChange={(e) => setF({ ...cur, received: e.target.value === '' ? '' : Number(e.target.value) })} />
                </Field>
                <Field label={cur.verdict !== 'match' || cur.kind === 'free' ? 'الملاحظة (إجبارية)' : 'ملاحظة'}><input className="input" value={cur.note} onChange={(e) => setF({ ...cur, note: e.target.value })} /></Field>
              </div>
              <div className="actions"><SaveButton>{r.verdict ? 'حفظ التعديل' : 'حفظ التدقيق'}</SaveButton></div>
            </form>
          ) : <div><Badge tone="ok">✓ معتمد {r.approvedInvoice ? '— فاتورة ' + r.approvedInvoice : ''}</Badge></div>}
          {/* مراجعة الهجوم C27: اللي دقق ما يعتمد */}
          {approver && r.status === 'audited' && r.verdict === 'match' && r.selfAudited && <div className="hint no-print">انت دققت هالحجز — الاعتماد من شخص ثاني</div>}
          {approver && r.status === 'audited' && r.verdict === 'match' && !r.selfAudited && (
            <form className="row no-print" style={{ alignItems: 'flex-end' }} onSubmit={(e) => { e.preventDefault(); run(post('/finance/audits/' + id + '/approve', { invoiceNo: inv }), 'انعتمد') }}>
              {r.kind === 'normal' && !r.bookingInvoice && <Field label="رقم الفاتورة"><input className="input w-md" value={inv} onChange={(e) => setInv(e.target.value)} /></Field>}
              <ApproveButton type="submit">✓ اعتماد</ApproveButton>
            </form>
          )}
          {approver && r.status === 'approved' && <div className="no-print"><button className="btn del" onClick={async () => {
            const reason = await askInput('سحب الاعتماد', 'السبب (إجباري — ما يمحي شي)')
            if (reason) run(post('/finance/audits/' + id + '/withdraw', { reason }), 'انسحب الاعتماد')
          }}>⏹ سحب الاعتماد</button></div>}
          {r.versions.length > 0 && <details open><summary>السجل (ما ينمحي)</summary>
            <ul>{r.versions.map((v) => <li key={v.version}>{fmtDateTime(v.at)} — {v.by}: <b>{ACTION[v.action]}</b> · {VERDICT[v.verdict]?.[0]} · {KIND[v.kind]} · مستلم {money(v.received)}{v.invoiceNo ? ' · فاتورة ' + v.invoiceNo : ''}{v.note ? ' · ' + v.note : ''}{v.reason ? ' · السبب: ' + v.reason : ''}</li>)}</ul>
          </details>}
          <div className="no-print"><button className="btn sm" onClick={() => window.print()}>🖨️ طباعة</button></div>
        </div>
      )}
    </Modal>
  )
}

// «صندوق بلاغات التدقيق» (١.٤): المراقبة تشوف كل غير المطابق وخطأ السعر ويا اسم الليدر.
export function FinanceMonitor() {
  const d = useLoad(() => api<{ list: Row[] }>('/finance/monitor'), [])
  const [open, setOpen] = useState<string | null>(null)
  return (
    <>
      <PageHead title="بلاغات التدقيق" sub="غير المطابق وخطأ السعر من كل المحاسبين، ويا اسم الليدر." />
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : <AuditTable list={d.data.list} filtered={false} onOpen={(r) => setOpen(r.bookingId)} />}
      {open && <MonitorView id={open} onClose={() => setOpen(null)} />}
    </>
  )
}

// مراجعة الهجوم L39: «فتح» بالصندوق — تفاصيل البلاغ وتقرير الليدر، قراءة بس (مسار المراقبة، مو مسار التدقيق)
function MonitorView({ id, onClose }: { id: string; onClose: () => void }) {
  const d = useLoad(() => api<Detail>('/finance/monitor/' + id), [id])
  const r = d.data
  return (
    <Modal title={r ? 'بلاغ ' + r.code : 'بلاغ'} onClose={onClose}>
      <ErrorBox error={d.error} />
      {!r ? !d.error && <Loading /> : (
        <div className="stack">
          <div><b>{r.customer}</b> · الليدر {r.leader ?? '—'} · {r.doneAt ? 'انجز ' + fmtDateTime(r.doneAt) : 'انعاد فتحه — بالشغل'}{r.bookingInvoice && <> · ورق الحجز: <code>{r.bookingInvoice}</code></>}</div>
          <div>{r.verdict && <Badge tone={VERDICT[r.verdict][1]}>{VERDICT[r.verdict][0]}</Badge>} المتوقع {money(r.expected)} · المستلم {money(r.received)} · {r.auditedBy ?? '—'}{r.note && <div className="hint">{r.note}</div>}</div>
          <table className="table">
            <thead><tr><th>الخدمة</th><th>البند</th><th>الكمية</th><th>المبلغ</th></tr></thead>
            <tbody>{r.lines.map((l, i) => <tr key={i}><td>{l.service}</td><td>{l.item}</td><td>{l.qty}</td><td>{money(l.total)}</td></tr>)}</tbody>
          </table>
          <LeaderReport id={id} base="/finance/monitor/" />
          {r.versions.length > 0 && <details><summary>السجل (ما ينمحي)</summary>
            <ul>{r.versions.map((v) => <li key={v.version}>{fmtDateTime(v.at)} — {v.by}: <b>{ACTION[v.action]}</b> · {VERDICT[v.verdict]?.[0]} · {KIND[v.kind]} · مستلم {money(v.received)}{v.note ? ' · ' + v.note : ''}{v.reason ? ' · السبب: ' + v.reason : ''}</li>)}</ul>
          </details>}
        </div>
      )}
    </Modal>
  )
}

// «الآجل» (٢): المفتوح وباقيه وعمره، والدفعات (جزئية أو كاملة)، والإلغاء بسبب.
// FINANCE ١.٤: «المحاسب يشوف تقارير العمل حتى يطابق» — تقرير الليدر ومراحله وصور «بعد الشغل»، تنفتح وقت الحاجة
function LeaderReport({ id, base = '/finance/audits/' }: { id: string; base?: '/finance/audits/' | '/finance/monitor/' }) {
  const [open, setOpen] = useState(false)
  const f = useLoad(() => (open ? api<FieldInfo>(base + id + '/field') : Promise.resolve(null)), [id, open, base])
  return (
    <details className="no-print" onToggle={(e) => setOpen((e.target as HTMLDetailsElement).open)}>
      <summary>📋 تقرير الليدر والصور</summary>
      <ErrorBox error={f.error} />
      {open && (!f.data ? !f.error && <Loading /> : <FieldView f={f.data} photoBase={'/api/v1' + base + id + '/photos/'} />)}
    </details>
  )
}

export function Credits() {
  const [status, setStatus] = useState('open')
  const d = useLoad(() => api<{ list: Credit[] }>('/finance/credits?status=' + status), [status])
  const [open, setOpen] = useState<string | null>(null)
  const total = d.data?.list.reduce((t, c) => t + c.remaining, 0) ?? 0
  return (
    <>
      <PageHead title="الآجل" sub="ينفتح من اعتماد تدقيق «آجل» بالباقي. الدفعة ما تعبر الباقي، والتسديد الكامل يسكّره.">
        <a className="btn" href={'/api/v1/finance/credits/export?status=' + status} download>⬇ إكسل</a>
      </PageHead>
      {status === 'open' && d.data && <div className="stats"><Stat tone="amber" icon="⏳" label="مجموع الباقي" value={money(total)} /></div>}
      <Tabs label="الآجل" value={status} onChange={setStatus} items={[{ key: 'open', label: 'المفتوح' }, { key: 'paid', label: 'المسدد' }, { key: 'all', label: 'الكل' }]} />
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.list.length === 0 ? <Empty title="ماكو آجل" reason={status === 'open' ? 'ماكو زبون عليه باقي — الآجل ينفتح من اعتماد تدقيق «آجل».' : 'ماكو آجل بهالقائمة.'} /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>الحجز</th><th>الزبون</th><th>المبلغ</th><th>الباقي</th><th>العمر</th><th /></tr></thead>
          <tbody>{d.data.list.map((c) => (
            <tr key={c.id}>
              <td><code>{c.booking}</code></td><td>{c.customer}<div className="hint" dir="ltr">{c.phone}</div></td><td>{money(c.amount)}</td><td><b>{money(c.remaining)}</b></td>
              <td>{c.ageDays} يوم {c.overdue && <Badge tone="danger">متأخر</Badge>}</td>
              <td><DetailsButton open={open === c.id} onClick={() => setOpen(c.id)} /></td>
            </tr>
          ))}</tbody>
        </table></div>
      )}
      {open && <CreditDetail id={open} onClose={() => setOpen(null)} onChange={d.reload} />}
    </>
  )
}

function CreditDetail({ id, onClose, onChange }: { id: string; onClose: () => void; onChange: () => void }) {
  const d = useLoad(() => api<Credit>('/finance/credits/' + id), [id])
  const [f, setF] = useState({ amount: 0, paidOn: today(), note: '' })
  const [busy, setBusy] = useState(false) // مراجعة الهجوم C1: ضغطتين ما يطلعن طلبين
  const run = async (p: () => Promise<unknown>, ok: string) => {
    if (busy) return
    setBusy(true)
    try {
      await p()
      toast(ok)
      d.reload()
      onChange()
    } catch (e) {
      toast(errMsg(e), true)
    } finally {
      setBusy(false)
    }
  }
  const c = d.data
  return (
    <Modal title={c ? 'آجل ' + c.booking + ' — ' + c.customer : 'آجل'} onClose={onClose}>
      <ErrorBox error={d.error} />
      {!c ? <Loading /> : (
        <div className="stack">
          <div>المبلغ {money(c.amount)} · المدفوع {money(c.paid)} · <b>الباقي {money(c.remaining)}</b></div>
          {c.payments?.length ? <ul className="list-rows">{c.payments.map((p) => (
            <li key={p.id} className={p.status === 'cancelled' ? 'inactive' : ''}><span>{fmtDate(p.paidOn)} — {money(p.amount)} {p.status === 'cancelled' && <Badge>ملغية: {p.reason}</Badge>} <span className="hint">{p.by}{p.note ? ' · ' + p.note : ''}</span></span>
              {p.status === 'active' && <RejectButton sm onClick={async () => {
                const reason = await askInput('إلغاء الدفعة', 'السبب')
                if (reason) run(() => post('/finance/credit-payments/' + p.id + '/cancel', { reason }), 'انلغت')
              }} disabled={busy}>✕ إلغاء الدفعة</RejectButton>}</li>
          ))}</ul> : <Empty bare title="ماكو دفعات بعد" reason="أول دفعة يدفعها الزبون تنسجل من تحت." />}
          {c.status === 'open' && c.remaining > 0 && <form className="row" style={{ alignItems: 'flex-end' }} onSubmit={(e) => { e.preventDefault(); run(() => post('/finance/credits/' + id + '/payments', f), 'انسجلت الدفعة') }}>
            <Field label="المبلغ"><input className="input w-sm" type="number" min={1} max={c.remaining} value={f.amount || ''} onChange={(e) => setF({ ...f, amount: Number(e.target.value) })} /></Field>
            <Field label="تاريخ الدفعة"><input className="input w-sm" type="date" max={today()} value={f.paidOn} onChange={(e) => setF({ ...f, paidOn: e.target.value })} /></Field>
            <Field label="ملاحظة"><input className="input" value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} /></Field>
            <AddButton type="submit" what="دفعة" disabled={busy || f.amount <= 0 || f.amount > c.remaining} />
          </form>}
        </div>
      )}
    </Modal>
  )
}

// «الإيراد» (٦.١): المقبوض فعلاً بس — الحجوزات المعتمدة + دفعات الآجل + دفعات المشاريع المؤكدة. والحجوزات حسب المنسق اللي ثبّتها (٦.٢).
export function Revenue() {
  const first = today().slice(0, 8) + '01'
  const [range, setRange] = useState({ from: first, to: today() })
  const d = useLoad(() => api<{ bookings: number; credit: number; projects: number; total: number; byCoordinator: { name: string; amount: number; bookings: number }[] }>(
    '/finance/revenue?from=' + range.from + '&to=' + range.to), [range.from, range.to])
  const r = d.data
  return (
    <>
      <PageHead title="الإيراد" sub="المقبوض فعلاً بس. الملغي واللي بالانتظار ما ينحسب أبداً." />
      <div className="filters">
        <Field label="من"><input className="input" type="date" value={range.from} onChange={(e) => setRange({ ...range, from: e.target.value })} /></Field>
        <Field label="لحد"><input className="input" type="date" value={range.to} onChange={(e) => setRange({ ...range, to: e.target.value })} /></Field>
      </div>
      <ErrorBox error={d.error} />
      {!r ? <Loading /> : (
        <div className="stack">
          <div className="stats mb-0">
            <Stat tone="green" icon="💰" label="المجموع" value={money(r.total)} />
            <Stat tone="blue" icon="📅" label="الحجوزات" value={money(r.bookings)} />
            <Stat tone="amber" icon="⏳" label="دفعات الآجل" value={money(r.credit)} />
            <Stat tone="violet" icon="🏗️" label="دفعات المشاريع" value={money(r.projects)} />
          </div>
          <h2 className="mt-2">الحجوزات حسب المنسق</h2>
          {r.byCoordinator.length === 0 ? <Empty title="ماكو حجوزات معتمدة" reason="ما انعتمد حجز بهالفترة — وسّع التاريخ من فوگ." /> : (
            <div className="table-wrap"><table className="table"><thead><tr><th>المنسق</th><th>الحجوزات</th><th>المبلغ</th></tr></thead>
              <tbody>{r.byCoordinator.map((c) => <tr key={c.name}><td>{c.name}</td><td>{c.bookings}</td><td>{money(c.amount)}</td></tr>)}</tbody></table></div>
          )}
        </div>
      )}
    </>
  )
}
