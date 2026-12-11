import { useState } from 'react'
import { Badge, Empty, ErrorBox, Field, Loading, Modal } from '../kit'
import { api, askText, errMsg, fmtDate, fmtDateTime, post, put, toast, useLoad } from '../kitlib'
import { ChecklistSelect, ChecksModal, QualityPanel } from './Quality'
import { SEVERITY, SITE_HINT, SITE_KIND, SITE_ST, SUB_ST, type Detail, type SaleUnit, type SiteDetail, type SiteItem, type SiteKind } from './types'

// سجل الموقع (المرحلة هـ): الفحص، عدم المطابقة، النواقص، السلامة، والاستفسارات — بسجل واحد بأرقام بنوعها.
// القواعد كلها بالخادم (المرفوض يفتح NCR، الـNCR يسكّرها غيرك، النقص الحرج يمنع التسليم) — الواجهة تعرض وتسأل.

const KINDS = Object.keys(SITE_KIND) as SiteKind[]
const SEV_TONE: Record<string, 'danger' | 'warn' | 'info' | ''> = { critical: 'danger', high: 'warn', medium: 'info', low: '' }
const nul = (s: string) => (s.trim() ? s.trim() : null)

export function SiteSheet({ x }: { x: Detail }) {
  const d = useLoad(() => api<SiteDetail>('/pm/projects/' + x.project.id + '/site'), [x.project.id])
  const [kind, setKind] = useState<SiteKind | 'all'>('all')
  const [showClosed, setShowClosed] = useState(false)
  const [edit, setEdit] = useState<SiteItem | SiteKind | null>(null)
  const [closing, setClosing] = useState<SiteItem | null>(null)
  const [checking, setChecking] = useState<SiteItem | null>(null)
  const [stamp, setStamp] = useState(0)
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const s = d.data
  const reload = () => { d.reload(); setStamp((n) => n + 1) }
  const rows = s.items.filter((i) => (kind === 'all' || i.kind === kind) && (showClosed || i.status === 'open' || i.status === 'in_progress'))
  const start = async (i: SiteItem) => {
    try { await post('/pm/site/' + i.id + '/start', {}); toast('صار قيد المعالجة'); reload() } catch (e) { toast(errMsg(e), true) }
  }
  const cancel = async (i: SiteItem) => {
    const r = await askText('إلغاء ' + i.code + ' — السبب؟')
    if (!r) return
    try { await post('/pm/site/' + i.id + '/cancel', { reason: r }); toast('أُلغي'); reload() } catch (e) { toast(errMsg(e), true) }
  }

  return (
    <div className="stack">
      <div className="site-kinds">
        <button className={'site-kind' + (kind === 'all' ? ' on' : '')} onClick={() => setKind('all')}>
          <b>الكل</b><span className="num">{s.items.filter((i) => i.status === 'open' || i.status === 'in_progress').length} مفتوح</span>
        </button>
        {KINDS.map((k) => {
          const m = s.summary[k]
          return (
            <button key={k} className={'site-kind' + (kind === k ? ' on' : '')} onClick={() => setKind(k)} title={SITE_HINT[k]}>
              <b>{SITE_KIND[k]}</b>
              <span className="num">{m.open} مفتوح{m.overdue ? <em> · {m.overdue} متأخر</em> : null}</span>
              {m.critical > 0 && <i>{m.critical} عالي/حرج</i>}
            </button>
          )
        })}
      </div>

      <div className="spread">
        <label className="row" style={{ gap: 6 }}><input type="checkbox" checked={showClosed} onChange={(e) => setShowClosed(e.target.checked)} /> أظهر المسكّر والملغي</label>
        <div className="row" style={{ gap: 6 }}>
          {(kind === 'all' ? KINDS : [kind]).map((k) => <button key={k} className="btn sm primary" onClick={() => setEdit(k)}>＋ {SITE_KIND[k]}</button>)}
        </div>
      </div>
      {kind !== 'all' && <p className="hint" style={{ margin: 0 }}>{SITE_HINT[kind]}</p>}
      {(kind === 'inspection' || kind === 'ncr') && <QualityPanel projectId={x.project.id} stamp={stamp} />}

      {rows.length === 0 ? <Empty icon="🦺" title={showClosed ? 'لا توجد بنود' : 'لا توجد بنود مفتوحة'} reason="أي فحص أو مخالفة أو نقص أو ملاحظة سلامة أو سؤال من الموقع: سجّله هنا برقم ومسؤول وموعد، وما يتسكر إلا بنتيجته." /> : (
        <div className="card table-wrap" style={{ padding: 0 }}>
          <table className="table">
            <thead><tr><th>البند</th><th>النوع</th><th>الخطورة</th><th>المسؤول</th><th>الموعد</th><th>الحالة</th><th /></tr></thead>
            <tbody>{rows.map((i) => {
              const open = i.status === 'open' || i.status === 'in_progress'
              return (
                <tr key={i.id} style={{ opacity: open ? 1 : 0.7 }}>
                  <td>
                    <b>{i.code}</b> {i.title}
                    <div className="hint">
                      {[i.location, i.taskName && 'مرحلة: ' + i.taskName, i.unitCode && 'وحدة ' + i.unitCode, i.parentCode && 'من ' + i.parentCode].filter(Boolean).join(' · ')}
                    </div>
                    {i.description && <div className="hint" style={{ whiteSpace: 'pre-line' }}>{i.description}</div>}
                    {i.kind === 'inspection' && (i.checksTotal > 0 || open) && (
                      <button className="btn sm ghost" style={{ marginTop: 4 }} onClick={() => setChecking(i)}>
                        {i.checksTotal > 0 ? <>✅ بنود الفحص {i.checksDone}/{i.checksTotal}{i.checksFail > 0 && <span style={{ color: '#e0245e' }}> · {i.checksFail} غير مطابق</span>}</> : '✅ ربط قائمة فحص'}
                      </button>
                    )}
                    {!open && <div className="hint" style={{ color: '#67e8f9' }}>
                      {i.result === 'pass' ? '✓ مقبول' : i.result === 'fail' ? '✕ مرفوض' : ''} {i.answer && 'الجواب: ' + i.answer}
                      {i.action && 'الإجراء: ' + i.action}{i.rootCause && ' · السبب: ' + i.rootCause} {i.closeNote && (i.answer || i.action ? ' · ' : '') + i.closeNote}
                      {i.closedByName && <> — {i.closedByName} {i.closedAt && fmtDateTime(i.closedAt)}</>}
                    </div>}
                  </td>
                  <td>{SITE_KIND[i.kind]}{i.dlp && <div><Badge tone="danger">🛡 عيب ضمان</Badge></div>}</td>
                  <td><Badge tone={SEV_TONE[i.severity]}>{SEVERITY[i.severity]}</Badge></td>
                  <td>{i.responsible ?? '—'}{i.subName && <div className="hint">{i.subName}</div>}<div className="hint">فتحه {i.raisedByName}</div></td>
                  <td>{fmtDate(i.dueDate)}{open && i.lateDays > 0 && <div style={{ color: '#e0245e', fontSize: 12 }}>متأخر {i.lateDays} يوم</div>}</td>
                  <td><Badge tone={i.status === 'open' ? 'warn' : i.status === 'in_progress' ? 'info' : i.status === 'closed' ? 'ok' : ''}>{SITE_ST[i.status]}</Badge></td>
                  <td>{open && <div className="row" style={{ gap: 4 }}>
                    <button className="btn sm primary" onClick={() => setClosing(i)}>تسكير</button>
                    {i.status === 'open' && <button className="btn sm" onClick={() => start(i)}>بدأنا</button>}
                    <button className="btn sm ghost" onClick={() => setEdit(i)}>تعديل</button>
                    <button className="btn sm ghost" onClick={() => cancel(i)}>إلغاء</button>
                  </div>}</td>
                </tr>
              )
            })}</tbody>
          </table>
        </div>
      )}
      {edit && <ItemModal x={x} item={typeof edit === 'string' ? undefined : edit} kind={typeof edit === 'string' ? edit : edit.kind} onClose={() => setEdit(null)} onSaved={() => { setEdit(null); reload() }} />}
      {checking && <ChecksModal item={checking} onClose={() => setChecking(null)} onSaved={reload} />}
      {closing && <CloseModal item={closing} onClose={() => setClosing(null)} onSaved={() => { setClosing(null); reload() }} />}
    </div>
  )
}

