import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Loading, PageHead, fmtDateTime } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

type Row = { id: string; code: string; customer: string; phone: string; address: string; reason: string | null; since: string | null; responsible: string | null; notes: string | null }
type Detail = Row & { lines?: { service: string; name: string; qty: number; removed: boolean }[]; events?: { kind: string; reason: string | null; by: string | null; at: string }[] }

// قواعد الحجوزات ٧.٣: الحجوزات المرحّلة للتقنيين — التقني يتواصل ويقرر.
export default function TechBookings() {
  const list = useLoad(() => api<Row[]>('/bookings/technicians'), [])
  const [open, setOpen] = useState<string | null>(null)
  const decide = async (r: Row, decision: 'phone' | 'visit' | 'crew') => {
    const label = { phone: 'انحلّت بالتلفون (الحجز يتسكّر)', visit: 'زيارة / كشف', crew: 'يحتاج طاقم (يرجع للحجوزات)' }[decision]
    const note = await askInput(r.code + ' — ' + label, 'شنو صار؟')
    if (!note) return
    try {
      await post('/bookings/' + r.id + '/tech', { decision, note })
      toast('انحفظ')
      list.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  return (
    <>
      <PageHead title="حجوزات التقنيين" sub="المرحّلة إلكم من الحجوزات بعد ما اتصلوا بالزبون. اتصل وقرر: بالتلفون، زيارة، أو طاقم. الحجز اللي انطلب له طاقم ما يتسكّر بالتلفون." />
      <ErrorBox error={list.error} />
      {!list.data ? <Loading /> : list.data.length === 0 ? <div className="card empty">ماكو حجوزات مرحّلة</div> : (
        <div className="stack">{list.data.map((r) => (
          <div key={r.id} className="card stack">
            <div className="spread">
              <button className="btn ghost" onClick={() => setOpen(open === r.id ? null : r.id)} aria-expanded={open === r.id}><b>{r.code}</b> — {r.customer}</button>
              <a href={'tel:' + r.phone} dir="ltr">📞 {r.phone}</a>
            </div>
            <div className="hint">سبب الترحيل: {r.reason} · {r.responsible} · {fmtDateTime(r.since)}</div>
            {open === r.id && <More id={r.id} />}
            <div className="row">
              <button className="btn sm primary" onClick={() => decide(r, 'phone')}>انحلّت بالتلفون</button>
              <button className="btn sm" onClick={() => decide(r, 'visit')}>زيارة / كشف</button>
              <button className="btn sm" onClick={() => decide(r, 'crew')}>يحتاج طاقم</button>
            </div>
          </div>
        ))}</div>
      )}
    </>
  )
}

function More({ id }: { id: string }) {
  const d = useLoad(() => api<Detail>('/bookings/technicians/' + id), [id])
  if (!d.data) return <Loading />
  return (
    <div className="hint">
      {d.data.address} · {d.data.lines?.filter((l) => !l.removed).map((l) => l.service + ': ' + l.name).join('، ')}
      {d.data.notes && <div>{d.data.notes}</div>}
      <ul>{d.data.events?.filter((e) => e.reason).map((e, i) => <li key={i}>{fmtDateTime(e.at)} — {e.reason} ({e.by ?? 'النظام'})</li>)}</ul>
    </div>
  )
}
