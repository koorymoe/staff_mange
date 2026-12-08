import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Empty, ErrorBox, Field, Loading, PageHead, fmtDate, fmtDateTime, today } from '../ui/kit'
import { askInput, askNumber } from '../ui/dialogs'
import { toast } from '../ui/toast'

type Person = { id: string; name: string }
type Target = { accountId: string; name: string; role: string; source: string }
type ToRate = { bookingId: string; code: string; doneAt: string; targets: Target[] }
type Task = { id: string; assigneeId: string; assignee: string; by: string; title: string; details: string | null; dueOn: string; status: string; claimedAt: string | null; claimNote: string | null; doneAt: string | null; cancelReason: string | null; score: number | null }
type Report = { id: string; accountId: string; name: string; day: string; body: string; stars: number | null; at: string }
type Excuse = { id: string; accountId: string; name: string; day: string; reason: string; status: string; note: string | null }
type Rating = { id: string; subjectId: string; subject: string; rater: string; source: string; sourceAr: string; booking: string | null; stars: number; reason: string | null; status: string; note: string | null; at: string }
type Problem = { id: string; partyA: string; aName: string; partyB: string; bName: string; by: string; description: string; status: string; atFault: string | null; note: string | null; at: string }
type Objection = { id: string; month: string; name: string; itemAr: string; reason: string }
type Std = { serviceId: string; name: string; learned: number | null; samples: number; override: number | null; reason: string | null; by: string | null; effective: number | null }

const TASK: Record<string, [string, string]> = { open: ['مفتوحة', 'warn'], claimed: ['خلصها — تنتظر تأكيد', ''], done: ['انأكدت', 'ok'], cancelled: ['ملغية', ''] }
const RATING: Record<string, [string, string]> = { counted: ['ينحسب', 'ok'], pending: ['ينتظر التأكيد', 'warn'], confirmed: ['تأكد', 'danger'], dismissed: ['مبرَّر — ما ينحسب', ''] }
const EXCUSE: Record<string, [string, string]> = { pending: ['ينتظر', 'warn'], accepted: ['انقبل', 'ok'], rejected: ['انرفض', 'danger'] }
const badge = (m: Record<string, [string, string]>, k: string) => <span className={'badge ' + (m[k]?.[1] ?? '')}>{m[k]?.[0] ?? k}</span>

async function run(p: Promise<unknown>, ok: string, after?: () => void) {
  try {
    await p
    toast(ok)
    after?.()
  } catch (e) {
    toast(errMsg(e), true)
  }
}

// نجوم بضغطة: 1–2 تطلب سبب (٥.١) وتروح للتأكيد.
function Stars({ onPick, label }: { onPick: (stars: number, reason: string) => void; label: string }) {
  return (
    <span className="row" style={{ gap: 2 }} aria-label={label}>
      {[1, 2, 3, 4, 5].map((n) => (
        <button key={n} type="button" className="btn ghost sm" title={n + ' نجوم'} onClick={async () => {
          let reason = ''
          if (n <= 2) {
            const r = await askInput(label + ' — ' + n + ' نجمة', 'السبب (السيء يروح لتأكيد المسؤول)')
            if (!r) return
            reason = r
          }
          onPick(n, reason)
        }}>{'★'.repeat(n)}</button>
      ))}
    </span>
  )
}

