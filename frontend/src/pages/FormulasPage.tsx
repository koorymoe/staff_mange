import { useEffect, useMemo, useRef, useState } from 'react'
import { useSearchParams } from 'react-router-dom'
import Modal from '../ui/Modal'
import { askConfirm } from '../ui/dialogs'
import { notify } from '../ui/notify'
import { useSession } from '../session'
import { FormulaValue } from '../components/FormulaResultsCard'
import {
  formulasApi, TYPE_LABELS, SOURCE_LABELS, DIRECTION_LABELS,
  type Formula, type FormulaAlert, type FormulaCatalog, type FormulaDraft, type FormulaInput,
  type FormulaModule, type FormulaRecord, type FormulaSheet, type FormulaTest, type FormulaType, type FormulaVersion, type FormulaDirection,
} from '../formulas'

// ═══ 🧮 المعادلات (دازاي 12-13) ═══
// «كل جزء بالنظام اريد اخليله معادلات… تشمل اف وايلس وتشمل كلشي كانما برمجه… ادخال يدوي».
// كل قسم إله معادلاته: المالك يكتبها بالعربي ويجرّبها على سجلات حقيقية قبل الحفظ، أو يطلب من
// ماتركس يكتبها ويعتمدها هو. كل تعديل نسخة تنرجع، وماكو حذف (أرشفة).
// (دازاي 12-16) والمالك يمنح «كتابة المعادلات» و«اعتماد المعادلات» للشخص (حتى مدير النظام ينتظره):
// الكتابة وحدها = مسودة تنتظر الاعتماد، والاعتماد = يعتمد ويشغّل ويطفي ويؤرشف ويرجّع نسخة.

const inp = 'w-full rounded-lg border border-slate-300 px-3 py-2 text-sm outline-none focus:border-brand-500'
const btn = 'rounded-lg px-3 py-1.5 text-sm font-bold disabled:opacity-50'
const errMsg = (e: unknown, f: string) => (e instanceof Error ? e.message : f)
const fmtDate = (s: string) => new Date(s).toLocaleString('ar-IQ', { dateStyle: 'medium', timeStyle: 'short' })

// ─── محرر المعادلة: الخانات والدوال بضغطة، والتجربة الحية ───

