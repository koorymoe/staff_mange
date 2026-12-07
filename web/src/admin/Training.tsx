import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Field, Loading, Modal, PageHead, fmtDate, fmtDateTime } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

// «الماتشينغ» (rules/TRAINING.md — مسودة ت٦١ على قرار دازاي 11-12): اسم الموظف والأشياء اللي يحتاج يتدرب عليها.

type Need = {
  id: string; accountId: string; name: string; kind: 'booking_issue' | 'manual' | 'skill_gap'; topic: string; reason?: string; bookingCode?: string | null
  status: 'open' | 'in_training' | 'done' | 'dismissed'; dueAt: string | null; overdue: boolean; createdAt: string; startedAt: string | null
  doneAt: string | null; reportText: string | null; reportScore: number | null; reportedBy: string | null; dismissNote?: string | null
}
type Opt = { id: string; label: string }
type Skill = { id: string; name: string; canPerform: boolean | null; note: string | null; setBy: string | null; setAt: string | null }
const KIND: Record<Need['kind'], [string, string]> = { booking_issue: ['🎯 إلزامي', 'danger'], manual: ['💡 اقتراح', 'primary'], skill_gap: ['🧩 نقص مهارة', 'warn'] }

const STATUS: Record<Need['status'], [string, string]> = { open: ['ينتظر', 'warn'], in_training: ['🎓 بالتدريب', 'primary'], done: ['✅ خلص', 'ok'], dismissed: ['انلغى', ''] }
const stars = (n: number) => '★'.repeat(n) + '☆'.repeat(5 - n)

