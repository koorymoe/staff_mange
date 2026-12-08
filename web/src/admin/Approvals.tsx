import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Field, Loading, PageHead, fmtDate } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

type Flow = { code: string; app: string; label: string; amountLabel?: string }
type Limit = { id: string; flow: string; minRank: number; maxAmount: number; enforced: boolean; active: boolean; reason?: string | null; createdAt: string }

// حدود القرار (DOA): كرسي برتبة كذا أو أعلى يقرر لحد كذا بكل مسار.
// «مرجع» = يگدر يوافق فوگه وينسجل. «إجباري» = الطلب يعبره للأعلى تلقائياً.
export default function Approvals() {
  const flows = useLoad(() => api<Flow[]>('/workflow/flows'), [])
  const limits = useLoad(() => api<Limit[]>('/workflow/limits'), [])
  const [f, setF] = useState({ flow: '', minRank: 60, maxAmount: 0, enforced: false })
  const label = (code: string) => flows.data?.find((x) => x.code === code)?.label ?? code
  const withAmount = (flows.data ?? []).filter((x) => x.amountLabel)
  const add = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/workflow/limits', f)
      toast('انضاف')
      limits.reload()
    } catch (err) {
      toast(errMsg(err), true)
    }
  }
  const stop = async (l: Limit) => {
    const reason = await askInput('إيقاف الحد', 'السبب')
    if (!reason) return
    try {
      await post('/workflow/limits/' + l.id + '/stop', { reason })
      toast('انوقف')
      limits.reload()
    } catch (err) {
      toast(errMsg(err), true)
    }
  }
  return (
    <>
      <PageHead title="حدود القرار" sub="الحد ما يتعدل — يتوقف بسبب وينضاف غيره. جدول DOA بعده مقترح لحد ما دازاي يعتمده." />
      <ErrorBox error={flows.error ?? limits.error} />
      <form className="card grid2" style={{ marginBottom: 16 }} onSubmit={add}>
        <Field label="المسار" hint={withAmount.length === 0 ? 'ماكو مسارات بمبلغ بعد — تنضاف ويا تطبيقاتها' : undefined}>
          <select className="input" value={f.flow} onChange={(e) => setF({ ...f, flow: e.target.value })}>
            <option value="">— اختار —</option>
            {withAmount.map((x) => <option key={x.code} value={x.code}>{x.label} ({x.amountLabel})</option>)}
          </select>
        </Field>
        <Field label="من رتبة" hint="الكرسي برتبة هالرقم أو أعلى"><input className="input" type="number" min={1} max={100} value={f.minRank} onChange={(e) => setF({ ...f, minRank: Number(e.target.value) })} /></Field>
        <Field label="يقرر لحد"><input className="input" type="number" min={0} value={f.maxAmount} onChange={(e) => setF({ ...f, maxAmount: Number(e.target.value) })} /></Field>
        <Field label="النوع">
          <select className="input" value={f.enforced ? '1' : '0'} onChange={(e) => setF({ ...f, enforced: e.target.value === '1' })}>
            <option value="0">مرجع (يوافق فوگه وينسجل)</option>
            <option value="1">إجباري (يصعد تلقائياً)</option>
          </select>
        </Field>
        <div className="actions"><button className="btn primary" disabled={!f.flow}>+ إضافة حد</button></div>
      </form>
      {!limits.data ? !limits.error && <Loading /> : limits.data.length === 0 ? <Empty icon="⚖️" title="ماكو حدود" reason="كل كرسي يقرر بلا سقف — ضيف حد من فوگ حتى المبلغ الأكبر يصعد لكرسي أعلى." /> : (
        <div className="table-wrap">
          <table className="table">
            <thead><tr><th>المسار</th><th>من رتبة</th><th>لحد</th><th>النوع</th><th>الحالة</th><th>من</th><th /></tr></thead>
            <tbody>{limits.data.map((l) => (
              <tr key={l.id} className={l.active ? '' : 'inactive'}>
                <td>{label(l.flow)}</td>
                <td>{l.minRank}</td>
                <td>{l.maxAmount.toLocaleString('en-US')}</td>
                <td>{l.enforced ? <span className="badge danger">إجباري</span> : <span className="badge">مرجع</span>}</td>
                <td>{l.active ? <span className="badge ok">فعال</span> : <span className="badge" title={l.reason ?? ''}>موقوف</span>}</td>
                <td>{fmtDate(l.createdAt)}</td>
                <td>{l.active && <button className="btn del" onClick={() => stop(l)}>⏹ إيقاف</button>}</td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
    </>
  )
}
