import { useEffect, useMemo, useRef, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import { api, errMsg, post, put } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, Tabs, fmtDateTime, type Tone } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

// ═══ ⚡ تصميم الكهرباء — المحور الأول: «إعداد التصاميم والمخططات واختيار المنتجات» (طلب المالك 12-10) ═══
// ثمان فقرات بنفس ترتيب المالك. **كل شي إدخال يدوي**: المدخلات بإيد المصمم، وكل رقم محسوب إله خانة
// «يدوي» تغلب المحسوب (والمحسوب يبقى ظاهر جنبه). الحساب بالسيرفر (نفس الرقم بكل جهاز).
// 🤖 المساعد يقترح وما يقرر: كل اقتراح بسببه، و«طبّق» = رقمه ينكتب يدوي بإيدك، والاعتماد لرئيس التصميم.

type Val = { key: string; label: string; unit: string; calc: number; final: number; manual: boolean; fixed?: boolean }
type Check = { level: 'ok' | 'warn' | 'danger'; text: string }
type Item = { name: string; spec: string; qty: number; unit: string }
type Section = { key: string; title: string; vals: Val[]; checks: Check[]; items: Item[]; notes: string[]; extra?: Record<string, unknown> }
type Result = { sections: Section[]; summary: Val[] }
type Appliance = { name: string; watts: number; qty: number; dayHours: number; nightHours: number; surge: number }
type Run = { name: string; kind: string; current: number; length: number; voltage: number; maxDrop: number; material: string }
type Inputs = {
  loads: { items: Appliance[]; diversity: number; gridHours: number; generator: boolean; systemType: string; phases: number }
  pv: Record<string, number | boolean>
  cables: { runs: Run[]; pvLength: number; battLength: number; acLength: number }
  inverters: Record<string, number>
  ats: { levels: number; subBoards: number; feederLen: number; phases: number; sources: string[]; delaySec: number; spare: number }
  earthing: Record<string, number | string>
  battery: Record<string, number | string>
  board: Record<string, number>
}
type Sug = { id: string; section: string; code: string; level: 'info' | 'warn' | 'danger'; text: string; why: string; apply: Record<string, number> | null; source: string; decision: string; decidedBy: string | null; at: string }
type Row = { id: string; code: string; title: string; status: string; statusAr: string; designer: string; designerId: string; reviewer: string | null; projectCode: string | null; projectName: string | null; projectOwner: string | null; customer: string | null; plansetCode: string | null; updatedAt: string; archivedAt: string | null; reviewNote: string | null }
type Detail = Row & { inputs: Inputs; overrides: Record<string, number>; result: Result; suggestions: Sug[]; sectionKeys: { Key: string; Title: string; Icon: string }[]; mine: boolean; editable: boolean }
type Opt = { id: string; label: string }

const ST_TONE: Record<string, Tone | ''> = { draft: '', review: 'warn', approved: 'ok', returned: 'danger' }
const LV: Record<string, string> = { ok: '✅', warn: '⚠️', danger: '⛔', info: '💡' }
const n = (v: number) => (Math.round(v * 100) / 100).toLocaleString('en-US')

