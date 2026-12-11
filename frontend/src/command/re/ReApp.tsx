import { useState } from 'react'
import { Badge, Bar, Empty, ErrorBox, Field, Kpi, Loading, Modal, PageHead, Tabs } from '../kit'
import { api, askText, errMsg, fmtDate, fmtDateTime, money, post, put, short, toast, today, useLoad } from '../kitlib'
import { CHARGE_KIND, CHARGE_TO, CYCLE, EVENT, EXP_CAT, METHOD, PRIORITY, PROP_KIND, TICKET_ST, UNIT_KIND, type Charge, type Ticket, type Detail, type Lease, type Overview, type Property, type Statement, type Unit } from './types'

// ⌂ إدارة عقارات الغير داخل مركز القيادة: لوحة كل العقارات، ومساحة لكل عقار (وحدات، عقود، تحصيل، مصاريف، كشف المالك).
// كل رقم يحسبه الخادم من الحركات نفسها — الواجهة تعرض وتسأل بس.

const n = (s: string) => Number(String(s).replace(/,/g, '')) || 0
const nul = (s: string) => (s.trim() ? s.trim() : null)

function useSubmit(onDone: () => void) {
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const run = async (fn: () => Promise<unknown>, msg = 'حُفظ') => {
    setBusy(true); setErr(null)
    try { await fn(); toast(msg); onDone() } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  return { busy, err, run }
}

async function act(path: string, body: unknown, ok: string, reload: () => void) {
  try { await post(path, body); toast(ok); reload() } catch (e) { toast(errMsg(e), true) }
}

export default function ReApp({ openId, onOpen }: { openId: string | null; onOpen: (id: string | null) => void }) {
  const [creating, setCreating] = useState(false)
  return (
    <>
      {openId ? <PropertyWorkspace key={openId} id={openId} onBack={() => onOpen(null)} /> : <OverviewPage onOpen={onOpen} onNew={() => setCreating(true)} />}
      {creating && <PropertyForm onClose={() => setCreating(false)} onSaved={(id) => { setCreating(false); if (id) onOpen(id) }} />}
    </>
  )
}

// ═══ اللوحة ═══
function OverviewPage({ onOpen, onNew }: { onOpen: (id: string) => void; onNew: () => void }) {
  const d = useLoad(() => api<Overview>('/re/overview'), [])
  const [pay, setPay] = useState<Charge | null>(null)
  if (d.loading && !d.data) return <Loading />
  if (d.error && !d.data) return <ErrorBox error={d.error} />
  const o = d.data!
  const t = o.totals
  return (
    <div className="edx stack">
      <PageHead title="العقارات المُدارة" sub={'اليوم ' + fmtDate(o.today) + ' · عقارات نديرها لمالكيها: نأجّر، نحصّل، نصرف، ونسلّم المالك صافيه'}>
        <button className="btn primary" onClick={onNew}>＋ عقار</button>
        <button className="btn" onClick={d.reload}>↻ تحديث</button>
      </PageHead>
      {o.properties.length === 0 ? <Empty icon="⌂" title="لا توجد عقارات بعد" reason="أضف أول عقار مع مالكه ونسبة أتعاب الإدارة، ثم الوحدات وعقود الإيجار — وتتولّد الأقساط تلقائياً." /> : (
        <>
          <div className="pm-kpis">
            <Kpi k="العقارات" v={t.properties ?? 0} h={(t.units ?? 0) + ' وحدة'} />
            <Kpi k="الإشغال" v={(t.occupancyPct ?? 0) + '%'} h={(t.occupied ?? 0) + ' مشغولة من ' + (t.units ?? 0)} tone={(t.occupancyPct ?? 0) >= 85 ? 'good' : 'warn'} />
            <Kpi k="الإيجار الشهري الكلي" v={short(t.rentRoll)} h={money(t.rentRoll)} />
            <Kpi k="المحصّل هذا الشهر" v={short(t.collectedMonth)} tone="good" h={'أتعابنا منه: ' + short(t.feesMonth)} />
            <Kpi k="متأخر على المستأجرين" v={short(t.overdue)} tone={(t.overdue ?? 0) > 0 ? 'bad' : ''} />
            <Kpi k="مستحق للمالكين" v={short(t.ownerOwed)} h="صافي محصّل ما تسلّم بعد" />
          </div>
          <div className="grid2">
            <div className="card">
              <div className="spread"><h3 style={{ margin: 0 }}>تنبيهات</h3><span className="hint">{o.alerts.length}</span></div>
              <div style={{ marginTop: 10, maxHeight: 280, overflowY: 'auto' }}>
                {o.alerts.length === 0 ? <p className="hint">لا توجد تنبيهات — التحصيل يسير والوحدات مشغولة.</p> : o.alerts.map((a, i) => (
                  <div key={i} className={'pm-alert ' + (a.level === 'info' ? '' : a.level)}>
                    <span>{a.level === 'danger' ? '⛔' : a.level === 'warn' ? '⚠' : '◇'}</span>
                    <span><b>{a.property}</b> — {a.text}</span>
                    <button className="btn sm" onClick={() => onOpen(a.propertyId)}>افتح</button>
                  </div>
                ))}
              </div>
            </div>
            <div className="card">
              <div className="spread"><h3 style={{ margin: 0 }}>مستحق خلال 30 يوم</h3><span className="hint">{o.dueSoon.length}</span></div>
              <div style={{ marginTop: 10, maxHeight: 280, overflowY: 'auto' }}>
                {o.dueSoon.length === 0 ? <p className="hint">لا توجد مطالبات قريبة غير مدفوعة.</p> : (
                  <table className="table"><tbody>{o.dueSoon.map((c) => (
                    <tr key={c.id}>
                      <td className="num" style={{ color: c.lateDays > 0 ? '#fb7185' : undefined }}>{fmtDate(c.dueDate)}{c.lateDays > 0 && <div className="hint">متأخر {c.lateDays} يوم</div>}</td>
                      <td>{c.tenantName}<div className="hint">{c.unitCode} · {CHARGE_KIND[c.kind]}</div></td>
                      <td className="num">{money(c.amount - c.paid, false)}</td>
                      <td><button className="btn sm success" onClick={() => setPay(c)}>استلام</button></td>
                    </tr>
                  ))}</tbody></table>
                )}
              </div>
            </div>
          </div>
          <div className="pm-cards">
            {o.properties.map((p) => (
              <button key={p.id} className="pm-card" onClick={() => onOpen(p.id)}>
                <div className="top"><div><h4>{p.name}</h4><div className="meta">{p.code} · {PROP_KIND[p.kind]} · المالك: {p.ownerName}</div></div>
                  {p.overdue > 0 ? <Badge tone="danger">متأخر</Badge> : <Badge tone="ok">منتظم</Badge>}</div>
                <Bar actual={p.units ? p.occupied / p.units : 0} />
                <div className="nums">
                  <span>الإشغال<b>{p.occupied}/{p.units}</b></span>
                  <span>الإيجار الشهري<b>{short(p.rentRoll)}</b></span>
                  <span>للمالك<b>{short(p.ownerOwed)}</b></span>
                </div>
              </button>
            ))}
          </div>
        </>
      )}
      {pay && <PayModal charge={pay} onClose={() => setPay(null)} onSaved={() => { setPay(null); d.reload() }} />}
    </div>
  )
}

// ═══ العقار ═══
function PropertyForm({ prop, onClose, onSaved }: { prop?: Property; onClose: () => void; onSaved: (id?: string) => void }) {
  const [f, setF] = useState({ name: prop?.name ?? '', kind: prop?.kind ?? 'residential', ownerName: prop?.ownerName ?? '', ownerPhone: prop?.ownerPhone ?? '', address: prop?.address ?? '', mgmtFeePct: String(prop?.mgmtFeePct ?? 10), notes: prop?.notes ?? '' })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    setBusy(true); setErr(null)
    const body = { name: f.name, kind: f.kind, ownerName: f.ownerName, ownerPhone: nul(f.ownerPhone), customerId: prop?.customerId ?? null, address: nul(f.address), mgmtFeePct: n(f.mgmtFeePct), notes: nul(f.notes) }
    try {
      if (prop) { await put('/re/properties/' + prop.id, body); toast('حُفظ'); onSaved(prop.id) } else { const r = await post<{ id: string }>('/re/properties', body); toast('أُضيف العقار'); onSaved(r.id) }
    } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  return (
    <Modal title={prop ? 'تعديل ' + prop.code : 'عقار جديد'} onClose={onClose}
      footer={<><button className="btn primary" disabled={busy} onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="اسم العقار" wide><input className="input" value={f.name} onChange={(e) => set('name', e.target.value)} placeholder="مثلاً: عمارة الكرادة — شارع 62" autoFocus /></Field>
        <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => set('kind', e.target.value)}>{Object.entries(PROP_KIND).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <Field label="أتعاب الإدارة %" hint="تُخصم من المحصّل في كشف المالك"><input className="input num" inputMode="decimal" value={f.mgmtFeePct} onChange={(e) => set('mgmtFeePct', e.target.value)} /></Field>
        <Field label="اسم المالك"><input className="input" value={f.ownerName} onChange={(e) => set('ownerName', e.target.value)} /></Field>
        <Field label="هاتف المالك"><input className="input num" value={f.ownerPhone} onChange={(e) => set('ownerPhone', e.target.value)} /></Field>
        <Field label="العنوان" wide><input className="input" value={f.address} onChange={(e) => set('address', e.target.value)} /></Field>
        <Field label="ملاحظات" wide><textarea className="input" value={f.notes} onChange={(e) => set('notes', e.target.value)} /></Field>
      </div>
    </Modal>
  )
}

type TabKey = 'units' | 'leases' | 'charges' | 'expenses' | 'tickets' | 'statement' | 'events'

function PropertyWorkspace({ id, onBack }: { id: string; onBack: () => void }) {
  const d = useLoad(() => api<Detail>('/re/properties/' + id), [id])
  const [tab, setTab] = useState<TabKey>('units')
  const [edit, setEdit] = useState(false)
  if (d.loading && !d.data) return <Loading />
  if (d.error && !d.data) return <div className="edx"><ErrorBox error={d.error} /><button className="btn" onClick={onBack}>→ رجوع</button></div>
  const x = d.data!
  const p = x.property
  const archive = async () => {
    const r = await askText('أرشفة ' + p.code + ' — ما السبب؟')
    if (!r) return
    try { await post('/re/properties/' + p.id + '/archive', { reason: r }); toast('انأرشف'); onBack() } catch (e) { toast(errMsg(e), true) }
  }
  const unpaid = x.charges.filter((c) => !c.voidedAt && c.amount > c.paid && c.lateDays > 0).length
  return (
    <div className="edx stack">
      <div className="edx-head">
        <div>
          <button className="btn sm ghost" onClick={onBack}>→ كل العقارات</button>
          <h1 style={{ marginTop: 6 }}>{p.name}</h1>
          <p><b>{p.code}</b> · {PROP_KIND[p.kind]} · المالك: {p.ownerName}{p.ownerPhone ? ' (' + p.ownerPhone + ')' : ''} · أتعاب الإدارة {p.mgmtFeePct}%{p.address ? ' · ' + p.address : ''}</p>
        </div>
        <div className="row" style={{ gap: 8 }}>
          <button className="btn" onClick={() => setEdit(true)}>✎ تعديل</button>
          <button className="btn" onClick={d.reload}>↻</button>
          <button className="btn danger-soft" onClick={archive}>أرشفة</button>
        </div>
      </div>
      <div className="pm-kpis">
        <Kpi k="الإشغال" v={p.occupied + '/' + p.units} h={p.units ? Math.round((p.occupied / p.units) * 100) + '%' : '—'} />
        <Kpi k="الإيجار الشهري" v={short(p.rentRoll)} h={money(p.rentRoll)} />
        <Kpi k="متأخر" v={short(p.overdue)} tone={p.overdue > 0 ? 'bad' : ''} />
        <Kpi k="محصّل هذا الشهر" v={short(x.statement.collected)} tone="good" h={'أتعابنا ' + short(x.statement.fee)} />
        <Kpi k="رصيد المالك" v={short(p.ownerOwed)} h="صافي ما تسلّم بعد" />
        <Kpi k="عقود تنتهي قريب" v={p.endingSoon} h="خلال 60 يوم" tone={p.endingSoon > 0 ? 'warn' : ''} />
      </div>
      <Tabs<TabKey> value={tab} onChange={setTab} items={[
        { key: 'units', label: 'الوحدات', count: x.units.length }, { key: 'leases', label: 'عقود الإيجار', count: x.leases.filter((l) => l.status === 'active').length },
        { key: 'charges', label: 'التحصيل', count: unpaid || null }, { key: 'expenses', label: 'المصاريف', count: x.expenses.filter((e) => !e.voidedAt).length || null },
        { key: 'tickets', label: 'الصيانة', count: x.tickets.filter((k) => k.status === 'open' || k.status === 'in_progress').length || null },
        { key: 'statement', label: 'كشف المالك' }, { key: 'events', label: 'السجل' },
      ]} />
      {tab === 'units' && <UnitsSheet x={x} reload={d.reload} />}
      {tab === 'leases' && <LeasesSheet x={x} reload={d.reload} />}
      {tab === 'charges' && <ChargesSheet x={x} reload={d.reload} />}
      {tab === 'expenses' && <ExpensesSheet x={x} reload={d.reload} />}
      {tab === 'tickets' && <TicketsSheet x={x} reload={d.reload} />}
      {tab === 'statement' && <StatementSheet x={x} reload={d.reload} />}
      {tab === 'events' && (
        <div className="card">
          {x.events.length === 0 ? <p className="hint">لا توجد حركات بعد.</p> : (
            <table className="table"><tbody>{x.events.map((e, i) => (
              <tr key={i}><td className="num muted" style={{ width: 120 }}>{fmtDateTime(e.createdAt)}</td><td><b>{e.actorName}</b> {EVENT[e.action] ?? e.action}</td><td className="muted">{e.detail}</td></tr>
            ))}</tbody></table>
          )}
        </div>
      )}
      {edit && <PropertyForm prop={p} onClose={() => setEdit(false)} onSaved={() => { setEdit(false); d.reload() }} />}
    </div>
  )
}

// ═══ الوحدات ═══
function UnitsSheet({ x, reload }: { x: Detail; reload: () => void }) {
  const [open, setOpen] = useState<Unit | 'new' | null>(null)
  const [lease, setLease] = useState<Unit | null>(null)
  const archive = async (u: Unit) => {
    const r = await askText('إزالة الوحدة ' + u.code + ' — السبب؟')
    if (r) act('/re/units/' + u.id + '/archive', { reason: r }, 'أُزيلت', reload)
  }
  return (
    <div className="stack">
      <div className="spread"><span className="hint">الوحدة المشغولة = عليها عقد إيجار فعّال. الفارغة تقدر تأجّرها من هنا.</span><button className="btn primary" onClick={() => setOpen('new')}>＋ وحدة</button></div>
      {x.units.length === 0 ? <Empty icon="🚪" title="لا توجد وحدات" reason="أضف الشقق أو المحلات أو المكاتب التي في العقار." /> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>الوحدة</th><th>النوع</th><th>المساحة</th><th>الحالة</th><th>الإيجار</th><th>متأخر</th><th /></tr></thead>
            <tbody>{x.units.map((u) => (
              <tr key={u.id}>
                <td><b>{u.code}</b>{u.notes && <div className="hint">{u.notes}</div>}</td>
                <td>{UNIT_KIND[u.kind]}{u.rooms != null && <div className="hint">{u.rooms} غرف</div>}</td>
                <td className="num">{u.area ? u.area + ' م²' : '—'}</td>
                <td>{u.leaseId ? <><Badge tone="ok">مشغولة</Badge><div className="hint">{u.tenantName} · حتى {fmtDate(u.leaseEnd)}</div></> : <Badge tone="warn">فارغة</Badge>}</td>
                <td className="num">{u.monthlyRent ? money(u.monthlyRent, false) : <span className="muted">مطلوب {money(u.askingRent, false)}</span>}</td>
                <td className="num" style={{ color: u.overdue > 0 ? '#fb7185' : undefined }}>{u.overdue > 0 ? money(u.overdue, false) : '—'}</td>
                <td><div className="row" style={{ gap: 4 }}>
                  {!u.leaseId && <button className="btn sm success" onClick={() => setLease(u)}>تأجير</button>}
                  <button className="btn sm" onClick={() => setOpen(u)}>تعديل</button>
                  {!u.leaseId && <button className="btn sm ghost" onClick={() => archive(u)}>إزالة</button>}
                </div></td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
      {open && <UnitModal x={x} unit={open === 'new' ? undefined : open} onClose={() => setOpen(null)} onSaved={() => { setOpen(null); reload() }} />}
      {lease && <LeaseModal unit={lease} onClose={() => setLease(null)} onSaved={() => { setLease(null); reload() }} />}
    </div>
  )
}

function UnitModal({ x, unit, onClose, onSaved }: { x: Detail; unit?: Unit; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({ code: unit?.code ?? '', kind: unit?.kind ?? 'apartment', area: unit?.area != null ? String(unit.area) : '', rooms: unit?.rooms != null ? String(unit.rooms) : '', askingRent: String(unit?.askingRent ?? 0), notes: unit?.notes ?? '' })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const s = useSubmit(onSaved)
  const save = () => s.run(() => {
    const body = { code: f.code, kind: f.kind, area: f.area.trim() ? n(f.area) : null, rooms: f.rooms.trim() ? Math.round(n(f.rooms)) : null, askingRent: n(f.askingRent), notes: nul(f.notes) }
    return unit ? put('/re/units/' + unit.id, body) : post('/re/properties/' + x.property.id + '/units', body)
  })
  return (
    <Modal title={unit ? 'الوحدة ' + unit.code : 'وحدة جديدة'} onClose={onClose}
      footer={<><button className="btn primary" disabled={s.busy} onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={s.err} />
      <div className="form">
        <Field label="رقم الوحدة"><input className="input" value={f.code} onChange={(e) => set('code', e.target.value)} placeholder="مثلاً: ط2-4" autoFocus /></Field>
        <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => set('kind', e.target.value)}>{Object.entries(UNIT_KIND).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <Field label="المساحة م²"><input className="input num" inputMode="decimal" value={f.area} onChange={(e) => set('area', e.target.value)} /></Field>
        <Field label="الغرف"><input className="input num" inputMode="numeric" value={f.rooms} onChange={(e) => set('rooms', e.target.value)} /></Field>
        <Field label="الإيجار المطلوب شهرياً"><input className="input num" inputMode="numeric" value={f.askingRent} onChange={(e) => set('askingRent', e.target.value)} /></Field>
        <Field label="ملاحظات" wide><input className="input" value={f.notes} onChange={(e) => set('notes', e.target.value)} /></Field>
      </div>
    </Modal>
  )
}

function LeaseModal({ unit, onClose, onSaved }: { unit: Unit; onClose: () => void; onSaved: () => void }) {
  const start = today()
  const y = new Date(start); y.setFullYear(y.getFullYear() + 1); y.setDate(y.getDate() - 1)
  const [f, setF] = useState({ tenantName: '', tenantPhone: '', startDate: start, endDate: y.toISOString().slice(0, 10), monthlyRent: String(unit.askingRent || ''), cycleMonths: '1', deposit: '0', notes: '' })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const s = useSubmit(onSaved)
  const months = Math.max(0, Math.round((new Date(f.endDate).getTime() - new Date(f.startDate).getTime()) / (30.44 * 86400_000)))
  return (
    <Modal title={'عقد إيجار — الوحدة ' + unit.code} onClose={onClose}
      footer={<><button className="btn primary" disabled={s.busy} onClick={() => s.run(() => post('/re/units/' + unit.id + '/leases', {
        tenantName: f.tenantName, tenantPhone: nul(f.tenantPhone), startDate: f.startDate, endDate: f.endDate, monthlyRent: n(f.monthlyRent), cycleMonths: Number(f.cycleMonths), deposit: n(f.deposit), notes: nul(f.notes),
      }), 'انعمل العقد وتولّدت الأقساط')}>حفظ وتوليد الأقساط</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={s.err} />
      <div className="form">
        <Field label="اسم المستأجر"><input className="input" value={f.tenantName} onChange={(e) => set('tenantName', e.target.value)} autoFocus /></Field>
        <Field label="هاتفه"><input className="input num" value={f.tenantPhone} onChange={(e) => set('tenantPhone', e.target.value)} /></Field>
        <Field label="البداية"><input className="input" type="date" value={f.startDate} onChange={(e) => set('startDate', e.target.value)} /></Field>
        <Field label="النهاية (آخر يوم)"><input className="input" type="date" value={f.endDate} onChange={(e) => set('endDate', e.target.value)} /></Field>
        <Field label="الإيجار الشهري (د.ع)"><input className="input num" inputMode="numeric" value={f.monthlyRent} onChange={(e) => set('monthlyRent', e.target.value)} /></Field>
        <Field label="الدفع"><select className="input" value={f.cycleMonths} onChange={(e) => set('cycleMonths', e.target.value)}>{Object.entries(CYCLE).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <Field label="التأمين (د.ع)" hint="يُحفظ لدينا ويُعاد في نهاية العقد — وليس دخلاً للمالك"><input className="input num" inputMode="numeric" value={f.deposit} onChange={(e) => set('deposit', e.target.value)} /></Field>
        <Field label="ملاحظات" wide><input className="input" value={f.notes} onChange={(e) => set('notes', e.target.value)} /></Field>
      </div>
      <p className="hint">≈ {months} شهر · كل قسط {money(n(f.monthlyRent) * Number(f.cycleMonths))} يستحق في بداية فترته — وآخر فترة إذا كانت ناقصة تُحسب بالأيام.</p>
    </Modal>
  )
}

// ═══ عقود الإيجار ═══
function LeasesSheet({ x, reload }: { x: Detail; reload: () => void }) {
  const [end, setEnd] = useState<Lease | null>(null)
  const [extra, setExtra] = useState<Lease | null>(null)
  return (
    <div className="stack">
      {x.leases.length === 0 ? <Empty icon="📝" title="لا توجد عقود" reason="أجّر وحدة فارغة من تبويب الوحدات." /> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>العقد</th><th>المستأجر</th><th>المدة</th><th>الإيجار</th><th>المطالب / المدفوع</th><th>التأمين</th><th>الحالة</th><th /></tr></thead>
            <tbody>{x.leases.map((l) => (
              <tr key={l.id} style={{ opacity: l.status === 'ended' ? 0.55 : 1 }}>
                <td><b>{l.code}</b><div className="hint">الوحدة {l.unitCode}</div></td>
                <td>{l.tenantName}{l.tenantPhone && <div className="hint num">{l.tenantPhone}</div>}</td>
                <td className="num">{fmtDate(l.startDate)} ← {fmtDate(l.endDate)}{l.status === 'active' && <div className="hint" style={{ color: l.daysLeft <= 60 ? '#f9a8d4' : undefined }}>باقي {l.daysLeft} يوم</div>}</td>
                <td className="num">{money(l.monthlyRent, false)}<div className="hint">{CYCLE[l.cycleMonths]}</div></td>
                <td className="num">{money(l.billed, false)} / {money(l.paid, false)}{l.overdue > 0 && <div className="hint" style={{ color: '#fb7185' }}>متأخر {money(l.overdue, false)}</div>}</td>
                <td className="num">{l.deposit > 0 ? <>{money(l.depositPaid, false)}<div className="hint">من {money(l.deposit, false)}{l.depositRefunded > 0 ? ' · رجع ' + short(l.depositRefunded) : ''}</div></> : '—'}</td>
                <td><Badge tone={l.status === 'active' ? 'ok' : ''}>{l.status === 'active' ? 'فعّال' : 'منتهي'}</Badge>{l.endNote && <div className="hint">{fmtDate(l.endedOn)} — {l.endNote}</div>}</td>
                <td>{l.status === 'active' && <div className="row" style={{ gap: 4 }}><button className="btn sm" onClick={() => setExtra(l)}>＋ مطالبة</button><button className="btn sm ghost" onClick={() => setEnd(l)}>إنهاء</button></div>}</td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
      {end && <EndLeaseModal lease={end} onClose={() => setEnd(null)} onSaved={() => { setEnd(null); reload() }} />}
      {extra && <ExtraChargeModal lease={extra} onClose={() => setExtra(null)} onSaved={() => { setExtra(null); reload() }} />}
    </div>
  )
}

function EndLeaseModal({ lease, onClose, onSaved }: { lease: Lease; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({ endedOn: today(), note: '', depositRefunded: String(lease.depositPaid) })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const s = useSubmit(onSaved)
  return (
    <Modal title={'إنهاء ' + lease.code + ' — ' + lease.tenantName} onClose={onClose}
      footer={<><button className="btn primary" disabled={s.busy} onClick={() => s.run(() => post('/re/leases/' + lease.id + '/end', { endedOn: f.endedOn, note: f.note, depositRefunded: n(f.depositRefunded) }), 'انتهى العقد')}>إنهاء</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={s.err} />
      <div className="form">
        <Field label="تاريخ الإنهاء"><input className="input" type="date" value={f.endedOn} onChange={(e) => set('endedOn', e.target.value)} /></Field>
        <Field label="التأمين المرجّع (د.ع)" hint={'المستلم منه ' + money(lease.depositPaid)}><input className="input num" inputMode="numeric" value={f.depositRefunded} onChange={(e) => set('depositRefunded', e.target.value)} /></Field>
        <Field label="السبب" wide><input className="input" value={f.note} onChange={(e) => set('note', e.target.value)} placeholder="مثلاً: انتهت المدة وطلع المستأجر" /></Field>
      </div>
      <p className="hint">الأقساط التي تبدأ بعد تاريخ الإنهاء وليس عليها دفعات تُلغى تلقائياً. والمتأخر قبله يبقى مطلوباً.</p>
    </Modal>
  )
}

function ExtraChargeModal({ lease, onClose, onSaved }: { lease: Lease; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({ kind: 'service', dueDate: today(), amount: '', note: '' })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const s = useSubmit(onSaved)
  return (
    <Modal title={'مطالبة على ' + lease.tenantName} onClose={onClose}
      footer={<><button className="btn primary" disabled={s.busy} onClick={() => s.run(() => post('/re/leases/' + lease.id + '/charges', { kind: f.kind, dueDate: f.dueDate, amount: n(f.amount), note: nul(f.note) }))}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={s.err} />
      <div className="form">
        <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => set('kind', e.target.value)}><option value="service">خدمات</option><option value="other">أخرى</option></select></Field>
        <Field label="الاستحقاق"><input className="input" type="date" value={f.dueDate} onChange={(e) => set('dueDate', e.target.value)} /></Field>
        <Field label="المبلغ"><input className="input num" inputMode="numeric" value={f.amount} onChange={(e) => set('amount', e.target.value)} /></Field>
        <Field label="ما المطالبة" wide hint="ليست غرامة — خدمات أو مصاريف على المستأجر حسب العقد"><input className="input" value={f.note} onChange={(e) => set('note', e.target.value)} /></Field>
      </div>
    </Modal>
  )
}

// ═══ التحصيل ═══
function PayModal({ charge, onClose, onSaved }: { charge: Charge; onClose: () => void; onSaved: () => void }) {
  const left = charge.amount - charge.paid
  const [f, setF] = useState({ amount: String(left), paidOn: today(), method: 'cash', note: '' })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const s = useSubmit(onSaved)
  return (
    <Modal title={'استلام من ' + charge.tenantName + ' — ' + charge.unitCode} onClose={onClose}
      footer={<><button className="btn primary" disabled={s.busy} onClick={() => s.run(() => post('/re/charges/' + charge.id + '/pay', { amount: n(f.amount), paidOn: f.paidOn, method: f.method, note: nul(f.note) }), 'انستلمت')}>استلام</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={s.err} />
      <p className="muted">{CHARGE_KIND[charge.kind]}{charge.periodFrom ? ' · ' + fmtDate(charge.periodFrom) + ' ← ' + fmtDate(charge.periodTo) : ''} · المطلوب {money(charge.amount)} · الباقي <b>{money(left)}</b></p>
      <div className="form">
        <Field label="المبلغ"><input className="input num" inputMode="numeric" value={f.amount} onChange={(e) => set('amount', e.target.value)} autoFocus /></Field>
        <Field label="التاريخ"><input className="input" type="date" value={f.paidOn} onChange={(e) => set('paidOn', e.target.value)} /></Field>
        <Field label="الطريقة"><select className="input" value={f.method} onChange={(e) => set('method', e.target.value)}>{Object.entries(METHOD).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <Field label="ملاحظة (رقم وصل…)"><input className="input" value={f.note} onChange={(e) => set('note', e.target.value)} /></Field>
      </div>
    </Modal>
  )
}

function ChargesSheet({ x, reload }: { x: Detail; reload: () => void }) {
  const [filter, setFilter] = useState<'open' | 'late' | 'all'>('open')
  const [pay, setPay] = useState<Charge | null>(null)
  const rows = x.charges.filter((c) => filter === 'all' || (!c.voidedAt && c.amount > c.paid && (filter === 'open' ? c.dueDate <= addDays(x.today, 45) : c.lateDays > 0)))
  const voidIt = async (c: Charge) => {
    const r = await askText('إلغاء المطالبة — السبب؟')
    if (r) act('/re/charges/' + c.id + '/void', { reason: r }, 'انلغت', reload)
  }
  return (
    <div className="stack">
      <div className="spread">
        <div className="pm-seg-tabs row" style={{ gap: 6 }}>
          {([['open', 'المفتوحة (حتى 45 يوماً)'], ['late', 'المتأخرة'], ['all', 'الكل']] as const).map(([k, v]) => <button key={k} className={'btn sm' + (filter === k ? ' primary' : '')} onClick={() => setFilter(k)}>{v}</button>)}
        </div>
        <span className="hint">التأخير تنبيه فقط — لا غرامات تلقائية.</span>
      </div>
      <div className="card table-wrap" style={{ padding: 0 }}>
        <table className="table">
          <thead><tr><th>الاستحقاق</th><th>المستأجر</th><th>النوع / الفترة</th><th>المبلغ</th><th>المدفوع</th><th>الباقي</th><th /></tr></thead>
          <tbody>
            {rows.length === 0 && <tr><td colSpan={7} className="hint">لا توجد مطالبات بهذه التصفية.</td></tr>}
            {rows.map((c) => {
              const left = c.amount - c.paid
              return (
                <tr key={c.id} style={{ opacity: c.voidedAt ? 0.45 : 1 }}>
                  <td className="num" style={{ color: !c.voidedAt && left > 0 && c.lateDays > 0 ? '#fb7185' : undefined }}>{fmtDate(c.dueDate)}{!c.voidedAt && left > 0 && c.lateDays > 0 && <div className="hint">متأخر {c.lateDays} يوم</div>}</td>
                  <td>{c.tenantName}<div className="hint">{c.unitCode} · {c.leaseCode}</div></td>
                  <td>{CHARGE_KIND[c.kind]}{c.periodFrom && <div className="hint num">{fmtDate(c.periodFrom)} ← {fmtDate(c.periodTo)}</div>}{c.note && <div className="hint">{c.note}</div>}{c.voidedAt && <div className="hint">ملغاة: {c.voidReason}</div>}</td>
                  <td className="num">{money(c.amount, false)}</td><td className="num">{money(c.paid, false)}</td>
                  <td className="num"><b>{left > 0 ? money(left, false) : '✓'}</b></td>
                  <td><div className="row" style={{ gap: 4 }}>
                    {!c.voidedAt && left > 0 && <button className="btn sm success" onClick={() => setPay(c)}>استلام</button>}
                    {!c.voidedAt && c.paid === 0 && <button className="btn sm ghost" onClick={() => voidIt(c)}>إلغاء</button>}
                  </div></td>
                </tr>
              )
            })}
          </tbody>
        </table>
      </div>
      {pay && <PayModal charge={pay} onClose={() => setPay(null)} onSaved={() => { setPay(null); reload() }} />}
    </div>
  )
}

const addDays = (d: string, k: number) => { const t = new Date(d + 'T00:00:00Z'); t.setUTCDate(t.getUTCDate() + k); return t.toISOString().slice(0, 10) }

// ═══ المصاريف ═══
function ExpensesSheet({ x, reload }: { x: Detail; reload: () => void }) {
  const [f, setF] = useState({ spentOn: today(), category: 'maintenance', description: '', amount: '', chargeTo: 'owner', unitId: '', vendor: '' })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const s = useSubmit(() => { setF((o) => ({ ...o, description: '', amount: '', vendor: '' })); reload() })
  const voidIt = async (id: string) => {
    const r = await askText('إلغاء المصروف — السبب؟')
    if (r) act('/re/expenses/' + id + '/void', { reason: r }, 'أُلغي', reload)
  }
  return (
    <div className="stack">
      <div className="card">
        <ErrorBox error={s.err} />
        <div className="form">
          <Field label="التاريخ"><input className="input" type="date" value={f.spentOn} onChange={(e) => set('spentOn', e.target.value)} /></Field>
          <Field label="الفئة"><select className="input" value={f.category} onChange={(e) => set('category', e.target.value)}>{Object.entries(EXP_CAT).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
          <Field label="على من" hint="مصروف المالك يُطرح من كشفه"><select className="input" value={f.chargeTo} onChange={(e) => set('chargeTo', e.target.value)}><option value="owner">على المالك</option><option value="company">على الشركة</option></select></Field>
          <Field label="الوحدة"><select className="input" value={f.unitId} onChange={(e) => set('unitId', e.target.value)}><option value="">العقار كله</option>{x.units.map((u) => <option key={u.id} value={u.id}>{u.code}</option>)}</select></Field>
          <Field label="الوصف" wide><input className="input" value={f.description} onChange={(e) => set('description', e.target.value)} placeholder="مثلاً: تصليح مضخة الماء" /></Field>
          <Field label="المبلغ"><input className="input num" inputMode="numeric" value={f.amount} onChange={(e) => set('amount', e.target.value)} /></Field>
          <Field label="الجهة"><input className="input" value={f.vendor} onChange={(e) => set('vendor', e.target.value)} /></Field>
        </div>
        <div className="row" style={{ marginTop: 10 }}><button className="btn primary" disabled={s.busy} onClick={() => s.run(() => post('/re/properties/' + x.property.id + '/expenses', { spentOn: f.spentOn, category: f.category, description: f.description, amount: n(f.amount), chargeTo: f.chargeTo, unitId: nul(f.unitId), vendor: nul(f.vendor) }))}>＋ سجّل المصروف</button></div>
      </div>
      <div className="card table-wrap" style={{ padding: 0 }}>
        <table className="table">
          <thead><tr><th>التاريخ</th><th>الوصف</th><th>الفئة</th><th>على</th><th>المبلغ</th><th /></tr></thead>
          <tbody>
            {x.expenses.length === 0 && <tr><td colSpan={6} className="hint">لا توجد مصاريف.</td></tr>}
            {x.expenses.map((e) => (
              <tr key={e.id} style={{ opacity: e.voidedAt ? 0.45 : 1 }}>
                <td className="num">{fmtDate(e.spentOn)}</td>
                <td>{e.description}<div className="hint">{e.unitCode ? 'الوحدة ' + e.unitCode : 'العقار كله'}{e.vendor ? ' · ' + e.vendor : ''} · {e.createdByName}</div>{e.voidedAt && <div className="hint">ملغى: {e.voidReason}</div>}</td>
                <td>{EXP_CAT[e.category]}</td><td><Badge tone={e.chargeTo === 'owner' ? 'warn' : 'info'}>{e.chargeTo === 'owner' ? 'المالك' : 'الشركة'}</Badge></td>
                <td className="num">{money(e.amount, false)}</td>
                <td>{!e.voidedAt && <button className="btn sm ghost" onClick={() => voidIt(e.id)}>إلغاء</button>}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  )
}

// ═══ كشف المالك ═══
function StatementSheet({ x, reload }: { x: Detail; reload: () => void }) {
  const [range, setRange] = useState({ from: x.statement.from, to: x.statement.to })
  const st = useLoad(() => api<Statement>('/re/properties/' + x.property.id + '/statement?from=' + range.from + '&to=' + range.to), [x.property.id, range.from, range.to, x.payouts.length])
  const [payout, setPayout] = useState(false)
  const s = st.data
  const voidPayout = async (id: string) => {
    const r = await askText('إلغاء التسليم — السبب؟')
    if (r) act('/re/payouts/' + id + '/void', { reason: r }, 'أُلغي', reload)
  }
  const print = () => { document.body.classList.add('edx-printing'); window.print(); document.body.classList.remove('edx-printing') }
  return (
    <div className="stack">
      <div className="spread">
        <div className="row" style={{ gap: 8 }}>
          <Field label="من"><input className="input" type="date" value={range.from} onChange={(e) => setRange((r) => ({ ...r, from: e.target.value }))} /></Field>
          <Field label="حتى"><input className="input" type="date" value={range.to} onChange={(e) => setRange((r) => ({ ...r, to: e.target.value }))} /></Field>
        </div>
        <div className="row" style={{ gap: 8 }}>
          <button className="btn" onClick={print} disabled={!s}>🖨 طباعة / PDF</button>
          <button className="btn primary" onClick={() => setPayout(true)}>＋ تسليم للمالك</button>
        </div>
      </div>
      <ErrorBox error={st.error} />
      {!s ? <Loading /> : (
        <div className="print-area stack">
          <div className="card">
            <h3 style={{ marginTop: 0 }}>كشف حساب المالك — {x.property.ownerName}</h3>
            <p className="muted">{x.property.name} ({x.property.code}) · من {fmtDate(s.from)} حتى {fmtDate(s.to)}</p>
            <table className="table"><tbody>
              <tr><td>المحصّل من المستأجرين (بلا التأمينات)</td><td className="num">{money(s.collected)}</td></tr>
              <tr><td>− أتعاب الإدارة ({s.feePct}%)</td><td className="num">{money(s.fee)}</td></tr>
              <tr><td>− مصاريف على المالك</td><td className="num">{money(s.ownerExpenses)}</td></tr>
              <tr><td><b>= صافي الفترة</b></td><td className="num"><b>{money(s.net)}</b></td></tr>
              <tr><td>المسلّم للمالك بالفترة</td><td className="num">{money(s.paidOut)}</td></tr>
              <tr><td><b>رصيد المالك حتى {fmtDate(s.to)}</b></td><td className="num"><b style={{ color: '#67e8f9' }}>{money(s.balance)}</b></td></tr>
            </tbody></table>
          </div>
          <div className="grid2">
            <div className="card">
              <h4 style={{ marginTop: 0 }}>الدفعات المستلمة</h4>
              {s.payments.length === 0 ? <p className="hint">لا شيء.</p> : (
                <table className="table"><tbody>{s.payments.map((p) => (
                  <tr key={p.id} style={{ opacity: p.voidedAt ? 0.45 : 1 }}><td className="num">{fmtDate(p.paidOn)}</td><td>{p.tenantName}<div className="hint">{p.unitCode} · {CHARGE_KIND[p.kind]} · {METHOD[p.method]}</div></td><td className="num">{money(p.amount, false)}</td>
                    <td>{!p.voidedAt && <button className="btn sm ghost" onClick={async () => { const r = await askText('إلغاء الدفعة — السبب؟'); if (r) act('/re/payments/' + p.id + '/void', { reason: r }, 'انلغت', () => { st.reload(); reload() }) }}>إلغاء</button>}</td></tr>
                ))}</tbody></table>
              )}
            </div>
            <div className="card">
              <h4 style={{ marginTop: 0 }}>المصاريف والتسليم</h4>
              <table className="table"><tbody>
                {s.expenses.filter((e) => e.chargeTo === 'owner').map((e) => <tr key={e.id} style={{ opacity: e.voidedAt ? 0.45 : 1 }}><td className="num">{fmtDate(e.spentOn)}</td><td>{e.description}</td><td className="num">−{money(e.amount, false)}</td><td /></tr>)}
                {s.payouts.map((o) => <tr key={o.id} style={{ opacity: o.voidedAt ? 0.45 : 1 }}><td className="num">{fmtDate(o.paidOn)}</td><td>تسليم للمالك · {METHOD[o.method]}{o.note ? ' · ' + o.note : ''}</td><td className="num">{money(o.amount, false)}</td>
                  <td>{!o.voidedAt && <button className="btn sm ghost" onClick={() => voidPayout(o.id)}>إلغاء</button>}</td></tr>)}
                {s.expenses.length === 0 && s.payouts.length === 0 && <tr><td className="hint">لا شيء.</td></tr>}
              </tbody></table>
            </div>
          </div>
        </div>
      )}
      {payout && <PayoutModal x={x} balance={x.property.ownerOwed} onClose={() => setPayout(false)} onSaved={() => { setPayout(false); reload() }} />}
    </div>
  )
}

function PayoutModal({ x, balance, onClose, onSaved }: { x: Detail; balance: number; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({ amount: String(Math.max(0, balance)), paidOn: today(), method: 'cash', note: '' })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const s = useSubmit(onSaved)
  return (
    <Modal title={'تسليم فلوس للمالك — ' + x.property.ownerName} onClose={onClose}
      footer={<><button className="btn primary" disabled={s.busy} onClick={() => s.run(() => post('/re/properties/' + x.property.id + '/payouts', { amount: n(f.amount), paidOn: f.paidOn, method: f.method, note: nul(f.note) }), 'سُجّل التسليم')}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={s.err} />
      <p className="muted">رصيده الآن <b className="num">{money(balance)}</b> — لا يتجاوزه التسليم.</p>
      <div className="form">
        <Field label="المبلغ"><input className="input num" inputMode="numeric" value={f.amount} onChange={(e) => set('amount', e.target.value)} autoFocus /></Field>
        <Field label="التاريخ"><input className="input" type="date" value={f.paidOn} onChange={(e) => set('paidOn', e.target.value)} /></Field>
        <Field label="الطريقة"><select className="input" value={f.method} onChange={(e) => set('method', e.target.value)}>{Object.entries(METHOD).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <Field label="ملاحظة"><input className="input" value={f.note} onChange={(e) => set('note', e.target.value)} /></Field>
      </div>
    </Modal>
  )
}

// ═══ طلبات الصيانة: تذكرة ← معالجة ← تسكير بكلفتها على المالك/الشركة (مصروف) أو المستأجر (مطالبة على عقده) ═══
function TicketsSheet({ x, reload }: { x: Detail; reload: () => void }) {
  const [adding, setAdding] = useState(false)
  const [closing, setClosing] = useState<Ticket | null>(null)
  const [showDone, setShowDone] = useState(false)
  const rows = x.tickets.filter((k) => showDone || k.status === 'open' || k.status === 'in_progress')
  const start = async (k: Ticket) => {
    const who = await askText('من يعالج ' + k.code + '؟', k.assignee ?? '')
    if (who === null) return
    try { await post('/re/tickets/' + k.id + '/start', { assignee: who || null }); toast('صارت قيد المعالجة'); reload() } catch (e) { toast(errMsg(e), true) }
  }
  const cancel = async (k: Ticket) => {
    const r = await askText('إلغاء ' + k.code + ' — السبب؟')
    if (!r) return
    try { await post('/re/tickets/' + k.id + '/cancel', { reason: r }); toast('انلغت'); reload() } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <div className="stack">
      <div className="spread">
        <label className="row hint" style={{ gap: 6 }}><input type="checkbox" checked={showDone} onChange={(e) => setShowDone(e.target.checked)} /> أظهر المنجز والملغي</label>
        <button className="btn primary" onClick={() => setAdding(true)}>＋ طلب صيانة</button>
      </div>
      {rows.length === 0 ? <Empty icon="🔧" title={showDone ? 'لا توجد طلبات صيانة' : 'لا توجد طلبات مفتوحة'} reason="أي عطل يبلّغ عنه المستأجر أو المالك أو موظفنا: افتح تذكرة، وعند التسكير الكلفة تُسجَّل وحدها على المالك أو الشركة أو المستأجر." /> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>الطلب</th><th>الوحدة</th><th>الأولوية</th><th>المعالج</th><th>العمر</th><th>الحالة</th><th /></tr></thead>
            <tbody>{rows.map((k) => {
              const open = k.status === 'open' || k.status === 'in_progress'
              return (
                <tr key={k.id} style={{ opacity: open ? 1 : 0.7 }}>
                  <td><b>{k.code}</b> {k.title}{k.description && <div className="hint">{k.description}</div>}
                    <div className="hint">بلّغ {k.reportedBy ?? '—'} · فتحها {k.createdByName} {fmtDateTime(k.createdAt)}</div>
                    {!open && <div className="hint" style={{ color: '#67e8f9' }}>{k.closeNote}{k.cost ? ' · ' + money(k.cost) + ' ' + CHARGE_TO[k.chargeTo ?? ''] : ''}{k.closedByName ? ' — ' + k.closedByName : ''}</div>}</td>
                  <td>{k.unitCode ?? 'العقار كله'}{k.tenantName && <div className="hint">{k.tenantName}</div>}</td>
                  <td><Badge tone={k.priority === 'urgent' ? 'danger' : k.priority === 'normal' ? 'info' : ''}>{PRIORITY[k.priority]}</Badge></td>
                  <td>{k.assignee ?? '—'}</td>
                  <td className="num">{open ? k.ageDays + ' يوم' : '—'}</td>
                  <td><Badge tone={k.status === 'open' ? 'warn' : k.status === 'in_progress' ? 'info' : k.status === 'done' ? 'ok' : ''}>{TICKET_ST[k.status]}</Badge></td>
                  <td>{open && <div className="row" style={{ gap: 4 }}>
                    <button className="btn sm primary" onClick={() => setClosing(k)}>تسكير</button>
                    {k.status === 'open' && <button className="btn sm" onClick={() => start(k)}>بدأنا</button>}
                    <button className="btn sm ghost" onClick={() => cancel(k)}>إلغاء</button>
                  </div>}</td>
                </tr>
              )
            })}</tbody>
          </table>
        </div>
      )}
      {adding && <TicketModal x={x} onClose={() => setAdding(false)} onSaved={() => { setAdding(false); reload() }} />}
      {closing && <CloseTicketModal ticket={closing} onClose={() => setClosing(null)} onSaved={() => { setClosing(null); reload() }} />}
    </div>
  )
}

function TicketModal({ x, onClose, onSaved }: { x: Detail; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({ unitId: '', title: '', description: '', reportedBy: '', priority: 'normal', assignee: '' })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const s = useSubmit(onSaved)
  const save = () => s.run(() => post('/re/properties/' + x.property.id + '/tickets', {
    unitId: nul(f.unitId), title: f.title, description: nul(f.description), reportedBy: nul(f.reportedBy), priority: f.priority, assignee: nul(f.assignee),
  }))
  return (
    <Modal title="طلب صيانة جديد" onClose={onClose}
      footer={<><button className="btn primary" disabled={s.busy} onClick={save}>افتح الطلب</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={s.err} />
      <div className="form">
        <Field label="المشكلة" wide><input className="input" value={f.title} onChange={(e) => set('title', e.target.value)} placeholder="مثلاً: تسريب ماء بالمطبخ" /></Field>
        <Field label="التفاصيل" wide><textarea className="input" value={f.description} onChange={(e) => set('description', e.target.value)} /></Field>
        <Field label="الوحدة"><select className="input" value={f.unitId} onChange={(e) => set('unitId', e.target.value)}><option value="">العقار كله (درج، سطح…)</option>{x.units.map((u) => <option key={u.id} value={u.id}>{u.code}</option>)}</select></Field>
        <Field label="الأولوية"><select className="input" value={f.priority} onChange={(e) => set('priority', e.target.value)}>{Object.entries(PRIORITY).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <Field label="من بلّغ"><input className="input" value={f.reportedBy} onChange={(e) => set('reportedBy', e.target.value)} placeholder="المستأجر، المالك…" /></Field>
        <Field label="المعالج"><input className="input" value={f.assignee} onChange={(e) => set('assignee', e.target.value)} placeholder="فني أو شركة" /></Field>
      </div>
    </Modal>
  )
}

function CloseTicketModal({ ticket, onClose, onSaved }: { ticket: Ticket; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({ note: '', cost: '0', chargeTo: ticket.leaseId ? 'tenant' : 'owner', vendor: ticket.assignee ?? '' })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const s = useSubmit(onSaved)
  const cost = n(f.cost)
  const save = () => s.run(() => post('/re/tickets/' + ticket.id + '/close', { note: f.note, cost, chargeTo: cost > 0 ? f.chargeTo : null, vendor: nul(f.vendor) }), 'تسكّرت')
  return (
    <Modal title={'تسكير ' + ticket.code + ' — ' + ticket.title} onClose={onClose}
      footer={<><button className="btn primary" disabled={s.busy} onClick={save}>تسكير</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={s.err} />
      <div className="form">
        <Field label="ما الذي نُفّذ" wide><textarea className="input" value={f.note} onChange={(e) => set('note', e.target.value)} /></Field>
        <Field label="الكلفة (د.ع)" hint="صفر إن لم تكن هناك كلفة"><input className="input num" inputMode="numeric" value={f.cost} onChange={(e) => set('cost', e.target.value)} /></Field>
        {cost > 0 && <Field label="الكلفة على من" hint={f.chargeTo === 'tenant' ? 'تُسجَّل مطالبة «خدمات» على عقد المستأجر' : 'تُسجَّل مصروف صيانة بالعقار'}>
          <select className="input" value={f.chargeTo} onChange={(e) => set('chargeTo', e.target.value)}>
            <option value="owner">على المالك</option><option value="company">على الشركة</option>{ticket.leaseId && <option value="tenant">على المستأجر ({ticket.tenantName})</option>}
          </select></Field>}
        {cost > 0 && f.chargeTo !== 'tenant' && <Field label="الفني/المورد"><input className="input" value={f.vendor} onChange={(e) => set('vendor', e.target.value)} /></Field>}
      </div>
    </Modal>
  )
}
