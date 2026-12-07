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
type Shortage = { id: string; account: string; tool: string; missing: number; priority: string; manualPriority: boolean; status: string; resolution: string | null; createdAt: string }

// «العُدد» (قواعد المخزن ١.١–١.٣): الأدوات، العدة القياسية لكل نوع منصب، ومتابعة النواقص.
export default function Tools() {
  const d = useLoad(() => api<{ kits: Kit[]; tools: Tool[] }>('/tools/kits'), [])
  const [status, setStatus] = useState('open')
  const sh = useLoad(() => api<Shortage[]>('/tools/shortages?status=' + status), [status])
  const [kit, setKit] = useState<Kit | null>(null)
  const [f, setF] = useState({ code: '', nameAr: '' })
  const run = async (p: Promise<unknown>, ok: string, after?: () => void) => {
    try {
      await p
      toast(ok)
      d.reload()
      sh.reload()
      after?.()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  return (
    <>
      <PageHead title="العُدد" sub="العدة القياسية تنطبق فوراً على كل اللي بالمنصب وعلى الجديد. الناقص بالجرد يصير نقص بأولوية." />
      <ErrorBox error={d.error ?? sh.error} />
      <h2>النواقص</h2>
      <Tabs label="النواقص" value={status} onChange={setStatus} items={[{ key: 'open', label: 'المفتوحة' }, { key: 'resolved', label: 'المحلولة' }]} />
      {!sh.data ? <Loading /> : sh.data.length === 0 ? <Empty icon="👌" title="ماكو نواقص" reason={status === 'open' ? 'كل العُدد كاملة — الناقص بالجرد يطلع هنا.' : 'ما انحل نقص بعد.'} /> : (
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
      )}

      <h2>العدة القياسية لكل نوع منصب</h2>
      {!d.data ? <Loading /> : (
        <div className="stack">{d.data.kits.map((k) => (
          <div key={k.kindCode} className="card spread">
            <div><b>{k.kind}</b> <span className="hint">{k.lines.length ? k.lines.map((l) => l.tool + (l.qty > 1 ? ' ×' + l.qty : '')).join('، ') : 'بلا عدة'}</span></div>
            <EditButton onClick={() => setKit(k)} />
          </div>
        ))}</div>
      )}

      <h2>الأدوات</h2>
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