// حقول كل فقرة (غير جدول الأحمال وجدول الكابلات). الفراغ = الافتراضي.
type F = { k: string; label: string; unit?: string; opts?: [string | number, string][]; bool?: boolean; step?: number }
const FIELDS: Record<string, F[]> = {
  loads: [
    { k: 'diversity', label: 'معامل التزامن', unit: '0–1', step: 0.05 },
    { k: 'gridHours', label: 'ساعات الوطنية باليوم', unit: 'ساعة' },
    { k: 'generator', label: 'أكو مولدة', bool: true },
    { k: 'systemType', label: 'نوع المنظومة', opts: [['auto', 'تلقائي (من الأحمال)'], ['hybrid', 'هايبرد'], ['off_grid', 'منفصلة'], ['on_grid', 'على الشبكة']] },
    { k: 'phases', label: 'الفاز', opts: [[1, 'فاز واحد'], [3, 'ثلاث فاز']] },
  ],
  pv: [
    { k: 'panelW', label: 'قدرة اللوح', unit: 'W' }, { k: 'voc', label: 'Voc', unit: 'V', step: 0.1 }, { k: 'vmp', label: 'Vmp', unit: 'V', step: 0.1 },
    { k: 'isc', label: 'Isc', unit: 'A', step: 0.1 }, { k: 'imp', label: 'Imp', unit: 'A', step: 0.1 }, { k: 'coefVoc', label: 'معامل حرارة Voc', unit: '%/°C', step: 0.01 },
    { k: 'sunHours', label: 'ساعات الشمس الفعّالة', unit: 'ساعة', step: 0.1 }, { k: 'pr', label: 'نسبة الأداء (PR)', unit: '0–1', step: 0.01 },
    { k: 'tMin', label: 'أبرد صبح', unit: '°C' }, { k: 'tCellMax', label: 'حرارة الخلية بالصيف', unit: '°C' },
    { k: 'mpptMinV', label: 'بداية الـMPPT', unit: 'V' }, { k: 'mpptMaxV', label: 'نهاية الـMPPT', unit: 'V' }, { k: 'maxDcV', label: 'أقصى جهد DC', unit: 'V' },
    { k: 'maxIscMppt', label: 'أقصى Isc لكل MPPT', unit: 'A' }, { k: 'mpptCount', label: 'عدد الـMPPT للجهاز' },
  ],
  cables: [{ k: 'pvLength', label: 'طول كابل الألواح', unit: 'm' }, { k: 'battLength', label: 'طول كابل البطارية', unit: 'm' }, { k: 'acLength', label: 'طول خرج الإنفرتر', unit: 'm' }],
  inverters: [
    { k: 'unitKW', label: 'قدرة الجهاز', unit: 'kW', step: 0.1 }, { k: 'surgeFactor', label: 'ذروة الجهاز ÷ قدرته', unit: '×', step: 0.1 },
    { k: 'unitPhases', label: 'فاز الجهاز', opts: [[1, 'فاز واحد'], [3, 'ثلاث فاز']] }, { k: 'margin', label: 'الهامش', unit: '×', step: 0.05 },
    { k: 'maxParallel', label: 'أقصى توازي للموديل' }, { k: 'maxPvW', label: 'أقصى ألواح لكل جهاز', unit: 'W' },
  ],
  ats: [
    { k: 'levels', label: 'البورد', opts: [[1, 'مرحلة وحدة (رئيسي بس)'], [2, 'مرحلتين (رئيسي + فرعيات)']] },
    { k: 'phases', label: 'الفاز', opts: [[1, 'فاز واحد'], [3, 'ثلاث فاز']] },
    { k: 'subBoards', label: 'عدد البوردات الفرعية' }, { k: 'feederLen', label: 'طول تغذية الفرعي', unit: 'm' },
    { k: 'spare', label: 'احتياط الفراغات', unit: '0–1', step: 0.05 }, { k: 'delaySec', label: 'تأخير التحويل (ATS)', unit: 'ثانية' },
  ],
  earthing: [
    { k: 'system', label: 'نظام التأريض', opts: [['TT', 'TT'], ['TN-S', 'TN-S'], ['TN-C-S', 'TN-C-S']] }, { k: 'resistivity', label: 'مقاومة التربة', unit: 'Ω·m' },
    { k: 'rodLength', label: 'طول القضيب', unit: 'm', step: 0.1 }, { k: 'rodDiamMM', label: 'قطر القضيب', unit: 'mm' }, { k: 'spacing', label: 'المسافة بين القضبان', unit: 'm', step: 0.1 }, { k: 'targetOhm', label: 'الهدف', unit: 'Ω', step: 0.5 },
  ],
  battery: [
    { k: 'chemistry', label: 'النوع', opts: [['lifepo4', 'ليثيوم LiFePO4'], ['lead', 'رصاص (جل/AGM)']] }, { k: 'systemV', label: 'جهد المنظومة', unit: 'V', step: 0.1 },
    { k: 'unitV', label: 'جهد البطارية', unit: 'V', step: 0.1 }, { k: 'unitAh', label: 'سعة البطارية', unit: 'Ah' }, { k: 'dod', label: 'عمق التفريغ', unit: '0–1', step: 0.05 },
    { k: 'efficiency', label: 'الكفاءة', unit: '0–1', step: 0.01 }, { k: 'autonomy', label: 'أيام الاستقلال', step: 0.5 }, { k: 'unitMaxA', label: 'أقصى تفريغ للبطارية', unit: 'A' },
    { k: 'extraNightH', label: 'ساعات انقطاع نهاري على البطارية', unit: 'ساعة' },
  ],
  board: [{ k: 'moduleMaxFuse', label: 'أقصى فيوز توالي للوح', unit: 'A' }, { k: 'rcdmA', label: 'قاطع التسرب', unit: 'mA' }],
}
const SOURCES: [string, string][] = [['solar', 'المنظومة'], ['grid', 'الوطنية'], ['generator', 'المولدة']]

