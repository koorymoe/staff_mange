import { useState } from 'react'
import { api, post, put, upload, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Field, Loading, PageHead, fmtDateTime } from '../ui/kit'
import { toast } from '../ui/toast'

type Expected = { toolId: string; tool: string; qty: number; personal: boolean }
type Shortage = { id: string; tool: string; missing: number; priority: string; createdAt: string }
type Request = { id: string; tool: string; qty: number; reason: string; reasonText: string | null; status: string; createdAt: string }
type Custody = { id: string; tool: string; takenAt: string; dueAt: string; status: string; overdue: boolean }
type Tool = { id: string; nameAr: string; inStore: number }
type Mine = { expected: Expected[]; checkedToday: string | null; shortages: Shortage[]; requests: Request[]; custody: Custody[]; storeTools: Tool[] }

export const REASONS: Record<string, string> = { damaged: 'تالفة', lost: 'ضايعة', consumed: 'مستهلكة', stolen: 'مسروقة', none: 'ما عندي', extra: 'نسخة إضافية', other: 'سبب آخر' }
export const REQ_STATUS: Record<string, string> = { pending: 'بانتظار الموافقة', approved: 'موافق — ينتظر الصرف', rejected: 'مرفوض', issued: 'انصرفت', to_purchase: 'انرفعت للشراء', withdrawn: 'مسحوب' }
export const PRIORITY: Record<string, [string, string]> = { urgent: ['🔴 عاجل', 'danger'], important: ['🟠 مهم', 'warn'], normal: ['⚪ عادي', ''] }

