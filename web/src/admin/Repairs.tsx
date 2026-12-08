import { useEffect, useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Field, Loading, Modal, PageHead, fmtDate, fmtDateTime, today } from '../ui/kit'
import { AddButton, CancelButton, RejectButton, SaveButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { PrintSheet } from '../ui/printSheet'

// صيانة الأجهزة (rules/REPAIRS.md — مسودة ت٧٢): جهاز الزبون بالورشة — تسجيل ← استلام ← تسليم ويا شنو انسوى.

type Status = 'new' | 'received' | 'delivered' | 'cancelled'
type Ticket = {
  id: string; code: string; customerId: string; customer: string; customerCode: string; phone: string; device: string; serial: string | null; problem: string
  appointment: string | null; status: Status; by: string; at: string; receivedAt: string | null; deliveredAt: string | null; workDone: string | null
  cancelledAt: string | null; cancelReason: string | null; late: boolean; missed: boolean
}
type Cust = { id: string; code: string; name: string; phone: string }

const STATUS: Record<Status, [string, string]> = { new: ['ينتظر الجهاز', ''], received: ['🔧 بالورشة', 'warn'], delivered: ['✅ تسلّم', 'ok'], cancelled: ['انلغى', ''] }

function NewTicket({ onClose }: { onClose: (saved: boolean) => void }) {
  const [q, setQ] = useState('')
  const [hits, setHits] = useState<Cust[]>([])
  const [cust, setCust] = useState<Cust | null>(null)
  const [f, setF] = useState({ device: '', serial: '', problem: '', appointment: '' })
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    if (cust || q.trim().length < 3) return
    const t = setTimeout(() => { api<{ list: Cust[] }>('/repairs/customers?q=' + encodeURIComponent(q.trim())).then((r) => setHits(r.list)).catch(() => setHits([])) }, 300)
    return () => clearTimeout(t)
  }, [q, cust])
  const shown = !cust && q.trim().length >= 3 ? hits : []
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!cust) return
    setBusy(true)
    try {
      const r = await post<{ code: string }>('/repairs', { ...f, customerId: cust.id })
      toast('انسجلت ' + r.code)
      onClose(true)
    } catch (er) { toast(errMsg(er), true) } finally { setBusy(false) }
  }
  return (
    <Modal title="جهاز جديد للصيانة" onClose={() => onClose(false)}>
      <form className="stack" onSubmit={save}>
        {cust ? (
          <div className="card is-ok spread mt-0"><span><b>{cust.name}</b><br /><span className="hint">{cust.code} · {cust.phone}</span></span><button type="button" className="btn soft sm" onClick={() => { setCust(null); setQ('') }}>تغيير</button></div>
        ) : (
          <Field label="الزبون" hint="الاسم أو الكود، أو رقم الهاتف كامل — الزبون الجديد ينضاف من صفحة الزبائن">
            <input className="input" value={q} onChange={(e) => setQ(e.target.value)} placeholder="🔍 بحث" />
            {shown.length > 0 && <div className="stack gap-2 mt-2">{shown.map((c) => <button type="button" key={c.id} className="btn" style={{ justifyContent: 'flex-start' }} onClick={() => setCust(c)}>{c.name} · {c.phone}</button>)}</div>}
          </Field>
        )}
        <div className="grid2">
          <Field label="الجهاز"><input className="input" maxLength={120} placeholder="مثلاً: كاميرا هيك فيجن" value={f.device} onChange={(e) => setF({ ...f, device: e.target.value })} /></Field>
          <Field label="السيريال (اختياري)"><input className="input" maxLength={80} dir="ltr" value={f.serial} onChange={(e) => setF({ ...f, serial: e.target.value })} /></Field>
        </div>
        <Field label="المشكلة"><textarea className="input" rows={3} maxLength={1000} value={f.problem} onChange={(e) => setF({ ...f, problem: e.target.value })} /></Field>
        <Field label="موعد جلب الجهاز (اختياري)"><input className="input" type="date" min={today()} value={f.appointment} onChange={(e) => setF({ ...f, appointment: e.target.value })} /></Field>
        <div className="actions"><SaveButton busy={busy} disabled={!cust || f.device.trim().length < 2 || f.problem.trim().length < 3}>تسجيل</SaveButton><CancelButton onClick={() => onClose(false)} /></div>
      </form>
    </Modal>
  )
}

