import { Fragment, useState } from 'react'
import { Link } from 'react-router-dom'
import { api, post, upload, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Loading, PageHead, fmtDateTime } from '../ui/kit'
import { askConfirm } from '../ui/dialogs'
import { toast } from '../ui/toast'

// 📥 استيراد البيانات من النظام القديم (docs/MIGRATION-CSV.md ٧) — المالك بس.
// ارفع ZIP «كل البيانات» (أو ملفات CSV) ← فحص يگول «شنو راح ياخذ» ويا الأخطاء بالسطر ← «طبّق» بتأكيد.
// التكرار آمن: نفس الملف مرة ثانية يحدّث وما يكرر. الصلاحيات وكلمات السر ما تنتقل.

type FileCount = {
  file: string; num: number; titleAr: string; mode: string; salary?: boolean; present: boolean; rows: number
  create: number; update: number; same: number; link: number; archive: number; rejected: number; rejectedArchived?: number; errors: number; warnings: number; blocked?: boolean; liveSupported: boolean
}
type Issue = { file: string; line?: number; oldId?: string; level: 'block' | 'error' | 'warning'; code: string; col?: string; message: string }
type Todo = { oldId: string; code?: string; text: string }
type Report = {
  id: string; status: string; phase: 'check' | 'apply'; blocked: boolean; checkedAt: string; appliedAt?: string; canApply: boolean; error?: string
  uploads: { name: string; size: number; kind: string }[]; manifest?: Record<string, unknown>; includesSalaries: boolean
  files: FileCount[] | null; todos: Record<string, Todo[]> | null; todoTitles: Record<string, string>; issues: Record<string, Issue[]>; totals: Record<string, number> | null
}
type Batch = { id: string; status: string; checkedAt: string; appliedAt?: string; uploads: { name: string }[]; totals: Record<string, number> | null }
type Spec = { file: string; titleAr: string; mode: string; salary: boolean; live: boolean }
type Check = { key: string; label: string; old: unknown; new: unknown; ok: boolean | null; note?: string }
type Rec = { entity: string; oldId: string; oldCode?: string; title: string; occurredOn?: string; data: Record<string, string>; live?: boolean }

const STATUS: Record<string, [string, string]> = {
  checked: ['🔍 مفحوصة', 'primary'], applying: ['⏳ تنطبق', 'warn'], applied: ['✅ منطبقة', 'ok'], failed: ['⛔ فشلت', 'danger'], superseded: ['قديمة', ''],
}
const MODE: Record<string, string> = { M: 'مطابقة بس', U: 'إنشاء/تحديث', I: 'إنشاء مرة', B: 'رصيد', A: 'أرشيف' }
const LEVEL: Record<Issue['level'], [string, string]> = { block: ['⛔ يمنع', 'danger'], error: ['❌ خطأ', 'danger'], warning: ['⚠️ تنبيه', 'warn'] }
const num = (n: number | undefined) => (n ?? 0).toLocaleString('en-US')
const size = (b: number) => (b > 1 << 20 ? (b / (1 << 20)).toFixed(1) + ' ميغا' : Math.max(1, Math.round(b / 1024)) + ' كيلو')
const show = (v: unknown) => (v === null || v === undefined ? '—' : typeof v === 'object' ? Object.entries(v as Record<string, unknown>).map(([k, x]) => k + ': ' + String(x)).join(' · ') : String(v))