// «عدتي» (قواعد المخزن ١): الجرد قبل الطلعة، النواقص، طلب أداة، والعهدة.
export default function MyTools() {
  const d = useLoad(() => api<Mine>('/me/tools'), [])
  const [present, setPresent] = useState<Record<string, number>>({})
  const [req, setReq] = useState({ toolId: '', reasonCode: 'damaged', reasonText: '', qty: 1 })
  const [take, setTake] = useState({ toolId: '', due: '' })
  const run = async (p: Promise<unknown>, ok: string) => {
    try {
      await p
      toast(ok)
      d.reload()
      return true
    } catch (e) {
      toast(errMsg(e), true)
      return false
    }
  }
  const m = d.data
  return (
    <>
      <PageHead title="عدتي" sub="جرد العدة مرة باليوم قبل «انطلاق». الناقص يوصل للعُدد والمخزن." />
      <ErrorBox error={d.error} />
      {!m ? <Loading /> : (
        <div className="stack">
          <div className="card stack">
            <div className="spread"><h2 style={{ margin: 0 }}>جرد اليوم</h2>{m.checkedToday ? <span className="badge ok">✓ جردت {fmtDateTime(m.checkedToday)}</span> : <span className="badge warn">ما جردت اليوم</span>}</div>
            {m.expected.length === 0 ? <div className="hint">ماكو عدة مطلوبة منك.</div> : (
              <form className="stack" onSubmit={(e) => {
                e.preventDefault()
                run(post<{ shortages: number }>('/me/tools/check', { lines: m.expected.map((x) => ({ toolId: x.toolId, present: present[x.toolId] ?? x.qty })) }), 'انحفظ الجرد')
              }}>
                <table className="table">
                  <thead><tr><th>الأداة</th><th>المطلوب</th><th>الموجود عندي</th></tr></thead>
                  <tbody>{m.expected.map((x) => (
                    <tr key={x.toolId}><td>{x.tool}{x.personal && <span className="hint"> (خاصة)</span>}</td><td>{x.qty}</td>
                      <td><input className="input" style={{ width: 80 }} type="number" min={0} disabled={!!m.checkedToday} value={present[x.toolId] ?? x.qty}
                        onChange={(e) => setPresent({ ...present, [x.toolId]: Number(e.target.value) })} aria-label={'الموجود من ' + x.tool} /></td></tr>
                  ))}</tbody>
                </table>
                {!m.checkedToday && <div className="actions"><button className="btn primary">حفظ الجرد</button></div>}
              </form>
            )}
            {m.shortages.length > 0 && <div><b>نواقصي:</b> {m.shortages.map((s) => <span key={s.id} className={'badge ' + PRIORITY[s.priority][1]}>{s.tool} ({s.missing}) {PRIORITY[s.priority][0]}</span>)}</div>}
          </div>

          <form className="card stack" onSubmit={(e) => { e.preventDefault(); run(post('/me/tools/requests', req), 'انرفع الطلب للموافقة').then((ok) => ok && setReq({ ...req, toolId: '', reasonText: '' })) }}>
            <h2 style={{ margin: 0 }}>طلب أداة</h2>
            <div className="grid2">
              <Field label="الأداة" hint="تگدر تطلب حتى لو مو موجودة بالمخزن">
                <select className="input" value={req.toolId} onChange={(e) => setReq({ ...req, toolId: e.target.value })}>
                  <option value="">— اختار —</option>{m.storeTools.map((t) => <option key={t.id} value={t.id}>{t.nameAr} (بالمخزن {t.inStore})</option>)}
                </select>
              </Field>
              <Field label="السبب"><select className="input" value={req.reasonCode} onChange={(e) => setReq({ ...req, reasonCode: e.target.value })}>{Object.entries(REASONS).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
              {req.reasonCode === 'other' && <Field label="اشرح"><input className="input" value={req.reasonText} onChange={(e) => setReq({ ...req, reasonText: e.target.value })} /></Field>}
              <Field label="العدد"><input className="input" type="number" min={1} max={20} value={req.qty} onChange={(e) => setReq({ ...req, qty: Number(e.target.value) })} /></Field>
            </div>
            <div className="actions"><button className="btn" disabled={!req.toolId}>اطلب</button></div>
            {m.requests.length > 0 && <ul className="stack">{m.requests.map((r) => <li key={r.id}>{r.tool} × {r.qty} — {r.reason} · <b>{REQ_STATUS[r.status]}</b> <span className="hint">{fmtDateTime(r.createdAt)}</span></li>)}</ul>}
          </form>

          <div className="card stack">
            <h2 style={{ margin: 0 }}>عهدتي</h2>
            <form className="row" onSubmit={(e) => { e.preventDefault(); run(post('/me/tools/custody', { toolId: take.toolId, due: new Date(take.due).toISOString() }), 'الأداة صارت بعهدتك') }}>
              <select className="input" style={{ maxWidth: 220 }} value={take.toolId} onChange={(e) => setTake({ ...take, toolId: e.target.value })} aria-label="الأداة">
                <option value="">أداة من المخزن…</option>{m.storeTools.filter((t) => t.inStore > 0).map((t) => <option key={t.id} value={t.id}>{t.nameAr} ({t.inStore})</option>)}
              </select>
              <input className="input" style={{ maxWidth: 220 }} type="datetime-local" value={take.due} onChange={(e) => setTake({ ...take, due: e.target.value })} aria-label="أرجعها إمتى" />
              <button className="btn" disabled={!take.toolId || !take.due}>آخذها</button>
            </form>
            {m.custody.length === 0 ? <div className="hint">ماكو أدوات بعهدتك.</div> : (
              <ul className="stack">{m.custody.map((c) => (
                <li key={c.id} className="spread">
                  <span>{c.tool} — ترجع {fmtDateTime(c.dueAt)} {c.overdue && <span className="badge danger">فات وقتها</span>}{c.status === 'returning' && <span className="badge warn">سلّمتها — تنتظر التدقيق</span>}</span>
                  {c.status === 'out' && <label className="btn sm">📷 سلّمها بصورة
                    <input type="file" accept="image/*" capture="environment" hidden onChange={(e) => {
                      const f = e.target.files?.[0]
                      if (!f) return
                      const fd = new FormData()
                      fd.append('photo', f)
                      run(upload('/me/tools/custody/' + c.id + '/return', fd), 'انسلمت — تنتظر تدقيق المخزن')
                    }} /></label>}
                </li>
              ))}</ul>
            )}
          </div>

          <div className="card">
            <b>أدوات خاصة بيك</b> <span className="hint">(تنضاف على عدتك وتدخل بالجرد)</span>
            <div className="row">{m.storeTools.filter((t) => !m.expected.some((x) => x.toolId === t.id)).slice(0, 30).map((t) => (
              <button key={t.id} className="btn sm" onClick={() => run(put('/me/tools/personal', { toolId: t.id, qty: 1 }), 'انضافت')}>+ {t.nameAr}</button>
            ))}{m.expected.filter((x) => x.personal).map((x) => (
              <button key={x.toolId} className="btn sm ghost" onClick={() => run(put('/me/tools/personal', { toolId: x.toolId, qty: 0 }), 'انشالت')}>✕ {x.tool}</button>
            ))}</div>
          </div>
        </div>
      )}
    </>
  )
}