function insertAt(el: HTMLTextAreaElement | null, text: string, value: string, set: (v: string) => void) {
  if (!el) { set(value + text); return }
  const s = el.selectionStart ?? value.length
  const e = el.selectionEnd ?? value.length
  const pad = s > 0 && !/\s|\(/.test(value[s - 1]) ? ' ' : ''
  const next = value.slice(0, s) + pad + text + value.slice(e)
  set(next)
  requestAnimationFrame(() => { el.focus(); const p = s + pad.length + text.length; el.setSelectionRange(p, p) })
}

function TestPanel({ module, expression, resultType, recordId }: { module: string; expression: string; resultType: FormulaType; recordId: string }) {
  const [res, setRes] = useState<{ key: string; test: FormulaTest | null; err: string | null } | null>(null)
  const key = `${module}|${resultType}|${recordId}|${expression}`
  useEffect(() => {
    if (!expression.trim()) return
    let alive = true
    const t = setTimeout(() => {
      formulasApi.test(module, expression, resultType, recordId)
        .then((test) => { if (alive) setRes({ key, test, err: null }) })
        .catch((e) => { if (alive) setRes({ key, test: null, err: errMsg(e, 'تعذرت التجربة') }) })
    }, 450)
    return () => { alive = false; clearTimeout(t) }
  }, [module, expression, resultType, recordId, key])
  if (!expression.trim()) return <p className="text-xs text-slate-500">اكتب المعادلة وستظهر التجربة هنا تلقائياً.</p>
  const stale = !res || res.key !== key
  if (!res) return <p className="text-xs text-slate-500">⏳ يجرّب…</p>
  if (res.err) return <p className="rounded-lg bg-red-50 p-2 text-sm text-red-700">{res.err}</p>
  const t = res.test!
  return (
    <div className={`space-y-2 ${stale ? 'opacity-60' : ''}`}>
      {t.error ? (
        <div className="rounded-lg border border-red-200 bg-red-50 p-2 text-sm text-red-800">
          ❌ {t.error.line > 0 && <b>سطر {t.error.line}، حرف {t.error.col}: </b>}{t.error.msg}
        </div>
      ) : (
        <>
          <p className={`text-xs font-bold ${t.ok ? 'text-emerald-700' : 'text-amber-700'}`}>
            {t.ok ? '✅ المعادلة صحيحة — هذه نتيجتها على سجلات حقيقية:' : '⚠️ المعادلة مكتوبة بشكل صحيح، لكن في بعض السجلات مشكلة:'}
          </p>
          {t.records.length === 0 && <p className="text-xs text-slate-500">لا توجد سجلات في هذا القسم بعد لتجربتها.</p>}
          <div className="max-h-64 overflow-auto rounded-lg border border-slate-200">
            <table className="w-full text-xs">
              <thead className="sticky top-0 bg-slate-100 text-slate-600">
                <tr><th className="p-1.5 text-start">السجل</th><th className="p-1.5 text-start">الخانات</th><th className="p-1.5 text-start">النتيجة</th></tr>
              </thead>
              <tbody>
                {t.records.map((r) => (
                  <tr key={r.id} className="border-t border-slate-100 align-top">
                    <td className="p-1.5 font-medium">{r.title}</td>
                    <td className="p-1.5 text-slate-500">{Object.entries(r.inputs).map(([k, v]) => <span key={k} className="me-2 inline-block">{k}: <b className="text-slate-700">{v}</b></span>)}</td>
                    <td className="p-1.5"><FormulaValue r={r} /></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
    </div>
  )
}

function RecordPicker({ module, value, onChange }: { module: string; value: string; onChange: (id: string) => void }) {
  const [q, setQ] = useState('')
  const [list, setList] = useState<FormulaRecord[]>([])
  useEffect(() => {
    let alive = true
    const t = setTimeout(() => {
      formulasApi.records(module, q).then((r) => { if (alive) setList(r) }).catch(() => {})
    }, 300)
    return () => { alive = false; clearTimeout(t) }
  }, [module, q])
  return (
    <div className="flex flex-wrap items-center gap-2 text-xs">
      <span className="text-slate-600">جرّب على:</span>
      <select className="rounded-lg border border-slate-300 px-2 py-1" value={value} onChange={(e) => onChange(e.target.value)}>
        <option value="">أول السجلات</option>
        {list.map((r) => <option key={r.id} value={r.id}>{r.title}</option>)}
      </select>
      <input className="w-40 rounded-lg border border-slate-300 px-2 py-1" placeholder="🔍 ابحث عن سجل" value={q} onChange={(e) => setQ(e.target.value)} />
    </div>
  )
}

const KEYWORDS: { t: string; label: string }[] = [
  { t: 'اذا  فـ  والا ', label: 'اذا … فـ … والا' },
  { t: 'و ', label: 'و' }, { t: 'او ', label: 'او' }, { t: 'ليس ', label: 'ليس' },
  { t: 'ليكن  = ', label: 'ليكن (متغير)' }, { t: '"أحمر"', label: '"أحمر"' }, { t: '"أصفر"', label: '"أصفر"' }, { t: '"أخضر"', label: '"أخضر"' },
  { t: 'اليوم', label: 'اليوم' }, { t: '%', label: '٪' },
]

function FormulaEditor({ catalog, module, initial, title, onClose, onSave }: {
  catalog: FormulaCatalog; module: FormulaModule; initial: FormulaInput; title: string
  onClose: () => void; onSave: (f: FormulaInput) => Promise<void>
}) {
  const [f, setF] = useState<FormulaInput>(initial)
  const [recordId, setRecordId] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const [help, setHelp] = useState(false)
  const ref = useRef<HTMLTextAreaElement>(null)
  const set = <K extends keyof FormulaInput>(k: K, v: FormulaInput[K]) => setF((p) => ({ ...p, [k]: v }))
  const setExpr = (v: string) => set('expression', v)
  const save = async () => {
    setBusy(true); setErr(null)
    const numeric = f.resultType === 'percent' || f.resultType === 'number' || f.resultType === 'money'
    try { await onSave({ ...f, notify: f.resultType === 'yesno' && f.notify, direction: numeric ? (f.direction ?? '') : '' }) } catch (e) { setErr(errMsg(e, 'تعذر الحفظ')) } finally { setBusy(false) }
  }
  return (
    <Modal title={title} onClose={onClose} busy={busy} size="xl"
      footer={<button disabled={busy || !f.name.trim() || !f.expression.trim()} onClick={save} className={`${btn} bg-brand-600 text-white`}>حفظ</button>}>
      <div className="grid gap-4 text-sm lg:grid-cols-[1fr_17rem]" dir="rtl">
        <div className="space-y-3">
          <div className="grid gap-2 sm:grid-cols-[1fr_11rem]">
            <label className="block">اسم المعادلة<input className={inp} value={f.name} onChange={(e) => set('name', e.target.value)} placeholder="مثال: لون صحة المشروع" /></label>
            <label className="block">نوع النتيجة
              <select className={inp} value={f.resultType} onChange={(e) => set('resultType', e.target.value as FormulaType)}>
                {catalog.resultTypes.map((t) => <option key={t.key} value={t.key}>{t.label}</option>)}
              </select>
            </label>
          </div>
          <label className="block">ماذا تحسب؟ (وصف اختياري)<input className={inp} value={f.description} onChange={(e) => set('description', e.target.value)} /></label>
          <div>
            <div className="mb-1 flex items-center justify-between">
              <span>المعادلة</span>
              <button type="button" onClick={() => setHelp((h) => !h)} className="text-xs text-brand-700 underline">{help ? 'سدّ الشرح' : '❓ كيف أكتب؟'}</button>
            </div>
            {help && <pre className="mb-2 max-h-56 font-sans overflow-auto whitespace-pre-wrap rounded-lg bg-sky-50 p-2 text-xs leading-6 text-sky-950">{catalog.guide}</pre>}
            <div className="mb-1 flex flex-wrap gap-1">
              {KEYWORDS.map((k) => (
                <button key={k.label} type="button" onClick={() => insertAt(ref.current, k.t, f.expression, setExpr)}
                  className="rounded-md bg-slate-100 px-2 py-0.5 text-xs text-slate-700 hover:bg-slate-200">{k.label}</button>
              ))}
            </div>
            <textarea ref={ref} dir="rtl" rows={6} spellCheck={false} className={`${inp} leading-7`} value={f.expression}
              onChange={(e) => setExpr(e.target.value)} placeholder={'مثال:\nاذا الانجاز < المخطط - 10 فـ "أحمر"\nوالا اذا الانجاز < المخطط فـ "أصفر"\nوالا "أخضر"'} />
          </div>
          {(f.resultType === 'percent' || f.resultType === 'number' || f.resultType === 'money') && (
            <label className="block">أيهما أفضل؟ (لـ«📏 مقاس الوحدات»)
              <select className={inp} value={f.direction ?? ''} onChange={(e) => set('direction', e.target.value as FormulaDirection | '')}>
                <option value="">— بلا اتجاه</option>
                <option value="up">{DIRECTION_LABELS.up}</option>
                <option value="down">{DIRECTION_LABELS.down}</option>
              </select>
              {f.resultType === 'percent' && !f.direction && <span className="mt-1 block text-xs text-slate-500">النسبة بلا اتجاه لا تدخل في النسبة العامة للوحدة.</span>}
            </label>
          )}
          {f.resultType === 'yesno' && (
            <label className="flex items-center gap-2 rounded-lg bg-amber-50 p-2 text-amber-900">
              <input type="checkbox" checked={f.notify} onChange={(e) => set('notify', e.target.checked)} />
              🔔 نبّهني (المالك والمدير) لما تصير النتيجة «صح» لأي سجل
            </label>
          )}
          {initial.name && <label className="block">ملاحظة التعديل (اختيارية)<input className={inp} value={f.note ?? ''} onChange={(e) => set('note', e.target.value)} placeholder="ماذا غيّرت ولماذا" /></label>}
          <div className="space-y-2 rounded-xl border border-slate-200 bg-slate-50 p-3">
            <div className="flex items-center justify-between"><b>🧪 التجربة</b><RecordPicker module={module.key} value={recordId} onChange={setRecordId} /></div>
            <TestPanel module={module.key} expression={f.expression} resultType={f.resultType} recordId={recordId} />
          </div>
          {err && <p className="rounded-lg bg-red-50 px-3 py-2 text-red-700">{err}</p>}
        </div>
        <aside className="space-y-3">
          <div>
            <h4 className="mb-1 font-bold">خانات «{module.label}»</h4>
            <p className="mb-1 text-xs text-slate-500">اضغط على الخانة لإضافتها إلى المعادلة</p>
            <ul className="max-h-72 space-y-1 overflow-auto">
              {module.fields.map((x) => (
                <li key={x.name}>
                  <button type="button" onClick={() => insertAt(ref.current, x.name, f.expression, setExpr)} title={x.desc}
                    className="w-full rounded-lg border border-slate-200 bg-white px-2 py-1 text-start hover:border-brand-400">
                    <span className="text-xs font-bold text-slate-800">{x.name}</span>
                    <span className="ms-1 text-[10px] text-slate-400">{TYPE_LABELS[x.type]}</span>
                    {x.desc && <span className="block text-[11px] leading-4 text-slate-500">{x.desc}</span>}
                  </button>
                </li>
              ))}
            </ul>
          </div>
          <div>
            <h4 className="mb-1 font-bold">الدوال</h4>
            <ul className="max-h-56 space-y-1 overflow-auto">
              {catalog.funcs.map((x) => (
                <li key={x.name}>
                  <button type="button" onClick={() => insertAt(ref.current, `${x.name}()`, f.expression, setExpr)} title={x.example}
                    className="w-full rounded-lg bg-white px-2 py-1 text-start text-xs hover:bg-slate-100">
                    <b>{x.name}</b> <span className="text-slate-500">— {x.desc}</span>
                  </button>
                </li>
              ))}
            </ul>
          </div>
        </aside>
      </div>
    </Modal>
  )
}

// ─── النسخ ───

function VersionsModal({ formula, canEdit, onClose, onRestored }: { formula: Formula; canEdit: boolean; onClose: () => void; onRestored: () => void }) {
  const [vs, setVs] = useState<FormulaVersion[] | null>(null)
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    let alive = true
    formulasApi.get(formula.id).then((r) => { if (alive) setVs(r.versions) }).catch((e) => notify(errMsg(e, 'تعذر الجلب'), 'error'))
    return () => { alive = false }
  }, [formula.id])
  const restore = async (v: number) => {
    if (!(await askConfirm(`ترجع المعادلة للنسخة ${v}؟ (تُحفظ كنسخة جديدة ويبقى السجل السابق)`))) return
    setBusy(true)
    try { await formulasApi.restore(formula.id, v); notify('رجعت للنسخة ' + v, 'success'); onRestored() } catch (e) { notify(errMsg(e, 'تعذر الرجوع'), 'error') } finally { setBusy(false) }
  }
  return (
    <Modal title={`📜 نسخ «${formula.name}»`} onClose={onClose} size="lg" busy={busy}>
      <ul className="space-y-2 text-sm" dir="rtl">
        {!vs && <li className="text-slate-500">⏳</li>}
        {vs?.map((v) => (
          <li key={v.id} className="rounded-lg border border-slate-200 p-2">
            <div className="flex flex-wrap items-center gap-2 text-xs text-slate-500">
              <b className="text-slate-800">نسخة {v.version}</b>
              <span>{SOURCE_LABELS[v.source]}</span>
              {v.byName && <span>· {v.byName}</span>}
              <span>· {fmtDate(v.createdAt)}</span>
              <span>· {TYPE_LABELS[v.resultType]}</span>
              {canEdit && v.version !== formula.version && (
                <button disabled={busy} onClick={() => restore(v.version)} className="ms-auto text-brand-700 underline">↩️ رجّعها</button>
              )}
              {v.version === formula.version && <span className="ms-auto rounded bg-emerald-100 px-1.5 text-emerald-800">الحالية</span>}
            </div>
            {v.name !== formula.name && <div className="text-xs">الاسم: {v.name}</div>}
            <pre dir="rtl" className="mt-1 whitespace-pre-wrap rounded bg-slate-50 p-2 font-sans text-xs">{v.expression}</pre>
            {v.note && <p className="mt-1 text-xs text-slate-600">📝 {v.note}</p>}
          </li>
        ))}
      </ul>
    </Modal>
  )
}

// ─── ماتركس ───

function DraftView({ draft, module, catalog, canEdit, onClose, onDone }: {
  draft: FormulaDraft; module: FormulaModule | undefined; catalog: FormulaCatalog; canEdit: boolean; onClose: () => void; onDone: () => void
}) {
  const [editing, setEditing] = useState(false)
  const [busy, setBusy] = useState(false)
  const open = draft.status === 'proposed'
  const fromRegister = draft.request.startsWith('📑')
  const manual = draft.request.startsWith('✍️')
  const manualNote = draft.request.replace(/^✍️ كتابة يدوية( — )?/, '')
  const apply = async (f?: FormulaInput) => {
    setBusy(true)
    try {
      await formulasApi.applyDraft(draft.id, f ?? {})
      notify('✅ اعتمدت المعادلة — دخلت الشغل', 'success'); onDone()
    } catch (e) { if (f) throw e; notify(errMsg(e, 'تعذر الاعتماد'), 'error') } finally { setBusy(false) }
  }
  const reject = async () => {
    setBusy(true)
    try { await formulasApi.rejectDraft(draft.id); notify('رُفضت المسودة', 'success'); onDone() } catch (e) { notify(errMsg(e, 'تعذر'), 'error') } finally { setBusy(false) }
  }
  if (editing && module && draft.expression) {
    const desc = (draft.description ?? '').replace(/^🔔\s*/, '')
    return <FormulaEditor catalog={catalog} module={module} title={fromRegister || manual ? '📑 عدّل المسودة واعتمدها' : '🤖 عدّل مسودة ماتركس واعتمدها'} onClose={() => setEditing(false)}
      initial={{ name: draft.name ?? '', description: desc, expression: draft.expression, resultType: draft.resultType ?? 'number', direction: draft.direction ?? '', notify: (draft.description ?? '').startsWith('🔔') }}
      onSave={(f) => apply(f)} />
  }
  return (
    <Modal title={fromRegister ? '📑 مسودة من السجل الموحد' : manual ? '✍️ مسودة مكتوبة يدوياً' : '🤖 مسودة ماتركس'} onClose={onClose} size="lg" busy={busy}
      footer={open && canEdit ? (
        <div className="flex flex-wrap gap-2">
          <button disabled={busy} onClick={() => apply()} className={`${btn} bg-emerald-600 text-white`}>✅ اعتمد</button>
          <button disabled={busy} onClick={() => setEditing(true)} className={`${btn} bg-slate-200 text-slate-800`}>✏️ عدّل قبل الاعتماد</button>
          <button disabled={busy} onClick={reject} className={`${btn} bg-red-50 text-red-700`}>ارفض</button>
        </div>
      ) : undefined}>
      <div className="space-y-3 text-sm" dir="rtl">
        {draft.byName && <p className="text-xs text-slate-500">✍️ كتبها: <b className="text-slate-700">{draft.byName}</b> · {fmtDate(draft.createdAt)}</p>}
        {manual
          ? manualNote && <p className="rounded-lg bg-slate-100 p-2"><b>ملاحظة الكاتب:</b> {manualNote}</p>
          : <p className="rounded-lg bg-slate-100 p-2"><b>{fromRegister ? 'من ملفك:' : 'الطلب:'}</b> {fromRegister ? draft.request.replace(/^📑 السجل الموحد — /, '') : draft.request}</p>}
        {draft.reply && <p className="whitespace-pre-wrap rounded-lg bg-violet-50 p-2 text-violet-950"><b>{fromRegister ? 'الصياغة:' : 'ماتركس:'}</b> {draft.reply}</p>}
        {draft.expression && (
          <>
            <div className="flex flex-wrap gap-2 text-xs">
              <b className="text-base">{draft.name}</b>
              {draft.resultType && <span className="rounded bg-slate-100 px-1.5 py-0.5">{TYPE_LABELS[draft.resultType]}</span>}
              {draft.direction && <span className="rounded bg-slate-100 px-1.5 py-0.5">{DIRECTION_LABELS[draft.direction]}</span>}
              {draft.formulaId && <span className="rounded bg-amber-100 px-1.5 py-0.5 text-amber-800">تعديل معادلة موجودة</span>}
              {(draft.description ?? '').startsWith('🔔') && <span className="rounded bg-amber-100 px-1.5 py-0.5 text-amber-800">🔔 تنبيه</span>}
            </div>
            <pre dir="rtl" className="whitespace-pre-wrap rounded-lg bg-slate-900 p-3 font-sans text-sm text-emerald-200">{draft.expression}</pre>
          </>
        )}
        {draft.test && (
          <div className="space-y-1">
            <b>🧪 التجربة على سجلات حقيقية</b>
            <ul className="space-y-1 text-xs">
              {draft.test.records.map((r) => (
                <li key={r.id} className="flex justify-between gap-2 rounded bg-white px-2 py-1 shadow-sm"><span>{r.title}</span><FormulaValue r={r} /></li>
              ))}
              {draft.test.records.length === 0 && <li className="text-slate-500">لا توجد سجلات في القسم بعد.</li>}
            </ul>
          </div>
        )}
        {!open && <p className="text-xs text-slate-500">الحالة: {({ applied: '✅ معتمدة', rejected: '❌ مرفوضة', failed: '⚠️ لم تُكتب', proposed: '' })[draft.status]}</p>}
        {open && !canEdit && <p className="rounded-lg bg-amber-50 px-3 py-1.5 text-xs text-amber-900">⏳ بانتظار الاعتماد — يعتمدها المالك أو من منحه «اعتماد المعادلات».</p>}
      </div>
    </Modal>
  )
}

function AskMatrix({ module, formula, canApprove, onClose, onDraft }: { module: FormulaModule; formula?: Formula; canApprove: boolean; onClose: () => void; onDraft: (d: FormulaDraft) => void }) {
  const [text, setText] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const send = async () => {
    setBusy(true); setErr(null)
    try { onDraft(await formulasApi.askMatrix(module.key, text, formula?.id)) } catch (e) { setErr(errMsg(e, 'تعذر')) } finally { setBusy(false) }
  }
  return (
    <Modal title={formula ? `🤖 ماتركس يعدّل «${formula.name}»` : `🤖 اطلب من ماتركس معادلة لـ«${module.label}»`} onClose={onClose} busy={busy}
      footer={<button disabled={busy || text.trim().length < 3} onClick={send} className={`${btn} bg-violet-600 text-white`}>{busy ? '⏳ ماتركس يكتب ويجرّب…' : 'أرسل'}</button>}>
      <div className="space-y-2 text-sm" dir="rtl">
        <p className="text-slate-600">اشرح بكلماتك ما تريد. يكتب ماتركس المعادلة ويجربها على سجلات حقيقية، ولا تدخل العمل إلا {canApprove ? 'بعد أن تعتمدها أنت' : 'بعد اعتمادها من المالك أو ممن يملك صلاحية الاعتماد'}.</p>
        <textarea className={inp} rows={4} value={text} onChange={(e) => setText(e.target.value)} autoFocus
          placeholder={formula ? 'مثال: اجعل الأصفر من ٥ وليس من ١٠' : 'مثال: أريد أن يصبح المشروع أحمر إذا تأخر عن الجدول أكثر من ١٠٪، وأصفر إذا تأخر قليلاً'} />
        {err && <p className="rounded-lg bg-red-50 px-3 py-2 text-red-700">{err}</p>}
      </div>
    </Modal>
  )
}

// ─── جدول النتائج ───

function SheetView({ module }: { module: FormulaModule }) {
  const [q, setQ] = useState('')
  const [sheet, setSheet] = useState<FormulaSheet | null>(null)
  const [err, setErr] = useState<string | null>(null)
  useEffect(() => {
    let alive = true
    const t = setTimeout(() => {
      formulasApi.sheet(module.key, q).then((s) => { if (alive) { setSheet(s); setErr(null) } }).catch((e) => { if (alive) setErr(errMsg(e, 'تعذر الجلب')) })
    }, 300)
    return () => { alive = false; clearTimeout(t) }
  }, [module.key, q])
  if (err) return <p className="text-red-700">{err}</p>
  if (!sheet) return <p className="text-slate-500">⏳</p>
  if (sheet.formulas.length === 0) return <p className="text-slate-500">لا توجد معادلات مفعّلة في هذا القسم بعد.</p>
  return (
    <div className="space-y-2">
      <input className={`${inp} max-w-xs`} placeholder="🔍 ابحث عن سجل" value={q} onChange={(e) => setQ(e.target.value)} />
      <div className="overflow-auto rounded-xl border border-slate-200">
        <table className="w-full text-sm">
          <thead className="bg-slate-100 text-xs text-slate-600">
            <tr><th className="p-2 text-start">السجل</th>{sheet.formulas.map((f) => <th key={f.id} className="p-2 text-start">{f.name}</th>)}</tr>
          </thead>
          <tbody>
            {sheet.rows.map((r) => (
              <tr key={r.id} className="border-t border-slate-100">
                <td className="p-2 font-medium">{r.title}</td>
                {r.results.map((x) => <td key={x.formulaId} className="p-2"><FormulaValue r={x} /></td>)}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p className="text-xs text-slate-500">يعرض أول ١٠٠ سجل — ابحث للوصول إلى غيرها.</p>
    </div>
  )
}

// ─── الصفحة ───

type Tab = 'formulas' | 'sheet'

export default function FormulasPage() {
  const { employee, permissions } = useSession()
  const isOwner = employee?.actualRole === 'OWNER'
  // (دازاي 12-16) نفس قاعدة الخادم: المالك، أو من منحه المالك الصلاحية بيده (مدير النظام لا يعبر بدوره)
  const canWrite = isOwner || permissions.includes('formulas_write')
  const canApprove = isOwner || permissions.includes('formulas_approve')
  const [params, setParams] = useSearchParams()
  const [catalog, setCatalog] = useState<FormulaCatalog | null>(null)
  const [list, setList] = useState<Formula[]>([])
  const [drafts, setDrafts] = useState<FormulaDraft[]>([])
  const [alerts, setAlerts] = useState<FormulaAlert[]>([])
  const [reload, setReload] = useState(0)
  const [err, setErr] = useState<string | null>(null)
  const [tab, setTab] = useState<Tab>('formulas')
  const [editor, setEditor] = useState<{ formula: Formula | null } | null>(null)
  const [versionsOf, setVersionsOf] = useState<Formula | null>(null)
  const [ask, setAsk] = useState<{ formula?: Formula } | null>(null)
  const [draft, setDraft] = useState<FormulaDraft | null>(null)
  const [busyId, setBusyId] = useState<string | null>(null)
  const moduleKey = params.get('module') || catalog?.modules[0]?.key || ''
  const module = catalog?.modules.find((m) => m.key === moduleKey)

  useEffect(() => {
    let alive = true
    Promise.all([formulasApi.catalog(), formulasApi.drafts(), formulasApi.alerts()])
      .then(([c, d, a]) => { if (alive) { setCatalog(c); setDrafts(d); setAlerts(a); setErr(null) } })
      .catch((e) => { if (alive) setErr(errMsg(e, 'تعذر الجلب')) })
    return () => { alive = false }
  }, [reload])
  useEffect(() => {
    if (!moduleKey) return
    let alive = true
    formulasApi.list(moduleKey).then((l) => { if (alive) setList(l) }).catch((e) => { if (alive) setErr(errMsg(e, 'تعذر الجلب')) })
    return () => { alive = false }
  }, [moduleKey, reload])
  // رابط من محادثة ماتركس: /formulas?draft=…
  const draftParam = params.get('draft')
  useEffect(() => {
    if (!draftParam) return
    let alive = true
    formulasApi.draft(draftParam).then((d) => {
      if (!alive) return
      setDraft(d)
      setParams((p) => { p.delete('draft'); p.set('module', d.module); return p }, { replace: true })
    }).catch(() => {})
    return () => { alive = false }
  }, [draftParam, setParams])

  const groups = useMemo(() => {
    const g: [string, FormulaModule[]][] = []
    for (const m of catalog?.modules ?? []) {
      const last = g.find(([k]) => k === m.group)
      if (last) last[1].push(m)
      else g.push([m.group, [m]])
    }
    return g
  }, [catalog])
  const openDrafts = drafts.filter((d) => d.status === 'proposed')
  const pick = (k: string) => { setParams((p) => { p.set('module', k); return p }); setTab('formulas') }
  const refresh = () => setReload((n) => n + 1)

  const toggle = async (f: Formula) => {
    setBusyId(f.id)
    try { await formulasApi.setEnabled(f.id, !f.enabled); refresh() } catch (e) { notify(errMsg(e, 'تعذر'), 'error') } finally { setBusyId(null) }
  }
  const archive = async (f: Formula) => {
    if (!(await askConfirm(`تأرشف «${f.name}»؟ تطلع من الشغل وتبقى نسخها محفوظة.`, { danger: true, okLabel: 'أرشف' }))) return
    setBusyId(f.id)
    try { await formulasApi.archive(f.id); notify('انأرشفت', 'success'); refresh() } catch (e) { notify(errMsg(e, 'تعذر'), 'error') } finally { setBusyId(null) }
  }

  if (err && !catalog) return <div className="p-6 text-red-700" dir="rtl">{err}</div>
  if (!catalog) return <div className="p-6 text-slate-500" dir="rtl">⏳</div>

  return (
    <div className="mx-auto max-w-7xl space-y-4 p-4" dir="rtl">
      <header className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-2xl font-black">🧮 المعادلات</h1>
          <p className="text-sm text-slate-600">كل قسم بالنظام إله معادلاته — تكتبها بإيدك أو تطلبها من ماتركس، تجربها على بيانات حقيقية، وكل تعديل يُحفظ كنسخة.</p>
        </div>
        {!canWrite && !canApprove && <p className="rounded-lg bg-amber-50 px-3 py-1.5 text-xs text-amber-900">👀 للعرض والتجربة فقط — الإضافة والاعتماد بصلاحية يمنحها المالك</p>}
        {canWrite && !canApprove && <p className="rounded-lg bg-violet-50 px-3 py-1.5 text-xs text-violet-900">✍️ ما تكتبه يُحفظ مسودة، ولا يدخل العمل إلا بعد اعتماده</p>}
        {canApprove && !canWrite && <p className="rounded-lg bg-emerald-50 px-3 py-1.5 text-xs text-emerald-900">✅ لديك صلاحية الاعتماد: تعتمد المسودات وتشغّل المعادلات وتطفئها</p>}
      </header>

      {(openDrafts.length > 0 || alerts.length > 0) && (
        <div className="grid gap-3 md:grid-cols-2">
          {openDrafts.length > 0 && (
            <section className="rounded-xl border border-violet-200 bg-violet-50 p-3">
              <h2 className="mb-2 font-bold text-violet-900">📝 مسودات بانتظار {canApprove ? 'اعتمادك' : 'الاعتماد'} ({openDrafts.length})</h2>
              <ul className="space-y-1 text-sm">
                {openDrafts.slice(0, 6).map((d) => (
                  <li key={d.id}>
                    <button onClick={() => formulasApi.draft(d.id).then(setDraft).catch((e) => notify(errMsg(e, 'تعذر'), 'error'))}
                      className="w-full rounded-lg bg-white px-2 py-1 text-start shadow-sm hover:bg-violet-100">
                      <b>{d.name}</b> <span className="text-xs text-slate-500">— {catalog.modules.find((m) => m.key === d.module)?.label}</span>
                    </button>
                  </li>
                ))}
              </ul>
            </section>
          )}
          {alerts.length > 0 && (
            <section className="rounded-xl border border-amber-200 bg-amber-50 p-3">
              <h2 className="mb-2 font-bold text-amber-900">🔔 تنبيهات مفتوحة ({alerts.length})</h2>
              <ul className="max-h-40 space-y-1 overflow-auto text-sm">
                {alerts.map((a) => (
                  <li key={a.formulaId + a.recordId} className="rounded-lg bg-white px-2 py-1 shadow-sm">
                    <b>{a.name}</b>: {a.title} <span className="text-xs text-slate-500">· {fmtDate(a.since)}</span>
                  </li>
                ))}
              </ul>
            </section>
          )}
        </div>
      )}

      <div className="grid gap-4 md:grid-cols-[15rem_1fr]">
        <nav className="space-y-3">
          {groups.map(([g, ms]) => (
            <div key={g}>
              <h3 className="mb-1 text-xs font-bold text-slate-500">{g}</h3>
              <ul className="space-y-0.5">
                {ms.map((m) => (
                  <li key={m.key}>
                    <button onClick={() => pick(m.key)}
                      className={`flex w-full items-center justify-between rounded-lg px-2 py-1.5 text-start text-sm ${m.key === moduleKey ? 'bg-brand-600 text-white' : 'hover:bg-slate-100'}`}>
                      <span>{m.icon} {m.label}</span>
                      {m.count > 0 && <span className={`rounded-full px-1.5 text-xs ${m.key === moduleKey ? 'bg-white/25' : 'bg-slate-200 text-slate-700'}`}>{m.count}</span>}
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </nav>

        {module && (
          <main className="space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-slate-200 bg-white p-3">
              <div>
                <h2 className="text-lg font-bold">{module.icon} {module.label}</h2>
                <p className="text-xs text-slate-500">{module.desc} · {module.fields.length} خانة</p>
              </div>
              <div className="flex flex-wrap gap-2">
                <div className="flex overflow-hidden rounded-lg border border-slate-300 text-sm">
                  <button onClick={() => setTab('formulas')} className={`px-3 py-1.5 ${tab === 'formulas' ? 'bg-slate-800 text-white' : ''}`}>المعادلات</button>
                  <button onClick={() => setTab('sheet')} className={`px-3 py-1.5 ${tab === 'sheet' ? 'bg-slate-800 text-white' : ''}`}>📊 جدول النتائج</button>
                </div>
                {canWrite && <>
                  <button onClick={() => setAsk({})} className={`${btn} bg-violet-600 text-white`}>🤖 اطلب من ماتركس</button>
                  <button onClick={() => setEditor({ formula: null })} className={`${btn} bg-brand-600 text-white`}>➕ معادلة جديدة</button>
                </>}
              </div>
            </div>

            {tab === 'sheet' ? <SheetView module={module} /> : (
              <>
                {list.length === 0 && (
                  <div className="rounded-xl border border-dashed border-slate-300 p-8 text-center text-slate-500">
                    لا توجد معادلات في «{module.label}» بعد.{canWrite && ' اضغط «➕ معادلة جديدة» أو «🤖 اطلب من ماتركس».'}
                  </div>
                )}
                <ul className="space-y-2">
                  {list.map((f) => (
                    <li key={f.id} className={`rounded-xl border bg-white p-3 ${f.enabled ? 'border-slate-200' : 'border-slate-200 opacity-60'}`}>
                      <div className="flex flex-wrap items-center gap-2">
                        <b className="text-base">{f.name}</b>
                        <span className="rounded bg-slate-100 px-1.5 py-0.5 text-xs">{TYPE_LABELS[f.resultType]}</span>
                        {f.notify && <span className="rounded bg-amber-100 px-1.5 py-0.5 text-xs text-amber-800">🔔 تنبيه</span>}
                        {f.direction && <span className="rounded bg-slate-100 px-1.5 py-0.5 text-xs">{DIRECTION_LABELS[f.direction]}</span>}
                        {!f.enabled && <span className="rounded bg-slate-200 px-1.5 py-0.5 text-xs">⏸ مطفية</span>}
                        <span className="text-xs text-slate-400">نسخة {f.version}{f.updatedBy && ` · ${f.updatedBy}`}</span>
                        <div className="ms-auto flex flex-wrap gap-1">
                          <button onClick={() => setVersionsOf(f)} className={`${btn} bg-slate-100 text-slate-700`}>📜 النسخ</button>
                          {canWrite && <>
                            <button onClick={() => setEditor({ formula: f })} className={`${btn} bg-slate-100 text-slate-700`}>✏️ تعديل</button>
                            <button onClick={() => setAsk({ formula: f })} className={`${btn} bg-violet-50 text-violet-700`}>🤖</button>
                          </>}
                          {canApprove && <>
                            <button disabled={busyId === f.id} onClick={() => toggle(f)} className={`${btn} ${f.enabled ? 'bg-slate-100 text-slate-700' : 'bg-emerald-50 text-emerald-700'}`}>{f.enabled ? '⏸ أطفئ' : '▶️ شغّل'}</button>
                            <button disabled={busyId === f.id} onClick={() => archive(f)} className={`${btn} bg-red-50 text-red-700`}>أرشف</button>
                          </>}
                        </div>
                      </div>
                      {f.description && <p className="mt-1 text-sm text-slate-600">{f.description}</p>}
                      <pre dir="rtl" className="mt-2 whitespace-pre-wrap rounded-lg bg-slate-50 p-2 font-sans text-sm leading-7">{f.expression}</pre>
                      {f.error && <p className="mt-1 rounded bg-red-50 px-2 py-1 text-xs text-red-700">⚠️ {f.error}</p>}
                      {f.uses.length > 0 && <p className="mt-1 text-xs text-slate-500">تستعمل: {f.uses.join('، ')}</p>}
                    </li>
                  ))}
                </ul>
              </>
            )}
          </main>
        )}
      </div>

      {editor && module && (
        <FormulaEditor catalog={catalog} module={module} title={editor.formula ? `✏️ تعديل «${editor.formula.name}»` : `➕ معادلة جديدة — ${module.label}`}
          initial={editor.formula
            ? { name: editor.formula.name, description: editor.formula.description ?? '', expression: editor.formula.expression, resultType: editor.formula.resultType, notify: editor.formula.notify, direction: editor.formula.direction ?? '', note: '' }
            : { name: '', description: '', expression: '', resultType: 'number', notify: false, direction: '' }}
          onClose={() => setEditor(null)}
          onSave={async (f) => {
            const saved = editor.formula ? await formulasApi.update(editor.formula.id, f) : await formulasApi.create({ ...f, module: module.key })
            // صاحب الكتابة بلا اعتماد: تُحفظ مسودة تنتظر الاعتماد (الخادم يقرر)
            if ('draft' in saved) notify('📝 حُفظت مسودة — لا تدخل العمل إلا بعد اعتمادها', 'success')
            else notify('✅ حُفظت المعادلة', 'success')
            setEditor(null); refresh()
          }} />
      )}
      {versionsOf && <VersionsModal formula={versionsOf} canEdit={canApprove} onClose={() => setVersionsOf(null)} onRestored={() => { setVersionsOf(null); refresh() }} />}
      {ask && module && <AskMatrix module={module} formula={ask.formula} canApprove={canApprove} onClose={() => setAsk(null)} onDraft={(d) => { setAsk(null); setDraft(d); refresh() }} />}
      {draft && (
        <DraftView draft={draft} module={catalog.modules.find((m) => m.key === draft.module)} catalog={catalog} canEdit={canApprove}
          onClose={() => setDraft(null)} onDone={() => { setDraft(null); refresh() }} />
      )}
    </div>
  )
}
