import { useState } from 'react'
import { Badge, Empty, ErrorBox, Field, Kpi, Loading, Modal, PageHead } from '../kit'
import { api, askText, errMsg, fmtDate, money, post, put, toast, today, useLoad } from '../kitlib'
import { OWNERSHIP, type Detail, type Equipment, type EquipmentUse, type Party } from './types'
import { MaintenancePanel } from './Maintenance'

// ═══ 🚜 سجل المعدات والآليات (الموجة الثانية ١٧) ═══
// المعدة برمز وكلفة ساعة؛ تشغيلها على مشروع يكتب كلفته مصروفاً على المشروع تلقائياً.

type Form = { name: string; kind: string; ownership: 'owned' | 'rented'; partyId: string; serial: string; hourlyCost: string; note: string }

function EquipmentModal({ eq, onClose, onSaved }: { eq?: Equipment; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState<Form>(eq
    ? { name: eq.name, kind: eq.kind, ownership: eq.ownership, partyId: eq.partyId ?? '', serial: eq.serial ?? '', hourlyCost: String(eq.hourlyCost), note: eq.note ?? '' }
    : { name: '', kind: '', ownership: 'owned', partyId: '', serial: '', hourlyCost: '', note: '' })
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const parties = useLoad(() => api<Party[]>('/pm/parties'), [])
  const save = async () => {
    setBusy(true); setErr(null)
    const body = {
      name: f.name, kind: f.kind, ownership: f.ownership, partyId: f.ownership === 'rented' && f.partyId ? f.partyId : null,
      serial: f.serial.trim() || null, hourlyCost: Number(f.hourlyCost.replace(/,/g, '')) || 0, note: f.note.trim() || null,
    }
    try {
      if (eq) await put('/pm/equipment/' + eq.id, body)
      else await post('/pm/equipment', body)
      toast(eq ? 'حُفظت المعدة' : 'سُجّلت المعدة'); onSaved()
    } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  return (
    <Modal title={eq ? 'تعديل ' + eq.code : 'معدة جديدة'} onClose={onClose}
      footer={<><button className="btn primary" disabled={busy} onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="الاسم"><input className="input" value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} placeholder="حفارة كوماتسو PC200" /></Field>
        <Field label="النوع"><input className="input" value={f.kind} onChange={(e) => setF({ ...f, kind: e.target.value })} placeholder="حفارة، رافعة، مولدة، خباطة…" /></Field>
        <Field label="الملكية">
          <select className="input" value={f.ownership} onChange={(e) => setF({ ...f, ownership: e.target.value as Form['ownership'], partyId: '' })}>
            <option value="owned">مملوكة</option><option value="rented">مؤجرة</option>
          </select>
        </Field>
        {f.ownership === 'rented' && (
          <Field label="المؤجر">
            <select className="input" value={f.partyId} onChange={(e) => setF({ ...f, partyId: e.target.value })}>
              <option value="">— بلا تحديد —</option>
              {(parties.data ?? []).map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
            </select>
          </Field>
        )}
        <Field label="كلفة الساعة (د.ع)" hint="تسري على التشغيل القادم؛ السابق يبقى بكلفته">
          <input className="input num" value={f.hourlyCost} onChange={(e) => setF({ ...f, hourlyCost: e.target.value.replace(/[^\d]/g, '') })} />
        </Field>
        <Field label="الرقم التسلسلي أو اللوحة"><input className="input" value={f.serial} onChange={(e) => setF({ ...f, serial: e.target.value })} /></Field>
        <Field label="ملاحظة" wide><input className="input" value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} /></Field>
      </div>
    </Modal>
  )
}

function HistoryModal({ eq, onClose }: { eq: Equipment; onClose: () => void }) {
  const d = useLoad(() => api<EquipmentUse[]>('/pm/equipment/' + eq.id + '/uses'), [eq.id])
  return (
    <Modal title={'تاريخ تشغيل ' + eq.code + ' · ' + eq.name} onClose={onClose} size="xl">
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.length === 0 ? <p className="hint">لم تُشغَّل بعد.</p> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>اليوم</th><th>المشروع</th><th>الساعات</th><th>كلفة الساعة</th><th>المبلغ</th><th>سجّله</th></tr></thead>
          <tbody>{d.data.map((u) => (
            <tr key={u.id}><td className="num">{fmtDate(u.useDate)}</td><td>{u.projectName}</td><td className="num">{u.hours}</td><td className="num">{money(u.rate, false)}</td><td className="num">{money(u.amount)}</td><td>{u.createdByName}</td></tr>
          ))}</tbody>
        </table></div>
      )}
    </Modal>
  )
}

