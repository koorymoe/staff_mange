import { useState } from 'react'
import { api, post, put, upload, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, PageHead, atBaghdad, fmtDateTime, type Tone } from '../ui/kit'
import { DeleteButton, SaveButton } from '../ui/buttons'
import { toast } from '../ui/toast'

type Expected = { toolId: string; tool: string; qty: number; personal: boolean }
type Shortage = { id: string; tool: string; missing: number; priority: string; createdAt: string }
type Request = { id: string; tool: string; qty: number; reason: string; reasonText: string | null; status: string; createdAt: string }
type Custody = { id: string; tool: string; takenAt: string; dueAt: string; status: string; overdue: boolean }
type Tool = { id: string; nameAr: string; inStore: number }
type Mine = { expected: Expected[]; checkedToday: string | null; shortages: Shortage[]; requests: Request[]; custody: Custody[]; storeTools: Tool[] }

export const REASONS: Record<string, string> = { damaged: 'تالفة', lost: 'ضايعة', consumed: 'مستهلكة', stolen: 'مسروقة', none: 'ما عندي', extra: 'نسخة إضافية', other: 'سبب آخر' }
export const REQ_STATUS: Record<string, string> = { pending: 'بانتظار الموافقة', approved: 'موافق — ينتظر الصرف', rejected: 'مرفوض', issued: 'انصرفت', to_purchase: 'انرفعت للشراء', withdrawn: 'مسحوب' }
const REQ_TONE: Record<string, string> = { pending: 'warn', approved: 'info', rejected: 'danger', issued: 'ok', to_purchase: 'warn' }
const OPEN_REQ = new Set(['pending', 'approved', 'to_purchase'])

// قبول النظام (assets): موعد الإرجاع يبدي بقيمة (ماكو «mm/dd/yyyy» الإنگليزي الفاضي) ويا اختيارات سريعة
const pad = (n: number) => String(n).padStart(2, '0')
const localAt = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
const dueAt = (days: number, hour: number) => { const d = new Date(); d.setDate(d.getDate() + days); d.setHours(hour, 0, 0, 0); return localAt(d) }
const DUE_PICKS: [string, () => string][] = [['آخر الدوام اليوم', () => dueAt(0, 17)], ['باچر الصبح', () => dueAt(1, 9)], ['بعد يومين', () => dueAt(2, 17)], ['بعد أسبوع', () => dueAt(7, 17)]]
const defaultDue = () => new Date().getHours() < 16 ? dueAt(0, 17) : dueAt(1, 17)

export const PRIORITY: Record<string, [string, string]> = { urgent: ['🔴 عاجل', 'danger'], important: ['🟠 مهم', 'warn'], normal: ['⚪ عادي', ''] }