// «تقييماتي» (قواعد التقييم ٥): أقيّم كادر حجوزاتي، مهامي، تقريري اليومي، عذر التأخير، ومشكلة ويا زميل.
export function MyEvaluation() {
  const d = useLoad(() => api<{ toRate: ToRate[]; tasks: Task[]; todayReport: Report | null; excuses: Excuse[]; received: Rating[] }>('/me/evaluation'), [])
  const people = useLoad(() => api<{ list: Person[] }>('/me/evaluation/people'), [])
  const [body, setBody] = useState('')
  const [ex, setEx] = useState({ day: today(), reason: '' })
  const [pr, setPr] = useState({ partyA: '', partyB: '', description: '' })
  const v = d.data
  return (
    <>
      <PageHead title="تقييماتي" sub="التقييم السيء ما ينحسب إلا بعد ما يأكده المسؤول. كل شي هنا ينسجل ويا اسمك." />
      <ErrorBox error={d.error} />
      {!v ? <Loading /> : (
        <div className="stack">
          {v.toRate.length > 0 && <div className="card stack">
            <b>قيّم كادر حجوزاتك (خلال 14 يوم من الإنجاز)</b>
            {v.toRate.map((b) => <div key={b.bookingId}>
              <code>{b.code}</code> <span className="hint">انجز {fmtDate(b.doneAt)}</span>
              {b.targets.map((t) => <div key={t.accountId} className="spread"><span>{t.name} <span className="hint">({t.role === 'leader' ? 'الليدر' : 'فني'})</span></span>
                <Stars label={'تقييم ' + t.name} onPick={(stars, reason) => run(post('/me/evaluation/bookings/' + b.bookingId + '/rate', { subjectId: t.accountId, stars, reason }), 'انسجل التقييم', d.reload)} /></div>)}
            </div>)}
          </div>}

          <h2>مهامي</h2>
          {v.tasks.length === 0 ? <Empty icon="📋" title="ماكو مهام" reason="المهمة يكلفك بيها مسؤولك وتطلع هنا ويا موعدها." /> : (
            <table className="table"><thead><tr><th>المهمة</th><th>الموعد</th><th>الحالة</th><th /></tr></thead>
              <tbody>{v.tasks.map((t) => <tr key={t.id}>
                <td>{t.title}<div className="hint">{t.by}{t.details ? ' · ' + t.details : ''}</div></td><td>{t.dueOn}</td>
                <td>{badge(TASK, t.status)}{t.score != null && <span className="hint"> {t.score === 1 ? 'بموعدها' : t.score === 0.5 ? 'يوم تأخير (نص)' : 'متأخرة (صفر)'}</span>}</td>
                <td>{t.status === 'open' && <button className="btn primary sm" onClick={async () => {
                  const note = await askInput('خلصت «' + t.title + '»', 'شنو سويت (اختياري)', 0)
                  if (note !== null) run(post('/me/evaluation/tasks/' + t.id + '/claim', { note }), 'انرسلت للتأكيد', d.reload)
                }}>خلصت</button>}</td>
              </tr>)}</tbody></table>
          )}

          <div className="grid2">
            <div className="card stack">
              <b>تقريري اليوم</b>
              {v.todayReport ? <><div style={{ whiteSpace: 'pre-wrap' }}>{v.todayReport.body}</div>{v.todayReport.stars && <span className="hint">تقييم المسؤول: {'★'.repeat(v.todayReport.stars)}</span>}</> : (
                <form className="stack" onSubmit={(e) => { e.preventDefault(); run(post('/me/evaluation/report', { body }), 'انحفظ التقرير', () => { setBody(''); d.reload() }) }}>
                  <textarea className="input" rows={4} placeholder="شنو سويت اليوم؟" value={body} onChange={(e) => setBody(e.target.value)} aria-label="التقرير" />
                  <div className="hint">المسؤول يقيّم المحتوى — الكتابة نفسها ما تنقيّم.</div>
                  <button className="btn primary sm" disabled={body.trim().length < 10}>حفظ</button>
                </form>
              )}
            </div>
            <div className="card stack">
              <b>عذر تأخير</b>
              <form className="row" onSubmit={(e) => { e.preventDefault(); run(post('/me/evaluation/excuses', ex), 'انرسل للمسؤول', () => { setEx({ ...ex, reason: '' }); d.reload() }) }}>
                <input className="input" type="date" style={{ maxWidth: 160 }} max={today()} value={ex.day} onChange={(e) => setEx({ ...ex, day: e.target.value })} aria-label="اليوم" />
                <input className="input" placeholder="العذر" value={ex.reason} onChange={(e) => setEx({ ...ex, reason: e.target.value })} aria-label="العذر" />
                <button className="btn sm" disabled={ex.reason.trim().length < 3}>إرسال</button>
              </form>
              <ul>{v.excuses.map((x) => <li key={x.id}>{x.day}: {x.reason} {badge(EXCUSE, x.status)}{x.note && <span className="hint"> {x.note}</span>}</li>)}</ul>
            </div>
          </div>

          <details className="card"><summary><b>تسجيل مشكلة بين زميلين</b></summary>
            <form className="stack" onSubmit={(e) => { e.preventDefault(); run(post('/me/evaluation/problems', pr), 'انسجلت — مدير الإدارة يحكم بيها', () => setPr({ partyA: '', partyB: '', description: '' })) }}>
              <div className="grid2">
                {(['partyA', 'partyB'] as const).map((k, i) => <Field key={k} label={'الطرف ' + (i + 1)}><select className="input" value={pr[k]} onChange={(e) => setPr({ ...pr, [k]: e.target.value })}>
                  <option value="">— اختار —</option>{people.data?.list.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}</select></Field>)}
              </div>
              <textarea className="input" rows={3} placeholder="شنو صار؟" value={pr.description} onChange={(e) => setPr({ ...pr, description: e.target.value })} aria-label="الوصف" />
              <div className="hint">تنحسب بس على اللي يثبت غلطه.</div>
              <button className="btn sm" disabled={!pr.partyA || !pr.partyB || pr.description.trim().length < 10}>تسجيل</button>
            </form>
          </details>

          {v.received.length > 0 && <><h2>التقييمات اللي جاتني هالشهر</h2>
            <ul>{v.received.map((r) => <li key={r.id}>{'★'.repeat(r.stars)} <span className="hint">{r.sourceAr}{r.booking ? ' · ' + r.booking : ''}</span> {badge(RATING, r.status)}{r.reason && ' — ' + r.reason}</li>)}</ul></>}
        </div>
      )}
    </>
  )
}