export default function ElecDesign() {
  const s = useSession()
  const reviewer = s.can('elecdesign.review')
  const worker = s.can('elecdesign.work')
  const [params, setParams] = useSearchParams()
  const open = params.get('open')
  const [tab, setTab] = useState<'mine' | 'all'>(worker ? 'mine' : 'all')
  const [archived, setArchived] = useState(false)
  const [creating, setCreating] = useState(false)
  const d = useLoad(() => api<{ list: Row[] }>((tab === 'all' ? '/elec/review' : '/elec/designs') + (archived ? '?archived=1' : '')), [tab, archived])
  if (open) return <Design id={open} viaReview={tab === 'all' || !worker} onClose={() => { setParams({}); d.reload() }} />
  const tabs = [...(worker ? [{ key: 'mine' as const, label: 'تصاميمي' }] : []), ...(reviewer ? [{ key: 'all' as const, label: 'كل التصاميم (الاعتماد)', count: d.data && tab === 'all' ? d.data.list.filter((r) => r.status === 'review').length : null }] : [])]
  return (
    <>
      <PageHead title="⚡ تصميم الكهرباء" sub="الأحمال ← الألواح ← الكابلات ← الإنفرترات ← بورد الكهرباء ← التأريض ← البطاريات ← بورد الحماية · كل رقم يدوي، والمساعد يقترح وما يقرر">
        {worker && <button className="btn primary" onClick={() => setCreating(true)}>➕ تصميم جديد</button>}
      </PageHead>
      <div className="row" style={{ gap: 12, flexWrap: 'wrap', marginBottom: 12 }}>
        {tabs.length > 1 && <Tabs value={tab} onChange={setTab} items={tabs} />}
        <label className="row" style={{ gap: 6 }}><input type="checkbox" checked={archived} onChange={(e) => setArchived(e.target.checked)} /> المؤرشفة</label>
      </div>
      <ErrorBox error={d.error} />
      {d.loading && !d.data ? <Loading /> : (d.data?.list.length ?? 0) === 0 ? (
        <Empty icon="⚡" title="ماكو تصاميم" reason={worker ? 'ابدي أول تصميم من «➕ تصميم جديد» — يجيك بافتراضيات تعدّلها' : 'محد أرسل تصميم بعد'} />
      ) : (
        <div className="table-wrap card" style={{ padding: 0 }}><table className="table">
          <thead><tr><th>الرقم</th><th>التصميم</th><th>المشروع</th><th>المصمم</th><th>الحالة</th><th>آخر تعديل</th></tr></thead>
          <tbody>{d.data!.list.map((r) => (
            <tr key={r.id} className="clickable" onClick={() => setParams({ open: r.id })}>
              <td dir="ltr"><b>{r.code}</b></td>
              <td>{r.title}{r.plansetCode && <div className="hint">🗂️ {r.plansetCode}</div>}</td>
              <td>{r.projectCode ? <><span dir="ltr">{r.projectCode}</span><div className="hint">{r.customer} · 👤 {r.projectOwner}</div></> : '—'}</td>
              <td>👤 {r.designer}</td>
              <td><Badge tone={ST_TONE[r.status]}>{r.statusAr}</Badge>{r.reviewer && <div className="hint">{r.reviewer}</div>}</td>
              <td>{fmtDateTime(r.updatedAt)}</td>
            </tr>
          ))}</tbody>
        </table></div>
      )}
      {creating && <NewDesign onClose={() => setCreating(false)} onDone={(id) => { setCreating(false); setTab('mine'); setParams({ open: id }) }} />}
    </>
  )
}