export function LegacyImport() {
  const [tab, setTab] = useState<'import' | 'batches' | 'reconcile' | 'archive'>('import')
  const [rep, setRep] = useState<Report | null>(null)
  const open = async (id: string) => {
    try { setRep(await api<Report>('/legacy/batches/' + id)); setTab('import') } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <>
      <PageHead title="📥 استيراد البيانات" sub="من النظام القديم بدل الباكاب: ارفع ملف «كل البيانات» (ZIP) أو ملفات CSV، النظام يفحصها ويگلك شنو راح ياخذ، وبعدين «طبّق». تكرار الرفع آمن — يحدّث وما يكرر." />
      <div className="row" role="tablist">
        {([['import', '📤 رفع وفحص'], ['batches', '🗂️ الدفعات'], ['reconcile', '⚖️ المطابقة'], ['archive', '🗄️ أرشيف القديم']] as const).map(([k, l]) => (
          <button key={k} role="tab" aria-selected={tab === k} className={'btn' + (tab === k ? ' primary' : '')} onClick={() => setTab(k)}>{l}</button>
        ))}
      </div>
      {tab === 'import' && <ImportTab rep={rep} setRep={setRep} />}
      {tab === 'batches' && <Batches onOpen={open} />}
      {tab === 'reconcile' && <Reconcile />}
      {tab === 'archive' && <Archive />}
    </>
  )
}

