import { useEffect, useState } from 'react'
import { ErrorBox, Field, Modal } from '../kit'
import { api, errMsg, post, put, toast } from '../kitlib'
import { KIND, STATUS, type Options, type Project, type Ref } from './types'

// إنشاء/تعديل مشروع. الزبون إما اسم يدوي، أو ربط بزبون من نظام الشركة (بحث) — والاسم ينكتب يدوياً بكل الأحوال.
type Form = {
  name: string; kind: string; status: string; clientName: string; clientPhone: string; customerId: string; customerLabel: string
  companyProjectId: string; siteAddress: string; managerId: string; contractValue: string; advancePct: string; retentionPct: string
  startDate: string; endDate: string; notes: string
}

const fromProject = (p?: Project): Form => ({
  name: p?.name ?? '', kind: p?.kind ?? 'solar', status: p?.status ?? 'lead', clientName: p?.clientName ?? '', clientPhone: p?.clientPhone ?? '',
  customerId: p?.customerId ?? '', customerLabel: p?.customerName ?? '', companyProjectId: p?.companyProjectId ?? '', siteAddress: p?.siteAddress ?? '',
  managerId: p?.managerId ?? '', contractValue: p ? String(p.contractValue) : '', advancePct: p ? String(p.advancePct) : '0', retentionPct: p ? String(p.retentionPct) : '5',
  startDate: p?.startDate ?? '', endDate: p?.endDate ?? '', notes: p?.notes ?? '',
})

const nul = (s: string) => (s.trim() ? s.trim() : null)
const num = (s: string) => Number(String(s).replace(/,/g, '')) || 0

export default function ProjectForm({ opts, project, onClose, onSaved }: { opts: Options; project?: Project; onClose: () => void; onSaved: (id: string) => void }) {
  const [f, setF] = useState<Form>(() => fromProject(project))
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const [q, setQ] = useState('')
  const [found, setFound] = useState<Ref[]>([])
  const set = <K extends keyof Form>(k: K, v: Form[K]) => setF((x) => ({ ...x, [k]: v }))

  useEffect(() => {
    if (q.trim().length < 2) return
    let alive = true
    const t = window.setTimeout(() => {
      api<Ref[]>('/pm/customers?q=' + encodeURIComponent(q.trim())).then((r) => { if (alive) setFound(r) }).catch(() => undefined)
    }, 300)
    return () => { alive = false; window.clearTimeout(t) }
  }, [q])

  const save = async () => {
    setBusy(true); setErr(null)
    const body = {
      name: f.name, kind: f.kind, status: f.status, clientName: f.clientName, clientPhone: nul(f.clientPhone), customerId: nul(f.customerId),
      companyProjectId: nul(f.companyProjectId), siteAddress: nul(f.siteAddress), managerId: nul(f.managerId),
      contractValue: num(f.contractValue), advancePct: num(f.advancePct), retentionPct: num(f.retentionPct),
      startDate: nul(f.startDate), endDate: nul(f.endDate), notes: nul(f.notes),
    }
    try {
      if (project) { await put('/pm/projects/' + project.id, body); toast('انحفظ'); onSaved(project.id) }
      else { const r = await post<{ id: string }>('/pm/projects', body); toast('انفتح المشروع'); onSaved(r.id) }
    } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }

  return (
    <Modal size="xl" title={project ? 'تعديل ' + project.code : 'مشروع جديد'} onClose={onClose}
      footer={<><button className="btn primary" disabled={busy} onClick={save}>{busy ? '…' : 'حفظ'}</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="اسم المشروع" wide><input className="input" value={f.name} onChange={(e) => set('name', e.target.value)} placeholder="مثلاً: منظومة 60 ك.و — مستشفى الحسين" autoFocus /></Field>
        <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => set('kind', e.target.value)}>{Object.entries(KIND).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <Field label="الحالة"><select className="input" value={f.status} onChange={(e) => set('status', e.target.value)}>{Object.entries(STATUS).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <Field label="مدير المشروع (من موظفين الشركة)">
          <select className="input" value={f.managerId} onChange={(e) => set('managerId', e.target.value)}>
            <option value="">— بلا —</option>
            {opts.people.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
          </select>
        </Field>
        <Field label="الزبون / الجهة"><input className="input" value={f.clientName} onChange={(e) => set('clientName', e.target.value)} /></Field>
        <Field label="هاتف الزبون"><input className="input" dir="ltr" value={f.clientPhone} onChange={(e) => set('clientPhone', e.target.value)} /></Field>
        <Field label="ربط بزبون من نظام الشركة" hint={f.customerId ? 'مربوط: ' + f.customerLabel : 'اختياري — اكتب حرفين من الاسم أو الرقم'}>
          <div style={{ position: 'relative' }}>
            <input className="input" value={q} onChange={(e) => { setQ(e.target.value); if (e.target.value.trim().length < 2) setFound([]) }} placeholder={f.customerLabel || 'بحث…'} />
            {found.length > 0 && (
              <div className="card" style={{ position: 'absolute', zIndex: 5, insetInline: 0, top: '110%', padding: 4, maxHeight: 220, overflowY: 'auto', background: '#1a0a12' }}>
                {found.map((c) => (
                  <button key={c.id} type="button" className="btn ghost" style={{ width: '100%', justifyContent: 'space-between' }}
                    onClick={() => { setF((x) => ({ ...x, customerId: c.id, customerLabel: c.name, clientName: x.clientName || c.name, clientPhone: x.clientPhone || c.sub })); setQ(''); setFound([]) }}>
                    <span>{c.name}</span><span className="muted num">{c.sub}</span>
                  </button>
                ))}
              </div>
            )}
            {f.customerId && <button type="button" className="btn sm ghost" onClick={() => setF((x) => ({ ...x, customerId: '', customerLabel: '' }))}>فك الربط</button>}
          </div>
        </Field>
        <Field label="ربط بمشروع بنظام الشركة" hint="اختياري — حتى تبين التصاميم والمخططات">
          <select className="input" value={f.companyProjectId} onChange={(e) => set('companyProjectId', e.target.value)}>
            <option value="">— بلا —</option>
            {opts.companyProjects.map((p) => <option key={p.id} value={p.id}>{p.sub} — {p.name}</option>)}
          </select>
        </Field>
        <Field label="الموقع" wide><input className="input" value={f.siteAddress} onChange={(e) => set('siteAddress', e.target.value)} placeholder="المحافظة، المنطقة، أقرب نقطة دالة" /></Field>
        <Field label="قيمة العقد (د.ع)"><input className="input num" inputMode="numeric" value={f.contractValue} onChange={(e) => set('contractValue', e.target.value.replace(/[^\d,]/g, ''))} /></Field>
        <Field label="المقدمة %"><input className="input num" inputMode="decimal" value={f.advancePct} onChange={(e) => set('advancePct', e.target.value)} /></Field>
        <Field label="الضمان المستقطع %" hint="Retention — ينحجز من المستخلصات لحد التسليم"><input className="input num" inputMode="decimal" value={f.retentionPct} onChange={(e) => set('retentionPct', e.target.value)} /></Field>
        <Field label="البداية"><input className="input" type="date" value={f.startDate} onChange={(e) => set('startDate', e.target.value)} /></Field>
        <Field label="النهاية التعاقدية"><input className="input" type="date" value={f.endDate} onChange={(e) => set('endDate', e.target.value)} /></Field>
        <Field label="ملاحظات" wide><textarea className="input" value={f.notes} onChange={(e) => set('notes', e.target.value)} /></Field>
      </div>
    </Modal>
  )
}