/** صفحة سجل المعدات (قسم المشاريع). */
export function EquipmentPage() {
  const d = useLoad(() => api<Equipment[]>('/pm/equipment'), [])
  const [open, setOpen] = useState<Equipment | 'new' | null>(null)
  const [hist, setHist] = useState<Equipment | null>(null)
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const live = d.data.filter((q) => !q.retiredAt)
  const retire = async (q: Equipment) => {
    const r = await askText('إيقاف ' + q.code + ' · ' + q.name + ' — السبب؟ (بيعت، أُرجعت للمؤجر، تلفت…)')
    if (!r) return
    try { await post('/pm/equipment/' + q.id + '/retire', { reason: r }); toast('أُوقفت المعدة'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <div className="edx stack">
      <PageHead title="المعدات والآليات" sub="كل معدة برمز وكلفة ساعة — تشغيلها على مشروع يُكتب مصروفاً عليه تلقائياً، وخطة صيانتها تُحسب من ساعات التشغيل">
        <button className="btn primary" onClick={() => setOpen('new')}>＋ معدة</button>
        <button className="btn" onClick={d.reload}>↻ تحديث</button>
      </PageHead>
      <div className="pm-kpis">
        <Kpi k="معدات فعّالة" v={live.length} h={live.filter((q) => q.ownership === 'rented').length + ' مؤجرة'} />
        <Kpi k="ساعات هذا الشهر" v={live.reduce((a, q) => a + q.hoursMonth, 0)} />
        <Kpi k="كلفة هذا الشهر" v={money(live.reduce((a, q) => a + q.costMonth, 0), false)} h="محمّلة على المشاريع" tone="warn" />
      </div>
      {d.data.length === 0 ? <Empty icon="🚜" title="لا توجد معدات بعد" reason="سجّل معداتك المملوكة والمؤجرة بكلفة ساعتها، ثم سجّل تشغيلها من تبويب «المعدات» بكل مشروع." /> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>الرمز</th><th>المعدة</th><th>الملكية</th><th>كلفة الساعة</th><th>هذا الشهر</th><th>الكلي</th><th>آخر تشغيل</th><th /></tr></thead>
            <tbody>{d.data.map((q) => (
              <tr key={q.id} style={q.retiredAt ? { opacity: 0.5 } : undefined}>
                <td className="num"><b>{q.code}</b></td>
                <td><b>{q.name}</b><div className="hint">{q.kind}{q.serial ? ' · ' + q.serial : ''}</div>{q.retiredAt && <div className="hint">موقوفة: {q.retireReason}</div>}</td>
                <td><Badge tone={q.ownership === 'rented' ? 'warn' : 'info'}>{OWNERSHIP[q.ownership]}</Badge>{q.partyName && <div className="hint">{q.partyName}</div>}</td>
                <td className="num">{money(q.hourlyCost, false)}</td>
                <td className="num">{q.hoursMonth} س<div className="hint">{money(q.costMonth, false)}</div></td>
                <td className="num">{q.hoursTotal} س<div className="hint">{money(q.costTotal, false)}</div></td>
                <td>{q.lastUse ? fmtDate(q.lastUse) : '—'}{q.lastProject && <div className="hint">{q.lastProject}</div>}</td>
                <td><div className="row" style={{ gap: 4 }}>
                  <button className="btn sm" onClick={() => setHist(q)}>التاريخ</button>
                  {!q.retiredAt && <button className="btn sm" onClick={() => setOpen(q)}>تعديل</button>}
                  {!q.retiredAt && <button className="btn sm ghost" onClick={() => retire(q)}>إيقاف</button>}
                </div></td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
      <MaintenancePanel eqs={live} onChanged={d.reload} />
      {open && <EquipmentModal eq={open === 'new' ? undefined : open} onClose={() => setOpen(null)} onSaved={() => { setOpen(null); d.reload() }} />}
      {hist && <HistoryModal eq={hist} onClose={() => setHist(null)} />}
    </div>
  )
}

/** تبويب «المعدات» داخل المشروع: تشغيل المعدات عليه وكلفته. */
export function EquipmentSheet({ x, reload }: { x: Detail; reload: () => void }) {
  const [tick, setTick] = useState(0)
  const uses = useLoad(() => api<EquipmentUse[]>('/pm/projects/' + x.project.id + '/equipment-uses'), [x.project.id, tick])
  const eqs = useLoad(() => api<Equipment[]>('/pm/equipment'), [])
  const [f, setF] = useState({ equipmentId: '', useDate: today(), hours: '8', note: '' })
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const live = (eqs.data ?? []).filter((q) => !q.retiredAt)
  const sel = live.find((q) => q.id === f.equipmentId)
  const hours = Number(f.hours) || 0
  const add = async () => {
    setBusy(true); setErr(null)
    try {
      await post('/pm/projects/' + x.project.id + '/equipment-uses', { equipmentId: f.equipmentId, useDate: f.useDate, hours, note: f.note.trim() || null })
      toast('سُجّل التشغيل' + (sel && sel.hourlyCost ? ' وكُتبت كلفته على المشروع' : '')); setF({ ...f, note: '' }); setTick((t) => t + 1); reload()
    } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  const voidUse = async (u: EquipmentUse) => {
    const r = await askText('سبب إلغاء تشغيل ' + u.code + ' يوم ' + fmtDate(u.useDate) + '؟ (يُلغى مصروفه معه)')
    if (!r) return
    try { await post('/pm/equipment-uses/' + u.id + '/void', { reason: r }); toast('أُلغي التشغيل ومصروفه'); setTick((t) => t + 1); reload() } catch (e) { toast(errMsg(e), true) }
  }
  const list = uses.data ?? []
  const total = list.reduce((a, u) => a + u.amount, 0)
  const totalH = list.reduce((a, u) => a + u.hours, 0)
  return (
    <div className="grid2">
      <div className="card stack">
        <h3 style={{ margin: 0 }}>تسجيل تشغيل</h3>
        {live.length === 0 ? <p className="hint">لا توجد معدات فعّالة. سجّلها أولاً من «المشاريع ← المعدات والآليات».</p> : (<>
          <div className="form">
            <Field label="المعدة">
              <select className="input" value={f.equipmentId} onChange={(e) => setF({ ...f, equipmentId: e.target.value })}>
                <option value="">اختر…</option>
                {live.map((q) => <option key={q.id} value={q.id}>{q.code} · {q.name} ({OWNERSHIP[q.ownership]})</option>)}
              </select>
            </Field>
            <Field label="اليوم"><input className="input" type="date" max={today()} value={f.useDate} onChange={(e) => setF({ ...f, useDate: e.target.value })} /></Field>
            <Field label="الساعات"><input className="input num" value={f.hours} onChange={(e) => setF({ ...f, hours: e.target.value.replace(/[^\d.]/g, '') })} /></Field>
            <Field label="ملاحظة" wide><input className="input" value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} placeholder="ماذا عملت المعدة" /></Field>
          </div>
          {sel && <p className="hint">الكلفة: {hours} س × {money(sel.hourlyCost, false)} = <b className="num">{money(Math.round(hours * sel.hourlyCost))}</b> — تُكتب مصروفاً بفئة المعدات.</p>}
          <ErrorBox error={err} />
          <div><button className="btn primary" disabled={busy || !f.equipmentId || hours <= 0} onClick={add}>＋ سجّل التشغيل</button></div>
        </>)}
      </div>
      <div className="card stack">
        <div className="spread"><h3 style={{ margin: 0 }}>تشغيل المعدات على المشروع</h3><span className="hint num">{totalH} س · {money(total)}</span></div>
        <ErrorBox error={uses.error} />
        {list.length === 0 ? <p className="hint">لم تُسجّل معدات على هذا المشروع بعد.</p> : (
          <div className="table-wrap"><table className="table">
            <thead><tr><th>اليوم</th><th>المعدة</th><th>الساعات</th><th>المبلغ</th><th /></tr></thead>
            <tbody>{list.map((u) => (
              <tr key={u.id}>
                <td className="num">{fmtDate(u.useDate)}</td>
                <td><b>{u.code}</b> {u.name}{u.note && <div className="hint">{u.note}</div>}</td>
                <td className="num">{u.hours}</td>
                <td className="num">{money(u.amount, false)}</td>
                <td><button className="btn sm" onClick={() => voidUse(u)}>إلغاء</button></td>
              </tr>
            ))}</tbody>
          </table></div>
        )}
      </div>
    </div>
  )
}
