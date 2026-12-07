import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, fmtDateTime, type Tone } from '../ui/kit'
import { AddButton, CancelButton, DeleteButton, SaveButton } from '../ui/buttons'
import { toast } from '../ui/toast'

export type MReq = {
  id: string; code: string; kind: string; booking: string | null; customer: string | null; project: string | null; requester: string; note: string | null; source: string
  status: string; statusAr: string; total: number | null; lines: number; linesDone: number; reason: string | null; createdAt: string; closedAt: string | null
}
export type MLine = {
  id: string; productId: string | null; description: string; unitLabel: string | null; qty: number; supplierId: string | null; supplier: string | null; unitPrice: number | null
  done: boolean; providedQty: number | null; providedPrice: number | null; providedSupplier: string | null; location: string | null
}
export type MDetail = MReq & {
  justification: string | null; round: number; rated: string[]; items: MLine[]
  quotes: { round: number; supplier: string; total: number; chosen: boolean; note: string | null }[]
  events: { kind: string; from: string | null; to: string | null; note: string | null; by: string | null; at: string }[]
}
type Product = { id: string; nameAr: string; model: string | null; unitLabel: string }
type LineIn = { productId: string; description: string; unitLabel: string; qty: number }

export const money = (n: number | null | undefined) => (n == null ? '—' : n.toLocaleString('en-US') + ' د.ع')
export const STATUS_BADGE: Record<string, string> = { new: 'warn', approval: 'warn', buying: '', done: 'ok', rejected: 'danger', withdrawn: '' }

// «طلباتي للمواد» (المشتريات ٣.٩): أي موظف يطلب — للزبون (برقم الحجز) أو احتياج، من الكتالوج أو نص حر.
export default function MyPurchasing() {
  const d = useLoad(() => api<{ list: MReq[] }>('/me/purchasing'), [])
  const [creating, setCreating] = useState(false)
  const [open, setOpen] = useState<string | null>(null)
  return (
    <>
      <PageHead title="طلباتي للمواد" sub="المشتريات تسعّر، والموافقة قبل الشراء، وتتبلّغ لما تتوفر (وإذا جزء، شكد توفّر).">
        <AddButton onClick={() => setCreating(true)}>+ طلب مواد</AddButton>
      </PageHead>
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.list.length === 0 ? <Empty icon="🛒" title="ماكو طلبات مواد" reason="اضغط «+ طلب مواد» فوگ تبدي — المشتريات تسعّر وتبلّغك لما تتوفر." /> : (
        <div className="items">{d.data.list.map((r) => {
          const tone = STATUS_BADGE[r.status] ?? ''
          return (
            <button key={r.id} type="button" className={'card reqcard' + (tone ? ' is-' + tone : ' is-info')} onClick={() => setOpen(r.id)}>
              <div className="spread"><code>{r.code}</code><Badge tone={tone as Tone}>{r.statusAr}</Badge></div>
              <b>{r.kind === 'customer' ? '👤 للزبون ' + (r.booking ?? '') : r.kind === 'project' ? '🏗️ للمشروع ' + (r.project ?? '') : '📦 احتياج'}</b>
              <div className="spread hint"><span>توفّر {r.linesDone} من {r.lines}</span><span>{fmtDateTime(r.createdAt)}</span></div>
              <div className="bar"><i className={r.linesDone >= r.lines ? 'ok' : 'primary'} style={{ width: (r.lines && r.linesDone ? Math.max(3, (r.linesDone / r.lines) * 100) : 0) + '%' }} /></div>
              {r.reason && <div className="hint">{r.reason}</div>}
            </button>
          )
        })}</div>
      )}
      {creating && <NewRequest onClose={() => setCreating(false)} onDone={() => { setCreating(false); d.reload() }} />}
      {open && <Mine id={open} onClose={() => setOpen(null)} onChange={d.reload} />}
    </>
  )
}