// «فريقي» (٥.٢–٥.٧): المسؤول يقيّم وحدته، المهام، التقارير، الأعذار، والشغل الإضافي.
export function EvalTeam() {
  const [tab, setTab] = useState(new URLSearchParams(location.search).get('tab') ?? 'rate')
  const people = useLoad(() => api<{ list: Person[] }>('/evaluation/team/people'), [])
  const ps = people.data?.list ?? []
  return (
    <>
      <PageHead title="تقييم فريقي" sub="موظفين وحداتك بس. التقييم السيء بسبب ويروح لتأكيد مدير الإدارة." />
      <div className="row" role="tablist" style={{ marginBottom: 8 }}>
        {[['rate', 'تقييم'], ['tasks', 'المهام'], ['reports', 'التقارير اليومية'], ['excuses', 'أعذار التأخير'], ['extra', 'شغل إضافي']].map(([k, v]) => <button key={k} className={'btn sm' + (tab === k ? ' primary' : '')} onClick={() => setTab(k)}>{v}</button>)}
      </div>
      <ErrorBox error={people.error} />
      {tab === 'rate' && <RateList people={ps} path="/evaluation/team/ratings" />}
      {tab === 'tasks' && <TeamTasks people={ps} />}
      {tab === 'reports' && <TeamReports />}
      {tab === 'excuses' && <TeamExcuses />}
      {tab === 'extra' && <TeamExtra people={ps} />}
    </>
  )
}

function RateList({ people, path }: { people: Person[]; path: string }) {
  if (people.length === 0) return <Empty icon="👥" title="ماكو موظفين" reason="ماكو موظفين بوحداتك هسه ينتظرون تقييمك." />
  return (
    <table className="table"><tbody>{people.map((p) => <tr key={p.id}><td>{p.name}</td>
      <td><Stars label={'تقييم ' + p.name} onPick={(stars, reason) => run(post(path, { subjectId: p.id, stars, reason }), 'انسجل التقييم')} /></td></tr>)}</tbody></table>
  )
}