export function TrainingMatching() {
  const s = useSession()
  const [tab, setTab] = useState<'open' | 'done' | 'skills'>('open')
  const done = tab === 'done'
  const [adding, setAdding] = useState(false)
  const [reporting, setReporting] = useState<Need | null>(null)
  const d = useLoad(() => (tab === 'skills' ? Promise.resolve({ list: [] as Need[] }) : api<{ list: Need[] }>('/training/needs' + (done ? '?done=1' : ''))), [tab])
  const run = async (p: Promise<unknown>, ok: string) => {
    try { await p; toast(ok); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  const dismiss = async (n: Need) => {
    const note = await askInput('إلغاء اقتراح «' + n.topic + '» — ' + n.name, 'السبب')
    if (note) run(post('/training/needs/' + n.id + '/dismiss', { note }), 'انلغى')
  }
  const mand = d.data?.list.filter((n) => n.kind === 'booking_issue' && (n.status === 'open' || n.status === 'in_training')).length ?? 0
  return (
    <>
      <PageHead title="🎯 الماتشينغ" sub="منو يحتاج تدريب وعلى شنو. الإلزامي يطلع لحاله من تقييم الليدر السيئ (المأكد) أو ملاحظة «ما يعرف» — 7 أيام وما ينلغي.">
        <button className="btn primary" onClick={() => setAdding(true)}>+ اقتراح تدريب</button>
      </PageHead>
      <div className="row" role="tablist">
        <button role="tab" aria-selected={tab === 'open'} className={'btn' + (tab === 'open' ? ' primary' : '')} onClick={() => setTab('open')}>المفتوح{tab === 'open' && d.data ? ' (' + d.data.list.length + ')' : ''}</button>
        <button role="tab" aria-selected={done} className={'btn' + (done ? ' primary' : '')} onClick={() => setTab('done')}>التقارير (90 يوم)</button>
        <button role="tab" aria-selected={tab === 'skills'} className={'btn' + (tab === 'skills' ? ' primary' : '')} onClick={() => setTab('skills')}>🧩 المهارات</button>
      </div>
      {tab === 'skills' ? <SkillsTab /> : <>
      {tab === 'open' && mand > 0 && <div className="alert warn" style={{ marginBottom: 10 }}>{mand} تدريب إلزامي مفتوح — يخلص بموعده وإلا يوصل للمالك.</div>}
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.length === 0 ? <div className="card empty">{done ? 'ماكو تقارير بعد' : '✅ ماكو أحد يحتاج تدريب هسه'}</div> : (
        <div className="items">{d.data.list.map((n) => (
          <div key={n.id} className={'card is-' + (n.status === 'done' ? 'ok' : n.status === 'dismissed' ? 'muted' : n.overdue ? 'danger' : n.kind === 'booking_issue' ? 'warn' : 'info')} style={{ margin: 0 }}>
            <div className="spread">
              <span className={'badge ' + KIND[n.kind][1]}>{KIND[n.kind][0]}</span>
              <span className="row" style={{ gap: 6 }}>{n.overdue && <span className="badge danger">⏰ فات الموعد</span>}<span className={'badge ' + STATUS[n.status][1]}>{STATUS[n.status][0]}</span></span>
            </div>
            <h3 style={{ margin: '8px 0 2px' }}>{n.name}</h3>
            <div>يتدرب على: <b>{n.topic}</b></div>
            <dl className="facts" style={{ marginTop: 8 }}>
              {n.reason && <><dt>ليش</dt><dd>{n.reason}</dd></>}
              {n.dueAt && n.status !== 'done' && <><dt>يخلص قبل</dt><dd>{fmtDate(n.dueAt)}</dd></>}
              {n.startedAt && <><dt>بدا</dt><dd>{fmtDateTime(n.startedAt)}</dd></>}
              {n.reportScore != null && <><dt>التقييم</dt><dd style={{ color: 'var(--warn)', letterSpacing: 2 }} aria-label={n.reportScore + ' من 5'}>{stars(n.reportScore)}</dd></>}
              {n.dismissNote && <><dt>سبب الإلغاء</dt><dd>{n.dismissNote}</dd></>}
            </dl>
            {n.reportText && <div className="alert info" style={{ marginTop: 8, display: 'block' }}><b>تقرير {n.reportedBy}:</b> {n.reportText}</div>}
            {n.accountId !== s.me.id && (n.status === 'open' || n.status === 'in_training') && (
              <div className="actions">
                {n.status === 'open' && <button className="btn primary" onClick={() => run(post('/training/needs/' + n.id + '/start'), 'بدا التدريب — الموظف تبلّغ')}>🎓 بدء التدريب</button>}
                {n.status === 'in_training' && <button className="btn primary" onClick={() => setReporting(n)}>📋 خلص — التقرير</button>}
                {n.kind !== 'booking_issue' && <button className="btn sm danger-soft" onClick={() => dismiss(n)}>✕ إلغاء</button>}
              </div>
            )}
          </div>
        ))}</div>
      )}
      </>}
      {adding && <SuggestForm onClose={() => setAdding(false)} onDone={() => { setAdding(false); d.reload() }} />}
      {reporting && <ReportForm n={reporting} onClose={() => setReporting(null)} onDone={() => { setReporting(null); d.reload() }} />}
    </>
  )
}

// المهارات (TRAINING ٥): اختار موظف وحدد «يكدر / ما يكدر» لكل مهارة. «يكدر» يسكّر اقتراح نقصها.
function SkillsTab() {
  const s = useSession()
  const staff = useLoad(() => api<{ list: Opt[] }>('/training/staff'), [])
  const [acc, setAcc] = useState('')
  const sk = useLoad(() => (acc ? api<{ list: Skill[] }>('/training/skills/' + acc) : Promise.resolve({ list: [] as Skill[] })), [acc])
  const set = async (k: Skill, can: boolean) => {
    try { await put('/training/skills/' + acc + '/' + k.id, { canPerform: can }); toast(can ? 'يكدر ✓' : 'ما يكدر'); sk.reload() } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <>
      <div className="hint" style={{ marginBottom: 10 }}>المهارات من قائمة «مهارات الفنيين» بالإعدادات، والخدمة تحدد مهاراتها. اللي يشتغل على خدمة وما عنده مهاراتها يطلعله «نقص مهارة» لحاله.</div>
      <select className="input" value={acc} onChange={(e) => setAcc(e.target.value)} aria-label="الموظف" style={{ marginBottom: 10 }}>
        <option value="">— اختار موظف —</option>
        {staff.data?.list.filter((o) => o.id !== s.me.id).map((o) => <option key={o.id} value={o.id}>{o.label}</option>)}
      </select>
      <ErrorBox error={staff.error ?? sk.error} />
      {acc && (!sk.data ? <Loading /> : sk.data.list.length === 0 ? <div className="card empty">ماكو مهارات بالقائمة — ضيفها من الإعدادات («مهارات الفنيين»)</div> : (
        <ul className="list-rows">{sk.data.list.map((k) => (
          <li key={k.id} className="spread">
            <span><b>{k.name}</b>{k.setBy && <div className="hint">{k.setBy} · {fmtDate(k.setAt)}{k.note && ' · ' + k.note}</div>}</span>
            <span className="seg" role="radiogroup" aria-label={k.name}>
              <button type="button" role="radio" aria-checked={k.canPerform === true} className={k.canPerform === true ? 'on' : ''} onClick={() => set(k, true)}>✓ يكدر</button>
              <button type="button" role="radio" aria-checked={k.canPerform === false} className={k.canPerform === false ? 'on' : ''} onClick={() => set(k, false)}>✕ ما يكدر</button>
            </span>
          </li>
        ))}</ul>
      ))}
    </>
  )
}

function SuggestForm({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const staff = useLoad(() => api<{ list: Opt[] }>('/training/staff'), [])
  const [f, setF] = useState({ accountId: '', topic: '', reason: '' })
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try { await post('/training/needs', f); toast('انضاف الاقتراح'); onDone() } catch (er) { toast(errMsg(er), true) }
  }
  return (
    <Modal title="اقتراح تدريب" onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="الموظف">
          <select className="input" value={f.accountId} onChange={(e) => setF({ ...f, accountId: e.target.value })}>
            <option value="">— اختار —</option>
            {staff.data?.list.map((o) => <option key={o.id} value={o.id}>{o.label}</option>)}
          </select>
        </Field>
        <Field label="على شنو"><input className="input" maxLength={200} placeholder="مثلاً: برمجة كاميرات IP" value={f.topic} onChange={(e) => setF({ ...f, topic: e.target.value })} /></Field>
        <Field label="ليش يحتاجه"><textarea className="input" rows={2} maxLength={1500} value={f.reason} onChange={(e) => setF({ ...f, reason: e.target.value })} /></Field>
        <div className="actions"><button className="btn primary" disabled={!f.accountId || f.topic.trim().length < 2 || f.reason.trim().length < 3}>إضافة</button></div>
      </form>
    </Modal>
  )
}

function ReportForm({ n, onClose, onDone }: { n: Need; onClose: () => void; onDone: () => void }) {
  const [text, setText] = useState('')
  const [score, setScore] = useState(0)
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try { await post('/training/needs/' + n.id + '/report', { text, score }); toast('انحفظ التقرير — وصل للمالك'); onDone() } catch (er) { toast(errMsg(er), true) }
  }
  return (
    <Modal title={'تقرير تدريب ' + n.name} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <div>الموضوع: <b>{n.topic}</b></div>
        <Field label="التقرير" hint="شنو تدرّب، وشلون صار — يوصل للمالك"><textarea className="input" rows={4} maxLength={4000} value={text} onChange={(e) => setText(e.target.value)} autoFocus /></Field>
        <Field label="تقييم الموظف بعد التدريب">
          <div className="seg" role="radiogroup" aria-label="التقييم" style={{ width: '100%' }}>
            {[1, 2, 3, 4, 5].map((k) => <button key={k} type="button" role="radio" aria-checked={score === k} className={score === k ? 'on' : ''} onClick={() => setScore(k)}>{k} ★</button>)}
          </div>
        </Field>
        <div className="actions"><button className="btn primary" disabled={text.trim().length < 10 || score === 0}>حفظ التقرير</button></div>
      </form>
    </Modal>
  )
}

