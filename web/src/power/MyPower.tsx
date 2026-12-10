import { useState } from 'react'
import { api, post, upload, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, fmtDateTime } from '../ui/kit'
import { CancelButton, DetailsButton, SaveButton, WarnButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { ReportView } from './Power'
import {
  BRK_EVENT_AR, CAUSE_AR, FUEL_KIND_AR, GRADE_AR, NATURE_AR, PRIO_TONE, STATE_AR, STATUS_TONE, mapLink, num,
  type Answer, type Checklist, type FaultCats, type Item, type Panel, type Report, type Task,
} from './power'

// ═══ «مهامي بالمولدات» — صفحة الفني بالموبايل (POWER.md ٨) ═══
// المهمة: استلم ← وصلت (ويا موقعك) ← افحص البنود بطريقتها + صور ← ارفع. والذكاء يقيّم فوراً ويگلك ليش.
// وبرا المهام: قراءة المولدة، تعبئة وقود/دهن، حركة قاطع، بلاغ عطل.

type Lite = { id: string; name: string; site: string; runHours: number; status: string }
type Assets = { generators: Lite[]; panels: Panel[] }
type Card = { name: string; openTasks: number; assigned30: number; done30: number; onTimePct: number | null; avgScore: number | null; returned30: number; flags30: number; rating: string; ratingAr: string }
type Detail = { task: Task; checklist: Checklist | null; reports: Report[] }

const ACTIVE = ['assigned', 'accepted', 'on_site', 'returned']

function where(): Promise<{ lat: number; lng: number } | null> {
  return new Promise((ok) => {
    if (!navigator.geolocation) return ok(null)
    navigator.geolocation.getCurrentPosition((p) => ok({ lat: p.coords.latitude, lng: p.coords.longitude }), () => ok(null), { enableHighAccuracy: true, timeout: 10000 })
  })
}

export default function MyPower() {
  const tasks = useLoad(() => api<{ list: Task[] }>('/me/power/tasks').then((d) => d.list), [])
  const score = useLoad(() => api<{ card: Card; reports: Report[] }>('/me/power/score'), [])
  const [open, setOpen] = useState<string | null>(null)
  const [quick, setQuick] = useState<'' | 'reading' | 'fuel' | 'fault' | 'breaker'>('')
  const all = tasks.data ?? []
  const active = all.filter((t) => ACTIVE.includes(t.status))
  const done = all.filter((t) => !ACTIVE.includes(t.status))
  const c = score.data?.card
  return (
    <>
      <PageHead title="مهامي بالمولدات" sub="الذكاء يوزّع الشغل حسب مهارتك وقربك — استلم، وصل، افحص كل بند بطريقته وصوّر، وارفع. التقييم يطلعلك فوراً ويا السبب." />
      {c && (
        <div className="pw-hero">
          <div><h2>👷 {c.name}</h2><p>آخر 30 يوم — تقييمك: {c.ratingAr}</p></div>
          <div className="pw-kpis">
            <div><b>{c.avgScore == null ? '—' : Math.round(c.avgScore)}</b><span>معدل تقاريرك</span></div>
            <div><b>{c.onTimePct == null ? '—' : c.onTimePct + '٪'}</b><span>بالموعد</span></div>
            <div><b>{c.done30}</b><span>منجزة</span></div>
            <div><b>{c.returned30}</b><span>ترجّعت</span></div>
          </div>
        </div>
      )}
      <div className="pw-quick">
        <button onClick={() => setQuick('reading')}><span>📈</span>قراءة مولدة</button>
        <button onClick={() => setQuick('fuel')}><span>⛽</span>وقود أو دهن</button>
        <button onClick={() => setQuick('breaker')}><span>🔌</span>حركة قاطع</button>
        <button onClick={() => setQuick('fault')}><span>🛠️</span>بلّغ عن عطل</button>
      </div>
      <h2>🗂️ شغلي هسه</h2>
      {tasks.error && <ErrorBox error={tasks.error} />}
      {!tasks.data ? <Loading /> : active.length === 0 ? <Empty title="ماكو شغل عليك هسه" reason="الذكاء يوزّع المهام بموعدها — توصلك إشعار. وإذا شفت عطل بلّغ من فوگ." icon="☕" /> : (
        <div className="stack">
          {active.map((t) => (
            <div key={t.id} className={'card pw-task ' + t.priority}>
              <div className="spread"><b>{t.title}</b><Badge tone={STATUS_TONE[t.status]}>{t.statusAr}</Badge></div>
              <div className="hint">{t.kindAr} · {t.target} · {t.site}</div>
              <div className="row"><Badge tone={PRIO_TONE[t.priority]}>{t.priorityAr}</Badge><span className="hint">الموعد {fmtDateTime(t.dueAt)}</span>{t.overdue && <Badge tone="danger">متأخرة</Badge>}</div>
              {t.reviewNote && t.status === 'returned' && <div className="alert">↩ المشرف رجّعه: {t.reviewNote}</div>}
              <button className="btn primary" onClick={() => setOpen(t.id)}>{t.status === 'assigned' ? 'شوف واستلم' : t.status === 'accepted' ? 'وصلت — ابدي' : 'كمّل الفحص'}</button>
            </div>
          ))}
        </div>
      )}
      <h2>✅ آخر شغلي</h2>
      {done.length === 0 ? <Empty title="ماكو شغل منتهي" reason="المهام اللي ترفعها وتنقبل تطلع هنا ويا تقييمها." icon="📭" /> : (
        <div className="table-wrap"><table className="table">
          <thead><tr><th>المهمة</th><th>الحالة</th><th>التقييم</th><th></th></tr></thead>
          <tbody>{done.slice(0, 20).map((t) => (
            <tr key={t.id}><td><code>{t.code}</code> {t.title}<div className="hint">{fmtDateTime(t.submittedAt)}</div></td><td><Badge tone={STATUS_TONE[t.status]}>{t.statusAr}</Badge></td><td>{t.aiScore ?? '—'}</td><td><DetailsButton onClick={() => setOpen(t.id)} /></td></tr>
          ))}</tbody>
        </table></div>
      )}
      {open && <TaskRun id={open} onClose={() => setOpen(null)} onDone={() => { tasks.reload(); score.reload() }} />}
      {quick === 'reading' && <ReadingForm onClose={() => setQuick('')} />}
      {quick === 'fuel' && <FuelForm onClose={() => setQuick('')} />}
      {quick === 'breaker' && <BreakerForm onClose={() => setQuick('')} />}
      {quick === 'fault' && <FaultForm onClose={() => setQuick('')} />}
    </>
  )
}

// ─── تنفيذ المهمة ───
function TaskRun({ id, onClose, onDone }: { id: string; onClose: () => void; onDone: () => void }) {
  const d = useLoad(() => api<Detail>('/me/power/tasks/' + id), [id])
  const [ans, setAns] = useState<Record<string, Answer>>({})
  const [photos, setPhotos] = useState<Record<string, File[]>>({})
  const [runHours, setRunHours] = useState('')
  const [notes, setNotes] = useState('')
  const [repair, setRepair] = useState({ rootCause: '', resolution: '', fixed: true })
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<{ score: number; grade: string; findings: { level: string; text: string }[] } | null>(null)
  if (d.error) return <Modal title="المهمة" onClose={onClose}><ErrorBox error={d.error} /></Modal>
  if (!d.data) return <Modal title="المهمة" onClose={onClose}><Loading /></Modal>
  const { task: t, checklist: cl, reports } = d.data
  const step = async (s: 'accept' | 'arrive' | 'decline') => {
    setBusy(true)
    try {
      let body: Record<string, unknown> = { step: s }
      if (s === 'arrive') {
        const p = await where()
        if (!p) toast('ما گدرت آخذ موقعك — فعّل الـGPS (التقييم يحسب المسافة عن الموقع)', true)
        body = { ...body, ...(p ?? {}) }
      }
      if (s === 'decline') {
        const reason = await askInput('اعتذار عن ' + t.code, 'ليش؟ (المهمة تروح لغيرك)')
        if (!reason) return
        body.reason = reason
      }
      await post('/me/power/tasks/' + t.id + '/step', body)
      toast(s === 'accept' ? 'استلمتها' : s === 'arrive' ? 'انسجل وصولك — بدا وقت الفحص' : 'اعتذرت — رجعت للتوزيع')
      onDone()
      if (s === 'decline') onClose()
      else d.reload()
    } catch (e) { toast(errMsg(e), true) } finally { setBusy(false) }
  }
  const setA = (code: string, a: Partial<Answer>) => setAns({ ...ans, [code]: { ...ans[code], ...a } })
  const addPhotos = (code: string, files: FileList | null) => files && setPhotos({ ...photos, [code]: [...(photos[code] ?? []), ...Array.from(files)] })
  const nPhotos = Object.values(photos).reduce((a, x) => a + x.length, 0)
  const minPhotos = cl?.minPhotos ?? (t.kind === 'repair' ? 2 : 1)
  const submit = async () => {
    setBusy(true)
    try {
      const p = await where()
      const data: Record<string, unknown> = { answers: ans, notes, runHours: runHours.trim() ? Number(runHours) : null, ...(p ?? {}) }
      if (t.kind === 'repair') Object.assign(data, repair)
      const form = new FormData()
      form.append('data', JSON.stringify(data))
      for (const [code, fs] of Object.entries(photos)) for (const f of fs) form.append(code === '_' ? 'photo' : 'photo:' + code, f)
      const r = await upload<{ evaluation: { score: number; grade: string; findings: { level: string; text: string }[] } }>('/me/power/tasks/' + t.id + '/report', form)
      setResult(r.evaluation)
      onDone()
    } catch (e) { toast(errMsg(e), true) } finally { setBusy(false) }
  }
  const canWork = t.status === 'on_site' || t.status === 'returned'
  return (
    <Modal title={t.code + ' — ' + t.title} onClose={onClose} size="lg">
      <div className="stack">
        <div className="row"><Badge tone={STATUS_TONE[t.status]}>{t.statusAr}</Badge><Badge tone={PRIO_TONE[t.priority]}>{t.priorityAr}</Badge><span className="hint">{t.target} · {t.site}</span>
          {mapLink(t.siteLat, t.siteLng) && <a href={mapLink(t.siteLat, t.siteLng)!} target="_blank" rel="noreferrer">📍 الطريق</a>}</div>
        {t.note && <div className="pw-why"><b>من المشرف:</b> {t.note}</div>}
        {t.byAi && t.aiReason?.chosen && <div className="pw-why">🤖 انطتلك لأن: {Object.entries(t.aiReason.chosen.parts).sort((a, b) => b[1] - a[1]).slice(0, 3).map(([k]) => k).join('، ')}</div>}
        {result ? (
          <div className="card stack">
            <div className="score-hero"><div className={'pw-score ' + (result.grade === 'excellent' ? '' : result.grade)}>{result.score}</div><div><b>انرفع ✅ — تقييم الذكاء: {GRADE_AR[result.grade]}</b><div className="hint">المشرف يراجعه ويقبله أو يرجّعه بسبب.</div></div></div>
            {result.findings.filter((f) => f.level !== 'ok').map((f, i) => <div key={i} className={'pw-find ' + f.level}>⚠ {f.text}</div>)}
            <button className="btn" onClick={onClose}>تمام</button>
          </div>
        ) : (
          <>
            {t.status === 'assigned' && <div className="row"><button className="btn primary" disabled={busy} onClick={() => step('accept')}>✋ استلمتها</button><button className="btn" disabled={busy} onClick={() => step('arrive')}>📍 وصلت هسه</button><WarnButton disabled={busy} onClick={() => step('decline')}>اعتذر</WarnButton></div>}
            {t.status === 'accepted' && <div className="row"><button className="btn primary" disabled={busy} onClick={() => step('arrive')}>📍 وصلت الموقع</button><WarnButton disabled={busy} onClick={() => step('decline')}>اعتذر</WarnButton></div>}
            {canWork && (
              <>
                {cl && <div className="hint">📋 {cl.name} — أقل شي {cl.minPhotos} صورة و{cl.minMinutes} دقيقة بالموقع. البند «حرج» إذا فشل ينفتح عطل لحاله.</div>}
                {cl && (
                  <div className="card" style={{ padding: 0 }}>
                    {cl.items.map((it) => <ItemRow key={it.code} it={it} a={ans[it.code]} set={(a) => setA(it.code, a)} photos={photos[it.code]?.length ?? 0} addPhotos={(f) => addPhotos(it.code, f)} />)}
                  </div>
                )}
                {t.kind === 'repair' && (
                  <div className="card stack">
                    <h3 className="mt-0">🛠️ التصليح</h3>
                    <Field label="السبب الجذري (شنو كان العطل فعلاً)"><input className="input" value={repair.rootCause} onChange={(e) => setRepair({ ...repair, rootCause: e.target.value })} /></Field>
                    <Field label="شنو سويت"><textarea className="input" rows={3} value={repair.resolution} onChange={(e) => setRepair({ ...repair, resolution: e.target.value })} /></Field>
                    <div className="pw-yn" role="group" aria-label="انحل العطل؟">
                      <button type="button" className={repair.fixed ? 'yes' : ''} onClick={() => setRepair({ ...repair, fixed: true })}>✅ انحل</button>
                      <button type="button" className={!repair.fixed ? 'no' : ''} onClick={() => setRepair({ ...repair, fixed: false })}>⏳ يحتاج ورشة/قطعة</button>
                    </div>
                  </div>
                )}
                {t.generatorId && <Field label="عداد ساعات المولدة" hint="من شاشة الكنترول — مثل ما هو"><input className="input" inputMode="decimal" dir="ltr" value={runHours} onChange={(e) => setRunHours(e.target.value.replace(/[^\d.]/g, ''))} /></Field>}
                <Field label="ملاحظاتك"><textarea className="input" rows={3} value={notes} onChange={(e) => setNotes(e.target.value)} /></Field>
                <Field label={'📷 صور عامة (' + nPhotos + ' من ' + minPhotos + ' أقل شي)'}><input className="input" type="file" accept="image/*" capture="environment" multiple onChange={(e) => addPhotos('_', e.target.files)} /></Field>
                <div className="row"><SaveButton busy={busy} type="button" onClick={submit}>⬆️ ارفع التقرير</SaveButton><CancelButton onClick={onClose} /></div>
              </>
            )}
            {reports.length > 0 && <><h3>📝 تقاريري على هالمهمة</h3>{reports.map((r) => <ReportView key={r.id} id={r.id} filesBase="/api/v1/me/power/files/" />)}</>}
          </>
        )}
      </div>
    </Modal>
  )
}

function ItemRow({ it, a, set, photos, addPhotos }: { it: Item; a?: Answer; set: (a: Partial<Answer>) => void; photos: number; addPhotos: (f: FileList | null) => void }) {
  const [show, setShow] = useState(false)
  const bad = a?.ok === false || (it.type === 'number' && a?.value != null && ((it.min != null && a.value < it.min) || (it.max != null && a.value > it.max)))
  return (
    <div className={'pw-item' + (bad ? ' bad' : '')}>
      <div><b>{it.label}</b>{it.critical && <span className="pw-crit"> ⚠ حرج</span>}<div><button type="button" className="btn soft sm" onClick={() => setShow(!show)}>🔍 طريقة الفحص</button></div></div>
      <div>
        {it.type === 'check' && (
          <div className="pw-yn" role="group" aria-label={it.label}>
            <button type="button" className={a?.ok === true ? 'yes' : ''} onClick={() => set({ ok: true })}>سليم</button>
            <button type="button" className={a?.ok === false ? 'no' : ''} onClick={() => set({ ok: false })}>مو سليم</button>
          </div>
        )}
        {it.type === 'number' && <input className="input w-sm" inputMode="decimal" dir="ltr" aria-label={it.label} placeholder={it.unit} value={a?.value ?? ''} onChange={(e) => { const v = e.target.value.replace(/[^\d.]/g, ''); set({ value: v === '' ? undefined : Number(v) }) }} />}
        {it.type === 'text' && <input className="input" aria-label={it.label} value={a?.text ?? ''} onChange={(e) => set({ text: e.target.value })} />}
      </div>
      {show && <div className="pw-method">🔍 {it.method}{it.type === 'number' && (it.min != null || it.max != null) && ' · المدى الطبيعي: ' + (it.min ?? '') + '–' + (it.max ?? '') + ' ' + (it.unit ?? '')}</div>}
      {bad && (
        <div style={{ gridColumn: '1 / -1' }} className="stack">
          <input className="input" placeholder="شنو المشكلة؟ (إجباري تقريباً — التقييم ينقص بلاها)" value={a?.note ?? ''} onChange={(e) => set({ note: e.target.value })} />
          <label className="btn soft sm">📷 صوّر المشكلة ({photos})<input type="file" accept="image/*" capture="environment" multiple hidden onChange={(e) => addPhotos(e.target.files)} /></label>
        </div>
      )}
    </div>
  )
}

// ─── الإجراءات السريعة ───
function useAssets() {
  return useLoad(() => api<Assets>('/me/power/assets'), [])
}

function ReadingForm({ onClose }: { onClose: () => void }) {
  const a = useAssets()
  const [f, setF] = useState({ generatorId: '', runHours: '', fuelPct: '', loadPct: '', voltage: '', freq: '', oilBar: '', coolantC: '', batteryV: '', status: '', note: '' })
  const [busy, setBusy] = useState(false)
  const n = (v: string) => (v.trim() ? Number(v) : null)
  const g = a.data?.generators.find((x) => x.id === f.generatorId)
  const save = async () => {
    setBusy(true)
    try {
      const r = await post<{ flags: string[] }>('/me/power/readings', { generatorId: f.generatorId, runHours: n(f.runHours) ?? 0, fuelPct: n(f.fuelPct), loadPct: n(f.loadPct), voltage: n(f.voltage), freq: n(f.freq), oilBar: n(f.oilBar), coolantC: n(f.coolantC), batteryV: n(f.batteryV), status: f.status, note: f.note })
      toast(r.flags.length ? '⚠️ انسجلت — والمشرف وصله تنبيه: ' + r.flags.join('، ') : 'انسجلت القراءة ✅', r.flags.length > 0)
      onClose()
    } catch (e) { toast(errMsg(e), true) } finally { setBusy(false) }
  }
  const box = (k: keyof typeof f, label: string, unit: string) => <Field label={label + ' (' + unit + ')'}><input className="input" inputMode="decimal" dir="ltr" value={f[k]} onChange={(e) => setF({ ...f, [k]: e.target.value.replace(/[^\d.]/g, '') })} /></Field>
  return (
    <Modal title="📈 قراءة مولدة" onClose={onClose} footer={<><SaveButton busy={busy} type="button" onClick={save} /><CancelButton onClick={onClose} /></>}>
      <div className="stack">
        <GenPick a={a.data} value={f.generatorId} onChange={(v) => setF({ ...f, generatorId: v })} />
        {g && <div className="hint">آخر عداد مسجّل: {num(g.runHours, 1)} — العداد ما يرجع لورا</div>}
        <div className="grid2">{box('runHours', 'العداد', 'ساعة')}{box('fuelPct', 'الوقود', '٪')}{box('loadPct', 'الحمل', '٪')}{box('voltage', 'الفولتية', 'V')}{box('freq', 'التردد', 'Hz')}{box('oilBar', 'ضغط الدهن', 'بار')}{box('coolantC', 'حرارة الماي', '°م')}{box('batteryV', 'البطارية', 'V')}</div>
        <Field label="حالة المولدة هسه"><select className="input" value={f.status} onChange={(e) => setF({ ...f, status: e.target.value })}><option value="">بلا تغيير</option><option value="running">شغالة</option><option value="standby">واقفة (جاهزة)</option></select></Field>
      </div>
    </Modal>
  )
}

function GenPick({ a, value, onChange }: { a?: Assets; value: string; onChange: (v: string) => void }) {
  return <Field label="المولدة"><select className="input" value={value} onChange={(e) => onChange(e.target.value)}><option value="">—</option>{(a?.generators ?? []).map((g) => <option key={g.id} value={g.id}>{g.name} · {g.site}</option>)}</select></Field>
}

function FuelForm({ onClose }: { onClose: () => void }) {
  const a = useAssets()
  const [f, setF] = useState({ generatorId: '', kind: 'fuel', liters: '', cost: '', receiptNo: '', runHours: '', note: '' })
  const [busy, setBusy] = useState(false)
  const save = async () => {
    setBusy(true)
    try {
      const r = await post<{ anomaly: string }>('/me/power/fuel', { generatorId: f.generatorId, kind: f.kind, liters: Number(f.liters || 0), cost: Number(f.cost || 0), receiptNo: f.receiptNo, runHours: f.runHours ? Number(f.runHours) : null, note: f.note })
      toast(r.anomaly ? '🚨 انسجل — الاستهلاك غير طبيعي: ' + r.anomaly : 'انسجل ✅', !!r.anomaly)
      onClose()
    } catch (e) { toast(errMsg(e), true) } finally { setBusy(false) }
  }
  return (
    <Modal title="⛽ وقود أو دهن" onClose={onClose} footer={<><SaveButton busy={busy} type="button" onClick={save} /><CancelButton onClick={onClose} /></>}>
      <div className="stack">
        <GenPick a={a.data} value={f.generatorId} onChange={(v) => setF({ ...f, generatorId: v })} />
        <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => setF({ ...f, kind: e.target.value })}>{Object.entries(FUEL_KIND_AR).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        <div className="grid2">
          <Field label="اللترات"><input className="input" inputMode="decimal" dir="ltr" value={f.liters} onChange={(e) => setF({ ...f, liters: e.target.value.replace(/[^\d.]/g, '') })} /></Field>
          <Field label="المبلغ (دينار)"><input className="input" inputMode="numeric" dir="ltr" value={f.cost} onChange={(e) => setF({ ...f, cost: e.target.value.replace(/[^\d]/g, '') })} /></Field>
          <Field label="عداد الساعات" hint={f.kind === 'oil_change' ? 'إجباري لتبديل الدهن' : 'منه ينحسب الاستهلاك'}><input className="input" inputMode="decimal" dir="ltr" value={f.runHours} onChange={(e) => setF({ ...f, runHours: e.target.value.replace(/[^\d.]/g, '') })} /></Field>
          <Field label="رقم الوصل"><input className="input" dir="ltr" value={f.receiptNo} onChange={(e) => setF({ ...f, receiptNo: e.target.value })} /></Field>
        </div>
      </div>
    </Modal>
  )
}

function BreakerForm({ onClose }: { onClose: () => void }) {
  const a = useAssets()
  const [f, setF] = useState({ breakerId: '', kind: 'trip', cause: 'overload', loadA: '', result: 'pass', note: '' })
  const [busy, setBusy] = useState(false)
  const save = async () => {
    setBusy(true)
    try {
      await post('/me/power/breaker-events', { breakerId: f.breakerId, kind: f.kind, cause: f.kind === 'trip' ? f.cause : '', loadA: f.loadA ? Number(f.loadA) : null, result: f.kind === 'test' ? f.result : '', note: f.note })
      toast('انسجلت الحركة ✅')
      onClose()
    } catch (e) { toast(errMsg(e), true) } finally { setBusy(false) }
  }
  return (
    <Modal title="🔌 حركة قاطع" onClose={onClose} footer={<><SaveButton busy={busy} type="button" onClick={save} /><CancelButton onClick={onClose} /></>}>
      <div className="stack">
        <Field label="القاطع"><select className="input" value={f.breakerId} onChange={(e) => setF({ ...f, breakerId: e.target.value })}><option value="">—</option>
          {(a.data?.panels ?? []).map((p) => <optgroup key={p.id} label={p.name + ' · ' + p.site}>{p.breakers.map((b) => <option key={b.id} value={b.id}>{b.code} {b.label} ({b.stateAr})</option>)}</optgroup>)}</select></Field>
        <Field label="الحركة"><select className="input" value={f.kind} onChange={(e) => setF({ ...f, kind: e.target.value })}>{Object.entries(BRK_EVENT_AR).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        {f.kind === 'trip' && <Field label="السبب"><select className="input" value={f.cause} onChange={(e) => setF({ ...f, cause: e.target.value })}>{Object.entries(CAUSE_AR).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>}
        {f.kind === 'test' && <Field label="النتيجة"><select className="input" value={f.result} onChange={(e) => setF({ ...f, result: e.target.value })}><option value="pass">نجح</option><option value="fail">فشل</option></select></Field>}
        <Field label="التيار وقتها (أمبير)" hint="بالكلامب — إذا أكثر من القاطع ينبّه"><input className="input" inputMode="decimal" dir="ltr" value={f.loadA} onChange={(e) => setF({ ...f, loadA: e.target.value.replace(/[^\d.]/g, '') })} /></Field>
        <Field label="ملاحظة"><input className="input" value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} /></Field>
        <div className="hint">🔒 القاطع المقفول (LOTO) ما ينشغل إلا بعد فك القفل. 3 فصلات بأسبوع أو قصر/تسريب = عطل يفتحه الذكاء.</div>
      </div>
    </Modal>
  )
}

function FaultForm({ onClose }: { onClose: () => void }) {
  const a = useAssets()
  const cats = useLoad(() => api<FaultCats>('/me/power/fault-categories'), [])
  const [f, setF] = useState({ domain: 'generator', target: '', category: '', nature: 'permanent', equipmentState: 'working', description: '' })
  const [files, setFiles] = useState<File[]>([])
  const [busy, setBusy] = useState(false)
  const panels = a.data?.panels ?? []
  const save = async () => {
    setBusy(true)
    try {
      const [type, id] = f.target.split(':')
      const site = type === 'generator' ? '' : panels.find((p) => p.id === id || p.breakers.some((b) => b.id === id))?.siteId ?? ''
      const body = { domain: f.domain, category: f.category, nature: f.nature, equipmentState: f.equipmentState, description: f.description, siteId: site, generatorId: type === 'generator' ? id : '', panelId: type === 'panel' ? id : '', breakerId: type === 'breaker' ? id : '' }
      const form = new FormData()
      form.append('data', JSON.stringify(body))
      files.forEach((x) => form.append('photo', x))
      await upload('/me/power/faults', form)
      toast('انفتح العطل — الذكاء فتح مهمة تصليح ووزّعها')
      onClose()
    } catch (e) { toast(errMsg(e), true) } finally { setBusy(false) }
  }
  return (
    <Modal title="🛠️ بلاغ عطل" onClose={onClose} footer={<><SaveButton busy={busy} type="button" onClick={save}>بلّغ</SaveButton><CancelButton onClick={onClose} /></>}>
      <div className="stack">
        <div className="seg"><button className={f.domain === 'generator' ? 'on' : ''} onClick={() => setF({ ...f, domain: 'generator', target: '', category: '' })}>⚙️ مولدة</button><button className={f.domain === 'electric' ? 'on' : ''} onClick={() => setF({ ...f, domain: 'electric', target: '', category: '' })}>🔌 كهرباء</button></div>
        <Field label="الجهاز"><select className="input" value={f.target} onChange={(e) => setF({ ...f, target: e.target.value })}><option value="">—</option>
          {f.domain === 'generator' ? (a.data?.generators ?? []).map((g) => <option key={g.id} value={'generator:' + g.id}>{g.name} · {g.site}</option>)
            : panels.map((p) => <optgroup key={p.id} label={p.name + ' · ' + p.site}><option value={'panel:' + p.id}>اللوحة كلها</option>{p.breakers.map((b) => <option key={b.id} value={'breaker:' + b.id}>{b.code} {b.label}</option>)}</optgroup>)}
        </select></Field>
        <Field label="نوع العطل"><select className="input" value={f.category} onChange={(e) => setF({ ...f, category: e.target.value })}><option value="">—</option>{(cats.data?.[f.domain as 'generator' | 'electric'] ?? []).map((c) => <option key={c.code} value={c.code}>{c.name}</option>)}</select></Field>
        <div className="grid2">
          <Field label="طبيعته"><select className="input" value={f.nature} onChange={(e) => setF({ ...f, nature: e.target.value })}>{Object.entries(NATURE_AR).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
          <Field label="الجهاز هسه"><select className="input" value={f.equipmentState} onChange={(e) => setF({ ...f, equipmentState: e.target.value })}>{Object.entries(STATE_AR).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
        </div>
        <Field label="الوصف"><textarea className="input" rows={3} value={f.description} onChange={(e) => setF({ ...f, description: e.target.value })} /></Field>
        <Field label={'📷 صور (' + files.length + ')'}><input className="input" type="file" accept="image/*" capture="environment" multiple onChange={(e) => e.target.files && setFiles([...files, ...Array.from(e.target.files)])} /></Field>
      </div>
    </Modal>
  )
}
