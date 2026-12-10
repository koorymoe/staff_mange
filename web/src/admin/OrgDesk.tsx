import { useEffect, useRef, useState, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { api, errMsg, post, put } from '../lib/api'
import { thisMonth } from '../lib/time'
import { Empty, PageHead } from '../ui/kit'
import { DirectiveManager, MyDirectives, OfficeOutputs } from './OrgDirectives'
import './OrgDesk.css'

// ═══ «🏛️ مكتب الإدارة» — نقل OrgDeskPage القديم بنفس شكله (دازاي 12-09) ═══
// نفس الأقراص: المشاكل، خطة التحسين، تطوير الوحدات، التوجيهات، المخرجات، الصلاحيات (DOA)، الفريق.
// الفرق عن القديم: الإدارة = أي وحدة بالهيكل الفعّال (مو قائمة ثابتة)، والصلاحية من المحرك (مو «مدير/نائب» بالكود)،
// وخطط الشهر نفسها خطط «تطوير الوحدة» (مكان واحد للخطة)، وجدول الصلاحيات يتبدّل بلا حذف.

type Unit = { id: string; name: string; type?: string }
type Severity = 'low' | 'medium' | 'high'
type Status = 'open' | 'in_progress' | 'resolved'
type Issue = {
  id: string; unitId: string; unitName: string; title: string; problem: string; impact: string
  scope: 'specific' | 'general'; clauseId: string | null; clause: string | null; severity: Severity; status: Status
  resolution: string | null; solutionPlan: string | null; authorId: string; authorName: string; createdAt: string
}
type Comment = { id: number; issueId: string; authorName: string; text: string; createdAt: string }
type AuthorityRow = { decision: string; mode: 'decide' | 'escalate'; limitIQD: number | null }
type Member = { unitId: string; unitName: string; position: string; kind: string; leadership: boolean; acting: boolean; name: string }
type PlanRow = { unitId: string; unitName: string; planId: string | null; status: 'none' | 'draft' | 'submitted' | 'approved' | 'returned'; items: number; done: number; late: number; progress: number }
type Clause = { id: string; article: number; articleTitle: string; no: number; title: string }
type Desk = {
  unit: Unit; children: Unit[]; month: string; canManage: boolean; canAuthority: boolean
  issues: Issue[]; comments: Comment[]; authority: AuthorityRow[]; team: Member[]; plans: PlanRow[]; clauses: Clause[]
}
type Tab = 'mine' | 'issues' | 'plan' | 'units' | 'directives' | 'outputs' | 'authority' | 'team'
type ModalKind = { kind: 'issue' } | { kind: 'status'; issue: Issue } | { kind: 'solution'; issue: Issue } | { kind: 'authority' }

const SEVERITY: Record<Severity, string> = { high: 'عالية', medium: 'متوسطة', low: 'واطية' }
const STATUSES: Record<Status, string> = { open: 'مفتوحة', in_progress: 'قيد المعالجة', resolved: 'انحلت' }
const PLAN_STATUS: Record<PlanRow['status'], string> = { none: 'ماكو خطة', draft: 'مسودة', submitted: 'مرفوعة', approved: 'معتمدة', returned: 'مرجعة للتعديل' }
const PLAN_CLASS: Record<PlanRow['status'], string> = { none: '', draft: '', submitted: 'plan-SUBMITTED', approved: 'plan-APPROVED', returned: 'plan-RETURNED' }
const SEV_CLASS: Record<Severity, string> = { high: 'HIGH', medium: 'MEDIUM', low: 'LOW' }
const ST_CLASS: Record<Status, string> = { open: 'OPEN', in_progress: 'IN_PROGRESS', resolved: 'RESOLVED' }

const num = (n: number) => new Intl.NumberFormat('ar-IQ', { maximumFractionDigits: 2 }).format(n)
const date = (v: string) => {
  const d = new Date(v)
  return Number.isNaN(d.getTime()) ? 'التاريخ مو متوفر' : new Intl.DateTimeFormat('ar-IQ', { timeZone: 'Asia/Baghdad', dateStyle: 'medium', timeStyle: 'short' }).format(d)
}
const field = (d: FormData, k: string) => String(d.get(k) ?? '').trim()
// نفس orgIQD القديم: أرقام عربية/فارسية، فواصل، والسقف كامل بالدينار
const iqd = (raw: string) => {
  const text = raw.replace(/[٠-٩]/g, (d) => String(d.charCodeAt(0) - 1632)).replace(/[۰-۹]/g, (d) => String(d.charCodeAt(0) - 1776)).replace(/[,٬\s]/g, '')
  const value = Number(text)
  return { value, valid: /^\d+$/.test(text) && Number.isSafeInteger(value), small: value > 0 && value < 1000 }
}

export default function OrgDesk() {
  const [desks, setDesks] = useState<Unit[] | null>(null)
  const [listError, setListError] = useState('')
  const [unit, setUnit] = useState(() => new URLSearchParams(window.location.search).get('unit') ?? '')
  const [month, setMonth] = useState(thisMonth())
  const [tab, setTab] = useState<Tab>('issues')
  useEffect(() => {
    let alive = true
    api<{ list: Unit[] }>('/orgdesk')
      .then((r) => {
        if (!alive) return
        setDesks(r.list)
        setUnit((u) => u || (r.list.find((x) => x.type === 'إدارة') ?? r.list[0])?.id || '')
      })
      .catch((e) => alive && setListError(errMsg(e)))
    return () => {
      alive = false
    }
  }, [])
  const groups = [...new Set((desks ?? []).map((d) => d.type ?? ''))]
  return (
    <main className="org-ui desk-page" dir="rtl">
      <PageHead icon={false} title="🏛️ مكتب الإدارة" sub="الأماني · مسؤولية وخطة ونتيجة">
        <div className="org-filters">
          <label>
            الإدارة
            <select className="org-select" aria-label="اختيار الإدارة" value={unit} onChange={(e) => setUnit(e.target.value)}>
              <option value="">اختار إدارة</option>
              {groups.map((g) => (
                <optgroup key={g} label={g}>
                  {(desks ?? []).filter((d) => (d.type ?? '') === g).map((d) => <option key={d.id} value={d.id}>{d.name}</option>)}
                </optgroup>
              ))}
            </select>
          </label>
          <label>
            الشهر
            <input type="month" aria-label="الشهر" required value={month} onChange={(e) => /^\d{4}-(0[1-9]|1[0-2])$/.test(e.target.value) && setMonth(e.target.value)} />
          </label>
        </div>
      </PageHead>
      {listError && <p role="alert" className="org-error">تعذّر جلب الإدارات: {listError}</p>}
      {!unit ? (
        <section className="org-panel">
          <h2>اختار المكتب الي تريد تراجعه</h2>
          {!desks && !listError && <p role="status">دا أجيب الإدارات…</p>}
          {desks && !desks.length && <Empty bare title="ماكو إدارات بالهيكل الفعّال" reason="فعّل نسخة الهيكل التنظيمي أول، وبعدين يطلع مكتب لكل إدارة." />}
          <div className="desk-directory">
            {(desks ?? []).map((d) => <button key={d.id} type="button" onClick={() => setUnit(d.id)}>{d.name} ←</button>)}
          </div>
        </section>
      ) : (
        <DeskContent key={`${unit}:${month}`} id={unit} month={month} tab={tab} setTab={setTab} />
      )}
    </main>
  )
}

function DeskContent({ id, month, tab, setTab }: { id: string; month: string; tab: Tab; setTab: (t: Tab) => void }) {
  const [data, setData] = useState<Desk | null>(null)
  const [error, setError] = useState('')
  const [reload, setReload] = useState(0)
  const [modal, setModal] = useState<ModalKind | null>(null)
  const [notice, setNotice] = useState('')
  useEffect(() => {
    let alive = true
    api<Desk>(`/orgdesk/units/${encodeURIComponent(id)}?month=${month}`)
      .then((r) => {
        if (alive) {
          setData(r)
          setError('')
        }
      })
      .catch((e) => alive && setError(errMsg(e)))
    return () => {
      alive = false
    }
  }, [id, month, reload])
  const refresh = () => {
    setError('')
    setReload((n) => n + 1)
  }
  const saved = () => {
    setModal(null)
    setNotice('انحفظ التغيير.')
    refresh()
  }
  if (error) return <p role="alert" className="org-error">{error} <button onClick={refresh}>أعد المحاولة</button></p>
  if (!data) return <p role="status">دا أجيب مكتب الإدارة…</p>
  const issues = data.issues
  const own = data.plans.find((p) => p.unitId === data.unit.id)
  const unitPlans = data.plans.filter((p) => p.unitId !== data.unit.id)
  const tabs: [Tab, string][] = [
    ['mine', '🏛️ مكاني'],
    ['issues', 'المشاكل'],
    ['plan', 'خطة التحسين'],
    ['units', 'تطوير الوحدات'],
    ['directives', 'التوجيهات'],
    ['outputs', 'المخرجات'],
    ['authority', 'الصلاحيات (DOA)'],
    ['team', 'الفريق'],
  ]
  return (
    <>
      <section className="desk-intro org-panel">
        <div>
          <h2>{data.unit.name}</h2>
          <p>{data.unit.type} · {data.children.length ? `${num(data.children.length)} وحدات تحتها` : 'بلا وحدات تحتها'}</p>
        </div>
        <span className="desk-badge">{data.canManage ? 'تدير حالات المشاكل وخطة الحل' : 'للقراءة، الإبلاغ والتعليق'}</span>
      </section>
      {notice && <p role="status" className="org-notice">{notice}</p>}
      <nav className="desk-tabs" aria-label="أقسام مكتب الإدارة">
        {tabs.map(([key, label]) => (
          <button key={key} aria-pressed={tab === key} onClick={() => setTab(key)}>{label}</button>
        ))}
      </nav>

      {tab === 'mine' && <MyDirectives />}
      {tab === 'directives' && (data.canManage ? <DirectiveManager unit={data.unit} children={data.children} clauses={data.clauses} /> : (
        <section className="org-panel"><Empty bare icon="📌" title="التوجيهات يصدرها مدير الإدارة" reason="التوجيهات الموجهة إلك تلگاها بتبويب «مكاني» وتقرّ بيها هناك." /></section>))}
      {tab === 'outputs' && (data.canManage ? <OfficeOutputs unit={data.unit} children={data.children} month={data.month} /> : (
        <section className="org-panel"><Empty bare icon="🎯" title="المخرجات لمدير الإدارة" reason="بيها درجات الناس، فتطلع للي يدير الإدارة أو الوحدة بس." /></section>))}

      {tab === 'issues' && (
        <>
          <div className="org-toolbar">
            <h2>المشاكل · {num(issues.length)}</h2>
            <button className="org-primary" onClick={() => setModal({ kind: 'issue' })}>+ مشكلة جديدة</button>
          </div>
          <div className="desk-cards">
            {issues.map((issue) => (
              <article key={issue.id} className={`desk-issue severity-${SEV_CLASS[issue.severity]}`}>
                <header>
                  <span className={`desk-badge severity-${SEV_CLASS[issue.severity]}`}>{SEVERITY[issue.severity]}</span>
                  <span className={`desk-badge status-${ST_CLASS[issue.status]}`}>{STATUSES[issue.status]}</span>
                </header>
                <h3>{issue.title}</h3>
                <h4>المشكلة</h4>
                <p>{issue.problem}</p>
                <h4>مضارها</h4>
                <p>{issue.impact || 'ما مذكورة'}</p>
                <p className="desk-meta">
                  {issue.scope === 'general' ? 'عامة' : 'خاصة'}
                  {issue.unitId !== data.unit.id && ` · ${issue.unitName}`}
                </p>
                {issue.clause && <p className="desk-principle">{issue.clause}</p>}
                <p className="desk-meta">كتبها: {issue.authorName} · {date(issue.createdAt)}</p>
                {issue.resolution && <p className="desk-resolution">الحل: {issue.resolution}</p>}
                {issue.solutionPlan && (
                  <section className="desk-solution">
                    <h4>خطة الحل</h4>
                    <p>{issue.solutionPlan}</p>
                  </section>
                )}
                <div className="org-actions">
                  <button onClick={() => setModal({ kind: 'solution', issue })}>خطة الحل</button>
                  {data.canManage && <button onClick={() => setModal({ kind: 'status', issue })}>تغيير الحالة</button>}
                </div>
                <Comments issue={issue.id} comments={data.comments} saved={saved} />
              </article>
            ))}
          </div>
          {!issues.length && <Empty bare title="ماكو مشاكل مسجلة" reason="إذا شايف شي يحتاج تحسين، بلّغ عنه." />}
        </>
      )}

      {tab === 'plan' &&
        (own && own.planId ? (
          <>
            <section className="org-panel desk-plan-heading">
              <ProgressRing value={own.progress} />
              <div>
                <h2>خطة {data.unit.name}</h2>
                <p>خطة {data.month}</p>
                <p className={`desk-plan-status ${PLAN_CLASS[own.status]}`}>{PLAN_STATUS[own.status]}</p>
                <p className="desk-meta">
                  {num(own.items)} بند · {num(own.done)} خلص{own.late > 0 && ` · ${num(own.late)} متأخر`}
                </p>
                <div className="org-actions">
                  <Link className="org-primary" to="/admin/devplans">افتح الخطة وبنودها</Link>
                  <Link to="/admin/devplans-review">اعتماد خطط الوحدات</Link>
                </div>
              </div>
            </section>
          </>
        ) : (
          <section className="org-panel">
            <Empty bare title="بعد ماكو خطة لهالشهر" reason="المشاكل تنحط بخطوات قابلة للقياس، والنسبة تبين من النتيجة. الخطة تنكتب من «تطوير الوحدة» وتنرفع للاعتماد." action={<Link className="org-primary" to="/admin/devplans">ابدي خطة هالشهر</Link>} />
          </section>
        ))}

      {tab === 'units' && (
        <section className="org-panel desk-unit-summary">
          <h2>تطوير الوحدات · {data.month}</h2>
          {unitPlans.map((p) => (
            <article key={p.unitId} className="desk-plan-row">
              <div>
                <h3>{p.unitName}</h3>
                <p className="desk-meta">
                  <span className={`desk-plan-status ${PLAN_CLASS[p.status]}`}>{PLAN_STATUS[p.status]}</span>
                  {p.planId && ` · ${num(p.items)} بند · ${num(p.done)} خلص${p.late ? ` · ${num(p.late)} متأخر` : ''}`}
                </p>
                {p.planId && <progress max={100} value={p.progress} aria-label={`تقدّم ${p.unitName}`} />}
              </div>
              <strong>{p.planId ? `${num(p.progress)}%` : '—'}</strong>
            </article>
          ))}
          {!unitPlans.length && <Empty bare title="ماكو وحدات تحت هالإدارة" reason="الوحدات تنضاف من الهيكل التنظيمي." />}
          {unitPlans.some((p) => p.status === 'submitted') && <Link className="org-primary" to="/admin/devplans-review">راجع الخطط المرفوعة</Link>}
        </section>
      )}

      {tab === 'authority' && (
        <section className="org-panel">
          <div className="org-toolbar">
            <div>
              <h2>جدول الصلاحيات (DOA)</h2>
              <p>شنو تقرر لحالك، وشنو ترفعه للإدارة.</p>
            </div>
            {data.canAuthority && <button className="org-primary" onClick={() => setModal({ kind: 'authority' })}>تعديل جدول الصلاحيات</button>}
          </div>
          <div className="org-table-wrap">
            <table>
              <thead>
                <tr><th>القرار</th><th>طريقة الحسم</th><th>السقف بالدينار</th></tr>
              </thead>
              <tbody>
                {data.authority.map((r, i) => (
                  <tr key={`${r.decision}:${i}`}>
                    <td>{r.decision}</td>
                    <td>{r.mode === 'decide' ? 'يقرر لحاله' : 'يرفعه'}</td>
                    <td>{r.limitIQD == null ? 'ما محدد' : <bdi>{new Intl.NumberFormat('en-US').format(r.limitIQD)} د.ع</bdi>}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {!data.authority.length && <Empty bare title="بعد ما محدد جدول صلاحيات لهالإدارة" reason={data.canAuthority ? 'اضغط «تعديل جدول الصلاحيات» وضيف القرارات.' : 'التعديل للي عنده صلاحية جدول الصلاحيات.'} />}
          {!data.canAuthority && <p className="desk-meta">الجدول مرجع مكتوب للمدير وماتركس وكمال: «يقرر» يحسمه المدير لحد السقف، و«يرفع» لازم يرفعه للإدارة.</p>}
        </section>
      )}

      {tab === 'team' && <Team data={data} />}

      {modal?.kind === 'issue' && <IssueEditor data={data} close={() => setModal(null)} saved={saved} />}
      {modal?.kind === 'status' && <StatusEditor issue={modal.issue} close={() => setModal(null)} saved={saved} />}
      {modal?.kind === 'solution' && <SolutionEditor issue={modal.issue} close={() => setModal(null)} saved={saved} />}
      {modal?.kind === 'authority' && <AuthorityEditor id={data.unit.id} rows={data.authority} close={() => setModal(null)} saved={saved} />}
    </>
  )
}


function ProgressRing({ value }: { value: number }) {
  const v = Math.min(100, Math.max(0, Number.isFinite(value) ? value : 0))
  const r = 64
  const c = 2 * Math.PI * r
  return (
    <div className="desk-ring" role="img" aria-label={`نسبة الإنجاز ${v}%`}>
      <svg viewBox="0 0 155 155">
        <circle className="desk-ring-track" cx="77.5" cy="77.5" r={r} />
        <circle className="desk-ring-value" cx="77.5" cy="77.5" r={r} strokeDasharray={c} strokeDashoffset={c - (c * v) / 100} transform="rotate(-90 77.5 77.5)" />
      </svg>
      <span>
        {num(v)}%<small>الإنجاز</small>
      </span>
    </div>
  )
}

function Team({ data }: { data: Desk }) {
  const units = [data.unit, ...data.children]
  return (
    <div className="desk-cards">
      {units.map((u) => {
        const people = data.team.filter((m) => m.unitId === u.id)
        const heads = people.filter((m) => m.leadership)
        const members = people.filter((m) => !m.leadership)
        return (
          <section className="org-panel" key={u.id}>
            <h3>{u.name}</h3>
            {(
              [
                ['المسؤولين', heads, 'بلا مسؤول'],
                ['الأعضاء', members, 'بلا أعضاء'],
              ] as const
            ).map(([label, list, none]) => (
              <div className="desk-team-position" key={label}>
                <h4>{label}</h4>
                {list.length ? (
                  <ul>
                    {list.map((p, i) => (
                      <li key={`${p.name}:${p.position}:${i}`}>
                        {p.name} · {p.position}
                        {p.acting && ' · بالوكالة'}
                      </li>
                    ))}
                  </ul>
                ) : (
                  <p className="desk-meta">{none}</p>
                )}
              </div>
            ))}
          </section>
        )
      })}
    </div>
  )
}

function Comments({ issue, comments, saved }: { issue: string; comments: Comment[]; saved: () => void }) {
  const [text, setText] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const lock = useRef(false)
  async function submit() {
    if (lock.current || text.trim().length < 2) return
    lock.current = true
    setBusy(true)
    setError('')
    try {
      await post(`/orgdesk/issues/${encodeURIComponent(issue)}/comments`, { text: text.trim() })
      setText('')
      saved()
    } catch (e) {
      setError(errMsg(e))
    } finally {
      lock.current = false
      setBusy(false)
    }
  }
  return (
    <section className="desk-comments" aria-label="التعليقات">
      <h4>التعليقات</h4>
      {comments
        .filter((c) => c.issueId === issue)
        .map((c) => (
          <div className="desk-comment" key={c.id}>
            <strong>{c.authorName}</strong>
            <small>{date(c.createdAt)}</small>
            <p>{c.text}</p>
          </div>
        ))}
      <form
        onSubmit={(e) => {
          e.preventDefault()
          void submit()
        }}
      >
        <label>
          تعليق جديد
          <textarea minLength={2} required disabled={busy} value={text} onChange={(e) => setText(e.target.value)} rows={2} />
        </label>
        {error && <p className="org-error" role="alert">{error}</p>}
        <button disabled={busy || text.trim().length < 2}>{busy ? 'دا أرسل…' : 'أضف التعليق'}</button>
      </form>
    </section>
  )
}

function DeskForm({ title, children, close, saved, submit, label = 'حفظ' }: { title: string; children: ReactNode; close: () => void; saved: () => void; submit: (d: FormData) => Promise<unknown>; label?: string }) {
  const ref = useRef<HTMLDialogElement>(null)
  const lock = useRef(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  useEffect(() => {
    const previous = document.activeElement as HTMLElement | null
    const dialog = ref.current
    const overflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    dialog?.showModal()
    return () => {
      dialog?.close()
      document.body.style.overflow = overflow
      if (previous?.isConnected) previous.focus()
    }
  }, [])
  async function save(form: HTMLFormElement) {
    if (lock.current) return
    lock.current = true
    setError('')
    setBusy(true)
    try {
      await submit(new FormData(form))
      saved()
    } catch (e) {
      setError(errMsg(e))
    } finally {
      lock.current = false
      setBusy(false)
    }
  }
  return (
    <dialog
      ref={ref}
      className="org-ui org-dialog desk-dialog"
      dir="rtl"
      aria-label={title}
      onCancel={(e) => {
        e.preventDefault()
        if (!busy) close()
      }}
    >
      <header className="org-toolbar">
        <h2>{title}</h2>
        <button disabled={busy} type="button" aria-label="إغلاق النافذة" onClick={close}>✕</button>
      </header>
      <form
        onSubmit={(e) => {
          e.preventDefault()
          void save(e.currentTarget)
        }}
      >
        <fieldset disabled={busy}>
          {children}
          {error && <p role="alert" className="org-error">{error}</p>}
          <div className="org-actions">
            <button type="submit" className="org-primary" disabled={busy}>{busy ? 'دا أحفظ…' : label}</button>
            <button type="button" onClick={close}>إلغاء</button>
          </div>
        </fieldset>
      </form>
    </dialog>
  )
}

function IssueEditor({ data, close, saved }: { data: Desk; close: () => void; saved: () => void }) {
  const articles = [...new Map(data.clauses.map((c) => [c.article, c.articleTitle])).entries()].sort(([a], [b]) => a - b)
  return (
    <DeskForm
      title="مشكلة جديدة"
      close={close}
      saved={saved}
      submit={(d) =>
        post('/orgdesk/issues', {
          unitId: field(d, 'unitId') || data.unit.id,
          title: field(d, 'title'),
          problem: field(d, 'problem'),
          impact: field(d, 'impact'),
          scope: field(d, 'scope'),
          clauseId: field(d, 'clauseId') || null,
          severity: field(d, 'severity'),
          solutionPlan: field(d, 'solutionPlan'),
        })
      }
    >
      <label>
        عنوان المشكلة
        <input name="title" minLength={3} required />
      </label>
      <label>
        شرح المشكلة
        <textarea name="problem" minLength={10} required rows={3} />
      </label>
      <label>
        مضارها
        <textarea name="impact" required rows={2} />
      </label>
      <label>
        خطة الحل (اختياري)
        <textarea name="solutionPlan" rows={3} />
      </label>
      <label>
        الوحدة
        <select name="unitId" aria-label="الوحدة">
          <option value="">على مستوى الإدارة</option>
          {data.children.map((u) => <option key={u.id} value={u.id}>{u.name}</option>)}
        </select>
      </label>
      <label>
        النطاق
        <select name="scope" aria-label="النطاق">
          <option value="specific">خاصة</option>
          <option value="general">عامة</option>
        </select>
      </label>
      <label>
        فقرة لائحة العمل
        <select name="clauseId" aria-label="فقرة لائحة العمل">
          <option value="">مو محددة</option>
          {articles.map(([article, title]) => (
            <optgroup key={article} label={`المادة ${article}: ${title}`}>
              {data.clauses.filter((c) => c.article === article).map((c) => <option key={c.id} value={c.id}>م{c.article}/{c.no} · {c.title}</option>)}
            </optgroup>
          ))}
        </select>
      </label>
      <label>
        الخطورة
        <select name="severity" aria-label="الخطورة" defaultValue="medium">
          <option value="low">واطية</option>
          <option value="medium">متوسطة</option>
          <option value="high">عالية</option>
        </select>
      </label>
    </DeskForm>
  )
}

function StatusEditor({ issue, close, saved }: { issue: Issue; close: () => void; saved: () => void }) {
  const [status, setStatus] = useState<Status>(issue.status)
  return (
    <DeskForm
      title="تغيير حالة المشكلة"
      close={close}
      saved={saved}
      submit={async (d) => {
        if (status === 'resolved' && !field(d, 'resolution')) throw new Error('اشرح شلون انحلت المشكلة.')
        return post(`/orgdesk/issues/${encodeURIComponent(issue.id)}/status`, { status, resolution: field(d, 'resolution') })
      }}
    >
      <h3>{issue.title}</h3>
      <label>
        الحالة
        <select aria-label="الحالة" value={status} onChange={(e) => setStatus(e.target.value as Status)}>
          {Object.entries(STATUSES).map(([k, l]) => <option value={k} key={k}>{l}</option>)}
        </select>
      </label>
      <label>
        شرح الحل{status !== 'resolved' && ' (اختياري)'}
        <textarea name="resolution" required={status === 'resolved'} defaultValue={issue.resolution ?? ''} rows={4} />
      </label>
    </DeskForm>
  )
}

function SolutionEditor({ issue, close, saved }: { issue: Issue; close: () => void; saved: () => void }) {
  return (
    <DeskForm
      title="خطة الحل"
      close={close}
      saved={saved}
      submit={async (d) => {
        const plan = field(d, 'plan')
        if ([...plan].length < 10) throw new Error('اكتب خطة الحل (١٠ حروف على الأقل)')
        return put(`/orgdesk/issues/${encodeURIComponent(issue.id)}/solution`, { plan })
      }}
    >
      <h3>{issue.title}</h3>
      <label>
        خطة الحل
        <textarea name="plan" aria-label="خطة الحل" required minLength={10} rows={5} defaultValue={issue.solutionPlan ?? ''} />
      </label>
    </DeskForm>
  )
}

function AuthorityEditor({ id, rows, close, saved }: { id: string; rows: AuthorityRow[]; close: () => void; saved: () => void }) {
  const [draft, setDraft] = useState(() => rows.map((r, i) => ({ ...r, key: `old-${i}`, amount: r.limitIQD == null ? '' : new Intl.NumberFormat('en-US').format(r.limitIQD) })))
  const edit = (key: string, patch: Partial<(typeof draft)[number]>) => setDraft((d) => d.map((row) => (row.key === key ? { ...row, ...patch } : row)))
  return (
    <DeskForm
      title="تعديل جدول الصلاحيات"
      close={close}
      saved={saved}
      submit={async () => {
        const out = draft.map((r) => {
          const n = iqd(r.amount)
          if (!r.decision.trim()) throw new Error('اكتب القرار أو شيل الصف الفارغ.')
          if (r.amount.trim() && (!n.valid || n.small)) throw new Error('اكتب السقف كامل بالدينار، بلا كسور أو اختصار ألوف.')
          return { decision: r.decision.trim(), mode: r.mode, limitIQD: r.amount.trim() ? n.value : null }
        })
        return put(`/orgdesk/units/${encodeURIComponent(id)}/authority`, { rows: out })
      }}
    >
      <p className="org-warning">الحفظ يبدّل الجدول كله. الصف الي تشيله هنا يطلع من الجدول عند الحفظ (ويبقى بالسجل).</p>
      {draft.map((r, i) => (
        <section className="desk-authority-row" key={r.key}>
          <label>
            القرار {i + 1}
            <input required value={r.decision} onChange={(e) => edit(r.key, { decision: e.target.value })} />
          </label>
          <label>
            طريقة الحسم
            <select aria-label={`طريقة الحسم ${i + 1}`} value={r.mode} onChange={(e) => edit(r.key, { mode: e.target.value as AuthorityRow['mode'] })}>
              <option value="decide">يقرر لحاله</option>
              <option value="escalate">يرفعه</option>
            </select>
          </label>
          <label>
            السقف بالدينار {i + 1}
            <input
              inputMode="numeric"
              dir="ltr"
              value={r.amount}
              placeholder="فاضي = ما محدد"
              onChange={(e) => {
                const n = iqd(e.target.value)
                edit(r.key, { amount: n.valid ? new Intl.NumberFormat('en-US').format(n.value) : e.target.value })
              }}
            />
          </label>
          {r.amount.trim() && (!iqd(r.amount).valid || iqd(r.amount).small) && <p role="alert" className="org-warning">اكتب المبلغ كامل مثل 50,000؛ الصفر مسموح.</p>}
          <button type="button" className="org-danger" onClick={() => setDraft((d) => d.filter((row) => row.key !== r.key))}>شيل الصف {i + 1}</button>
        </section>
      ))}
      <button type="button" onClick={() => setDraft((d) => [...d, { key: crypto.randomUUID(), decision: '', mode: 'decide', limitIQD: null, amount: '' }])}>+ إضافة صف</button>
      <label className="desk-check">
        <input type="checkbox" required />
        راجعت الجدول وأوافق على استبداله بالكامل
      </label>
    </DeskForm>
  )
}
