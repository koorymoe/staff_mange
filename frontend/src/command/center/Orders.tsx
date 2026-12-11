import { useMemo, useState } from 'react'
import { Badge, Bar, ErrorBox, Field, Loading, PageHead } from '../kit'
import { api, errMsg, fmtDateTime, post, toast, useLoad } from '../kitlib'
import { bgDay, bgDaysAgo, hoursSince, type Order, type Orders } from './types'

// ◆ الأوامر = توجيهات الهيكل نفسها: تصل لكل موظف بالنطاق كإشعار بنظامه، ويقرّ «اطّلعت وألتزم».
// صلاحية الإصدار من قاعدة الهيكل (الشركة كلها: المالك ومدير النظام؛ الإدارة والوحدة: رؤساؤها).

type Draft = { scope: 'COMPANY' | 'DIVISION' | 'UNIT'; divisionId: string; unitId: string; title: string; body: string }
const EMPTY: Draft = { scope: 'COMPANY', divisionId: '', unitId: '', title: '', body: '' }

export function IssuePage() {
  const d = useLoad(() => api<Orders>('/center/orders'), [])
  const [f, setF] = useState<Draft>(EMPTY)
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const divisions = useMemo(() => {
    const m = new Map<string, string>()
    d.data?.scopes.forEach((s) => m.set(s.divisionId, s.division))
    return [...m.entries()]
  }, [d.data])
  const units = (d.data?.scopes ?? []).filter((s) => s.divisionId === f.divisionId && s.unitId)
  const templates = useMemo(() => {
    const seen = new Set<string>()
    return (d.data?.orders ?? []).filter((o) => !seen.has(o.title) && seen.add(o.title)).slice(0, 12)
  }, [d.data])
  if (d.loading && !d.data) return <Loading />
  const send = async () => {
    setBusy(true); setErr(null)
    try {
      const body: Record<string, string> = { scope: f.scope, title: f.title, body: f.body }
      if (f.scope !== 'COMPANY') body.divisionId = f.divisionId
      if (f.scope === 'UNIT') body.unitId = f.unitId
      const r = await post<{ id: string; audience: number }>('/center/orders', body)
      toast('صدر الأمر ووصل إشعاره إلى ' + r.audience + ' موظفاً')
      setF(EMPTY); d.reload()
    } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  const ok = f.title.trim().length >= 3 && f.body.trim().length >= 10 &&
    (f.scope === 'COMPANY' || f.divisionId) && (f.scope !== 'UNIT' || f.unitId)
  return (
    <div className="edx stack">
      <PageHead title="إصدار أمر" sub="يصل إلى الموظفين بنظامهم كتوجيه ملزم، ويُتابَع إقرارهم من «قيد التنفيذ»" />
      <ErrorBox error={d.error} />
      <div className="grid2">
        <div className="card stack">
          <h3 style={{ margin: 0 }}>أمر جديد</h3>
          <div className="form">
            <Field label="إلى من">
              <select className="input" value={f.scope} onChange={(e) => setF({ ...f, scope: e.target.value as Draft['scope'], unitId: '' })}>
                <option value="COMPANY">الشركة كلها</option>
                <option value="DIVISION">إدارة</option>
                <option value="UNIT">وحدة</option>
              </select>
            </Field>
            {f.scope !== 'COMPANY' && (
              <Field label="الإدارة">
                <select className="input" value={f.divisionId} onChange={(e) => setF({ ...f, divisionId: e.target.value, unitId: '' })}>
                  <option value="">اختر…</option>
                  {divisions.map(([id, name]) => <option key={id} value={id}>{name}</option>)}
                </select>
              </Field>
            )}
            {f.scope === 'UNIT' && (
              <Field label="الوحدة">
                <select className="input" value={f.unitId} onChange={(e) => setF({ ...f, unitId: e.target.value })}>
                  <option value="">اختر…</option>
                  {units.map((u) => <option key={u.unitId!} value={u.unitId!}>{u.unit}</option>)}
                </select>
              </Field>
            )}
            <Field label="العنوان" wide><input className="input" value={f.title} maxLength={200} onChange={(e) => setF({ ...f, title: e.target.value })} /></Field>
            <Field label="نص الأمر" hint="عشرة أحرف على الأقل: ماذا، ومتى، وكيف يُنفَّذ" wide>
              <textarea className="input" rows={5} value={f.body} onChange={(e) => setF({ ...f, body: e.target.value })} />
            </Field>
          </div>
          <ErrorBox error={err} />
          <div className="row" style={{ gap: 8 }}>
            <button className="btn primary" disabled={!ok || busy} onClick={send}>{busy ? 'يُرسل…' : '▶ أصدر الأمر'}</button>
            <button className="btn" onClick={() => setF(EMPTY)}>تفريغ</button>
          </div>
        </div>
        <div className="card stack">
          <div className="spread"><h3 style={{ margin: 0 }}>قوالب جاهزة</h3><span className="hint">أوامر سابقة — اضغط لتعبئة النموذج</span></div>
          {templates.length === 0 ? <p className="hint">لا توجد أوامر سابقة بعد. أول أمر تصدره يصبح قالباً هنا.</p> : templates.map((o) => (
            <button key={o.id} className="pm-alert cc-tpl" onClick={() => setF({ ...EMPTY, scope: o.scope as Draft['scope'], divisionId: o.divisionId ?? '', unitId: o.unitId ?? '', title: o.title, body: o.body })}>
              <span>▶</span><span><b>{o.title}</b><br /><span className="hint">{o.place}</span></span>
            </button>
          ))}
        </div>
      </div>
    </div>
  )
}

function OrderRow({ o, onArchive }: { o: Order; onArchive?: () => void }) {
  const [sure, setSure] = useState(false)
  return (
    <tr>
      <td><b>{o.title}</b><div className="hint" style={{ maxWidth: 420, whiteSpace: 'pre-wrap' }}>{o.body}</div></td>
      <td>{o.place}</td>
      <td>{o.issuedBy ?? '—'}</td>
      <td className="num">{fmtDateTime(o.issuedAt)}</td>
      <td style={{ minWidth: 150 }}>
        <div className="num" style={{ marginBottom: 4 }}>{o.acks} / {o.audience}</div>
        <Bar actual={o.audience ? o.acks / o.audience : 0} />
      </td>
      <td>{o.archivedAt ? <Badge>موقوف {fmtDateTime(o.archivedAt)}</Badge> : o.acks >= o.audience ? <Badge tone="ok">أقرّ الجميع</Badge> : <Badge tone="warn">بانتظار الإقرار</Badge>}</td>
      {onArchive && <td>{!o.archivedAt && (sure
        ? <button className="btn sm primary" onClick={onArchive}>تأكيد الإيقاف</button>
        : <button className="btn sm" onClick={() => setSure(true)}>إيقاف</button>)}</td>}
    </tr>
  )
}

function OrdersTable({ list, onArchive }: { list: Order[]; onArchive?: (id: string) => void }) {
  if (list.length === 0) return <p className="hint">لا توجد أوامر.</p>
  return (
    <div className="table-wrap"><table className="table">
      <thead><tr><th>الأمر</th><th>النطاق</th><th>أصدره</th><th>الوقت</th><th>الإقرار</th><th>الحالة</th>{onArchive && <th />}</tr></thead>
      <tbody>{list.map((o) => <OrderRow key={o.id} o={o} onArchive={onArchive && (() => onArchive(o.id))} />)}</tbody>
    </table></div>
  )
}

export function LivePage() {
  const d = useLoad(() => api<Orders>('/center/orders'), [])
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const live = d.data.orders.filter((o) => !o.archivedAt)
  const today = bgDaysAgo(0)
  const issuedToday = live.filter((o) => bgDay(o.issuedAt) === today).length
  const pending = live.filter((o) => o.acks < o.audience)
  const late = pending.filter((o) => hoursSince(o.issuedAt) > 48).length
  const archive = async (id: string) => {
    try { await post('/center/orders/' + id + '/archive'); toast('أُوقف الأمر'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <div className="edx stack">
      <PageHead title="قيد التنفيذ" sub="الأوامر السارية ومن أقرّ بها من جمهورها">
        <button className="btn" onClick={d.reload}>↻ تحديث</button>
      </PageHead>
      <div className="pm-kpis">
        <div className="pm-kpi"><div className="k">صدرت اليوم</div><div className="v">{issuedToday}</div></div>
        <div className="pm-kpi warn"><div className="k">بانتظار الإقرار</div><div className="v">{pending.length}</div><div className="h">من {live.length} سارية</div></div>
        <div className="pm-kpi bad"><div className="k">متأخرة</div><div className="v">{late}</div><div className="h">أكثر من ٤٨ ساعة بلا إقرار الجميع</div></div>
      </div>
      <div className="card"><OrdersTable list={live} onArchive={archive} /></div>
    </div>
  )
}

export function LogPage() {
  const d = useLoad(() => api<Orders>('/center/orders'), [])
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  return (
    <div className="edx stack">
      <PageHead title="سجل الأوامر" sub="كل أمر صدر: من أصدره، ومتى، ومن أقرّ به — الموقوف يبقى بالسجل" />
      <div className="card"><OrdersTable list={d.data.orders} /></div>
    </div>
  )
}
