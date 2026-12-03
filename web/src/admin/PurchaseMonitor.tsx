import { useState } from 'react'
import { api, put, errMsg } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Loading, PageHead, fmtDateTime } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { money } from '../pages/MyPurchasing'

export type PAlert = {
  id: string; kind: string; kindAr: string; request: string | null; requestId: string | null; item: string | null; buyer: string; buyerId: string; supplier: string
  expected: number | null; actual: number | null; diff: number; pct: number; month: string; justification: string | null; justifiedAt: string | null; createdAt: string
}
type Standard = { productId: string; product: string; unitLabel: string; price: number | null; manual: boolean; note: string | null; last: number | null }

export const thisMonth = () => {
  const d = new Date()
  return d.getFullYear() + '-' + String(d.getMonth() + 1).padStart(2, '0')
}

// «رقابة المشتريات» (قواعد المخزن ٣.٤، ٣.١٥): تنبيه بلا عقوبة — الفرق بالدينار وتبرير المشتري. ماكو غرامات ولا نقاط.
export default function PurchaseMonitor() {
  const s = useSession()
  const [month, setMonth] = useState(thisMonth())
  const [open, setOpen] = useState(false)
  const a = useLoad(() => api<{ list: PAlert[] }>('/purchasing/alerts?month=' + month + (open ? '&open=1' : '')), [month, open])
  const st = useLoad(() => api<{ list: Standard[] }>('/purchasing/standards'), [])
  const setStd = async (x: Standard) => {
    const v = await askInput('السعر الستاندرد — ' + x.product, 'السعر اليدوي (فاضي = يرجع للمحسوب: أرخص سعر آخر 90 يوم)', 0)
    if (v === null) return
    const price = v.trim() === '' ? null : Number(v)
    if (price !== null && (!Number.isInteger(price) || price < 0)) return toast('اكتب رقم صحيح', true)
    try {
      await put('/purchasing/standards/' + x.productId, { price })
      toast('انحفظ')
      st.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const sum = a.data?.list.reduce((t, x) => t + (x.kind === 'over_standard' || x.kind === 'cheaper_quote' ? x.diff : 0), 0) ?? 0
  return (
    <>
      <PageHead title="رقابة المشتريات" sub="تنبيه بلا عقوبة: أغلى من الستاندرد أو أرخص عرض، المورد رفع سعره، والميل لمورد. المشتري يكتب التبرير." />
      <ErrorBox error={a.error ?? st.error} />
      <div className="row" style={{ marginBottom: 8 }}>
        <input className="input" type="month" style={{ maxWidth: 180 }} value={month} onChange={(e) => setMonth(e.target.value)} aria-label="الشهر" />
        <label className="row"><input type="checkbox" checked={open} onChange={(e) => setOpen(e.target.checked)} /> بلا تبرير بس</label>
        {a.data && <span className="hint">«چان ممكن نوفّر»: <b>{money(sum)}</b></span>}
      </div>
      {!a.data ? <Loading /> : a.data.list.length === 0 ? <div className="card empty">ماكو تنبيهات 👌</div> : <AlertTable list={a.data.list} />}

      <h2>الأسعار الستاندرد</h2>
      {!st.data ? <Loading /> : (
        <table className="table">
          <thead><tr><th>المنتج</th><th>الستاندرد</th><th>آخر سعر</th><th /></tr></thead>
          <tbody>{st.data.list.map((x) => (
            <tr key={x.productId}>
              <td>{x.product}</td>
              <td>{money(x.price)} {x.price != null && <span className="hint">{x.manual ? 'يدوي' + (x.note ? ' — ' + x.note : '') : 'أرخص آخر 90 يوم'}</span>}</td>
              <td>{money(x.last)}</td>
              <td>{s.can('purchasing.settings') && <button className="btn sm ghost" onClick={() => setStd(x)}>يدوي</button>}</td>
            </tr>
          ))}</tbody>
        </table>
      )}
    </>
  )
}

export function AlertTable({ list, onJustify }: { list: PAlert[]; onJustify?: (a: PAlert) => void }) {
  return (
    <table className="table">
      <thead><tr><th>التاريخ</th><th>التنبيه</th><th>المشتري / المورد</th><th>المتوقع ← الفعلي</th><th>الفرق</th><th>التبرير</th></tr></thead>
      <tbody>{list.map((x) => (
        <tr key={x.id}>
          <td>{fmtDateTime(x.createdAt)}</td>
          <td><b>{x.kindAr}</b>{x.request && <div className="hint">{x.request}{x.item ? ' · ' + x.item : ''}</div>}</td>
          <td>{x.buyer}<div className="hint">{x.supplier}</div></td>
          <td>{x.kind === 'bias' ? x.pct + '٪ من مشترياته' : money(x.expected) + ' ← ' + money(x.actual)}</td>
          <td>{x.diff ? money(x.diff) : '—'}{x.kind !== 'bias' && <div className="hint">{x.pct}٪</div>}</td>
          <td>{x.justification ?? (onJustify ? <button className="btn sm primary" onClick={() => onJustify(x)}>اكتب التبرير</button> : <span className="badge warn">ينتظر</span>)}</td>
        </tr>
      ))}</tbody>
    </table>
  )
}