function TeamTasks({ people }: { people: Person[] }) {
  const [status, setStatus] = useState('claimed')
  const d = useLoad(() => api<{ list: Task[] }>('/evaluation/team/tasks?status=' + status), [status])
  const [f, setF] = useState({ assigneeId: '', title: '', details: '', dueOn: today() })
  return (
    <div className="stack">
      <form className="card row" onSubmit={(e) => { e.preventDefault(); run(post('/evaluation/team/tasks', f), 'انرسلت المهمة', () => { setF({ ...f, title: '', details: '' }); d.reload() }) }}>
        <select className="input" style={{ maxWidth: 200 }} value={f.assigneeId} onChange={(e) => setF({ ...f, assigneeId: e.target.value })} aria-label="الموظف"><option value="">— الموظف —</option>{people.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}</select>
        <input className="input" placeholder="المهمة" value={f.title} onChange={(e) => setF({ ...f, title: e.target.value })} aria-label="المهمة" />
        <input className="input" placeholder="تفاصيل (اختياري)" value={f.details} onChange={(e) => setF({ ...f, details: e.target.value })} aria-label="التفاصيل" />
        <input className="input" type="date" style={{ maxWidth: 160 }} min={today()} value={f.dueOn} onChange={(e) => setF({ ...f, dueOn: e.target.value })} aria-label="الموعد" />
        <button className="btn primary sm" disabled={!f.assigneeId || f.title.trim().length < 3}>+ مهمة</button>
      </form>
      <div className="row">{[['claimed', 'تنتظر تأكيدك'], ['open', 'مفتوحة'], ['done', 'انأكدت'], ['all', 'الكل']].map(([k, v]) => <button key={k} className={'btn sm' + (status === k ? ' primary' : '')} onClick={() => setStatus(k)}>{v}</button>)}</div>
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.list.length === 0 ? <Empty icon="📋" title="ماكو مهام بهالقائمة" reason="غيّر الحالة من فوگ، أو ضيف مهمة جديدة." /> : (
        <table className="table"><thead><tr><th>الموظف</th><th>المهمة</th><th>الموعد</th><th>الحالة</th><th /></tr></thead>
          <tbody>{d.data.list.map((t) => <tr key={t.id}><td>{t.assignee}</td><td>{t.title}{t.claimNote && <div className="hint">{t.claimNote}</div>}</td><td>{t.dueOn}</td>
            <td>{badge(TASK, t.status)}{t.claimedAt && <div className="hint">خلصها {fmtDateTime(t.claimedAt)}</div>}</td>
            <td className="row">{t.status === 'claimed' && <button className="btn primary sm" onClick={() => run(post('/evaluation/team/tasks/' + t.id + '/confirm'), 'انأكدت', d.reload)}>تأكيد</button>}
              {(t.status === 'open' || t.status === 'claimed') && <button className="btn sm danger-soft" onClick={async () => { const r = await askInput('إلغاء المهمة', 'السبب'); if (r) run(post('/evaluation/team/tasks/' + t.id + '/cancel', { reason: r }), 'انلغت', d.reload) }}>✕ إلغاء</button>}</td></tr>)}</tbody></table>
      )}
    </div>
  )
}

function TeamReports() {
  const d = useLoad(() => api<{ list: Report[] }>('/evaluation/team/reports'), [])
  return (
    <div className="stack">
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.list.length === 0 ? <Empty icon="📝" title="ماكو تقارير بآخر 14 يوم" reason="التقرير اليومي يكتبه الموظف من «تقييماتي» ويطلع هنا." /> : d.data.list.map((r) => (
        <div key={r.id} className="card">
          <div className="spread"><b>{r.name} <span className="hint">{r.day}</span></b>{r.stars ? <span>{'★'.repeat(r.stars)}</span> : <Stars label={'تقرير ' + r.name} onPick={(stars, reason) => run(post('/evaluation/team/reports/' + r.id + '/rate', { stars, reason }), 'انقيّم', d.reload)} />}</div>
          <div style={{ whiteSpace: 'pre-wrap' }}>{r.body}</div>
        </div>
      ))}
    </div>
  )
}

function TeamExcuses() {
  const d = useLoad(() => api<{ list: Excuse[] }>('/evaluation/team/excuses'), [])
  return (
    <div className="stack">
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.list.length === 0 ? <Empty icon="⏰" title="ماكو أعذار" reason="عذر التأخير يكتبه الموظف ويطلع هنا حتى تقبله أو ترفضه." /> : (
        <table className="table"><tbody>{d.data.list.map((x) => <tr key={x.id}><td>{x.name}</td><td>{x.day}</td><td>{x.reason}</td><td>{badge(EXCUSE, x.status)}{x.note && <div className="hint">{x.note}</div>}</td>
          <td className="row">{x.status === 'pending' && <><button className="btn primary sm" onClick={() => run(post('/evaluation/team/excuses/' + x.id + '/decide', { accept: true }), 'انقبل', d.reload)}>قبول</button>
            <button className="btn sm danger-soft" onClick={async () => { const n = await askInput('رفض العذر', 'السبب'); if (n) run(post('/evaluation/team/excuses/' + x.id + '/decide', { accept: false, note: n }), 'انرفض', d.reload) }}>✕ رفض</button></>}</td></tr>)}</tbody></table>
      )}
    </div>
  )
}

