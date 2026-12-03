import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Loading, PageHead, fmtDateTime } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { REQ_STATUS } from '../pages/MyTools'

type Tool = { id: string; nameAr: string; inStore: number; out: number }
type Request = { id: string; account: string; tool: string; toolId: string; qty: number; reason: string; reasonText: string | null; status: string; inStore: number; createdAt: string }
type Custody = { id: string; tool: string; account: string; takenAt: string; dueAt: string; status: string; overdue: boolean }

// «مخزن الأدوات» (قواعد المخزن ١.٤–١.٦): الرصيد من الحركات، صرف الموافَق عليه أو تحويله للشراء، وتدقيق إرجاع العهدة.
export default function ToolStore() {
  const d = useLoad(() => api<{ tools: Tool[]; requests: Request[]; custody: Custody[] }>('/tools/store'), [])
  const [photo, setPhoto] = useState<string | null>(null)
  const run = async (p: Promise<unknown>, ok: string) => {
    try {
      await p
      toast(ok)
      d.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const qtyAsk = async (t: Tool, adjust: boolean) => {
    const v = await askInput((adjust ? 'تسوية ' : 'استلام ') + t.nameAr, adjust ? 'العدد (+ أو −)' : 'العدد المستلم', 1)
    if (!v) return
    const qty = Number(v)
    if (!Number.isInteger(qty) || qty === 0) return toast('اكتب عدد صحيح', true)
    const reason = adjust ? await askInput('سبب التسوية', 'مثلاً: جرد المخزن') : ''
    if (adjust && !reason) return
    run(post('/tools/store/' + t.id + '/receive', { qty, adjust, reason }), 'انحفظ')
  }
  return (
    <>
      <PageHead title="مخزن الأدوات" sub="الرصيد من الحركات بس — ما ينكتب باليد وما ينزل تحت الصفر." />
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : (
        <div className="stack">
          <h2>طلبات الأدوات</h2>
          {d.data.requests.length === 0 ? <div className="card empty">ماكو طلبات</div> : (
            <table className="table">
              <thead><tr><th>الموظف</th><th>الأداة</th><th>السبب</th><th>الحالة</th><th>بالمخزن</th><th /></tr></thead>
              <tbody>{d.data.requests.map((r) => (
                <tr key={r.id}>
                  <td>{r.account}</td><td>{r.tool} × {r.qty}</td><td>{r.reason}{r.reasonText ? ' — ' + r.reasonText : ''}</td>
                  <td>{REQ_STATUS[r.status]}<div className="hint">{fmtDateTime(r.createdAt)}</div></td><td>{r.inStore}</td>
                  <td>{r.status === 'approved' && <div className="row">
                    <button className="btn sm primary" disabled={r.inStore < r.qty} onClick={() => run(post('/tools/requests/' + r.id + '/dispense', {}), 'انصرفت')}>صرف</button>
                    <button className="btn sm" onClick={() => run(post('/tools/requests/' + r.id + '/dispense', { toPurchase: true }), 'انرفعت للشراء')}>للشراء</button>
                  </div>}</td>
                </tr>
              ))}</tbody>
            </table>
          )}
          <h2>العهدة</h2>
          {d.data.custody.length === 0 ? <div className="card empty">ماكو أدوات بالعهدة</div> : (
            <table className="table">
              <thead><tr><th>الأداة</th><th>عند</th><th>ترجع</th><th /></tr></thead>
              <tbody>{d.data.custody.map((c) => (
                <tr key={c.id}>
                  <td>{c.tool}</td><td>{c.account}</td><td>{fmtDateTime(c.dueAt)} {c.overdue && <span className="badge danger">فات وقتها</span>}</td>
                  <td>{c.status === 'returning' && <div className="row">
                    <button className="btn sm" onClick={() => setPhoto(photo === c.id ? null : c.id)}>📷 الصورة</button>
                    <button className="btn sm primary" onClick={() => run(post('/tools/custody/' + c.id + '/verify', { ok: true }), 'رجعت للمخزن')}>صحيح</button>
                    <button className="btn sm danger" onClick={async () => {
                      const reason = await askInput('الإرجاع مو صحيح', 'السبب')
                      if (reason) run(post('/tools/custody/' + c.id + '/verify', { ok: false, reason }), 'رجعت لعهدته')
                    }}>مو صحيح</button>
                  </div>}
                    {photo === c.id && <img src={'/api/v1/tools/custody/' + c.id + '/photo'} alt={'صورة إرجاع ' + c.tool} style={{ maxWidth: 240, borderRadius: 8, marginTop: 8 }} />}</td>
                </tr>
              ))}</tbody>
            </table>
          )}
          <h2>الرصيد</h2>
          <table className="table">
            <thead><tr><th>الأداة</th><th>بالمخزن</th><th>بالعهدة</th><th /></tr></thead>
            <tbody>{d.data.tools.map((t) => (
              <tr key={t.id}><td>{t.nameAr}</td><td>{t.inStore}</td><td>{t.out}</td>
                <td><div className="row"><button className="btn sm" onClick={() => qtyAsk(t, false)}>استلام</button><button className="btn sm ghost" onClick={() => qtyAsk(t, true)}>تسوية</button></div></td></tr>
            ))}</tbody>
          </table>
        </div>
      )}
    </>
  )
}