function ItemModal({ x, item, kind, onClose, onSaved }: { x: Detail; item?: SiteItem; kind: SiteKind; onClose: () => void; onSaved: () => void }) {
  const units = useLoad(() => api<{ units: SaleUnit[] }>('/pm/projects/' + x.project.id + '/sales').then((r) => r.units), [x.project.id])
  const [f, setF] = useState({
    title: item?.title ?? '', description: item?.description ?? '', location: item?.location ?? '', taskId: item?.taskId ?? '', unitId: item?.unitId ?? '',
    subcontractId: item?.subcontractId ?? '', responsible: item?.responsible ?? '', severity: item?.severity ?? (kind === 'hse' ? 'high' : 'medium'), dueDate: item?.dueDate ?? '',
    checklistId: '',
  })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    setBusy(true); setErr(null)
    const body = { kind, title: f.title, description: nul(f.description), location: nul(f.location), taskId: nul(f.taskId), unitId: nul(f.unitId), subcontractId: nul(f.subcontractId),
      responsible: nul(f.responsible), severity: f.severity, dueDate: nul(f.dueDate), checklistId: !item && kind === 'inspection' ? nul(f.checklistId) : null }
    try {
      if (item) await put('/pm/site/' + item.id, body)
      else await post('/pm/projects/' + x.project.id + '/site', body)
      toast('حُفظ'); onSaved()
    } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  return (
    <Modal title={item ? item.code + ' — ' + SITE_KIND[kind] : SITE_KIND[kind] + ' جديد'} onClose={onClose}
      footer={<><button className="btn primary" disabled={busy} onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err ?? units.error} />
      <p className="hint">{SITE_HINT[kind]}</p>
      <div className="form">
        <Field label={kind === 'rfi' ? 'السؤال' : 'العنوان'} wide><input className="input" value={f.title} onChange={(e) => set('title', e.target.value)} /></Field>
        <Field label="التفاصيل" wide><textarea className="input" value={f.description} onChange={(e) => set('description', e.target.value)} /></Field>
        <Field label="المكان"><input className="input" value={f.location} onChange={(e) => set('location', e.target.value)} placeholder="الطابق، المحور، الغرفة…" /></Field>
        <Field label="الخطورة"><select className="input" value={f.severity} onChange={(e) => set('severity', e.target.value)}>{Object.entries(SEVERITY).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <Field label="المرحلة"><select className="input" value={f.taskId} onChange={(e) => set('taskId', e.target.value)}><option value="">—</option>{x.tasks.map((t) => <option key={t.id} value={t.id}>{t.code} {t.name}</option>)}</select></Field>
        <Field label="الوحدة"><select className="input" value={f.unitId} onChange={(e) => set('unitId', e.target.value)}><option value="">—</option>{(units.data ?? []).map((u) => <option key={u.id} value={u.id}>{u.code}</option>)}</select></Field>
        <Field label="مقاول الباطن المسؤول"><select className="input" value={f.subcontractId} onChange={(e) => set('subcontractId', e.target.value)}><option value="">—</option>{x.subcontracts.map((s) => <option key={s.id} value={s.id}>{s.code} {s.partyName} ({SUB_ST[s.status]})</option>)}</select></Field>
        <Field label="المسؤول"><input className="input" value={f.responsible} onChange={(e) => set('responsible', e.target.value)} placeholder="اسم أو جهة" /></Field>
        <Field label="الموعد"><input className="input" type="date" value={f.dueDate} onChange={(e) => set('dueDate', e.target.value)} /></Field>
        {!item && kind === 'inspection' && (
          <Field label="قائمة فحص الجودة" wide hint="تُنسخ بنودها لهذا الطلب، ولا يُقبل الطلب إلا بعد فحصها كلها">
            <ChecklistSelect value={f.checklistId} onChange={(v) => set('checklistId', v)} />
          </Field>
        )}
      </div>
    </Modal>
  )
}

function CloseModal({ item, onClose, onSaved }: { item: SiteItem; onClose: () => void; onSaved: () => void }) {
  const [f, setF] = useState({ result: '', rootCause: item.rootCause ?? '', action: '', answer: '', note: '' })
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    setBusy(true); setErr(null)
    try {
      const r = await post<{ ncrId: string }>('/pm/site/' + item.id + '/close', { result: nul(f.result), rootCause: nul(f.rootCause), action: nul(f.action), answer: nul(f.answer), note: nul(f.note) })
      toast(r.ncrId ? 'رُفض الفحص وفُتحت عدم مطابقة' : 'أُغلق'); onSaved()
    } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  const k = item.kind
  return (
    <Modal title={'تسكير ' + item.code} onClose={onClose}
      footer={<><button className="btn primary" disabled={busy} onClick={save}>تسكير</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <p><b>{item.title}</b></p>
      <div className="form">
        {k === 'inspection' && (
          <Field label="النتيجة" wide>
            <div className="row" style={{ gap: 8 }}>
              <button className={'btn' + (f.result === 'pass' ? ' primary' : '')} onClick={() => set('result', 'pass')}>✓ مقبول</button>
              <button className={'btn' + (f.result === 'fail' ? ' danger-soft' : '')} onClick={() => set('result', 'fail')}>✕ مرفوض</button>
            </div>
          </Field>
        )}
        {k === 'ncr' && <>
          <Field label="السبب الجذري" wide><textarea className="input" value={f.rootCause} onChange={(e) => set('rootCause', e.target.value)} /></Field>
          <Field label="الإجراء التصحيحي الذي نُفّذ" wide hint="يغلقها شخص غير الذي فتحها"><textarea className="input" value={f.action} onChange={(e) => set('action', e.target.value)} /></Field>
        </>}
        {k === 'rfi' && <Field label="الجواب" wide><textarea className="input" value={f.answer} onChange={(e) => set('answer', e.target.value)} /></Field>}
        {(k === 'punch' || k === 'hse' || k === 'inspection') && (
          <Field label={k === 'inspection' ? (f.result === 'fail' ? 'لماذا رُفض؟ (يُكتب في عدم المطابقة)' : 'ملاحظة') : 'ما الذي نُفّذ'} wide>
            <textarea className="input" value={f.note} onChange={(e) => set('note', e.target.value)} />
          </Field>
        )}
      </div>
    </Modal>
  )
}
