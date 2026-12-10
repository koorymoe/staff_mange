import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Field, Loading, Modal, PageHead, Tabs, fmtDateTime } from '../ui/kit'
import { AddButton, ApproveButton, CancelButton, EditButton, SaveButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { PRIORITY } from '../pages/MyTools'

type Tool = { id: string; code: string; nameAr: string; active: boolean; reason?: string | null; inStore: number; out: number }
type Kit = { kindCode: string; kind: string; lines: { toolId: string; tool: string; qty: number }[] }
type Ov = {
  day: string
  checks: { accountId: string; account: string; at: string; lines: number; missing: number }[]
  personal: { accountId: string; account: string; tool: string; qty: number }[]
  requests: { id: string; account: string; tool: string; qty: number; reason: string; reasonText: string | null; status: string; createdAt: string }[]
  custody: { id: string; account: string; tool: string; takenAt: string; dueAt: string; status: string; overdue: boolean }[]
}
const REQ: Record<string, string> = { pending: 'ينتظر موافقة', approved: 'موافَق — ينتظر الصرف', issued: 'انصرف', rejected: 'مرفوض', to_purchase: 'تحوّل للشراء', withdrawn: 'سحبه' }
type Shortage = { id: string; account: string; tool: string; missing: number; priority: string; manualPriority: boolean; status: string; resolution: string | null; createdAt: string }

// «العُدد» (قواعد المخزن ١.١–١.٣): الأدوات، العدة القياسية لكل نوع منصب، ومتابعة النواقص.
export default function Tools() {
  const d = useLoad(() => api<{ kits: Kit[]; tools: Tool[] }>('/tools/kits'), [])
  // تبويبات «جرد الأدوات» القديمة (12-10)
  const [tab, setTab] = useState('today')
  const status = tab === 'reports' ? 'resolved' : 'open'
  const ov = useLoad(() => api<Ov>('/tools/overview'), [])
  const sh = useLoad(() => api<Shortage[]>('/tools/shortages?status=' + status), [status])
  const [kit, setKit] = useState<Kit | null>(null)
  const [f, setF] = useState({ code: '', nameAr: '' })
  const run = async (p: Promise<unknown>, ok: string, after?: () => void) => {
    try {
      await p
      toast(ok)
      d.reload()
      sh.reload()
      ov.reload()
      after?.()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  return (
    <>
      <PageHead title="العُدد" sub="تتبع الأدوات الخاصة وأدوات حسب الحاجة وطلبات الأدوات. العدة القياسية تنطبق فوراً على كل اللي بالمنصب، والناقص بالجرد يصير نقص بأولوية." />
      <ErrorBox error={d.error ?? sh.error ?? ov.error} />
      <Tabs label="جرد الأدوات" value={tab} onChange={setTab} items={[
        { key: 'today', label: 'نتائج جرد اليوم' }, { key: 'open', label: 'النواقص المفتوحة' }, { key: 'personal', label: 'أدوات خاصة' },
        { key: 'custody', label: 'أدوات حسب الحاجة' }, { key: 'requests', label: 'طلبات الأدوات' }, { key: 'kits', label: 'العدة القياسية' },
        { key: 'tools', label: 'الأدوات' }, { key: 'reports', label: 'تقارير النواقص' }]} />

      {tab === 'today' && <>
        <p className="hint">نتائج جرد الفنيين لهذا اليوم — لمنو اكو نقص، وفرلهم البديل قبل ما يطلعون للحجز.</p>
        {!ov.data ? <Loading /> : ov.data.checks.length === 0 ? <Empty icon="📋" title="ما جرد أحد اليوم بعد" reason="أول ما يجرد فني عدته تطلع نتيجته هنا." /> : (
          <div className="table-wrap"><table className="table"><thead><tr><th>الموظف</th><th>وكت الجرد</th><th>الأدوات</th><th>الناقص</th></tr></thead>
            <tbody>{ov.data.checks.map((c) => (
              <tr key={c.accountId}><td>{c.account}</td><td>{fmtDateTime(c.at)}</td><td>{c.lines}</td>
                <td>{c.missing > 0 ? <span className="badge danger">ناقصه {c.missing}</span> : <span className="badge ok">كاملة</span>}</td></tr>
            ))}</tbody></table></div>
        )}
      </>}

      {tab === 'personal' && (!ov.data ? <Loading /> : ov.data.personal.length === 0 ? <Empty icon="🧰" title="ماكو أدوات خاصة" reason="الأداة اللي يضيفها الموظف لعدته (غير القياسية) تطلع هنا." /> : (
        <div className="table-wrap"><table className="table"><thead><tr><th>الموظف</th><th>الأداة</th><th>العدد</th></tr></thead>
          <tbody>{ov.data.personal.map((p, i) => <tr key={i}><td>{p.account}</td><td>{p.tool}</td><td>{p.qty}</td></tr>)}</tbody></table></div>
      ))}

      {tab === 'custody' && (!ov.data ? <Loading /> : ov.data.custody.length === 0 ? <Empty icon="🔁" title="ماكو أداة طالعة" reason="الأداة اللي ياخذها الموظف من المخزن عهدة (حسب الحاجة) تطلع هنا لحد ما يرجعها." /> : (
        <div className="table-wrap"><table className="table"><thead><tr><th>الموظف</th><th>الأداة</th><th>أخذها</th><th>يرجعها</th><th>الحالة</th></tr></thead>
          <tbody>{ov.data.custody.map((c) => <tr key={c.id}><td>{c.account}</td><td>{c.tool}</td><td>{fmtDateTime(c.takenAt)}</td><td>{fmtDateTime(c.dueAt)}</td>
            <td>{c.overdue ? <span className="badge danger">فات وقتها</span> : c.status === 'out' ? <span className="badge warn">عنده</span> : <span className="badge">رجعها — تنتظر تدقيق</span>}</td></tr>)}</tbody></table></div>
      ))}

      {tab === 'requests' && (!ov.data ? <Loading /> : ov.data.requests.length === 0 ? <Empty icon="📨" title="ماكو طلبات أدوات" reason="طلب الموظف لأداة (تالفة، ضايعة، ما عنده) يطلع هنا ويمشي بالموافقة." /> : (
        <div className="table-wrap"><table className="table"><thead><tr><th>الموظف</th><th>الأداة</th><th>العدد</th><th>السبب</th><th>الحالة</th><th>التاريخ</th></tr></thead>
          <tbody>{ov.data.requests.map((r) => <tr key={r.id}><td>{r.account}</td><td>{r.tool}</td><td>{r.qty}</td><td>{r.reason}{r.reasonText ? ' — ' + r.reasonText : ''}</td>
            <td>{REQ[r.status] ?? r.status}</td><td>{fmtDateTime(r.createdAt)}</td></tr>)}</tbody></table></div>
      ))}

      {(tab === 'open' || tab === 'reports') && (!sh.data ? <Loading /> : sh.data.length === 0 ? <Empty icon="👌" title="ماكو نواقص" reason={status === 'open' ? 'كل العُدد كاملة — الناقص بالجرد يطلع هنا.' : 'ما انحل نقص بعد.'} /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>الموظف</th><th>الأداة</th><th>الناقص</th><th>الأولوية</th><th>من</th><th /></tr></thead>
          <tbody>{sh.data.map((s) => (
            <tr key={s.id}>
              <td>{s.account}</td><td>{s.tool}</td><td>{s.missing}</td>
              <td>{status === 'open' ? (
                <select className="input" value={s.manualPriority ? s.priority : ''} onChange={(e) => run(post('/tools/shortages/' + s.id, { priority: e.target.value }), 'تغيّرت')} aria-label="الأولوية">
                  <option value="">تلقائي ({PRIORITY[s.priority][0]})</option>{Object.entries(PRIORITY).map(([k, [v]]) => <option key={k} value={k}>{v}</option>)}
                </select>) : (s.resolution === 'found' ? 'لگاها بالجرد' : 'تم الحل')}</td>
              <td>{fmtDateTime(s.createdAt)}</td>
              <td>{status === 'open' && <ApproveButton sm onClick={async () => {
                const note = await askInput('تم الحل — ' + s.tool, 'شنو صار؟', 0)
                if (note !== null) run(post('/tools/shortages/' + s.id, { resolve: true, note }), 'انحل')
              }}>✓ تم الحل</ApproveButton>}</td>
            </tr>
          ))}</tbody>
        </table></div>
      ))}

      {tab === 'kits' && (!d.data ? <Loading /> : (
        <div className="stack">{d.data.kits.map((k) => (
          <div key={k.kindCode} className="card spread">
            <div><b>{k.kind}</b> <span className="hint">{k.lines.length ? k.lines.map((l) => l.tool + (l.qty > 1 ? ' ×' + l.qty : '')).join('، ') : 'بلا عدة'}</span></div>
            <EditButton onClick={() => setKit(k)} />
          </div>
        ))}</div>
      ))}

      {tab === 'tools' && <>
      <form className="card row mb-4" style={{ alignItems: 'flex-end' }} onSubmit={(e) => { e.preventDefault(); run(post('/tools/items', f), 'انضافت', () => setF({ code: '', nameAr: '' })) }}>
        <Field label="الرمز (ثابت)"><input className="input" dir="ltr" value={f.code} onChange={(e) => setF({ ...f, code: e.target.value })} /></Field>
        <Field label="الاسم"><input className="input" value={f.nameAr} onChange={(e) => setF({ ...f, nameAr: e.target.value })} /></Field>
        <AddButton type="submit" what="أداة" disabled={!f.code || f.nameAr.trim().length < 2} />
      </form>
      {d.data && (d.data.tools.length === 0 ? <Empty icon="🔧" title="ماكو أدوات بعد" reason="ضيف أول أداة من النموذج فوگ." /> :
        <div className="table-wrap"><table className="table">
          <thead><tr><th>الأداة</th><th>بالمخزن</th><th>بالعهدة</th><th /></tr></thead>
          <tbody>{d.data.tools.map((t) => (
            <tr key={t.id} className={t.active ? '' : 'inactive'}>
              <td>{t.nameAr} <code>{t.code}</code></td><td>{t.inStore}</td><td>{t.out}</td>
              <td><button className={t.active ? 'btn del' : 'btn sm soft'} onClick={async () => {
                if (t.active) {
                  const reason = await askInput('إيقاف «' + t.nameAr + '»', 'السبب')
                  if (reason) run(post('/tools/items/' + t.id + '/active', { active: false, reason }), 'انوقفت')
                } else run(post('/tools/items/' + t.id + '/active', { active: true }), 'رجعت')
              }}>{t.active ? '⏹ إيقاف' : '▶ إرجاع'}</button></td>
            </tr>
          ))}</tbody>
        </table></div>
      )}
      </>}
      {kit && d.data && <KitForm kit={kit} tools={d.data.tools.filter((t) => t.active)} onClose={() => setKit(null)}
        onSave={(lines) => run(put('/tools/kits/' + kit.kindCode, { lines }), 'انحفظت العدة', () => setKit(null))} />}
    </>
  )
}

function KitForm({ kit, tools, onClose, onSave }: { kit: Kit; tools: Tool[]; onClose: () => void; onSave: (l: { toolId: string; qty: number }[]) => void }) {
  const [qty, setQty] = useState<Record<string, number>>(() => Object.fromEntries(kit.lines.map((l) => [l.toolId, l.qty])))
  return (
    <Modal title={'عدة «' + kit.kind + '»'} onClose={onClose}>
      <form className="stack" onSubmit={(e) => { e.preventDefault(); onSave(Object.entries(qty).filter(([, q]) => q > 0).map(([toolId, q]) => ({ toolId, qty: q }))) }}>
        <div className="hint">العدد صفر = مو بالعدة.</div>
        {tools.map((t) => (
          <div key={t.id} className="row"><span style={{ minWidth: 160 }}>{t.nameAr}</span>
            <input className="input" style={{ width: 80 }} type="number" min={0} max={100} value={qty[t.id] ?? 0} onChange={(e) => setQty({ ...qty, [t.id]: Number(e.target.value) })} aria-label={'عدد ' + t.nameAr} /></div>
        ))}
        <div className="actions"><SaveButton /><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}
