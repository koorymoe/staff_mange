import { useEffect, useMemo, useRef, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { api, apiBlob, errMsg, post, put, upload } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, fmtDate, fmtDateTime } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

// ═══ 🗂️ سيت المخططات — بالنظام الأحمر (نقل «سيت المخططات» القديم (ك) 11-10) ═══
// السيت = مخططات شغلة على أقسام الحزمة العشرة، كل نوع ترفع عليه صورة أو PDF،
// و«اطبع الحزمة» تطلّع: غلاف بهوية الشركة ← فهرس ← المخططات ← عرض السعر المربوط.

type Type = { code: string; name: string }
type Group = { no: number; name: string; en: string; icon: string; types: Type[] }
type Row = { id: string; code: string; title: string; projectCode: string | null; projectName: string | null; quotationCode: string | null; customer: string | null; createdBy: string; createdAt: string; archivedAt: string | null; files: number; groups: number }
type PFile = { id: string; type: string; title: string; scale: string | null; name: string; mime: string; by: string; at: string }
type QLine = { desc: string; unit: string; qty: string; price: number; total: number }
type Quote = { id: string; code: string; status: string; customer: string; owner: string; version: number | null; total: number | null; subtotal: number | null; discount: number | null; tax: number | null; terms: string | null; lines: QLine[] }
type Detail = Row & { projectId: string | null; quotationId: string | null; projectOwner: string | null; site: string | null; notes: string | null; company: string; items: PFile[]; quotation: Quote | null; catalog: Group[] }
type Opt = { id: string; label: string }

const money = (n: number | null | undefined) => (n == null ? '—' : n.toLocaleString('en-US') + ' د.ع')
const Q_AR: Record<string, string> = { draft: 'مسودة', pending: 'بانتظار الموافقة', issued: 'مُصدَر', accepted: 'مقبول', rejected: 'مرفوض', expired: 'منتهي', withdrawn: 'مسحوب' }