function TeamExtra({ people }: { people: Person[] }) {
  const [f, setF] = useState({ accountId: '', points: 1, reason: '' })
  return (
    <form className="card row" onSubmit={(e) => { e.preventDefault(); run(post('/evaluation/team/extra', f), 'انضاف', () => setF({ ...f, reason: '' })) }}>
      <select className="input" style={{ maxWidth: 200 }} value={f.accountId} onChange={(e) => setF({ ...f, accountId: e.target.value })} aria-label="الموظف"><option value="">— الموظف —</option>{people.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}</select>
      <select className="input" style={{ maxWidth: 90 }} value={f.points} onChange={(e) => setF({ ...f, points: Number(e.target.value) })} aria-label="النقاط">{[1, 2, 3, 4, 5].map((n) => <option key={n} value={n}>+{n}</option>)}</select>
      <input className="input" placeholder="شنو الشغل الإضافي" value={f.reason} onChange={(e) => setF({ ...f, reason: e.target.value })} aria-label="السبب" />
      <button className="btn primary sm" disabled={!f.accountId || f.reason.trim().length < 3}>إضافة</button>
      <span className="hint">لحد +5 بالشهر للموظف، وما ينقّص أبداً.</span>
    </form>
  )
}

// «⚖️ تنتظر تأكيدك» (٠.٥ / ٠.١٢): السلبي ينحسب بس بعد تأكيدك، والمشكلة على الغلطان بس.
export function EvalConfirm() {
  const d = useLoad(() => api<{ ratings: Rating[]; problems: Problem[]; objections: Objection[] }>('/evaluation/confirm'), [])
  const v = d.data
  return (
    <>
      <PageHead title="تنتظر تأكيدك" sub="التقييم السيء ما ينحسب إلا إذا أكدته. إذا عنده مبرر مقبول، اكتبه وما ينحسب." />
      <ErrorBox error={d.error} />
      {!v ? <Loading /> : <div className="stack">
        <h2>تقييمات سيئة ({v.ratings.length})</h2>
        {v.ratings.length === 0 ? <Empty icon="👌" title="ماكو تقييمات سيئة" reason="التقييم السيء من مسؤول أو زميل يطلع هنا ينتظر تأكيدك." /> : v.ratings.map((r) => (
          <div key={r.id} className="card spread">
            <span><b>{r.subject}</b> — {'★'.repeat(r.stars)} من {r.rater} <span className="hint">({r.sourceAr}{r.booking ? ' · ' + r.booking : ''})</span><div>{r.reason}</div></span>
            <span className="row"><button className="btn warn-soft sm" onClick={() => run(post('/evaluation/confirm/ratings/' + r.id, { confirm: true }), 'تأكد — ينحسب', d.reload)}>تأكيد</button>
              <button className="btn sm" onClick={async () => { const n = await askInput('مبرر مقبول', 'شنو المبرر؟'); if (n) run(post('/evaluation/confirm/ratings/' + r.id, { confirm: false, note: n }), 'مبرَّر — ما ينحسب', d.reload) }}>مبرَّر</button></span>
          </div>
        ))}
        <h2>مشاكل زملاء ({v.problems.length})</h2>
        {v.problems.length === 0 ? <Empty icon="👌" title="ماكو مشاكل زملاء" reason="المشكلة اللي يرفعها زميل على زميله تطلع هنا." /> : v.problems.map((p) => <ProblemCard key={p.id} p={p} onDone={d.reload} />)}
        <h2>اعتراضات على التقييم الشهري ({v.objections.length})</h2>
        {v.objections.length === 0 ? <Empty icon="👌" title="ماكو اعتراضات" reason="اعتراض الموظف على تقييمه الشهري يطلع هنا." /> : v.objections.map((o) => (
          <div key={o.id} className="card spread">
            <span><b>{o.name}</b> — {o.itemAr} <span className="hint">({o.month})</span><div>{o.reason}</div></span>
            <span className="row"><button className="btn primary sm" onClick={() => run(post('/evaluation/confirm/objections/' + o.id, { accept: true }), 'انقبل — البند طلع من شهره', d.reload)}>قبول</button>
              <button className="btn sm danger-soft" onClick={async () => { const n = await askInput('رفض الاعتراض', 'السبب'); if (n) run(post('/evaluation/confirm/objections/' + o.id, { accept: false, note: n }), 'انرفض', d.reload) }}>✕ رفض</button></span>
          </div>
        ))}
      </div>}
    </>
  )
}