function NewDesign({ onClose, onDone }: { onClose: () => void; onDone: (id: string) => void }) {
  const o = useLoad(() => api<{ projects: Opt[]; plansets: Opt[] }>('/elec/options'), [])
  const [f, setF] = useState({ title: '', projectId: '', plansetId: '' })
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const save = async () => {
    setBusy(true); setErr('')
    try { onDone((await post<{ id: string }>('/elec/designs', f)).id) } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  return (
    <Modal title="➕ تصميم كهرباء جديد" onClose={onClose} footer={<><button className="btn primary" disabled={busy} onClick={save}>فتح التصميم</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <div className="stack">
        <Field label="العنوان"><input className="input" autoFocus value={f.title} onChange={(e) => setF({ ...f, title: e.target.value })} placeholder="مثلاً: منظومة بيت أبو علي — 10kW هايبرد" /></Field>
        <Field label="المشروع (اختياري)" hint="وبين قوسين صاحب المشروع من الموظفين">
          <select className="input" value={f.projectId} onChange={(e) => setF({ ...f, projectId: e.target.value })}><option value="">—</option>{o.data?.projects.map((p) => <option key={p.id} value={p.id}>{p.label}</option>)}</select>
        </Field>
        <Field label="سيت المخططات (اختياري)">
          <select className="input" value={f.plansetId} onChange={(e) => setF({ ...f, plansetId: e.target.value })}><option value="">—</option>{o.data?.plansets.map((p) => <option key={p.id} value={p.id}>{p.label}</option>)}</select>
        </Field>
        <ErrorBox error={err} />
      </div>
    </Modal>
  )
}

function worst(sec?: Section) {
  if (!sec) return 'ok'
  return sec.checks.some((c) => c.level === 'danger') ? 'danger' : sec.checks.some((c) => c.level === 'warn') ? 'warn' : 'ok'
}

function Design({ id, viaReview, onClose }: { id: string; viaReview: boolean; onClose: () => void }) {
  const s = useSession()
  const d = useLoad(() => api<Detail>((viaReview ? '/elec/review/' : '/elec/designs/') + id), [id, viaReview])
  const [inputs, setInputs] = useState<Inputs | null>(null)
  const [ov, setOv] = useState<Record<string, number>>({})
  const [res, setRes] = useState<Result | null>(null)
  const [sec, setSec] = useState('loads')
  const [dirty, setDirty] = useState(false)
  const [busy, setBusy] = useState(false)
  const [sugs, setSugs] = useState<Sug[]>([])
  const [print, setPrint] = useState(false)
  const loadedFor = useRef('')
  const x = d.data
  useEffect(() => {
    if (!x || loadedFor.current === x.id + x.updatedAt) return
    loadedFor.current = x.id + x.updatedAt
    setInputs(x.inputs); setOv(x.overrides ?? {}); setRes(x.result); setSugs(x.suggestions); setDirty(false)
  }, [x])
  // معاينة لحظية بالسيرفر وانت تكتب (بلا حفظ)
  useEffect(() => {
    if (!dirty || !inputs || !x?.editable) return
    const t = window.setTimeout(() => {
      post<Result>('/elec/preview', { inputs, overrides: ov }).then(setRes).catch((e) => toast(errMsg(e), true))
    }, 350)
    return () => window.clearTimeout(t)
  }, [inputs, ov, dirty, x?.editable])
  const section = res?.sections.find((q) => q.key === sec)
  if (d.loading && !x) return <Loading />
  if (!x || !inputs || !res) return <ErrorBox error={d.error ?? undefined} />
  const ed = x.editable
  const setIn = (part: keyof Inputs, k: string, v: unknown) => { setInputs({ ...inputs, [part]: { ...(inputs[part] as object), [k]: v } } as Inputs); setDirty(true) }
  const setManual = (key: string, v: string) => {
    const next = { ...ov }
    if (v.trim() === '') delete next[key]
    else { const num = Number(v); if (!Number.isFinite(num)) return; next[key] = num }
    setOv(next); setDirty(true)
  }
  const save = async () => {
    setBusy(true)
    try { const r = await put<Result>('/elec/designs/' + x.id, { inputs, overrides: ov }); setRes(r); setDirty(false); toast('انحفظ'); d.reload() } catch (e) { toast(errMsg(e), true) } finally { setBusy(false) }
  }
  const copilot = async () => {
    if (dirty) await save()
    setBusy(true)
    try { const r = await post<{ list: Sug[] }>('/elec/designs/' + x.id + '/copilot'); setSugs(r.list); toast(r.list.filter((q) => q.decision === 'pending').length + ' اقتراح من المساعد') } catch (e) { toast(errMsg(e), true) } finally { setBusy(false) }
  }
  const decide = async (g: Sug, decision: 'accepted' | 'ignored') => {
    try { await post('/elec/suggestions/' + g.id, { decision }); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  const submit = async () => {
    if (dirty) await save()
    try { await post('/elec/designs/' + x.id + '/submit'); toast('انرسل لرئيس التصميم'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  const review = async (decision: 'approve' | 'return') => {
    const dangers = res.sections.reduce((a, q) => a + q.checks.filter((c) => c.level === 'danger').length, 0)
    let note = ''
    if (decision === 'return' || dangers > 0) {
      const v = await askInput(decision === 'return' ? 'إرجاع للتعديل' : 'اعتماد ويا ' + dangers + ' فحص خطر', decision === 'return' ? 'شنو لازم يتعدل؟' : 'ليش تعتمده؟', 5)
      if (!v) return
      note = v
    }
    try { await post('/elec/review/' + x.id, { decision, note }); toast(decision === 'approve' ? 'انعتمد' : 'رجع للمصمم'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  const archive = async () => {
    const reason = await askInput('أرشفة ' + x.code, 'السبب')
    if (!reason) return
    try { await post((viaReview ? '/elec/review/' : '/elec/designs/') + x.id + '/archive', { reason }); onClose() } catch (e) { toast(errMsg(e), true) }
  }
  const canReview = viaReview && s.can('elecdesign.review') && !x.mine && !x.archivedAt
  const pending = sugs.filter((g) => g.decision === 'pending')
  return (
    <>
      <PageHead title={'⚡ ' + x.title} sub={`${x.code} · المصمم 👤 ${x.designer}${x.projectCode ? ' · ' + x.projectCode + ' — ' + (x.customer ?? '') + ' (👤 ' + x.projectOwner + ')' : ''}`}>
        <button className="btn" onClick={onClose}>↩ القائمة</button>
        <Badge tone={ST_TONE[x.status]}>{x.statusAr}</Badge>
        <button className="btn soft" onClick={() => setPrint(true)}>🖨️ تقرير التصميم</button>
        {ed && <button className="btn soft" disabled={busy} onClick={copilot}>🤖 اسأل المساعد</button>}
        {ed && <button className="btn" disabled={busy || !dirty} onClick={save}>💾 حفظ</button>}
        {ed && <button className="btn primary" disabled={busy} onClick={submit}>📤 إرسال للاعتماد</button>}
        {canReview && x.status === 'review' && <button className="btn success" onClick={() => review('approve')}>✓ اعتماد</button>}
        {canReview && (x.status === 'review' || x.status === 'approved') && <button className="btn danger-soft" onClick={() => review('return')}>↩️ إرجاع</button>}
        {((ed && x.mine) || (viaReview && s.can('elecdesign.review'))) && !x.archivedAt && <button className="btn ghost" onClick={archive}>🗄️</button>}
      </PageHead>
      {x.reviewNote && <div className={'ed-chk ' + (x.status === 'returned' ? 'danger' : 'ok')}>📝 ملاحظة {x.reviewer ?? 'المراجع'}: {x.reviewNote}</div>}
      {!ed && x.status !== 'approved' && <p className="hint">{x.mine ? 'التصميم ' + x.statusAr + ' — مقفول لحد قرار رئيس التصميم.' : 'عرض بس — التعديل للمصمم.'}</p>}
      <div className="ed-sum">
        {res.summary.map((v) => <div key={v.key}><span>{v.label}</span>{v.unit && <b>{n(v.final)} <small style={{ fontSize: '.75rem' }}>{v.unit}</small></b>}</div>)}
      </div>
      <div className="ed-steps" role="tablist" aria-label="فقرات التصميم">
        {x.sectionKeys.map((k, i) => {
          const w = worst(res.sections.find((q) => q.key === k.Key))
          return (
            <button key={k.Key} role="tab" aria-selected={sec === k.Key} className={'ed-step' + (sec === k.Key ? ' on' : '')} onClick={() => setSec(k.Key)}>
              <span className="ic" aria-hidden>{k.Icon}</span><span>{i + 1}. {k.Title}</span><i className={'dot ' + w} aria-label={w} />
            </button>
          )
        })}
      </div>
      <div className="ed-grid">
        <div className="stack">
          <div className="card stack">
            <h3 style={{ margin: 0 }}>✍️ المدخلات — {section?.title}</h3>
            {sec === 'loads' && <LoadsTable items={inputs.loads.items} ed={ed} onChange={(items) => setIn('loads', 'items', items)} />}
            {sec === 'cables' && <RunsTable runs={inputs.cables.runs ?? []} ed={ed} onChange={(runs) => setIn('cables', 'runs', runs)} />}
            {sec === 'ats' && (
              <Field label="مصادر الدخول بالأولوية" hint="مصدرين أو أكثر = تحويل تلقائي (ATS) بمدخل البورد · أول واحد = الأولوية">
                <div className="row" style={{ gap: 6, flexWrap: 'wrap' }}>
                  {SOURCES.map(([k, l]) => {
                    const on = inputs.ats.sources?.includes(k)
                    return <button key={k} type="button" disabled={!ed} className={'btn sm ' + (on ? 'primary' : '')} onClick={() => setIn('ats', 'sources', on ? inputs.ats.sources.filter((q) => q !== k) : [...(inputs.ats.sources ?? []), k])}>{on ? (inputs.ats.sources.indexOf(k) + 1) + '. ' : ''}{l}</button>
                  })}
                </div>
              </Field>
            )}
            <div className="ed-form">
              {(FIELDS[sec] ?? []).map((f) => {
                const part = inputs[sec as keyof Inputs] as Record<string, unknown>
                const v = part?.[f.k]
                if (f.bool) return <label key={f.k} className="row" style={{ gap: 6, alignSelf: 'end' }}><input type="checkbox" disabled={!ed} checked={!!v} onChange={(e) => setIn(sec as keyof Inputs, f.k, e.target.checked)} /> {f.label}</label>
                if (f.opts) return (
                  <Field key={f.k} label={f.label}>
                    <select className="input" disabled={!ed} value={String(v ?? '')} onChange={(e) => setIn(sec as keyof Inputs, f.k, typeof f.opts![0][0] === 'number' ? Number(e.target.value) : e.target.value)}>
                      {f.opts.map(([ov2, l]) => <option key={ov2} value={ov2}>{l}</option>)}
                    </select>
                  </Field>
                )
                return (
                  <Field key={f.k} label={f.label + (f.unit ? ' (' + f.unit + ')' : '')}>
                    <input className="input" type="number" dir="ltr" disabled={!ed} step={f.step ?? 1} value={v === undefined || v === null ? '' : String(v)} onChange={(e) => setIn(sec as keyof Inputs, f.k, e.target.value === '' ? 0 : Number(e.target.value))} />
                  </Field>
                )
              })}
            </div>
          </div>
          <CopilotPanel list={sugs.filter((g) => g.section === sec || sec === 'loads')} all={pending.length} ed={ed} onDecide={decide} onRun={copilot} busy={busy} />
        </div>
        {section && <SectionResult s={section} ov={ov} ed={ed} onManual={setManual} />}
      </div>
      {print && <Report x={x} res={res} onClose={() => setPrint(false)} />}
    </>
  )
}

function LoadsTable({ items, ed, onChange }: { items: Appliance[]; ed: boolean; onChange: (a: Appliance[]) => void }) {
  const set = (i: number, k: keyof Appliance, v: string) => onChange(items.map((a, j) => (j === i ? { ...a, [k]: k === 'name' ? v : Number(v) || 0 } : a)))
  const add = (a: Appliance) => onChange([...items, a])
  const presets: Appliance[] = [
    { name: 'سبلت 1.5 طن', watts: 1400, qty: 1, dayHours: 6, nightHours: 4, surge: 3 }, { name: 'سبلت 2 طن', watts: 1900, qty: 1, dayHours: 6, nightHours: 4, surge: 3 },
    { name: 'ثلاجة', watts: 200, qty: 1, dayHours: 12, nightHours: 12, surge: 3 }, { name: 'مجمدة', watts: 250, qty: 1, dayHours: 12, nightHours: 12, surge: 3 },
    { name: 'إنارة LED', watts: 15, qty: 10, dayHours: 0, nightHours: 6, surge: 1 }, { name: 'تلفزيون', watts: 120, qty: 1, dayHours: 4, nightHours: 4, surge: 1 },
    { name: 'ماطور ماء', watts: 750, qty: 1, dayHours: 0.5, nightHours: 0, surge: 3 }, { name: 'غسالة', watts: 500, qty: 1, dayHours: 1, nightHours: 0, surge: 2 },
    { name: 'سخان ماء', watts: 2000, qty: 1, dayHours: 1, nightHours: 0, surge: 1 }, { name: 'مبردة هواء', watts: 250, qty: 1, dayHours: 8, nightHours: 6, surge: 2 },
  ]
  return (
    <>
      <div className="table-wrap"><table className="table ed-loads">
        <thead><tr><th>الجهاز</th><th>واط</th><th>العدد</th><th>ساعات نهار</th><th>ساعات ليل</th><th>الإقلاع ×</th><th /></tr></thead>
        <tbody>
          {items.map((a, i) => (
            <tr key={i}>
              <td><input className="name" disabled={!ed} value={a.name} onChange={(e) => set(i, 'name', e.target.value)} /></td>
              {(['watts', 'qty', 'dayHours', 'nightHours', 'surge'] as const).map((k) => <td key={k}><input type="number" dir="ltr" disabled={!ed} value={a[k]} onChange={(e) => set(i, k, e.target.value)} /></td>)}
              <td>{ed && <button className="btn ghost sm" aria-label="شيل" onClick={() => onChange(items.filter((_, j) => j !== i))}>✕</button>}</td>
            </tr>
          ))}
          {items.length === 0 && <tr><td colSpan={7} className="hint">ماكو أجهزة — ضيف من تحت أو اكتب الحمل بإيدك بالنتيجة</td></tr>}
        </tbody>
      </table></div>
      {ed && (
        <div className="row" style={{ gap: 6, flexWrap: 'wrap' }}>
          <button className="btn sm primary" onClick={() => add({ name: '', watts: 0, qty: 1, dayHours: 0, nightHours: 0, surge: 1 })}>➕ جهاز</button>
          {presets.map((p) => <button key={p.name} className="btn sm soft" onClick={() => add(p)}>+ {p.name}</button>)}
        </div>
      )}
    </>
  )
}

function RunsTable({ runs, ed, onChange }: { runs: Run[]; ed: boolean; onChange: (r: Run[]) => void }) {
  const set = (i: number, k: keyof Run, v: string) => onChange(runs.map((a, j) => (j === i ? { ...a, [k]: ['name', 'kind', 'material'].includes(k) ? v : Number(v) || 0 } : a)))
  return (
    <>
      <p className="hint" style={{ margin: 0 }}>{runs.length === 0 ? 'الكابلات تتولد لحالها من الألواح والبطاريات والإنفرتر — أو ضيف كابلاتك بإيدك:' : 'كابلاتك اليدوية (تبدّل المولّدة):'}</p>
      {runs.length > 0 && <div className="table-wrap"><table className="table ed-loads">
        <thead><tr><th>الخط</th><th>النوع</th><th>التيار A</th><th>الطول m</th><th>الجهد V</th><th>الهبوط %</th><th>المادة</th><th /></tr></thead>
        <tbody>{runs.map((r, i) => (
          <tr key={i}>
            <td><input className="name" disabled={!ed} value={r.name} onChange={(e) => set(i, 'name', e.target.value)} /></td>
            <td><select className="input" disabled={!ed} value={r.kind} onChange={(e) => set(i, 'kind', e.target.value)}><option value="dc">DC</option><option value="ac1">AC فاز</option><option value="ac3">AC 3 فاز</option></select></td>
            {(['current', 'length', 'voltage', 'maxDrop'] as const).map((k) => <td key={k}><input type="number" dir="ltr" disabled={!ed} value={r[k]} onChange={(e) => set(i, k, e.target.value)} /></td>)}
            <td><select className="input" disabled={!ed} value={r.material} onChange={(e) => set(i, 'material', e.target.value)}><option value="cu">نحاس</option><option value="al">ألمنيوم</option></select></td>
            <td>{ed && <button className="btn ghost sm" aria-label="شيل" onClick={() => onChange(runs.filter((_, j) => j !== i))}>✕</button>}</td>
          </tr>
        ))}</tbody>
      </table></div>}
      {ed && <div className="row" style={{ gap: 6 }}><button className="btn sm primary" onClick={() => onChange([...runs, { name: 'خط جديد', kind: 'ac1', current: 20, length: 15, voltage: 230, maxDrop: 3, material: 'cu' }])}>➕ كابل</button>{runs.length > 0 && <button className="btn sm" onClick={() => onChange([])}>↺ رجّع المولّدة</button>}</div>}
    </>
  )
}

function SectionResult({ s, ov, ed, onManual }: { s: Section; ov: Record<string, number>; ed: boolean; onManual: (k: string, v: string) => void }) {
  const runs = (s.extra?.runs as (Run & { area: number; drop: number; amp: number; okDrop: boolean; okAmp: boolean })[] | undefined) ?? []
  const circuits = (s.extra?.circuits as { name: string; amps: number; mcb: number; area: number; phase: string; board: number; rcd: boolean }[] | undefined) ?? []
  const boards = (s.extra?.boards as { name: string; circuits: number; amps: number; feeder: number; area: number; dropPct: number; modules: number; ways: number }[] | undefined) ?? []
  return (
    <div className="stack">
      <div className="card">
        <h3 style={{ marginTop: 0 }}>📐 النتيجة</h3>
        <table className="ed-vals">
          <thead><tr><th style={{ textAlign: 'start' }}>البند</th><th>المحسوب</th><th>يدوي</th><th>المعتمد</th></tr></thead>
          <tbody>{s.vals.map((v) => (
            <tr key={v.key} className={v.manual ? 'manual' : ''}>
              <td>{v.label}</td>
              <td className="num">{n(v.calc)} {v.unit}</td>
              <td>{v.fixed ? <span className="hint">—</span> : <input type="number" aria-label={'يدوي: ' + v.label} disabled={!ed} value={ov[v.key] ?? ''} placeholder="—" onChange={(e) => onManual(v.key, e.target.value)} />}</td>
              <td className="num"><b>{n(v.final)}</b> {v.unit}{v.manual && ' ✍️'}</td>
            </tr>
          ))}</tbody>
        </table>
        {runs.length > 0 && (
          <div className="table-wrap" style={{ marginTop: 10 }}><table className="table">
            <thead><tr><th>الخط</th><th>التيار</th><th>المقطع</th><th>الهبوط</th><th>التحمّل</th></tr></thead>
            <tbody>{runs.map((r, i) => <tr key={i}><td>{r.name}</td><td dir="ltr">{n(r.current)} A</td><td dir="ltr"><b>{r.area} mm²</b></td><td dir="ltr">{r.okDrop ? '✅' : '⛔'} {r.drop}% / {r.maxDrop}%</td><td dir="ltr">{r.okAmp ? '✅' : '⛔'} {r.amp} A</td></tr>)}</tbody>
          </table></div>
        )}
        {circuits.length > 0 && (
          <div className="table-wrap" style={{ marginTop: 10 }}><table className="table">
            <thead><tr><th>الدائرة</th><th>البورد</th><th>الفاز</th><th>التيار</th><th>القاطع</th><th>السلك</th><th>تسرب</th></tr></thead>
            <tbody>{circuits.map((c, i) => <tr key={i}><td>{c.name}</td><td>{c.board === 0 ? 'الرئيسي' : 'فرعي ' + c.board}</td><td dir="ltr">{c.phase}</td><td dir="ltr">{n(c.amps)} A</td><td dir="ltr"><b>{c.mcb} A</b></td><td dir="ltr">{c.area} mm²</td><td>{c.rcd ? '30mA' : '—'}</td></tr>)}</tbody>
          </table></div>
        )}
        {boards.length > 0 && (
          <div className="table-wrap" style={{ marginTop: 10 }}><table className="table">
            <thead><tr><th>البورد</th><th>الدوائر</th><th>التيار</th><th>القاطع/التغذية</th><th>كابل التغذية</th><th>الفراغات</th></tr></thead>
            <tbody>{boards.map((b) => <tr key={b.name}><td><b>{b.name}</b></td><td>{b.circuits}</td><td dir="ltr">{n(b.amps)} A</td><td dir="ltr">{b.feeder} A</td><td dir="ltr">{b.area ? `${b.area} mm² · ${b.dropPct}%` : '—'}</td><td dir="ltr">{b.ways} ({n(b.modules)} مستعمل)</td></tr>)}</tbody>
          </table></div>
        )}
        {s.extra?.stages != null && <ul>{(s.extra.stages as string[]).map((t) => <li key={t}>{t}</li>)}</ul>}
        {s.notes.map((t) => <p key={t} className="hint" style={{ margin: '6px 0 0' }}>ℹ️ {t}</p>)}
      </div>
      <div className="card">
        <h3 style={{ marginTop: 0 }}>🔎 الفحوصات</h3>
        {s.checks.length === 0 ? <p className="hint">ماكو ملاحظات</p> : s.checks.map((c, i) => <div key={i} className={'ed-chk ' + c.level}>{LV[c.level]} {c.text}</div>)}
      </div>
      {s.items.length > 0 && (
        <div className="card">
          <h3 style={{ marginTop: 0 }}>📦 المواد (اختيار المنتجات)</h3>
          <div className="table-wrap"><table className="table"><thead><tr><th>المادة</th><th>المواصفة</th><th>الكمية</th></tr></thead>
            <tbody>{s.items.map((it, i) => <tr key={i}><td>{it.name}</td><td dir="ltr">{it.spec}</td><td>{n(it.qty)} {it.unit}</td></tr>)}</tbody>
          </table></div>
        </div>
      )}
    </div>
  )
}

function CopilotPanel({ list, all, ed, onDecide, onRun, busy }: { list: Sug[]; all: number; ed: boolean; onDecide: (g: Sug, d: 'accepted' | 'ignored') => void; onRun: () => void; busy: boolean }) {
  return (
    <div className="ed-ai">
      <div className="spread"><h3>🤖 المساعد (Co-pilot)</h3>{ed && <button className="btn sm" disabled={busy} onClick={onRun}>شغّل الفحص</button>}</div>
      <p className="hint" style={{ margin: 0 }}>يختصر الحسابات ويقترح بدائل تقلل الغلط — <b>يقترح وما يقرر</b>: «طبّق» يكتب رقمه يدوي بإيدك، والاعتماد لرئيس التصميم.{all > 0 ? ' · ' + all + ' اقتراح ينتظرك' : ''}</p>
      {list.length === 0 && <p className="hint">ماكو اقتراحات على هالفقرة — اضغط «شغّل الفحص» بعد ما تخلص المدخلات.</p>}
      {list.map((g) => (
        <div key={g.id} className={'ed-sug ' + g.level}>
          <div><b>{LV[g.level]} {g.text}</b> {g.source === 'ai' && <Badge tone="info">نموذج الذكاء</Badge>}</div>
          <div className="why">ليش: {g.why}{g.apply ? ' · يكتب: ' + Object.entries(g.apply).map(([k, v]) => k + ' = ' + v).join('، ') : ''}</div>
          {g.decision === 'pending' ? (ed && <div className="row" style={{ gap: 6 }}>
            {g.apply && <button className="btn sm success" onClick={() => onDecide(g, 'accepted')}>✓ طبّق</button>}
            <button className="btn sm" onClick={() => onDecide(g, 'ignored')}>تجاهل</button>
          </div>) : <Badge tone={g.decision === 'accepted' ? 'ok' : ''}>{g.decision === 'accepted' ? 'انطبق' : 'انتجاهل'} — {g.decidedBy}</Badge>}
        </div>
      ))}
    </div>
  )
}

function Report({ x, res, onClose }: { x: Detail; res: Result; onClose: () => void }) {
  const bom = useMemo(() => res.sections.flatMap((s) => s.items.map((it) => ({ ...it, sec: s.title }))), [res])
  return (
    <Modal title={'🖨️ تقرير التصميم ' + x.code} size="xl" onClose={onClose} footer={<button className="btn primary" onClick={() => window.print()}>🖨️ طباعة / حفظ PDF</button>}>
      <div className="print-area stack">
        <div className="spread" style={{ borderBottom: '3px solid #be123c', paddingBottom: 8 }}>
          <div><b style={{ fontSize: '1.3rem' }}>◆ تصميم الكهرباء — {x.title}</b><div className="hint">{x.code} · المصمم: {x.designer}{x.reviewer ? ' · المراجع: ' + x.reviewer : ''} · الحالة: {x.statusAr}</div></div>
          <span className="hint">{x.projectCode ? x.projectCode + ' · ' + (x.customer ?? '') : ''}<br />طُبع {fmtDateTime(new Date().toISOString())}</span>
        </div>
        {res.sections.map((s, i) => (
          <section key={s.key} style={{ pageBreakInside: 'avoid' }}>
            <h3 style={{ margin: '10px 0 4px' }}>{i + 1}. {s.title}</h3>
            <table className="table"><tbody>{s.vals.map((v) => <tr key={v.key}><td>{v.label}</td><td dir="ltr">{n(v.final)} {v.unit}{v.manual ? ' (يدوي — المحسوب ' + n(v.calc) + ')' : ''}</td></tr>)}</tbody></table>
            {s.checks.filter((c) => c.level !== 'ok').map((c, j) => <div key={j} className={'ed-chk ' + c.level}>{LV[c.level]} {c.text}</div>)}
          </section>
        ))}
        <h3>📦 قائمة المواد</h3>
        <table className="table"><thead><tr><th>الفقرة</th><th>المادة</th><th>المواصفة</th><th>الكمية</th></tr></thead>
          <tbody>{bom.map((it, i) => <tr key={i}><td>{it.sec}</td><td>{it.name}</td><td dir="ltr">{it.spec}</td><td>{n(it.qty)} {it.unit}</td></tr>)}</tbody></table>
        <div className="spread" style={{ marginTop: 40 }}>
          <div style={{ borderTop: '1px solid currentColor', paddingTop: 4, minWidth: 160, textAlign: 'center' }}>المصمم<br />{x.designer}</div>
          <div style={{ borderTop: '1px solid currentColor', paddingTop: 4, minWidth: 160, textAlign: 'center' }}>رئيس التصميم<br />{x.reviewer ?? ''}</div>
        </div>
      </div>
    </Modal>
  )
}