// «عدتي» (قواعد المخزن ١): الجرد قبل الطلعة، النواقص، طلب أداة، والعهدة.
export default function MyTools() {
  const d = useLoad(() => api<Mine>('/me/tools'), [])
  const [present, setPresent] = useState<Record<string, number>>({})
  const [req, setReq] = useState({ toolId: '', reasonCode: 'damaged', reasonText: '', qty: 1 })
  const [take, setTake] = useState({ toolId: '', due: defaultDue() })
  const [allClosed, setAllClosed] = useState(false)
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
            <div className="spread"><h2>📋 جرد اليوم</h2>{m.checkedToday ? <Badge tone="ok">✓ جردت {fmtDateTime(m.checkedToday)}</Badge> : <Badge tone="warn">ما جردت اليوم</Badge>}</div>
            {m.expected.length === 0 ? <Empty bare icon="🧰" title="ماكو عدة مطلوبة منك" reason="العُدد تحدد عدّة كل فني — أو ضيف أدوات خاصة بيك من تحت." /> : (
              <form className="stack" onSubmit={(e) => {
                e.preventDefault()
                run(post<{ shortages: number }>('/me/tools/check', { lines: m.expected.map((x) => ({ toolId: x.toolId, present: present[x.toolId] ?? x.qty })) }), 'انحفظ الجرد')
              }}>
                <div className="checklist">{m.expected.map((x) => {
                  const v = present[x.toolId] ?? x.qty
                  const put1 = (n: number) => setPresent({ ...present, [x.toolId]: Math.max(0, n) })
                  return (
                    <div key={x.toolId} className={v < x.qty ? 'short' : ''}>
                      <span>{x.tool}{x.personal && <span className="hint"> (خاصة)</span>}{v < x.qty && <span className="hint" style={{ display: 'block', color: 'var(--warn)' }}>ناقص {x.qty - v}</span>}</span>
                      <span className="stepper">
                        <button type="button" disabled={!!m.checkedToday || v <= 0} onClick={() => put1(v - 1)} aria-label={'نقّص ' + x.tool}>−</button>
                        <output aria-label={'الموجود من ' + x.tool}>{v} <small>/ {x.qty}</small></output>
                        <button type="button" disabled={!!m.checkedToday} onClick={() => put1(v + 1)} aria-label={'زيد ' + x.tool}>+</button>
                      </span>
                    </div>
                  )
                })}</div>
                {!m.checkedToday && <div className="actions"><SaveButton className="lg">✓ حفظ الجرد</SaveButton></div>}
              </form>
            )}
            {m.shortages.length > 0 && <div className="alert warn" style={{ display: 'block' }}><b>نواقصي (وصلت للعُدد والمخزن):</b><div className="row mt-2">{m.shortages.map((s) => <Badge key={s.id} tone={PRIORITY[s.priority][1] as Tone}>{s.tool} × {s.missing} · {PRIORITY[s.priority][0]}</Badge>)}</div></div>}
          </div>

          <form className="card stack" onSubmit={(e) => { e.preventDefault(); run(post('/me/tools/requests', req), 'انرفع الطلب للموافقة').then((ok) => ok && setReq({ ...req, toolId: '', reasonText: '' })) }}>
            <h2>🔧 طلب أداة</h2>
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
            <div className="actions"><SaveButton disabled={!req.toolId}>اطلب</SaveButton></div>
            {m.requests.length > 0 && (() => {
              // قبول النظام (assets): المفتوحة دايماً، والمسكّرة مطوية (آخر 5 ويا «كلها»)
              const row = (r: Request) => <li key={r.id}><span><b>{r.tool} × {r.qty}</b> <span className="hint">— {r.reason} · {fmtDateTime(r.createdAt)}</span></span><Badge tone={(REQ_TONE[r.status] ?? '') as Tone}>{REQ_STATUS[r.status]}</Badge></li>
              const open = m.requests.filter((r) => OPEN_REQ.has(r.status)), closed = m.requests.filter((r) => !OPEN_REQ.has(r.status))
              return <>
                <h3 className="mt-2">طلباتي</h3>
                {open.length === 0 ? <div className="hint">ماكو طلب مفتوح — كل طلباتك انحسمت.</div> : <ul className="list-rows">{open.map(row)}</ul>}
                {closed.length > 0 && <details>
                  <summary className="hint">المحسومة ({closed.length})</summary>
                  <ul className="list-rows">{(allClosed ? closed : closed.slice(0, 5)).map(row)}</ul>
                  {!allClosed && closed.length > 5 && <button type="button" className="btn soft sm" onClick={() => setAllClosed(true)}>اللي بعده ({closed.length - 5})</button>}
                </details>}
              </>
            })()}
          </form>

          <div className="card stack">
            <h2>🤝 عهدتي</h2>
            <form className="stack" onSubmit={(e) => { e.preventDefault(); run(post('/me/tools/custody', { toolId: take.toolId, due: atBaghdad(take.due) }), 'الأداة صارت بعهدتك').then((ok) => ok && setTake({ toolId: '', due: defaultDue() })) }}>
              <div className="grid2">
                <Field label="الأداة"><select className="input" value={take.toolId} onChange={(e) => setTake({ ...take, toolId: e.target.value })}>
                  <option value="">أداة من المخزن…</option>{m.storeTools.filter((t) => t.inStore > 0).map((t) => <option key={t.id} value={t.id}>{t.nameAr} ({t.inStore})</option>)}
                </select></Field>
                <Field label="أرجعها إمتى"><input className="input" type="datetime-local" lang="ar-IQ" value={take.due} onChange={(e) => setTake({ ...take, due: e.target.value })} /></Field>
              </div>
              <div className="row">{DUE_PICKS.map(([l, f]) => <button key={l} type="button" className="btn soft sm" onClick={() => setTake({ ...take, due: f() })}>{l}</button>)}</div>
              <div className="actions mt-0"><SaveButton disabled={!take.toolId || !take.due}>آخذها</SaveButton></div>
            </form>
            {m.custody.length === 0 ? <Empty bare icon="🤝" title="ماكو أدوات بعهدتك" reason="الأداة اللي تاخذها من المخزن (فوگ) تطلع هنا لحد ما ترجعها." /> : (
              <ul className="list-rows">{m.custody.map((c) => (
                <li key={c.id}>
                  <span><b>{c.tool}</b> <span className="hint">ترجع {fmtDateTime(c.dueAt)}</span> {c.overdue && <Badge tone="danger">فات وقتها</Badge>}{c.status === 'returning' && <Badge tone="warn">سلّمتها — تنتظر التدقيق</Badge>}</span>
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
            <h2>⭐ أدوات خاصة بيك</h2> <div className="hint">تنضاف على عدتك وتدخل بالجرد</div>
            <div className="row mt-3">{m.storeTools.filter((t) => !m.expected.some((x) => x.toolId === t.id)).slice(0, 30).map((t) => (
              <button key={t.id} type="button" className="btn soft sm" onClick={() => run(put('/me/tools/personal', { toolId: t.id, qty: 1 }), 'انضافت')}>+ {t.nameAr}</button>
            ))}{m.expected.filter((x) => x.personal).map((x) => (
              <DeleteButton key={x.toolId} label={'🗑️ ' + x.tool} ok="شيل" confirm={'تشيل «' + x.tool + '» من عدتك الخاصة؟'} onConfirm={() => run(put('/me/tools/personal', { toolId: x.toolId, qty: 0 }), 'انشالت')} />
            ))}</div>
          </div>
        </div>
      )}
    </>
  )
}