export default function PlanSets() {
  const s = useSession()
  const manage = s.can('plansets.manage')
  const [params, setParams] = useSearchParams()
  const open = params.get('open')
  const [archived, setArchived] = useState(false)
  const [q, setQ] = useState('')
  const [form, setForm] = useState<null | 'new'>(null)
  const d = useLoad(() => api<{ list: Row[]; catalog: Group[] }>('/plansets?archived=' + (archived ? '1' : '0') + '&q=' + encodeURIComponent(q)), [archived, q])
  if (open) return <PlanSet id={open} manage={manage} onClose={() => { setParams({}); d.reload() }} />
  return (
    <>
      <PageHead title="🗂️ سيت المخططات" sub="مخططات كل شغلة على أقسام الحزمة العشرة — والحزمة تنطبع بهوية الشركة ويا عرض السعر">
        {manage && <button className="btn primary" onClick={() => setForm('new')}>➕ سيت جديد</button>}
      </PageHead>
      <div className="card row" style={{ gap: 8, flexWrap: 'wrap', marginBottom: 12 }}>
        <input className="input" placeholder="🔍 بحث بالعنوان أو الرقم أو رقم المشروع" value={q} onChange={(e) => setQ(e.target.value)} style={{ flex: 1, minWidth: 220 }} />
        <label className="row" style={{ gap: 6 }}><input type="checkbox" checked={archived} onChange={(e) => setArchived(e.target.checked)} /> المؤرشفة</label>
      </div>
      <ErrorBox error={d.error} />
      {d.loading && !d.data ? <Loading /> : (d.data?.list.length ?? 0) === 0 ? (
        <Empty title="ماكو سيتات" reason={archived ? 'ماكو سيت مؤرشف' : manage ? 'افتح سيت لأول شغلة من «➕ سيت جديد»' : 'محد فتح سيت بعد'} icon="🗂️" />
      ) : (
        <div className="card" style={{ padding: 0, overflow: 'auto' }}>
          <table className="table">
            <thead><tr><th>الرقم</th><th>العنوان</th><th>المشروع</th><th>الزبون</th><th>عرض السعر</th><th>المخططات</th><th>فتحه</th><th>التاريخ</th></tr></thead>
            <tbody>
              {d.data!.list.map((r) => (
                <tr key={r.id} className="clickable" onClick={() => setParams({ open: r.id })}>
                  <td dir="ltr"><b>{r.code}</b></td>
                  <td>{r.title}</td>
                  <td>{r.projectCode ? <span dir="ltr">{r.projectCode}</span> : '—'}</td>
                  <td>{r.customer ?? '—'}</td>
                  <td>{r.quotationCode ? <span dir="ltr">{r.quotationCode}</span> : '—'}</td>
                  <td><Badge tone={r.files ? 'info' : ''}>{r.files} ملف · {r.groups}/10 قسم</Badge></td>
                  <td>👤 {r.createdBy}</td>
                  <td>{fmtDate(r.createdAt)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {form && <SetForm onClose={() => setForm(null)} onSaved={(id) => { setForm(null); setParams({ open: id }) }} />}
    </>
  )
}

function SetForm({ set, onClose, onSaved }: { set?: Detail; onClose: () => void; onSaved: (id: string) => void }) {
  const o = useLoad(() => api<{ projects: Opt[]; quotations: Opt[] }>('/plansets-options'), [])
  const [f, setF] = useState({ title: set?.title ?? '', projectId: set?.projectId ?? '', quotationId: set?.quotationId ?? '', site: set?.site ?? '', notes: set?.notes ?? '' })
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const save = async () => {
    setBusy(true); setErr('')
    try {
      if (set) { await put('/plansets/' + set.id, f); onSaved(set.id) }
      else { const r = await post<{ id: string }>('/plansets', f); onSaved(r.id) }
    } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  return (
    <Modal title={set ? 'تعديل السيت ' + set.code : '➕ سيت مخططات جديد'} onClose={onClose} footer={<><button className="btn primary" disabled={busy} onClick={save}>{busy ? 'دا يحفظ…' : 'حفظ'}</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <div className="stack">
        <Field label="العنوان"><input className="input" value={f.title} onChange={(e) => setF({ ...f, title: e.target.value })} placeholder="مثلاً: بيت أبو أحمد — المنصور" autoFocus /></Field>
        <Field label="المشروع (اختياري)" hint="المشاريع الشغّالة — وبين قوسين صاحب المشروع من الموظفين">
          <select className="input" value={f.projectId} onChange={(e) => setF({ ...f, projectId: e.target.value })}>
            <option value="">— بلا مشروع —</option>
            {o.data?.projects.map((p) => <option key={p.id} value={p.id}>{p.label}</option>)}
          </select>
        </Field>
        <Field label="عرض السعر (اختياري)" hint="يطلع بآخر الحزمة المطبوعة">
          <select className="input" value={f.quotationId} onChange={(e) => setF({ ...f, quotationId: e.target.value })}>
            <option value="">— بلا عرض —</option>
            {o.data?.quotations.map((p) => <option key={p.id} value={p.id}>{p.label}</option>)}
          </select>
        </Field>
        <Field label="موقع المشروع"><input className="input" value={f.site} onChange={(e) => setF({ ...f, site: e.target.value })} placeholder="بغداد — المنصور، شارع 14 رمضان" /></Field>
        <Field label="ملاحظات"><textarea className="input" rows={3} value={f.notes} onChange={(e) => setF({ ...f, notes: e.target.value })} /></Field>
        <ErrorBox error={err} />
      </div>
    </Modal>
  )
}

function PlanSet({ id, manage, onClose }: { id: string; manage: boolean; onClose: () => void }) {
  const d = useLoad(() => api<Detail>('/plansets/' + id), [id])
  const [edit, setEdit] = useState(false)
  const [up, setUp] = useState<Type | null>(null)
  const [view, setView] = useState<PFile | null>(null)
  const [print, setPrint] = useState(false)
  const set = d.data
  const byType = useMemo(() => {
    const m: Record<string, PFile[]> = {}
    for (const f of set?.items ?? []) (m[f.type] ||= []).push(f)
    return m
  }, [set])
  if (d.loading && !set) return <Loading />
  if (!set) return <ErrorBox error={d.error} />
  const live = !set.archivedAt
  const archive = async () => {
    const reason = await askInput('أرشفة السيت ' + set.code, 'السبب')
    if (!reason) return
    try { await post('/plansets/' + set.id + '/archive', { reason }); toast('انأرشف'); onClose() } catch (e) { toast(errMsg(e), true) }
  }
  const remove = async (f: PFile) => {
    const reason = await askInput('شيل «' + f.title + '»', 'السبب (يبقى بالسجل)')
    if (!reason) return
    try { await post('/plansets/files/' + f.id + '/remove', { reason }); setView(null); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <>
      <PageHead title={'🗂️ ' + set.title} sub={`${set.code} · فتحه ${set.createdBy} · ${fmtDate(set.createdAt)}${set.archivedAt ? ' · مؤرشف' : ''}`}>
        <button className="btn" onClick={onClose}>↩ القائمة</button>
        <button className="btn primary" onClick={() => setPrint(true)} disabled={set.items.length === 0 && !set.quotation}>🖨️ اطبع الحزمة</button>
        {manage && live && <button className="btn soft" onClick={() => setEdit(true)}>✏️ تعديل</button>}
        {manage && live && <button className="btn danger-soft" onClick={archive}>🗄️ أرشفة</button>}
      </PageHead>
      <div className="ed-sum">
        <div><span>المشروع</span><b style={{ fontSize: '1rem' }}>{set.projectCode ?? '—'}</b><span>{set.projectName ?? ''}{set.projectOwner ? ' · 👤 ' + set.projectOwner : ''}</span></div>
        <div><span>الزبون</span><b style={{ fontSize: '1rem' }}>{set.customer ?? '—'}</b><span>{set.site ?? ''}</span></div>
        <div><span>عرض السعر</span><b style={{ fontSize: '1rem' }}>{set.quotation?.code ?? '—'}</b><span>{set.quotation ? Q_AR[set.quotation.status] + ' · ' + money(set.quotation.total) + ' · 👤 ' + set.quotation.owner : 'اربطه من «تعديل»'}</span></div>
        <div><span>المخططات</span><b>{set.items.length}</b><span>{set.groups}/10 أقسام فيها شغل</span></div>
      </div>
      <div className="ps-groups">
        {set.catalog.map((g) => {
          const n = g.types.reduce((a, t) => a + (byType[t.code]?.length ?? 0), 0)
          return (
            <div key={g.no} className="ps-group">
              <h3><span>{g.icon} {g.no}. {g.name}</span><small dir="ltr">{n ? n + ' ✓' : g.en}</small></h3>
              {g.types.map((t) => (
                <div key={t.code} className="ps-type">
                  <span><span dir="ltr" className="hint">{t.code}</span> {t.name}</span>
                  <span className="files">
                    {(byType[t.code] ?? []).map((f) => <button key={f.id} className="ps-file" onClick={() => setView(f)} title={'رفعه ' + f.by}>{f.mime === 'application/pdf' ? '📄' : '🖼️'} {f.title === t.name ? f.name : f.title}</button>)}
                    {manage && live && <button className="btn ghost sm" onClick={() => setUp(t)} aria-label={'ارفع ' + t.name}>⬆️</button>}
                  </span>
                </div>
              ))}
            </div>
          )
        })}
      </div>
      {edit && <SetForm set={set} onClose={() => setEdit(false)} onSaved={() => { setEdit(false); d.reload() }} />}
      {up && <UploadForm set={set} type={up} onClose={() => setUp(null)} onDone={() => { setUp(null); d.reload() }} />}
      {view && <FileView f={view} canRemove={manage && live} onRemove={() => remove(view)} onClose={() => setView(null)} />}
      {print && <PrintPack set={set} onClose={() => setPrint(false)} />}
    </>
  )
}

function UploadForm({ set, type, onClose, onDone }: { set: Detail; type: Type; onClose: () => void; onDone: () => void }) {
  const file = useRef<HTMLInputElement>(null)
  const [title, setTitle] = useState('')
  const [scale, setScale] = useState('1:100')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const send = async () => {
    const f = file.current?.files?.[0]
    if (!f) { setErr('اختار ملف (صورة أو PDF)'); return }
    const fd = new FormData()
    fd.append('type', type.code); fd.append('title', title); fd.append('scale', scale); fd.append('file', f)
    setBusy(true); setErr('')
    try { await upload('/plansets/' + set.id + '/files', fd); toast('انرفع'); onDone() } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  return (
    <Modal title={'⬆️ ' + type.code + ' ' + type.name} onClose={onClose} footer={<><button className="btn primary" disabled={busy} onClick={send}>{busy ? 'دا يرفع…' : 'ارفع'}</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <div className="stack">
        <Field label="الملف" hint="صورة أو PDF لحد 20MB"><input ref={file} type="file" accept="image/jpeg,image/png,image/webp,application/pdf" className="input" /></Field>
        <Field label="العنوان (اختياري)"><input className="input" value={title} onChange={(e) => setTitle(e.target.value)} placeholder={type.name} /></Field>
        <Field label="المقياس"><input className="input" dir="ltr" value={scale} onChange={(e) => setScale(e.target.value)} /></Field>
        <ErrorBox error={err} />
      </div>
    </Modal>
  )
}

function useBlobUrl(fileId: string | null) {
  const [url, setUrl] = useState<string | null>(null)
  useEffect(() => {
    if (!fileId) return
    let u: string | null = null
    let alive = true
    apiBlob('/plansets/files/' + fileId).then((b) => { if (b && alive) { u = URL.createObjectURL(b); setUrl(u) } }).catch(() => undefined)
    return () => { alive = false; if (u) URL.revokeObjectURL(u) }
  }, [fileId])
  return url
}

function FileView({ f, canRemove, onRemove, onClose }: { f: PFile; canRemove: boolean; onRemove: () => void; onClose: () => void }) {
  const url = useBlobUrl(f.id)
  return (
    <Modal title={f.title} size="xl" onClose={onClose} footer={<>{url && <a className="btn primary" href={url} download={f.name}>⬇️ تنزيل</a>}{canRemove && <button className="btn danger-soft end" onClick={onRemove}>شيل بسبب</button>}</>}>
      <p className="hint">{f.name}{f.scale ? ' · المقياس ' + f.scale : ''} · رفعه 👤 {f.by} · {fmtDateTime(f.at)}</p>
      {!url ? <Loading /> : f.mime.startsWith('image/') ? <img src={url} alt={f.title} style={{ maxWidth: '100%', borderRadius: 8 }} /> : <Empty bare icon="📄" title="ملف PDF" reason="نزّله وافتحه — المتصفح ما يعرض PDF داخل النظام (سياسة الأمان)" />}
    </Modal>
  )
}

// الحزمة المطبوعة: غلاف ← فهرس ← مخطط بكل صفحة ← عرض السعر. «حفظ PDF» من طباعة المتصفح.
function PrintPack({ set, onClose }: { set: Detail; onClose: () => void }) {
  const imgs = set.items.filter((f) => f.mime.startsWith('image/'))
  const pdfs = set.items.filter((f) => !f.mime.startsWith('image/'))
  const name = (code: string) => set.catalog.flatMap((g) => g.types).find((t) => t.code === code)?.name ?? code
  const q = set.quotation
  return (
    <Modal title={'🖨️ حزمة ' + set.code} size="xl" onClose={onClose} footer={<button className="btn primary" onClick={() => window.print()}>🖨️ طباعة / حفظ PDF</button>}>
      <div className="print-area pack">
        <section style={{ minHeight: 420, display: 'flex', flexDirection: 'column', justifyContent: 'center', alignItems: 'center', textAlign: 'center', borderBottom: '3px solid #be123c', pageBreakAfter: 'always', padding: 24 }}>
          <div style={{ fontSize: 40, color: '#be123c' }}>◆</div>
          <h1 style={{ margin: '8px 0', fontSize: 28 }}>{set.company}</h1>
          <h2 style={{ margin: 0, fontWeight: 700 }}>حزمة المخططات — {set.title}</h2>
          <p style={{ marginTop: 14 }}>{set.customer ?? ''}{set.site ? ' · ' + set.site : ''}</p>
          <p dir="ltr" style={{ margin: 0 }}>{set.code}{set.projectCode ? ' · ' + set.projectCode : ''}{q ? ' · ' + q.code : ''}</p>
          <p className="hint">التاريخ {fmtDate(new Date().toISOString())}{set.projectOwner ? ' · مسؤول المشروع: ' + set.projectOwner : ''}</p>
        </section>
        <section style={{ pageBreakAfter: 'always', padding: '16px 0' }}>
          <h2>الفهرس</h2>
          <table className="table"><thead><tr><th>#</th><th>القسم</th><th>المخطط</th><th>المقياس</th><th>رفعه</th></tr></thead>
            <tbody>{set.items.map((f, i) => <tr key={f.id}><td>{i + 1}</td><td dir="ltr">{f.type}</td><td>{name(f.type)}{f.title !== name(f.type) ? ' — ' + f.title : ''}</td><td dir="ltr">{f.scale ?? '—'}</td><td>{f.by}</td></tr>)}</tbody>
          </table>
          {pdfs.length > 0 && <p className="hint">ملفات PDF ({pdfs.length}) ترفق ويا الحزمة كما هي: {pdfs.map((f) => f.name).join('، ')}</p>}
        </section>
        {imgs.map((f) => <PackImage key={f.id} f={f} label={f.type + ' ' + name(f.type)} company={set.company} code={set.code} />)}
        {q && (
          <section style={{ padding: '16px 0' }}>
            <h2>عرض السعر {q.code}{q.version ? ' — النسخة ' + q.version : ''}</h2>
            <p>الزبون: {q.customer} · الحالة: {Q_AR[q.status]} · أعدّه: {q.owner}</p>
            <table className="table"><thead><tr><th>البند</th><th>الكمية</th><th>السعر</th><th>المجموع</th></tr></thead>
              <tbody>{q.lines.map((l, i) => <tr key={i}><td>{l.desc}</td><td dir="ltr">{l.qty} {l.unit}</td><td>{money(l.price)}</td><td>{money(l.total)}</td></tr>)}</tbody>
            </table>
            <p style={{ textAlign: 'left' }}>المجموع {money(q.subtotal)} · الخصم {money(q.discount)} · الضريبة {money(q.tax)} · <b>الصافي {money(q.total)}</b></p>
            {q.terms && <p className="hint" style={{ whiteSpace: 'pre-wrap' }}>{q.terms}</p>}
          </section>
        )}
      </div>
    </Modal>
  )
}

function PackImage({ f, label, company, code }: { f: PFile; label: string; company: string; code: string }) {
  const url = useBlobUrl(f.id)
  return (
    <section style={{ pageBreakAfter: 'always', padding: '10px 0' }}>
      <div className="spread" style={{ borderBottom: '2px solid #be123c', paddingBottom: 6, marginBottom: 8 }}><b>{label}</b><span dir="ltr">{company} · {code}{f.scale ? ' · ' + f.scale : ''}</span></div>
      {url ? <img src={url} alt={label} style={{ width: '100%', maxHeight: 900, objectFit: 'contain' }} /> : <Loading />}
    </section>
  )
}