function Mine({ id, onClose, onChange }: { id: string; onClose: () => void; onChange: () => void }) {
  const d = useLoad(() => api<MDetail>('/me/purchasing/' + id), [id])
  const withdraw = async (reason?: string) => {
    if (!reason) return
    await post('/me/purchasing/' + id + '/withdraw', { reason })
    toast('انسحب')
    onChange()
    onClose()
  }
  return (
    <Modal title={d.data ? 'طلب ' + d.data.code : 'طلب'} onClose={onClose}>
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : (
        <div className="stack">
          <div><Badge tone={(STATUS_BADGE[d.data.status] ?? '') as Tone}>{d.data.statusAr}</Badge> {d.data.booking && <span>الحجز <code>{d.data.booking}</code> — {d.data.customer}</span>}</div>
          <div className="table-wrap">
            <table className="table">
              <thead><tr><th>المادة</th><th>المطلوب</th><th>توفّر</th></tr></thead>
              <tbody>{d.data.items.map((l) => (
                <tr key={l.id}><td>{l.description}</td><td>{l.qty} {l.unitLabel ?? ''}</td><td>{l.done ? '✓ ' + l.providedQty : '—'}</td></tr>
              ))}</tbody>
            </table>
          </div>
          {d.data.status === 'new' && <div className="actions"><DeleteButton label="⏹ سحب الطلب" ok="سحب" confirm="سحب الطلب" reason="ليش؟" onConfirm={withdraw} /></div>}
        </div>
      )}
    </Modal>
  )
}

function NewRequest({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const cat = useLoad(() => api<{ list: Product[] }>('/stock/catalog'), [])
  const [kind, setKind] = useState('internal')
  const [booking, setBooking] = useState('')
  const [project, setProject] = useState('')
  const [note, setNote] = useState('')
  const [lines, setLines] = useState<LineIn[]>([{ productId: '', description: '', unitLabel: '', qty: 1 }])
  const [busy, setBusy] = useState(false)
  const set = (i: number, p: Partial<LineIn>) => setLines(lines.map((l, j) => (j === i ? { ...l, ...p } : l)))
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      const r = await post<{ code: string }>('/me/purchasing', { kind, bookingCode: kind === 'customer' ? booking : '', projectCode: kind === 'project' ? project : '', note, lines })
      toast('انرفع الطلب ' + r.code)
      onDone()
    } catch (err) {
      toast(errMsg(err), true)
    } finally {
      setBusy(false)
    }
  }
  return (
    <Modal title="طلب مواد" onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <ErrorBox error={cat.error} />
        <div className="grid2">
          <Field label="النوع"><select className="input" value={kind} onChange={(e) => setKind(e.target.value)}><option value="internal">احتياج (شخصي / للشركة)</option><option value="customer">للزبون (مربوط بحجز)</option><option value="project">للمشروع (برقمه)</option></select></Field>
          {kind === 'project' && <Field label="رقم المشروع"><input className="input" dir="ltr" placeholder="PRJ-2026-0001" value={project} onChange={(e) => setProject(e.target.value)} /></Field>}
          {kind === 'customer' && <Field label="رقم الحجز"><input className="input" dir="ltr" placeholder="BK-000123" value={booking} onChange={(e) => setBooking(e.target.value)} /></Field>}
        </div>
        {lines.map((l, i) => (
          <div key={i} className="card row mt-0" style={{ alignItems: 'end' }}>
            <Field label="من الكتالوج">
              <select className="input" value={l.productId} onChange={(e) => {
                const p = cat.data?.list.find((x) => x.id === e.target.value)
                set(i, p ? { productId: p.id, description: p.nameAr + (p.model ? ' (' + p.model + ')' : ''), unitLabel: p.unitLabel } : { productId: '' })
              }}>
                <option value="">— مو بالكتالوج (اكتبها) —</option>
                {cat.data?.list.map((p) => <option key={p.id} value={p.id}>{p.nameAr}{p.model ? ' — ' + p.model : ''}</option>)}
              </select>
            </Field>
            <Field label="المادة"><input className="input" value={l.description} disabled={!!l.productId} onChange={(e) => set(i, { description: e.target.value })} /></Field>
            <Field label="الوحدة"><input className="input" style={{ width: 80 }} value={l.unitLabel} disabled={!!l.productId} onChange={(e) => set(i, { unitLabel: e.target.value })} /></Field>
            <Field label="الكمية"><input className="input" style={{ width: 80 }} type="number" min={0} step="any" value={l.qty} onChange={(e) => set(i, { qty: Number(e.target.value) })} /></Field>
            {lines.length > 1 && <DeleteButton label="🗑️ شيل" ok="شيل" aria-label="شيل المادة" confirm={'تشيل المادة ' + (i + 1) + '؟'} onConfirm={() => setLines(lines.filter((_, j) => j !== i))} />}
          </div>
        ))}
        <div><button type="button" className="btn soft sm" onClick={() => setLines([...lines, { productId: '', description: '', unitLabel: '', qty: 1 }])}>+ مادة</button></div>
        <Field label="ملاحظة"><input className="input" value={note} onChange={(e) => setNote(e.target.value)} /></Field>
        <div className="actions"><SaveButton busy={busy} disabled={(kind === 'customer' && !booking) || (kind === 'project' && !project)}>رفع الطلب</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}