function ProblemCard({ p, onDone }: { p: Problem; onDone: () => void }) {
  const [fault, setFault] = useState('')
  const [note, setNote] = useState('')
  return (
    <form className="card stack" onSubmit={(e) => { e.preventDefault(); run(post('/evaluation/confirm/problems/' + p.id, { atFault: fault, note }), 'انحسمت', onDone) }}>
      <div><b>{p.aName}</b> و<b>{p.bName}</b> <span className="hint">سجّلها {p.by} · {fmtDate(p.at)}</span></div>
      <div>{p.description}</div>
      <div className="row">
        <select className="input" style={{ maxWidth: 200 }} value={fault} onChange={(e) => setFault(e.target.value)} aria-label="الغلطان">
          <option value="">ماحد غلطان</option><option value={p.partyA}>{p.aName}</option><option value={p.partyB}>{p.bName}</option></select>
        <input className="input" placeholder="الحكم وسببه" value={note} onChange={(e) => setNote(e.target.value)} aria-label="الحكم" />
        <button className="btn primary sm" disabled={note.trim().length < 3}>حسم</button>
      </div>
    </form>
  )
}

// «تقييم المراقب» (٥.٢): المراقب يقيّم أي موظف.
export function EvalMonitor() {
  const people = useLoad(() => api<{ list: Person[] }>('/evaluation/monitor/people'), [])
  return (
    <>
      <PageHead title="تقييم المراقب" sub="نجوم بسبب. السيء يروح لتأكيد مدير الإدارة." />
      <ErrorBox error={people.error} />
      {!people.data ? <Loading /> : <RateList people={people.data.list} path="/evaluation/monitor/ratings" />}
    </>
  )
}

// «الأوقات القياسية» (٥.٦) — المالك: المتعلَّم من آخر 90 يوم، وتعديلك يغلب.
export function StandardTimes() {
  const d = useLoad(() => api<{ list: Std[] }>('/evaluation/standard-times'), [])
  const set = async (s: Std, reset: boolean) => {
    const m = reset ? null : await askNumber('الوقت القياسي لـ' + s.name, 'بالدقايق', { min: 1 })
    if (!reset && m == null) return
    const reason = await askInput(reset ? 'رجّعه للمتعلَّم' : 'سبب التعديل', 'السبب')
    if (reason) run(put('/evaluation/standard-times/' + s.serviceId, { minutes: reset ? null : m, reason }), 'انحفظ', d.reload)
  }
  return (
    <>
      <PageHead title="الأوقات القياسية" sub="مدة الشغل (بدء العمل ← الإنجاز) لكل خدمة. المتعلَّم = الوسيط لآخر 90 يوم (5 حجوزات فما فوگ)." />
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : (
        <table className="table"><thead><tr><th>الخدمة</th><th>المتعلَّم</th><th>تعديلك</th><th>اللي ينحسب</th><th /></tr></thead>
          <tbody>{d.data.list.map((s) => <tr key={s.serviceId}><td>{s.name}</td>
            <td>{s.learned != null ? s.learned + ' د' : <span className="hint">ماكو كفاية ({s.samples}/5)</span>}</td>
            <td>{s.override != null ? <>{s.override} د <div className="hint">{s.reason} · {s.by}</div></> : '—'}</td>
            <td><b>{s.effective != null ? s.effective + ' د' : '—'}</b></td>
            <td className="row"><button className="btn sm soft" onClick={() => set(s, false)}>✏️ تعديل</button>{s.override != null && <button className="btn ghost sm" onClick={() => set(s, true)}>رجّعه للمتعلَّم</button>}</td></tr>)}</tbody></table>
      )}
    </>
  )
}
