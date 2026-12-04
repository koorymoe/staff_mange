import { useState } from 'react'
import { api, post, upload, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { useSession } from '../lib/session'
import { ErrorBox, Field, Loading, Modal, PageHead, fmtDate, fmtDateTime, today } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

// «صيت التصاميم» (rules/DESIGN-WORK.md — مسودة ت٥٩): المشروع مقسّم على تخصصات، كل تخصص مصمم وموعد،
// يرفع شغله ويرسله، ورئيس التصميم يعتمد أو يرجّع بملاحظة. المعتمد بموعده = بند «الأقسام بموعدها».

type Disc = { code: string; ar: string; icon: string }
type DFile = { id: string; title: string; url: string | null; fileId: string | null; contentType: string | null; by: string; at: string }
type Section = {
  id: string; setId: string; setCode: string; setTitle: string; project: string | null; discipline: string; label: string
  status: 'todo' | 'in_progress' | 'review' | 'approved' | 'returned'
  assigneeId: string | null; assignee: string | null; due: string | null; overdue: boolean; submittedAt: string | null
  reviewNote: string | null; reviewer: string | null; reviewedAt: string | null; files: DFile[]
}
type DSet = {
  id: string; code: string; title: string; projectId: string | null; project: string | null; customer: string | null; notes: string | null
  by: string; createdAt: string; archived: boolean; total: number; approved: number; review: number; late: number; sections?: Section[]
}
type Opt = { id: string; label: string }
type Options = { disciplines: Disc[]; designers: Opt[]; projects: Opt[] }

const STATUS: Record<Section['status'], [string, string]> = {
  todo: ['ما بلش', ''], in_progress: ['✏️ بالشغل', 'primary'], review: ['🔍 بالمراجعة', 'warn'], approved: ['✅ معتمد', 'ok'], returned: ['↩️ راجع للتعديل', 'danger'],
}
const tone = (x: Section) => (x.status === 'approved' ? 'ok' : x.overdue || x.status === 'returned' ? 'danger' : x.status === 'review' ? 'warn' : x.status === 'todo' ? 'muted' : 'info')
const discOf = (list: Disc[] | undefined, code: string) => list?.find((d) => d.code === code) ?? { code, ar: code, icon: '📐' }

function Files({ files, base, onRemove }: { files: DFile[]; base: string; onRemove?: (f: DFile) => void }) {
  if (files.length === 0) return <div className="hint">ماكو ملفات بعد</div>
  return (
    <ul className="list-rows">{files.map((f) => (
      <li key={f.id} className="spread">
        <span>{f.url ? '🔗' : f.contentType === 'application/pdf' ? '📄' : '🖼️'} <a href={f.url ?? base + f.id} target="_blank" rel="noreferrer">{f.title}</a> <span className="hint">· {f.by} · {fmtDateTime(f.at)}</span></span>
        {onRemove && <button className="btn ghost sm" onClick={() => onRemove(f)} aria-label={'شيل ' + f.title}>✕</button>}
      </li>
    ))}</ul>
  )
}

function SectionCard({ x, children, showSet, fileBase, onRemove }: { x: Section; children?: React.ReactNode; showSet?: boolean; fileBase: string; onRemove?: (f: DFile) => void }) {
  return (
    <div className={'card is-' + tone(x)} style={{ margin: 0 }}>
      <div className="spread">
        <h3 style={{ margin: 0 }}>{x.label}</h3>
        <span className="row" style={{ gap: 6 }}>{x.overdue && <span className="badge danger">⏰ فات الموعد</span>}<span className={'badge ' + STATUS[x.status][1]}>{STATUS[x.status][0]}</span></span>
      </div>
      {showSet && <div className="hint" style={{ marginTop: 4 }}><code>{x.setCode}</code> {x.setTitle}{x.project && ' · ' + x.project}</div>}
      <dl className="facts" style={{ marginTop: 8 }}>
        <dt>المصمم</dt><dd>{x.assignee ?? <span className="badge warn">بلا تكليف</span>}</dd>
        {x.due && <><dt>الموعد</dt><dd>{fmtDate(x.due)}</dd></>}
        {x.submittedAt && <><dt>انرسل</dt><dd>{fmtDateTime(x.submittedAt)}</dd></>}
        {x.reviewer && <><dt>راجعه</dt><dd>{x.reviewer} · {fmtDateTime(x.reviewedAt)}</dd></>}
      </dl>
      {x.reviewNote && <div className={'alert' + (x.status === 'returned' ? '' : ' info')} style={{ marginTop: 8, display: 'block' }}><b>ملاحظة المراجعة:</b> {x.reviewNote}</div>}
      <div style={{ marginTop: 8 }}><Files files={x.files} base={fileBase} onRemove={onRemove} /></div>
      {children && <div className="actions">{children}</div>}
    </div>
  )
}

// ── المسؤول: الصيتات ──
export function DesignSets() {
  const [archived, setArchived] = useState(false)
  const [open, setOpen] = useState<string | null>(null)
  const [adding, setAdding] = useState(false)
  const list = useLoad(() => api<{ list: DSet[] }>('/design/sets' + (archived ? '?archived=1' : '')), [archived])
  const opts = useLoad(() => api<Options>('/design/options'), [])
  return (
    <>
      <PageHead title="📐 صيت التصاميم" sub="كل مشروع إله صيت مقسّم على تخصصات: تكلّف مصمم بموعد، هو يرفع ويرسل، ورئيس التصميم يعتمد أو يرجّع.">
        <button className="btn primary" onClick={() => setAdding(true)} disabled={!opts.data}>+ صيت جديد</button>
      </PageHead>
      <div className="row" role="tablist">
        <button role="tab" aria-selected={!archived} className={'btn' + (!archived ? ' primary' : '')} onClick={() => setArchived(false)}>الفعّالة</button>
        <button role="tab" aria-selected={archived} className={'btn' + (archived ? ' primary' : '')} onClick={() => setArchived(true)}>المؤرشفة</button>
      </div>
      <ErrorBox error={list.error ?? opts.error} />
      {!list.data ? !list.error && <Loading /> : list.data.list.length === 0 ? <div className="card empty">{archived ? 'ماكو صيتات مؤرشفة' : 'ماكو صيتات — افتح أول صيت لمشروع'}</div> : (
        <div className="items">{list.data.list.map((s) => (
          <button key={s.id} className={'card is-' + (s.late > 0 ? 'danger' : s.review > 0 ? 'warn' : s.total > 0 && s.approved === s.total ? 'ok' : 'info')} style={{ margin: 0, textAlign: 'start', cursor: 'pointer' }} onClick={() => setOpen(s.id)}>
            <div className="spread"><code>{s.code}</code>{s.late > 0 && <span className="badge danger">⏰ {s.late} متأخر</span>}</div>
            <h3 style={{ margin: '8px 0 2px' }}>{s.title}</h3>
            {s.project && <div className="hint">{s.project}{s.customer && ' — ' + s.customer}</div>}
            <div className="bar" style={{ marginTop: 10 }} role="progressbar" aria-valuenow={s.approved} aria-valuemax={s.total} aria-label="المعتمد"><i className={s.total > 0 && s.approved === s.total ? 'ok' : ''} style={{ width: (s.total ? (s.approved * 100) / s.total : 0) + '%' }} /></div>
            <div className="hint" style={{ marginTop: 4 }}>{s.approved} من {s.total} معتمد{s.review > 0 && ' · ' + s.review + ' بالمراجعة'}</div>
          </button>
        ))}</div>
      )}
      {adding && opts.data && <NewSet opts={opts.data} onClose={() => setAdding(false)} onDone={(id) => { setAdding(false); list.reload(); setOpen(id) }} />}
      {open && opts.data && <SetView id={open} opts={opts.data} onClose={() => { setOpen(null); list.reload() }} />}
    </>
  )
}

function NewSet({ opts, onClose, onDone }: { opts: Options; onClose: () => void; onDone: (id: string) => void }) {
  const [f, setF] = useState({ title: '', projectId: '', notes: '' })
  const [pick, setPick] = useState<string[]>([])
  const toggle = (c: string) => setPick((p) => (p.includes(c) ? p.filter((x) => x !== c) : [...p, c]))
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      const r = await post<{ id: string }>('/design/sets', { ...f, disciplines: pick })
      toast('انفتح الصيت — كلّف المصممين')
      onDone(r.id)
    } catch (er) {
      toast(errMsg(er), true)
    }
  }
  return (
    <Modal title="صيت تصاميم جديد" onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="العنوان"><input className="input" maxLength={200} placeholder="مثلاً: بيت أبو أحمد — الطابق الأول" value={f.title} onChange={(e) => setF({ ...f, title: e.target.value })} autoFocus /></Field>
        <Field label="المشروع (اختياري)">
          <select className="input" value={f.projectId} onChange={(e) => setF({ ...f, projectId: e.target.value })}>
            <option value="">— بلا مشروع —</option>
            {opts.projects.map((p) => <option key={p.id} value={p.id}>{p.label}</option>)}
          </select>
        </Field>
        <Field label="التخصصات" hint="تكدر تضيف غيرها بعدين">
          <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(150px, 1fr))', gap: 2 }}>{opts.disciplines.map((d) => (
            <label key={d.code} className="check"><input type="checkbox" checked={pick.includes(d.code)} onChange={() => toggle(d.code)} /><span>{d.icon} {d.ar}</span></label>
          ))}</div>
        </Field>
        <Field label="ملاحظات (اختياري)"><textarea className="input" rows={2} maxLength={2000} value={f.notes} onChange={(e) => setF({ ...f, notes: e.target.value })} /></Field>
        <div className="actions"><button className="btn primary" disabled={f.title.trim().length < 2 || pick.length === 0}>فتح الصيت ({pick.length} تخصص)</button></div>
      </form>
    </Modal>
  )
}