export function Repairs() {
  const [q, setQ] = useState('')
  const [term, setTerm] = useState('')
  const [adding, setAdding] = useState(false)
  const [printing, setPrinting] = useState<Ticket | null>(null)
  const d = useLoad(() => api<{ list: Ticket[] }>('/repairs' + (term ? '?q=' + encodeURIComponent(term) : '')), [term])
  useEffect(() => { const t = setTimeout(() => setTerm(q.trim()), 350); return () => clearTimeout(t) }, [q])
  const step = async (x: Ticket, s: 'receive' | 'deliver' | 'cancel') => {
    let note = ''
    if (s !== 'receive') {
      const v = await askInput((s === 'deliver' ? 'تسليم ' : 'إلغاء ') + x.code + ' — ' + x.device, s === 'deliver' ? 'شنو انسوى بالجهاز؟ (وإذا رجع بلا تصليح اكتب ليش)' : 'سبب الإلغاء', s === 'deliver' ? 3 : 5)
      if (v == null) return
      note = v
    }
    try { await post('/repairs/' + x.id + '/step', { step: s, note }); toast(s === 'receive' ? 'استلمنا الجهاز' : s === 'deliver' ? 'تسلّم للزبون' : 'انلغت'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  const open = d.data?.list.filter((x) => x.status === 'new' || x.status === 'received') ?? []
  const closed = d.data?.list.filter((x) => x.status === 'delivered' || x.status === 'cancelled') ?? []
  const card = (x: Ticket) => (
    <div key={x.id} className={'card mt-0 is-' + (x.late ? 'danger' : x.status === 'received' ? 'warn' : x.status === 'delivered' ? 'ok' : 'muted')}>
      <div className="spread"><span><code>{x.code}</code> <b>{x.device}</b></span><span className={'badge ' + (x.late || x.missed ? 'danger' : STATUS[x.status][1])}>{x.late ? 'متأخر' : x.missed ? 'فات الموعد' : STATUS[x.status][0]}</span></div>
      <div className="muted" style={{ whiteSpace: 'pre-wrap' }}>{x.problem}</div>
      <div className="hint">{x.customer} · <a href={'tel:' + x.phone}>{x.phone}</a>{x.serial && ' · ' + x.serial}{x.appointment && x.status === 'new' && ' · الموعد ' + fmtDate(x.appointment)}</div>
      <div className="hint">سجّله {x.by} · {fmtDateTime(x.at)}{x.receivedAt && ' · استلمنا ' + fmtDateTime(x.receivedAt)}{x.deliveredAt && ' · تسلّم ' + fmtDateTime(x.deliveredAt)}</div>
      {x.workDone && <div className="alert ok" style={{ display: 'block' }}>🔧 {x.workDone}</div>}
      {x.cancelReason && <div className="alert" style={{ display: 'block' }}>انلغى: {x.cancelReason}</div>}
      {x.status !== 'cancelled' && (
        <div className="actions">
          {x.status === 'new' && <button className="btn primary" onClick={() => step(x, 'receive')}>📥 استلمنا الجهاز</button>}
          {x.status === 'received' && <button className="btn primary" onClick={() => step(x, 'deliver')}>📤 تسليم للزبون</button>}
          {x.status !== 'new' && <button className="btn soft sm" onClick={() => setPrinting(x)}>🖨️ {x.status === 'delivered' ? 'وصل التسليم' : 'وصل الاستلام'}</button>}
          {x.status === 'new' && <RejectButton sm onClick={() => step(x, 'cancel')}>✕ إلغاء التذكرة</RejectButton>}
        </div>
      )}
    </div>
  )
  return (
    <>
      <PageHead title="صيانة الأجهزة" sub="أجهزة الزبائن بالورشة (كاميرا، إنذار، بصمة…). الجهاز اللي صار له أسبوع عندنا يطلع أحمر.">
        <AddButton what="جهاز" onClick={() => setAdding(true)} />
      </PageHead>
      <div className="filters">
        <label className="field search"><span>بحث</span><input className="input" placeholder="🔍 رقم التذكرة، الجهاز، السيريال، الزبون أو هاتفه" value={q} onChange={(e) => setQ(e.target.value)} /></label>
      </div>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : (
        <>
          {open.length === 0 ? <Empty icon="✅" title="ماكو أجهزة مفتوحة" reason={term ? 'ماكو جهاز مفتوح يطابق البحث.' : 'كل الأجهزة تسلّمت — «+ إضافة جهاز» يسجّل جهاز زبون جديد.'} /> : <div className="items">{open.map(card)}</div>}
          {closed.length > 0 && <><h2 className="mt-6">المسكّرة (60 يوم)</h2><div className="items">{closed.map(card)}</div></>}
        </>
      )}
      {adding && <NewTicket onClose={(saved) => { setAdding(false); if (saved) d.reload() }} />}
      {printing && <PrintSheet title={printing.status === 'delivered' ? 'وصل تسليم جهاز' : 'وصل استلام جهاز'} number={printing.code} onClose={() => setPrinting(null)}
        rows={[
          ['الزبون', printing.customer + ' (' + printing.customerCode + ')'],
          ['الهاتف', <span dir="ltr">{printing.phone}</span>],
          ['الجهاز', printing.device],
          ...(printing.serial ? [['السيريال', <span dir="ltr">{printing.serial}</span>] as [string, React.ReactNode]] : []),
          ['المشكلة', printing.problem],
          ['استلمنا الجهاز', printing.receivedAt ? fmtDateTime(printing.receivedAt) : '—'],
          ...(printing.deliveredAt ? [['تسلّم للزبون', fmtDateTime(printing.deliveredAt)] as [string, React.ReactNode], ['شنو انسوى', printing.workDone ?? '—'] as [string, React.ReactNode]] : []),
        ]}
        signers={[{ role: 'الورشة' }, { role: 'الزبون', name: printing.customer }]}>
        <p className="hint">احتفظ بهالوصل — رقمه <span dir="ltr">{printing.code}</span> تسأل بيه عن جهازك.</p>
      </PrintSheet>}
    </>
  )
}
