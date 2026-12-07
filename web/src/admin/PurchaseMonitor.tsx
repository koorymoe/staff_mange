import { useState } from 'react'
import { api, put, errMsg } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Loading, PageHead, Stat, fmtDateTime } from '../ui/kit'
import { askOptionalNumber } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { money } from '../pages/MyPurchasing'
import { MonthNav } from '../ui/attendance'
import { thisMonth } from '../lib/time'

export type PAlert = {
  id: string; kind: string; kindAr: string; request: string | null; requestId: string | null; item: string | null; buyer: string; buyerId: string; supplier: string
  expected: number | null; actual: number | null; diff: number; pct: number; month: string; justification: string | null; justifiedAt: string | null; createdAt: string
}
type Standard = { productId: string; product: string; unitLabel: string; price: number | null; manual: boolean; note: string | null; last: number | null }

// الشهر ببغداد (مراجعة الهجوم L58) — مو توقيت الجهاز
export { thisMonth }

// «رقابة المشتريات» (قواعد المخزن ٣.٤، ٣.١٥): تنبيه بلا عقوبة — الفرق بالدينار وتبرير المشتري. ماكو غرامات ولا نقاط.
export default function PurchaseMonitor() {
  const s = useSession()
  const [month, setMonth] = useState(thisMonth())
  const [open, setOpen] = useState(false)
  const a = useLoad(() => api<{ list: PAlert[] }>('/purchasing/alerts?month=' + month + (open ? '&open=1' : '')), [month, open])
  const st = useLoad(() => api<{ list: Standard[] }>('/purchasing/standards'), [])
  const setStd = async (x: Standard) => {
    const v = await askOptionalNumber('السعر الستاندرد — ' + x.product, 'السعر اليدوي (فاضي = يرجع للمحسوب: أرخص سعر آخر 90 يوم)', { min: 0 })
    if (v === null) return
    const price = v === '' ? null : v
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
      <PageHead title="رقابة المشتريات" sub="تنبيه بلا عقوبة: أغلى من الستاندرد أو أرخص عرض، المورد رفع سعره، والميل لمورد. المشتري يكتب التبرير.">
        <MonthNav month={month} onChange={setMonth} />
      </PageHead>
      <ErrorBox error={a.error ?? st.error} />
      {a.data && <div className="stats">
        <Stat tone="amber" icon="💡" label="چان ممكن نوفّر" value={money(sum)} hint="أغلى من الستاندرد + اختيار الأغلى" />
        <Stat tone="red" icon="🔔" label="التنبيهات" value={a.data.list.length} hint={'بلا تبرير ' + a.data.list.filter((x) => !x.justification).length} />
      </div>}
      <label className="check mb-2"><input type="checkbox" checked={open} onChange={(e) => setOpen(e.target.checked)} /> بلا تبرير بس</label>
      {!a.data ? <Loading /> : a.data.list.length === 0 ? <Empty icon="👌" title="ماكو تنبيهات" reason={open ? 'كل تنبيهات هالشهر انكتب إلها تبرير.' : 'المشتريات بهالشهر ضمن الستاندرد — غيّر الشهر من فوگ.'} /> : <AlertTable list={a.data.list} />}

      <h2>الأسعار الستاندرد</h2>
      {!st.data ? <Loading /> : st.data.list.length === 0 ? <Empty icon="🏷️" title="ماكو أسعار ستاندرد" reason="السعر الستاندرد ينحسب من المشتريات (أرخص سعر آخر 90 يوم) أول ما تتم مشتريات." /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>المنتج</th><th>الستاندرد</th><th>آخر سعر</th><th /></tr></thead>
          <tbody>{st.data.list.map((x) => (
            <tr key={x.productId}>
              <td>{x.product}</td>
              <td>{money(x.price)} {x.price != null && <span className="hint">{x.manual ? 'يدوي' + (x.note ? ' — ' + x.note : '') : 'أرخص آخر 90 يوم'}</span>}</td>
              <td>{money(x.last)}</td>
              <td>{s.can('purchasing.settings') && <button className="btn soft sm" onClick={() => setStd(x)}>✏️ يدوي</button>}</td>
            </tr>
          ))}</tbody>
        </table></div>
      )}
    </>
  )
}

export function AlertTable({ list, onJustify }: { list: PAlert[]; onJustify?: (a: PAlert) => void }) {
  return (
    <div className="table-wrap"><table className="table">
      <thead><tr><th>التاريخ</th><th>التنبيه</th><th>المشتري / المورد</th><th>المتوقع ← الفعلي</th><th>الفرق</th><th>التبرير</th></tr></thead>
      <tbody>{list.map((x) => (
        <tr key={x.id}>
          <td>{fmtDateTime(x.createdAt)}</td>
          <td><b>{x.kindAr}</b>{x.request && <div className="hint">{x.request}{x.item ? ' · ' + x.item : ''}</div>}</td>
          <td>{x.buyer}<div className="hint">{x.supplier}</div></td>
          <td>{x.kind === 'bias' ? x.pct + '٪ من مشترياته' : money(x.expected) + ' ← ' + money(x.actual)}</td>
          <td>{x.diff ? money(x.diff) : '—'}{x.kind !== 'bias' && <div className="hint">{x.pct}٪</div>}</td>
          <td>{x.justification ?? (onJustify ? <button className="btn sm primary" onClick={() => onJustify(x)}>✍️ اكتب التبرير</button> : <Badge tone="warn">ينتظر تبرير</Badge>)}</td>
        </tr>
      ))}</tbody>
    </table></div>
  )
}