function SetView({ id, opts, onClose }: { id: string; opts: Options; onClose: () => void }) {
  const d = useLoad(() => api<DSet>('/design/sets/' + id), [id])
  const [assigning, setAssigning] = useState<Section | null>(null)
  const run = async (p: Promise<unknown>, ok: string) => {
    try { await p; toast(ok); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  const archive = async () => {
    const reason = await askInput('أرشفة الصيت', 'السبب (يطلع من شغل المصممين، وما ينحذف)')
    if (reason) { await run(post('/design/sets/' + id + '/archive', { reason }), 'تأرشف'); onClose() }
  }
  const have = new Set(d.data?.sections?.map((x) => x.discipline))
  const missing = opts.disciplines.filter((x) => !have.has(x.code))
  return (
    <Modal title={d.data ? d.data.code + ' — ' + d.data.title : 'الصيت'} onClose={onClose}>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : (
        <div className="stack">
          {(d.data.project || d.data.notes) && <dl className="facts">{d.data.project && <><dt>المشروع</dt><dd>{d.data.project}{d.data.customer && ' — ' + d.data.customer}</dd></>}{d.data.notes && <><dt>ملاحظات</dt><dd>{d.data.notes}</dd></>}</dl>}
          <div className="items">{d.data.sections?.map((x) => (
            <SectionCard key={x.id} x={x} fileBase="/api/v1/design/files/">
              {!d.data!.archived && x.status !== 'approved' && x.status !== 'review' && <button className="btn sm" onClick={() => setAssigning(x)}>{x.assignee ? '🔁 تبديل / موعد' : '👤 تكليف'}</button>}
            </SectionCard>
          ))}</div>
          {!d.data.archived && (
            <div className="actions">
              {missing.length > 0 && (
                <select className="input" value="" onChange={(e) => e.target.value && run(post('/design/sets/' + id + '/disciplines', { code: e.target.value }), 'انضاف التخصص')} aria-label="إضافة تخصص">
                  <option value="">+ تخصص…</option>
                  {missing.map((m) => <option key={m.code} value={m.code}>{m.icon} {m.ar}</option>)}
                </select>
              )}
              <button className="btn ghost danger" onClick={archive}>أرشفة الصيت</button>
            </div>
          )}
        </div>
      )}
      {assigning && <AssignForm x={assigning} opts={opts} onClose={() => setAssigning(null)} onDone={() => { setAssigning(null); d.reload() }} />}
    </Modal>
  )
}

function AssignForm({ x, opts, onClose, onDone }: { x: Section; opts: Options; onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ assigneeId: x.assigneeId ?? '', due: x.due ?? '', reason: '' })
  const d = discOf(opts.disciplines, x.discipline)
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/design/sections/' + x.id + '/assign', f)
      toast('انكلّف — المصمم تبلّغ')
      onDone()
    } catch (er) {
      toast(errMsg(er), true)
    }
  }
  return (
    <Modal title={'تكليف ' + d.icon + ' ' + d.ar} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        {opts.designers.length === 0 && <div className="alert warn">ماكو أحد عنده صلاحية «مصمم» (design.work) — امنحها من الأدوار أول.</div>}
        <Field label="المصمم">
          <select className="input" value={f.assigneeId} onChange={(e) => setF({ ...f, assigneeId: e.target.value })}>
            <option value="">— اختار —</option>
            {opts.designers.map((o) => <option key={o.id} value={o.id}>{o.label}</option>)}
          </select>
        </Field>
        <Field label="الموعد" hint="آخر يوم للإرسال — بعده يتنبّه ويحسب بالتقييم"><input className="input" type="date" min={today()} value={f.due} onChange={(e) => setF({ ...f, due: e.target.value })} /></Field>
        {x.assigneeId && <Field label="سبب التبديل" hint="مطلوب — التكليف يأثر على تقييم المصمم"><input className="input" value={f.reason} onChange={(e) => setF({ ...f, reason: e.target.value })} /></Field>}
        <div className="actions"><button className="btn primary" disabled={!f.assigneeId || !f.due}>حفظ</button></div>
      </form>
    </Modal>
  )
}