function ImportTab({ rep, setRep }: { rep: Report | null; setRep: (r: Report | null) => void }) {
  const [files, setFiles] = useState<File[]>([])
  const [busy, setBusy] = useState(false)
  const [key, setKey] = useState(0)
  const spec = useLoad(() => api<{ list: Spec[] }>('/legacy/spec'), [])
  const check = async () => {
    if (files.length === 0) return
    const form = new FormData()
    files.forEach((f) => form.append('files', f, f.name))
    setBusy(true)
    try {
      const r = await upload<Report>('/legacy/check', form)
      setRep(r)
      setFiles([])
      setKey(key + 1)
      toast(r.blocked ? 'انفحص — بيه أخطاء تمنع التطبيق' : 'انفحص — شوف شنو راح ياخذ')
    } catch (e) {
      toast(errMsg(e), true)
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="stack">
      <div className="card">
        <h3 style={{ marginTop: 0 }}>1️⃣ ارفع الملفات</h3>
        <p className="hint">ملف «كل البيانات» من النظام القديم (صفحة المالك ← تصدير كل البيانات)، أو ملفات CSV وحدها (مثلاً ملف صلّحته بالإكسل). الملف اللي ترفعه ويا الـZIP يغلب على نفس الاسم داخله.</p>
        <div className="row">
          <label className="btn">📎 اختار الملفات<input key={key} type="file" multiple accept=".zip,.csv,.json,application/zip,text/csv" hidden onChange={(e) => setFiles(Array.from(e.target.files ?? []))} /></label>
          <button className="btn primary" disabled={busy || files.length === 0} onClick={check}>{busy ? '⏳ يفحص…' : '🔍 افحص'}</button>
        </div>
        {files.length > 0 && <ul className="hint">{files.map((f) => <li key={f.name}>{f.name} — {size(f.size)}</li>)}</ul>}
      </div>
      {rep && <ReportView rep={rep} setRep={setRep} />}
      {!rep && (
        <details className="card">
          <summary>📋 الملفات اللي يقراها المستورد ({spec.data?.list.length ?? '…'})</summary>
          <ErrorBox error={spec.error} />
          {spec.data && (
            <table className="table">
              <thead><tr><th>الملف</th><th>شنو بيه</th><th>النمط</th><th>ينقل للحي</th></tr></thead>
              <tbody>{spec.data.list.map((s) => (
                <tr key={s.file}><td dir="ltr"><code>{s.file}</code></td><td>{s.titleAr}{s.salary && ' 🔒'}</td><td>{MODE[s.mode] ?? s.mode}</td>
                  <td>{s.live ? <span className="badge ok">نعم</span> : <span className="badge">أرشيف للحين</span>}</td></tr>
              ))}</tbody>
            </table>
          )}
        </details>
      )}
    </div>
  )
}

function ReportView({ rep, setRep }: { rep: Report; setRep: (r: Report | null) => void }) {
  const [busy, setBusy] = useState(false)
  const [openFile, setOpenFile] = useState<string | null>(null)
  const t = rep.totals ?? {}
  const files = rep.files ?? []
  const apply = async () => {
    const ok = await askConfirm(
      `راح ينكتب بالنظام الجديد: ${num(t.create)} جديد · ${num(t.update)} تحديث · ${num(t.link)} ربط بموجود · ${num(t.archive)} أرشيف.\n` +
      `${num(t.rejected)} صف غلط ما يدخل الحي${t.rejectedArchived ? ` (${num(t.rejectedArchived)} منها تنحفظ بالأرشيف لحد ما تتصلّح)` : ''} — تصلّحه وترفعه مرة ثانية. ماكو حذف لأي شي. نكمل؟`, { ok: '✅ طبّق' })
    if (!ok) return
    setBusy(true)
    try {
      setRep(await post<Report>('/legacy/batches/' + rep.id + '/apply'))
      toast('انطبقت الدفعة')
    } catch (e) {
      toast(errMsg(e), true)
    } finally {
      setBusy(false)
    }
  }
  const m = rep.manifest as { exported_at?: string; source?: { git_commit?: string; schema_version?: string }; cutover?: { as_of?: string } } | undefined
  return (
    <div className="stack">
      <div className={'card ' + (rep.blocked ? 'is-danger' : rep.status === 'applied' ? 'is-ok' : 'is-info')}>
        <div className="row" style={{ justifyContent: 'space-between' }}>
          <h3 style={{ margin: 0 }}>2️⃣ {rep.phase === 'apply' ? 'نتيجة التطبيق' : 'شنو راح ياخذ'} <span className={'badge ' + (STATUS[rep.status]?.[1] ?? '')}>{STATUS[rep.status]?.[0] ?? rep.status}</span></h3>
          <div className="row">
            <a className="btn" href={'/api/v1/legacy/batches/' + rep.id + '/issues.csv'} download>⬇️ كل الأخطاء (إكسل)</a>
            {rep.canApply && <button className="btn primary" disabled={busy} onClick={apply}>{busy ? '⏳ يطبّق…' : '✅ طبّق'}</button>}
          </div>
        </div>
        <dl className="facts">
          <dt>الفحص</dt><dd>{fmtDateTime(rep.checkedAt)}{rep.appliedAt && <> · انطبقت {fmtDateTime(rep.appliedAt)}</>}</dd>
          <dt>الملفات</dt><dd>{rep.uploads.map((u) => u.name + ' (' + size(u.size) + ')').join('، ')}</dd>
          {m?.exported_at && <><dt>التصدير من القديم</dt><dd>{fmtDateTime(m.exported_at)}{m.source?.git_commit && <> · نسخة <code dir="ltr">{String(m.source.git_commit).slice(0, 8)}</code></>}</dd></>}
          {rep.includesSalaries && <><dt>الرواتب</dt><dd>🔒 بيها ملفات رواتب (للمالك بس)</dd></>}
        </dl>
        <div className="row" style={{ flexWrap: 'wrap', gap: 8 }}>
          <span className="badge ok">جديد {num(t.create)}</span>
          <span className="badge primary">تحديث {num(t.update)}</span>
          <span className="badge">بلا تغيير {num(t.same)}</span>
          <span className="badge primary">ربط بموجود {num(t.link)}</span>
          <span className="badge">أرشيف {num(t.archive)}</span>
          <span className="badge danger">مرفوض {num(t.rejected)}{t.rejectedArchived ? ' (' + num(t.rejectedArchived) + ' منها بالأرشيف لحد ما تتصلّح)' : ''}</span>
          <span className="badge warn">تنبيهات {num(t.warning)}</span>
        </div>
        {rep.blocked && <div className="alert" style={{ marginTop: 10 }}>⛔ بالفحص شي يمنع التطبيق (ملف ناقص عمود، أو نسخة تصدير غلط، أو ماكو هيكل مفعّل) — صلّحه وارفع من جديد.</div>}
        {!rep.canApply && rep.status === 'checked' && !rep.blocked && <div className="alert warn" style={{ marginTop: 10, display: 'block' }}>مرت أكثر من ساعة على الفحص — ارفع الملفات وافحص من جديد قبل التطبيق.</div>}
        {rep.error && <div className="alert">{rep.error}</div>}
      </div>
      <table className="table">
        <thead><tr><th>الملف</th><th>الصفوف</th><th>جديد</th><th>تحديث</th><th>بلا تغيير</th><th>ربط</th><th>أرشيف</th><th>مرفوض</th><th>ملاحظات</th></tr></thead>
        <tbody>{files.map((f) => {
          const is = rep.issues[f.file] ?? []
          return [
            <tr key={f.file} onClick={() => setOpenFile(openFile === f.file ? null : f.file)} style={{ cursor: is.length ? 'pointer' : undefined }}>
              <td><b>{f.titleAr}</b>{f.salary && ' 🔒'}<div className="hint" dir="ltr">{f.file}</div>{!f.liveSupported && <span className="badge">أرشيف للحين</span>}</td>
              <td>{num(f.rows)}</td><td>{num(f.create)}</td><td>{num(f.update)}</td><td>{num(f.same)}</td><td>{num(f.link)}</td><td>{num(f.archive)}</td>
              <td>{f.rejected ? <><span className="badge danger">{num(f.rejected)}</span>{f.rejectedArchived ? <div className="hint">{num(f.rejectedArchived)} منها بالأرشيف</div> : null}</> : '0'}</td>
              <td>{f.blocked && <span className="badge danger">⛔ ينرفض كله</span>} {f.errors > 0 && <span className="badge danger">{num(f.errors)} خطأ</span>} {f.warnings > 0 && <span className="badge warn">{num(f.warnings)} تنبيه</span>} {is.length > 0 && <span className="hint">{openFile === f.file ? '▲' : '▼ أمثلة'}</span>}</td>
            </tr>,
            openFile === f.file && is.length > 0 && (
              <tr key={f.file + ':i'}><td colSpan={9}>
                <ul className="stack" style={{ margin: 0 }}>{is.map((x, i) => (
                  <li key={i}><span className={'badge ' + LEVEL[x.level][1]}>{LEVEL[x.level][0]}</span> {x.line ? 'سطر ' + x.line + ' · ' : ''}{x.oldId && <code dir="ltr">{x.oldId}</code>} {x.message} <span className="hint" dir="ltr">{x.code}{x.col ? ' · ' + x.col : ''}</span></li>
                ))}</ul>
                <div className="hint">أول 5 بس — الكل بـ«⬇️ كل الأخطاء (إكسل)».</div>
              </td></tr>
            ),
          ]
        })}</tbody>
      </table>
      {rep.todos && Object.keys(rep.todos).length > 0 && (
        <div className="card">
          <h3 style={{ marginTop: 0 }}>3️⃣ تحتاج شغل بعد النقل</h3>
          {Object.entries(rep.todos).map(([k, list]) => (
            <details key={k}>
              <summary><b>{rep.todoTitles[k] ?? k}</b> ({num(list.length)})</summary>
              <ul>{list.slice(0, 200).map((x) => <li key={x.oldId + (x.code ?? '')}>{x.code && <code dir="ltr">{x.code}</code>} {x.text}</li>)}</ul>
              {list.length > 200 && <div className="hint">… و{num(list.length - 200)} غيرهم</div>}
            </details>
          ))}
          <p className="hint">الموظف المنقول ما يدخل لحد ما تعيّن كلمة سره من <Link to="/admin/people">«الموظفين والحسابات»</Link> (كلمات السر ما تنتقل)، وصلاحياته تجي من منصبه بالهيكل الجديد (الصلاحيات القديمة ما تنتقل).</p>
        </div>
      )}
    </div>
  )
}

function Batches({ onOpen }: { onOpen: (id: string) => void }) {
  const d = useLoad(() => api<{ list: Batch[] }>('/legacy/batches'), [])
  if (d.error) return <ErrorBox error={d.error} />
  if (!d.data) return <Loading />
  if (d.data.list.length === 0) return <Empty icon="🗂️" title="ماكو دفعات للحين" reason="الدفعة تنسجل أول ما تطبّق ملفات من «📤 رفع وفحص»." />
  return (
    <table className="table">
      <thead><tr><th>الوقت</th><th>الملفات</th><th>الحالة</th><th>جديد</th><th>تحديث</th><th>أرشيف</th><th>مرفوض</th></tr></thead>
      <tbody>{d.data.list.map((b) => (
        <tr key={b.id} onClick={() => onOpen(b.id)} style={{ cursor: 'pointer' }}>
          <td>{fmtDateTime(b.appliedAt ?? b.checkedAt)}</td>
          <td>{b.uploads.map((u) => u.name).join('، ')}</td>
          <td><span className={'badge ' + (STATUS[b.status]?.[1] ?? '')}>{STATUS[b.status]?.[0] ?? b.status}</span></td>
          <td>{num(b.totals?.create)}</td><td>{num(b.totals?.update)}</td><td>{num(b.totals?.archive)}</td><td>{num(b.totals?.rejected)}</td>
        </tr>
      ))}</tbody>
    </table>
  )
}

function Reconcile() {
  const d = useLoad(() => api<{ batchId?: string; appliedAt?: string; checks: Check[]; rejected: number }>('/legacy/reconcile'), [])
  if (d.error) return <ErrorBox error={d.error} />
  if (!d.data) return <Loading />
  if (!d.data.batchId) return <Empty icon="⚖️" title="ماكو دفعة منطبقة للحين" reason="المطابقة تطلع بعد أول «✅ طبّق» من «📤 رفع وفحص»." />
  return (
    <div className="stack">
      <p className="hint">القديم من ملف التصدير (manifest) لآخر دفعة منطبقة ({fmtDateTime(d.data.appliedAt)})، والجديد محسوب هسه. الفرق يتفسّر بالصفوف المرفوضة ({num(d.data.rejected)}) أو النازلة حالة بتقرير الدفعة.</p>
      <table className="table">
        <thead><tr><th>الفحص</th><th>بالقديم</th><th>بالجديد</th><th>النتيجة</th></tr></thead>
        <tbody>{d.data.checks.map((c) => (
          <tr key={c.key}>
            <td><b>{c.label}</b><div className="hint" dir="ltr">{c.key}</div></td>
            <td>{show(c.old)}</td><td>{show(c.new)}</td>
            <td>{c.ok === true ? <span className="badge ok">✅ مطابق</span> : c.ok === false ? <span className="badge danger">❌ يختلف</span> : <span className="badge">—</span>}{c.note && <div className="hint">{c.note}</div>}</td>
          </tr>
        ))}</tbody>
      </table>
    </div>
  )
}

function Archive() {
  const [q, setQ] = useState('')
  const [term, setTerm] = useState('')
  const d = useLoad(() => (term ? api<{ list: Rec[] }>('/legacy/records?q=' + encodeURIComponent(term)) : Promise.resolve({ list: [] as Rec[] })), [term])
  return (
    <div className="stack">
      <form className="row" onSubmit={(e) => { e.preventDefault(); setTerm(q.trim()) }}>
        <input className="input" placeholder="الرقم القديم (حجز، عرض، سند…) أو كلمة من العنوان" value={q} onChange={(e) => setQ(e.target.value)} aria-label="بحث بالأرشيف" />
        <button className="btn primary" disabled={!q.trim()}>🔎 بحث</button>
      </form>
      <ErrorBox error={d.error} />
      {term && !d.data ? <Loading /> : term && d.data?.list.length === 0 ? <Empty icon="🔎" title="ماكو شي بهالرقم" reason="لا بالأرشيف ولا بالجديد — تأكد من الرقم القديم أو جرّب كلمة من العنوان." /> : (
        d.data?.list.map((r) => (
          <details key={r.entity + r.oldId} className="card">
            <summary>{r.live && <span className="badge ok">بالجديد</span>} <b>{r.title}</b> {r.oldCode && <code dir="ltr">{r.oldCode}</code>} <span className="hint">{r.occurredOn ?? ''} · {r.entity}</span></summary>
            <dl className="facts">{Object.entries(r.data).map(([k, v]) => <Fragment key={k}><dt dir="ltr">{k}</dt><dd>{v}</dd></Fragment>)}</dl>
          </details>
        ))
      )}
    </div>
  )
}