export function MyTraining() {
  const d = useLoad(() => api<{ list: Need[] }>('/me/training'), [])
  const sk = useLoad(() => api<{ list: Skill[] }>('/me/skills'), [])
  const mine = sk.data?.list.filter((k) => k.canPerform !== null) ?? []
  return (
    <>
      <PageHead title="🎓 تدريبي" sub="التدريبات المطلوبة منك وتقاريرها. وحدة التدريب تتواصل وياك لموعد التدريب." />
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.length === 0 ? <div className="card empty">ماكو تدريبات عليك هسه 👍</div> : (
        <div className="items">{d.data.list.map((n) => (
          <div key={n.id} className={'card is-' + (n.status === 'done' ? 'ok' : n.overdue ? 'danger' : 'info')} style={{ margin: 0 }}>
            <div className="spread"><h3 style={{ margin: 0 }}>{n.topic}</h3><span className={'badge ' + STATUS[n.status][1]}>{STATUS[n.status][0]}</span></div>
            <dl className="facts" style={{ marginTop: 8 }}>
              {n.dueAt && n.status !== 'done' && <><dt>يخلص قبل</dt><dd>{fmtDate(n.dueAt)}</dd></>}
              {n.doneAt && <><dt>خلص</dt><dd>{fmtDate(n.doneAt)}</dd></>}
              {n.reportScore != null && <><dt>تقييمك</dt><dd style={{ color: 'var(--warn)', letterSpacing: 2 }} aria-label={n.reportScore + ' من 5'}>{stars(n.reportScore)}</dd></>}
            </dl>
            {n.reportText && <div className="alert info" style={{ marginTop: 8, display: 'block' }}><b>تقرير المدرّب:</b> {n.reportText}</div>}
          </div>
        ))}</div>
      )}
      {mine.length > 0 && <>
        <h2 style={{ margin: '20px 0 10px' }}>مهاراتي</h2>
        <ul className="list-rows">{mine.map((k) => <li key={k.id} className="spread"><span>{k.name}</span><span className={'badge ' + (k.canPerform ? 'ok' : 'warn')}>{k.canPerform ? '✓ أكدر' : 'أحتاج تدريب'}</span></li>)}</ul>
      </>}
    </>
  )
}