// ── رئيس التصميم: المراجعة ──
export function DesignReview() {
  const me = useSession().me.id
  const d = useLoad(() => api<{ list: Section[] }>('/design/review'), [])
  const [pending, setPending] = useState(true)
  const decide = async (x: Section, decision: 'approve' | 'return') => {
    let note = ''
    if (decision === 'return') {
      const v = await askInput('إرجاع للتعديل', 'شنو يتعدل؟ (توصل للمصمم)', 5)
      if (!v) return
      note = v
    }
    try {
      await post('/design/review/' + x.id, { decision, note })
      toast(decision === 'approve' ? 'انعتمد ✅' : 'رجع للمصمم')
      d.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const list = d.data?.list.filter((x) => (pending ? x.status === 'review' : x.status !== 'review')) ?? []
  return (
    <>
      <PageHead title="🔍 مراجعة التصاميم" sub="شوف الملفات وقرر: اعتماد، أو إرجاع بملاحظة واضحة. المعتمد يرجع إذا طلع بيه شي." />
      <div className="row" role="tablist">
        <button role="tab" aria-selected={pending} className={'btn' + (pending ? ' primary' : '')} onClick={() => setPending(true)}>تنتظر{d.data ? ' (' + d.data.list.filter((x) => x.status === 'review').length + ')' : ''}</button>
        <button role="tab" aria-selected={!pending} className={'btn' + (!pending ? ' primary' : '')} onClick={() => setPending(false)}>المحسومة (14 يوم)</button>
      </div>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : list.length === 0 ? <div className="card empty">{pending ? '✅ ماكو شي ينتظر مراجعة' : 'ماكو'}</div> : (
        <div className="items">{list.map((x) => (
          <SectionCard key={x.id} x={x} showSet fileBase="/api/v1/design/review/files/">
            {x.assigneeId === me && <span className="hint">شغلك — غيرك يراجعه</span>}
            {x.assigneeId !== me && x.status === 'review' && <button className="btn primary" onClick={() => decide(x, 'approve')}>✅ اعتماد</button>}
            {x.assigneeId !== me && (x.status === 'review' || x.status === 'approved') && <button className="btn danger" onClick={() => decide(x, 'return')}>↩️ إرجاع للتعديل</button>}
          </SectionCard>
        ))}</div>
      )}
    </>
  )
}

// ── المصمم: تصاميمي ──
export function MyDesigns() {
  const d = useLoad(() => api<{ list: Section[] }>('/me/designs'), [])
  const [linkFor, setLinkFor] = useState<Section | null>(null)
  const run = async (p: Promise<unknown>, ok: string) => {
    try { await p; toast(ok); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  const file = (x: Section) => (e: React.ChangeEvent<HTMLInputElement>) => {
    const f = e.target.files?.[0]
    e.target.value = ''
    if (!f) return
    const fd = new FormData()
    fd.append('file', f)
    fd.append('title', f.name)
    run(upload('/me/designs/' + x.id + '/file', fd), 'انرفع الملف')
  }
  const remove = async (f: DFile) => {
    const reason = await askInput('شيل «' + f.title + '»', 'السبب (يبقى بالسجل)')
    if (reason) run(post('/me/designs/files/' + f.id + '/remove', { reason }), 'انشال')
  }
  const editable = (x: Section) => x.status !== 'review' && x.status !== 'approved'
  return (
    <>
      <PageHead title="✏️ تصاميمي" sub="التخصصات المكلّف بيها. ارفع الشغل (صورة، PDF، أو رابط الأداة) واضغط «إرسال للمراجعة» قبل الموعد." />
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.length === 0 ? <div className="card empty">ماكو تصاميم مكلّف بيها هسه</div> : (
        <div className="items">{d.data.list.map((x) => (
            <SectionCard key={x.id} x={x} showSet fileBase="/api/v1/me/designs/files/" onRemove={editable(x) ? remove : undefined}>
              {editable(x) && <>
                <label className="btn">📎 ملف<input type="file" accept="image/*,application/pdf" hidden onChange={file(x)} /></label>
                <button className="btn" onClick={() => setLinkFor(x)}>🔗 رابط</button>
                <button className="btn primary" disabled={x.files.length === 0} onClick={() => run(post('/me/designs/' + x.id + '/submit'), 'انرسل للمراجعة')}>📤 إرسال للمراجعة</button>
              </>}
            </SectionCard>
        ))}</div>
      )}
      {linkFor && <LinkForm x={linkFor} onClose={() => setLinkFor(null)} onDone={() => { setLinkFor(null); d.reload() }} />}
    </>
  )
}

function LinkForm({ x, onClose, onDone }: { x: Section; onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ title: '', url: '' })
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/me/designs/' + x.id + '/link', f)
      toast('انضاف الرابط')
      onDone()
    } catch (er) {
      toast(errMsg(er), true)
    }
  }
  return (
    <Modal title="رابط الشغل" onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="الرابط" hint="لازم يبدي بـ https://"><input className="input" dir="ltr" type="url" placeholder="https://" value={f.url} onChange={(e) => setF({ ...f, url: e.target.value })} autoFocus /></Field>
        <Field label="العنوان (اختياري)"><input className="input" maxLength={200} value={f.title} onChange={(e) => setF({ ...f, title: e.target.value })} /></Field>
        <div className="actions"><button className="btn primary" disabled={!f.url.startsWith('https://')}>إضافة</button></div>
      </form>
    </Modal>
  )
}
