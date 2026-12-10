import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Loading, PageHead, fmtDateTime } from '../ui/kit'
import { ApproveButton, RejectButton } from '../ui/buttons'
import { askInput, askNumber } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { REQ_STATUS } from '../pages/MyTools'

type Tool = { id: string; nameAr: string; inStore: number; out: number }
type Request = { id: string; account: string; tool: string; toolId: string; qty: number; reason: string; reasonText: string | null; status: string; inStore: number; createdAt: string }
type Custody = { id: string; tool: string; account: string; takenAt: string; dueAt: string; status: string; overdue: boolean }

// «مخزن الأدوات» (قواعد المخزن ١.٤–١.٦): الرصيد من الحركات، صرف الموافَق عليه أو تحويله للشراء، وتدقيق إرجاع العهدة.
export default function ToolStore() {
  const d = useLoad(() => api<{ tools: Tool[]; requests: Request[]; custody: Custody[] }>('/tools/store'), [])
  const [photo, setPhoto] = useState<string | null>(null)
  const [q, setQ] = useState('')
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
    const qty = await askNumber((adjust ? 'تسوية ' : 'استلام ') + t.nameAr, adjust ? 'العدد (+ أو −)' : 'العدد المستلم', adjust ? { nonZero: true } : { min: 1 })
    if (qty == null) return
    const reason = adjust ? await askInput('سبب التسوية', 'مثلاً: جرد المخزن') : ''
    if (adjust && !reason) return
    run(post('/tools/store/' + t.id + '/receive', { qty, adjust, reason }), 'انحفظ')
  }
  return (
    <>
      <PageHead variant="banner" icon={false} title="🧰 مخزن الأدوات" sub="الرصيد من الحركات بس — ما ينكتب باليد وما ينزل تحت الصفر. من ينقص شي عند موظف انطيه من هنا، ومن يرجّعها يرجع العدد بعد التدقيق." />
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : (
        <div className="stack">
          {/* «أدوات المخزن التخصصية» القديمة (12-10): الرصيد أول شي ويا بحث */}
          <input className="input" placeholder="بحث باسم الأداة..." value={q} onChange={(e) => setQ(e.target.value)} aria-label="بحث باسم الأداة" />
          {d.data.tools.length === 0 ? <Empty icon="🔧" title="ماكو أدوات بعد" reason="الأدوات تنضاف من صفحة «العُدد»." /> : <div className="table-wrap"><table className="table">
            <thead><tr><th>الأداة</th><th>الكل</th><th>بالمخزن هسه</th><th>عند الموظفين</th><th>إجراء</th></tr></thead>
            <tbody>{d.data.tools.filter((t) => !q.trim() || t.nameAr.includes(q.trim())).map((t) => (
              <tr key={t.id}><td>{t.nameAr}</td><td>{t.inStore + t.out}</td><td>{t.inStore}</td><td>{t.out}</td>
                <td><div className="row"><button className="btn soft sm" onClick={() => qtyAsk(t, false)}>📥 استلام</button><button className="btn soft sm" onClick={() => qtyAsk(t, true)}>⚖️ تسوية</button></div></td></tr>
            ))}</tbody>
          </table></div>}
          <h2>طلبات الأدوات</h2>
          {d.data.requests.length === 0 ? <Empty icon="🧰" title="ماكو طلبات أدوات" reason="الطلب يوصل هنا بعد ما ينوافق عليه من «عدتي»." /> : (
            <div className="table-wrap"><table className="table">
              <thead><tr><th>الموظف</th><th>الأداة</th><th>السبب</th><th>الحالة</th><th>بالمخزن</th><th /></tr></thead>
              <tbody>{d.data.requests.map((r) => (
                <tr key={r.id}>
                  <td>{r.account}</td><td>{r.tool} × {r.qty}</td><td>{r.reason}{r.reasonText ? ' — ' + r.reasonText : ''}</td>
                  <td>{REQ_STATUS[r.status]}<div className="hint">{fmtDateTime(r.createdAt)}</div></td><td>{r.inStore}</td>
                  <td>{r.status === 'approved' && <div className="row">
                    <button className="btn sm primary" disabled={r.inStore < r.qty} onClick={() => run(post('/tools/requests/' + r.id + '/dispense', {}), 'انصرفت')}>📤 صرف</button>
                    <button className="btn sm" onClick={() => run(post('/tools/requests/' + r.id + '/dispense', { toPurchase: true }), 'انرفعت للشراء')}>🛒 للشراء</button>
                  </div>}</td>
                </tr>
              ))}</tbody>
            </table></div>
          )}
          <h2>العهدة</h2>
          {d.data.custody.length === 0 ? <Empty icon="🪛" title="ماكو أدوات بالعهدة" reason="الأداة تصير بالعهدة من تنصرف لموظف." /> : (
            <div className="table-wrap"><table className="table">
              <thead><tr><th>الأداة</th><th>عند</th><th>ترجع</th><th /></tr></thead>
              <tbody>{d.data.custody.map((c) => (
                <tr key={c.id}>
                  <td>{c.tool}</td><td>{c.account}</td><td>{fmtDateTime(c.dueAt)} {c.overdue && <Badge tone="danger">فات وقتها</Badge>}</td>
                  <td>{c.status === 'returning' && <div className="row">
                    <button className="btn soft sm" onClick={() => setPhoto(photo === c.id ? null : c.id)}>📷 الصورة</button>
                    <ApproveButton sm onClick={() => run(post('/tools/custody/' + c.id + '/verify', { ok: true }), 'رجعت للمخزن')}>✓ صحيح</ApproveButton>
                    <RejectButton sm onClick={async () => {
                      const reason = await askInput('الإرجاع مو صحيح', 'السبب')
                      if (reason) run(post('/tools/custody/' + c.id + '/verify', { ok: false, reason }), 'رجعت لعهدته')
                    }}>✕ مو صحيح</RejectButton>
                  </div>}
                    {photo === c.id && <img src={'/api/v1/tools/custody/' + c.id + '/photo'} alt={'صورة إرجاع ' + c.tool} className="mt-2" style={{ maxWidth: 240, borderRadius: 8 }} />}</td>
                </tr>
              ))}</tbody>
            </table></div>
          )}
        </div>
      )}
    </>
  )
}
