import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, Stat, Tabs, fmtDate, fmtDateTime, type Tone } from '../ui/kit'
import { ApproveButton, CancelButton, DeleteButton, EditButton, RejectButton, SaveButton, WarnButton } from '../ui/buttons'
import { askConfirm, askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

// «🧠 الذكاء» (AI-PORT م١ — المالك بس): الوكلاء ودرجاتهم، آخر أفعالهم، الصرف مقابل السقف، اللي ينتظرك، وأزرار الإيقاف.
// كل المسارات agents.* للمالك، فالصفحة تختفي لغيره والسيرفر يرد 404.

type Level = { kind: string; labelAr: string; level: string; forbidden?: string; decided: number; accepted: number; pct: number; bad: number; eligible: boolean; changedAt: string | null; reason: string | null }
type Agent = {
  id: string; code: string; nameAr: string; jobAr: string; color: string; brain: string; model: string; legacy: string | null; seesNames: boolean
  dailyUsd: number; monthlyUsd: number; stopped: boolean; stopReason: string | null; stoppedAt: string | null; spentToday: number; spentMonth: number
  levels: Level[]; lastAction: string | null; pendingRequests: number
}
type Config = { dailyUsd: number; monthlyUsd: number; stopped: boolean; stopReason: string | null; stoppedAt: string | null; kamalNames: string; gateDecided: number; gatePct: number; autoPerDay: number; demoteAfter: number; spentToday: number; spentMonth: number }
type Act = { id: string; number: number; agentId: string; agent: string; color: string; kind: string; kindAr: string; mode: string; target: string; summary: string; why: Record<string, unknown>; refused: string | null; undoneAt: string | null; undoReason: string | null; createdAt: string }
type Kind = { code: string; labelAr: string; action: string; agents: string[]; forbidden: string; forbiddenAr: string }
type Member = { code: string; nameAr: string; jobAr: string }
type Overview = { config: Config; agents: Agent[]; actions: Act[]; pending: number; missing: Member[]; kinds: Kind[]; provider: string; levels: Record<string, string> }
type Req = { id: string; number: number; agentId: string; agent: string; color: string; kind: string; title: string; details: string | null; needsCode: boolean; actionKind: string | null; toLevel: string | null; status: string; decidedBy: string | null; decidedAt: string | null; note: string | null; verifyResult: string | null; verifyNote: string | null; createdAt: string; eligible?: boolean }
type Mem = { id: string; number: number; agentId: string; agent: string; kind: string; text: string; context: string | null; route: string | null; source: string; status: string; decidedBy: string | null; note: string | null; retiredReason: string | null; legacyId: string | null; createdAt: string }
type Spend = { day: string; agentId: string; agent: string; usd: number; calls: number; refused: number }
type Hist = { kind: string; kindAr: string; from: string | null; to: string; by: string | null; reason: string; at: string }

const LEVEL_AR: Record<string, string> = { off: 'مطفي', read: 'يشوف بس', suggest: 'يقترح', auto: 'ينفّذ لحاله' }
const LEVEL_CLS: Record<string, Tone | ''> = { off: '', read: 'primary', suggest: 'warn', auto: 'ok' }
const MODE_AR: Record<string, [string, Tone | '']> = { auto: ['سوّاها لحاله', 'ok'], suggest: ['اقترح', 'warn'], refused: ['انرفض', 'danger'] }
const REFUSED_AR: Record<string, string> = {
  all_stopped: 'الكل موقوف', stopped: 'الوكيل موقوف', 'forbidden:money': 'ممنوع بالكود (فلوس)', 'forbidden:permissions': 'ممنوع بالكود (صلاحيات)',
  'forbidden:penalty': 'ممنوع بالكود (عقوبات)', 'forbidden:delete': 'ممنوع بالكود (حذف)', 'level:off': 'درجته «مطفي»', 'level:read': 'درجته «يشوف بس»',
  daily_limit: 'وصل حد اليوم', failed: 'فشل التنفيذ', unknown_kind: 'نوع مو معروف',
}
const STATUS_AR: Record<string, [string, Tone | '']> = {
  new: ['ينتظرك', 'warn'], accepted: ['مقبول', 'primary'], rejected: ['مرفوض', 'danger'], done: ['خلص ✓', 'ok'], verifying: ['الوكيل يتأكد', 'primary'],
  proposed: ['ينتظرك', 'warn'], active: ['فعّال', 'ok'], retired: ['متقاعد', ''],
}
const SOURCE_AR: Record<string, string> = { owner: 'المالك', agent: 'الوكيل', legacy: 'من القديم' }
const usd = (n: number) => '$' + (n < 1 ? n.toFixed(3) : n.toFixed(2))
const refusedAr = (r: string | null) => (r ? REFUSED_AR[r] ?? (r.startsWith('engine:') ? 'ماعنده صلاحية بالمحرك' : r) : '')

function Meter({ spent, cap, label }: { spent: number; cap: number; label: string }) {
  const pct = cap > 0 ? Math.min(100, (spent / cap) * 100) : 0
  return (
    <div>
      <div className="spread meta"><span>{label}</span><span><bdi className="num">{usd(spent)}</bdi> من <bdi className="num">{usd(cap)}</bdi></span></div>
      <div className="bar" role="progressbar" aria-label={label} aria-valuenow={Math.round(pct)} aria-valuemax={100}><i className={pct >= 100 ? 'danger' : pct >= 80 ? 'warn' : 'ok'} style={{ width: Math.max(spent > 0 ? 2 : 0, pct) + '%' }} /></div>
    </div>
  )
}

async function run(p: Promise<unknown>, ok: string, reload: () => void) {
  try {
    await p
    toast(ok)
    reload()
    return true
  } catch (e) {
    toast(errMsg(e), true)
    return false
  }
}

const TAB_KEYS = ['board', 'ladder', 'requests', 'memory', 'spend', 'settings'] as const
type TabKey = (typeof TAB_KEYS)[number]

export default function Ai() {
  const ov = useLoad(() => api<Overview>('/agents/overview'), [])
  const [tab, setTab] = useState<TabKey>(() => {
    const t = new URLSearchParams(location.search).get('tab')
    return TAB_KEYS.includes(t as TabKey) ? (t as TabKey) : 'board'
  })
  const [agent, setAgent] = useState('')
  const d = ov.data
  return (
    <>
      <PageHead title="🧠 الذكاء" sub="وكلاء النظام: شنو درجة كل واحد، شنو سوّى، شكد صرف، وشنو ينتظر قرارك. الفلوس والصلاحيات والعقوبات والحذف ممنوعة عليهم بالكود." />
      <ErrorBox error={ov.error} />
      {!d ? <Loading /> : (
        <>
          <Tabs value={tab} onChange={setTab} label="أقسام الذكاء" items={[
            { key: 'board', label: 'اللوحة' }, { key: 'ladder', label: '🪜 السلّم' }, { key: 'requests', label: '📨 طلبات التحديث', count: d.pending || null },
            { key: 'memory', label: '📘 الذاكرة' }, { key: 'spend', label: '💸 الصرف' }, { key: 'settings', label: '⚙️ السقوف والبوابة' },
          ]} />
          {tab === 'board' && <Board d={d} reload={ov.reload} openLadder={(id) => { setAgent(id); setTab('ladder') }} openRequests={() => setTab('requests')} />}
          {tab === 'ladder' && <Ladder d={d} agent={agent || d.agents[0]?.id || ''} setAgent={setAgent} reload={ov.reload} />}
          {tab === 'requests' && <Requests reload={ov.reload} />}
          {tab === 'memory' && <Memory agents={d.agents} reload={ov.reload} />}
          {tab === 'spend' && <SpendTab />}
          {tab === 'settings' && <Settings c={d.config} reload={ov.reload} />}
        </>
      )}
    </>
  )
}

function Board({ d, reload, openLadder, openRequests }: { d: Overview; reload: () => void; openLadder: (id: string) => void; openRequests: () => void }) {
  const [edit, setEdit] = useState<Agent | null>(null)
  const c = d.config
  const live = c.stopped ? 0 : d.agents.filter((a) => !a.stopped).length
  const startAll = async () => {
    if (await askConfirm('تشغّل الوكلاء؟ اللي مو موقوف بروحه يرجع يشتغل بدرجته.', { ok: 'شغّل' })) run(post('/agents/stop-all', { stop: false }), 'انشغلوا', reload)
  }
  const start = async (a: Agent) => {
    if (await askConfirm('تشغّل «' + a.nameAr + '»؟', { ok: 'شغّل' })) run(post('/agents/agent/' + a.id + '/stop', { stop: false }), 'انشغل', reload)
  }
  const undo = async (x: Act) => {
    const reason = await askInput('تراجع عن فعل ' + x.agent + ' #' + x.number, 'ليش؟ (التراجع ينحسب عليه — ٣ بالشهر ينزل «يقترح»)')
    if (reason) run(post('/agents/actions/' + x.id + '/undo', { reason }), 'انرجع', reload)
  }
  return (
    <div className="stack">
      {c.stopped && (
        <div className="alert warn spread">
          <span>⛔ <b>كل الوكلاء موقوفين</b>{c.stopReason ? ' — ' + c.stopReason : ''}</span>
          <button type="button" className="btn sm primary" onClick={startAll}>▶ شغّل الكل</button>
        </div>
      )}
      {d.provider === 'off' && <div className="alert info">🔒 ماكو مزوّد ذكاء مشغّل بعد (المرحلة ١) — ولا طلب يطلع برّا السيرفر. الأساس جاهز: السلّم والسقوف والبوابة.</div>}
      <div className="stats">
        <Stat label="شغالين" value={live} hint={'من ' + d.agents.length + ' وكيل'} tone={live ? 'green' : 'slate'} icon="🤖" />
        <Stat label="صرف اليوم" value={<span className="num">{usd(c.spentToday)}</span>} hint={'السقف ' + usd(c.dailyUsd)} tone={c.spentToday >= c.dailyUsd ? 'red' : 'blue'} icon="💸" />
        <Stat label="صرف الشهر" value={<span className="num">{usd(c.spentMonth)}</span>} hint={'السقف ' + usd(c.monthlyUsd)} tone={c.spentMonth >= c.monthlyUsd ? 'red' : 'blue'} icon="📅" />
        <Stat label="ينتظر قرارك" value={d.pending} tone={d.pending ? 'amber' : 'slate'} icon="📨" onClick={d.pending ? openRequests : undefined} />
      </div>
      {d.missing.length > 0 && (
        <div className="card spread">
          <div>
            <b>الفريق ناقص {d.missing.length}</b>
            <div className="meta">{d.missing.map((m) => m.nameAr).join('، ')} — ينفتحون حسابات وكيل <b>موقوفة</b> وبلا أي درجة.</div>
          </div>
          <button type="button" className="btn primary" onClick={() => run(post('/agents/team'), 'انفتح الفريق', reload)}>+ جهّز الفريق</button>
        </div>
      )}
      {!c.stopped && (
        <div className="row">
          <DeleteButton label="⛔ أوقف كل الوكلاء" ok="إيقاف" confirm="⛔ إيقاف كل الوكلاء" reason="ليش؟ (ينكتب بالسجل)" onConfirm={(reason) => run(post('/agents/stop-all', { stop: true, reason }), 'انوقفوا كلهم', reload)} />
        </div>
      )}
      <div className="grid2">
        {d.agents.map((a) => {
          const on = a.levels.filter((l) => !l.forbidden && l.level !== 'off')
          return (
            <div key={a.id} className={'card' + (a.stopped || c.stopped ? ' is-muted' : ' is-ok')} style={{ borderInlineStart: '5px solid ' + a.color }}>
              <div className="spread">
                <div>
                  <b style={{ fontSize: '1.05rem' }}>{a.nameAr}</b>
                  {a.legacy && <> <Badge title="الوكيل بالنظام القديم">{a.legacy}</Badge></>}
                  {a.seesNames && <> <Badge tone="warn">يشوف الأسماء</Badge></>}
                </div>
                {a.stopped ? <Badge tone="danger" title={a.stopReason ?? ''}>موقوف</Badge> : <Badge tone="ok">شغال</Badge>}
              </div>
              <div className="meta" style={{ margin: '6px 0 10px' }}>{a.jobAr}</div>
              {a.stopped && a.stopReason && <div className="hint">السبب: {a.stopReason}</div>}
              <Meter spent={a.spentToday} cap={a.dailyUsd} label="اليوم" />
              <div style={{ height: 8 }} />
              <Meter spent={a.spentMonth} cap={a.monthlyUsd} label="الشهر" />
              <div className="row" style={{ marginTop: 10 }}>
                {on.length === 0 ? <span className="hint">ولا نوع فعل مفتوح إله بعد</span> : on.map((l) => <Badge key={l.kind} tone={LEVEL_CLS[l.level]}>{l.labelAr}: {LEVEL_AR[l.level]}</Badge>)}
              </div>
              <div className="hint" style={{ marginTop: 8 }}>
                آخر فعل: {a.lastAction ? fmtDateTime(a.lastAction) : '—'}{a.pendingRequests ? ' · ' + a.pendingRequests + ' ينتظرك' : ''}
              </div>
              <div className="row" style={{ marginTop: 10 }}>
                {a.stopped
                  ? <button type="button" className="btn sm soft" onClick={() => start(a)}>▶ تشغيل</button>
                  : <DeleteButton label="⏹ إيقاف" ok="إيقاف" confirm={'إيقاف «' + a.nameAr + '»'} reason="ليش؟ (ينكتب بالسجل)" onConfirm={(reason) => run(post('/agents/agent/' + a.id + '/stop', { stop: true, reason }), 'انوقف', reload)} />}
                <button type="button" className="btn sm soft" onClick={() => openLadder(a.id)}>🪜 السلّم</button>
                <EditButton onClick={() => setEdit(a)} />
              </div>
            </div>
          )
        })}
      </div>
      <h3 style={{ margin: '8px 0 0' }}>آخر الأفعال</h3>
      {d.actions.length === 0 ? <Empty icon="🤖" title="ماكو أفعال بعد" reason="الوكلاء كلهم «مطفي» لحد ما ترقّيهم من السلّم — وماكو مزوّد ذكاء مشغّل بالمرحلة ١." /> : <ActionsTable list={d.actions} undo={undo} />}
      {edit && <EditAgent a={edit} onClose={() => setEdit(null)} reload={reload} />}
    </div>
  )
}

function ActionsTable({ list, undo }: { list: Act[]; undo: (x: Act) => void }) {
  return (
    <div className="table-wrap">
      <table className="table">
        <thead><tr><th>الفعل</th><th>الوكيل</th><th>النوع</th><th>شنو صار</th><th>ليش؟</th><th>الوقت</th><th /></tr></thead>
        <tbody>{list.map((x) => {
          const [m, cls] = MODE_AR[x.mode] ?? [x.mode, '']
          return (
            <tr key={x.id} className={x.undoneAt ? 'inactive' : ''}>
              <td>{x.summary}</td>
              <td><span style={{ color: x.color, fontWeight: 700 }}>●</span> {x.agent}</td>
              <td>{x.kindAr}</td>
              <td><Badge tone={cls}>{m}</Badge>{x.refused && <span className="hint"> {refusedAr(x.refused)}</span>}{x.undoneAt && <span className="hint"> · انرجع: {x.undoReason}</span>}</td>
              <td><span className="hint" dir="auto">{Object.entries(x.why).map(([k, v]) => k + ': ' + String(v)).join(' · ')}</span></td>
              <td className="num">{fmtDateTime(x.createdAt)}</td>
              <td>{x.mode === 'auto' && !x.undoneAt && <WarnButton sm onClick={() => undo(x)}>↩ تراجع</WarnButton>}</td>
            </tr>
          )
        })}</tbody>
      </table>
    </div>
  )
}

function EditAgent({ a, onClose, reload }: { a: Agent; onClose: () => void; reload: () => void }) {
  const [f, setF] = useState({ nameAr: a.nameAr, color: a.color, model: a.model, dailyUsd: a.dailyUsd, monthlyUsd: a.monthlyUsd, seesNames: a.seesNames })
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    if (await run(put('/agents/agent/' + a.id, f), 'انحفظ', reload)) onClose()
  }
  return (
    <Modal title={'تعديل «' + a.nameAr + '»'} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <div className="grid2">
          <Field label="الاسم"><input className="input" value={f.nameAr} onChange={(e) => setF({ ...f, nameAr: e.target.value })} /></Field>
          <Field label="اللون"><input className="input" type="color" value={f.color} onChange={(e) => setF({ ...f, color: e.target.value })} /></Field>
          <Field label="الموديل" hint="haiku أرخص — sonnet للشغل الأصعب">
            <select className="input" value={f.model} onChange={(e) => setF({ ...f, model: e.target.value })}><option value="haiku">haiku</option><option value="sonnet">sonnet</option></select>
          </Field>
          <Field label="سقف اليوم ($)"><input className="input" type="number" step="0.01" min={0.01} dir="ltr" value={f.dailyUsd} onChange={(e) => setF({ ...f, dailyUsd: Number(e.target.value) })} /></Field>
          <Field label="سقف الشهر ($)"><input className="input" type="number" step="0.5" min={0.01} dir="ltr" value={f.monthlyUsd} onChange={(e) => setF({ ...f, monthlyUsd: Number(e.target.value) })} /></Field>
        </div>
        {a.code === 'kamal' && (
          <label className="check"><input type="checkbox" checked={f.seesNames} onChange={(e) => setF({ ...f, seesNames: e.target.checked })} /> يشوف الأسماء (الشرط الثاني «أسماء كمال» من تبويب السقوف والبوابة) — الرواتب والصور ممنوعة عليه دائماً</label>
        )}
        <div className="row"><SaveButton /><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function Ladder({ d, agent, setAgent, reload }: { d: Overview; agent: string; setAgent: (id: string) => void; reload: () => void }) {
  const lv = useLoad(() => (agent ? api<{ levels: Level[]; history: Hist[] }>('/agents/agent/' + agent + '/levels') : Promise.resolve({ levels: [], history: [] })), [agent])
  const a = d.agents.find((x) => x.id === agent)
  const kindAgents = Object.fromEntries(d.kinds.map((k) => [k.code, k.agents]))
  const change = async (l: Level, level: string) => {
    if (!a || level === l.level) return
    const up = ['off', 'read', 'suggest', 'auto'].indexOf(level) > ['off', 'read', 'suggest', 'auto'].indexOf(l.level)
    const reason = await askInput((up ? '⬆️ ترقية ' : '⬇️ تنزيل ') + a.nameAr + ' بـ«' + l.labelAr + '» لـ«' + LEVEL_AR[level] + '»', 'السبب (ينكتب بتاريخ السلّم)')
    if (reason) {
      await run(post('/agents/agent/' + a.id + '/levels/' + l.kind, { level, reason }), up ? 'انرقّى' : 'نزل', () => { lv.reload(); reload() })
    }
  }
  if (d.agents.length === 0) return <Empty icon="🪜" title="ماكو وكلاء بعد" reason="جهّز الفريق من «اللوحة» أول — ينفتحون موقوفين وبلا درجات." />
  const c = d.config
  return (
    <div className="stack">
      <div className="card row">
        <select className="input" style={{ maxWidth: 260 }} value={agent} onChange={(e) => setAgent(e.target.value)} aria-label="الوكيل">
          {d.agents.map((x) => <option key={x.id} value={x.id}>{x.nameAr}</option>)}
        </select>
        <span className="hint">«ينفّذ لحاله» يحتاج {c.gateDecided} قرار و{c.gatePct}٪ قبول بآخر 30 يوم، والترقية بإيدك بس. {c.demoteAfter} رفض/تراجع بالشهر = ينزل «يقترح» لحاله. حد اليوم {c.autoPerDay} أفعال لكل نوع.</span>
      </div>
      <ErrorBox error={lv.error} />
      {!lv.data ? <Loading /> : (
        <>
          <div className="table-wrap">
            <table className="table">
              <thead><tr><th>نوع الفعل</th><th>الدرجة</th><th>القرارات (30 يوم)</th><th>البوابة</th><th>غيّر</th></tr></thead>
              <tbody>{lv.data.levels.map((l) => (
                <tr key={l.kind} className={l.forbidden ? 'inactive' : ''}>
                  <td>{l.labelAr}{a && kindAgents[l.kind]?.includes(a.code) && <> <Badge tone="primary">شغله</Badge></>}</td>
                  <td>{l.forbidden ? <Badge tone="danger">⛔ ممنوع بالكود ({d.kinds.find((k) => k.code === l.kind)?.forbiddenAr})</Badge> : <Badge tone={LEVEL_CLS[l.level]}>{LEVEL_AR[l.level]}</Badge>}</td>
                  <td className="num">{l.forbidden ? '—' : `${l.accepted}/${l.decided} مقبول${l.decided ? ' (' + l.pct + '٪)' : ''}${l.bad ? ' · ' + l.bad + ' رفض/تراجع' : ''}`}</td>
                  <td>{l.forbidden ? '—' : l.eligible ? <Badge tone="ok">مؤهل</Badge> : <span className="hint">مو بعد</span>}</td>
                  <td>{!l.forbidden && (
                    <select className="input" aria-label={'درجة ' + l.labelAr} value={l.level} onChange={(e) => change(l, e.target.value)}>
                      {['off', 'read', 'suggest', 'auto'].map((x) => <option key={x} value={x} disabled={x === 'auto' && !l.eligible && l.level !== 'auto'}>{LEVEL_AR[x]}{x === 'auto' && !l.eligible ? ' (ما وصل البوابة)' : ''}</option>)}
                    </select>
                  )}</td>
                </tr>
              ))}</tbody>
            </table>
          </div>
          <h3 style={{ margin: '8px 0 0' }}>تاريخ السلّم</h3>
          {lv.data.history.length === 0 ? <Empty title="ماكو تغيير بعد" reason="كل ترقية أو نزول ينكتب هنا ويا سببه ومنو سوّاه." /> : (
            <div className="table-wrap">
              <table className="table">
                <thead><tr><th>النوع</th><th>من ← لـ</th><th>منو</th><th>السبب</th><th>متى</th></tr></thead>
                <tbody>{lv.data.history.map((h, i) => (
                  <tr key={i}>
                    <td>{h.kindAr}</td>
                    <td>{LEVEL_AR[h.from ?? 'off']} ← <b>{LEVEL_AR[h.to]}</b></td>
                    <td>{h.by ?? <Badge tone="warn">النظام (نزول تلقائي)</Badge>}</td>
                    <td>{h.reason}</td>
                    <td className="num">{fmtDateTime(h.at)}</td>
                  </tr>
                ))}</tbody>
              </table>
            </div>
          )}
        </>
      )}
    </div>
  )
}

function Requests({ reload }: { reload: () => void }) {
  const [open, setOpen] = useState(true)
  const rq = useLoad(() => api<{ list: Req[] }>('/agents/requests'), [])
  const again = () => { rq.reload(); reload() }
  const list = (rq.data?.list ?? []).filter((r) => !open || r.status === 'new' || r.status === 'verifying')
  const accept = async (r: Req) => {
    const msg = r.kind === 'promotion' ? 'ترقّي ' + r.agent + ': ' + r.title + '؟' : 'تقبل طلب ' + r.agent + ': «' + r.title + '»؟'
    if (await askConfirm(msg, { ok: r.kind === 'promotion' ? 'رقّي' : 'اقبل' })) run(post('/agents/requests/' + r.id + '/decide', { accept: true, note: '' }), 'انقبل', again)
  }
  const reject = async (r: Req) => {
    const note = await askInput('رفض طلب ' + r.agent, 'ليش؟ (الوكيل يتعلم من السبب)')
    if (note) run(post('/agents/requests/' + r.id + '/decide', { accept: false, note }), 'انرفض', again)
  }
  const done = async (r: Req) => {
    if (await askConfirm('التطوير «' + r.title + '» انبنى؟ ' + r.agent + ' راح يتأكد بنفسه.', { ok: 'تم' })) run(post('/agents/requests/' + r.id + '/done'), 'ينتظر تأكد الوكيل', again)
  }
  return (
    <div className="stack">
      <div className="row">
        <div className="seg" role="radiogroup" aria-label="العرض">
          <button type="button" className={open ? 'on' : ''} onClick={() => setOpen(true)}>المفتوحة</button>
          <button type="button" className={!open ? 'on' : ''} onClick={() => setOpen(false)}>الكل</button>
        </div>
        <span className="hint">الوكيل يطلب تطوير (أداة ناقصة) أو ترقية — وانت تقرر. الترقية تمر بالبوابة.</span>
      </div>
      <ErrorBox error={rq.error} />
      {!rq.data ? <Loading /> : list.length === 0 ? <Empty icon="📨" title={open ? 'ماكو طلبات مفتوحة' : 'ماكو طلبات'} reason="الوكيل يرفع طلب لما يحتاج أداة أو يوصل البوابة ويريد ترقية — وماكو وكيل شغال بالمرحلة ١." /> : list.map((r) => {
        const [st, cls] = STATUS_AR[r.status] ?? [r.status, '']
        return (
          <div key={r.id} className={'card' + (r.status === 'new' ? ' is-warn' : '')} style={{ borderInlineStart: '5px solid ' + r.color }}>
            <div className="spread">
              <b>#{r.number} {r.kind === 'promotion' ? '⬆️' : '🛠️'} {r.title}</b>
              <Badge tone={cls}>{st}</Badge>
            </div>
            <div className="meta">{r.agent} · {fmtDate(r.createdAt)}{r.needsCode ? ' · يحتاج برمجة' : ''}{r.kind === 'promotion' && r.eligible === false ? ' · ⚠️ ما وصل البوابة بعد' : ''}</div>
            {r.details && <p style={{ margin: '8px 0' }}>{r.details}</p>}
            {r.note && <div className="hint">قرارك: {r.note}</div>}
            {r.verifyResult && <div className="hint">تأكد الوكيل: {r.verifyResult === 'found' ? 'لگاه ✓' : 'ما لگاه'}{r.verifyNote ? ' — ' + r.verifyNote : ''}</div>}
            <div className="row" style={{ marginTop: 8 }}>
              {r.status === 'new' && <><ApproveButton sm disabled={r.kind === 'promotion' && r.eligible === false} onClick={() => accept(r)}>{r.kind === 'promotion' ? '✓ رقّي' : '✓ اقبل'}</ApproveButton><RejectButton sm onClick={() => reject(r)}>✕ ارفض</RejectButton></>}
              {r.status === 'accepted' && r.kind === 'dev' && <button type="button" className="btn sm soft" onClick={() => done(r)}>✓ انبنى</button>}
            </div>
          </div>
        )
      })}
    </div>
  )
}

function Memory({ agents, reload }: { agents: Agent[]; reload: () => void }) {
  const [agent, setAgent] = useState('')
  const [status, setStatus] = useState('')
  const mem = useLoad(() => api<{ list: Mem[] }>('/agents/memory?agent=' + agent + '&status=' + status), [agent, status])
  const [f, setF] = useState({ agentId: '', kind: 'lesson', text: '', route: '' })
  const again = () => { mem.reload(); reload() }
  const add = async (e: React.FormEvent) => {
    e.preventDefault()
    if (await run(post('/agents/memory', { ...f, context: '' }), 'انحفظ — فعّال هسه', again)) setF({ ...f, text: '', route: '' })
  }
  const decide = async (m: Mem, accept: boolean) => {
    if (accept) {
      if (await askConfirm('تفعّل هالدرس لـ' + m.agent + '؟\n«' + m.text + '»', { ok: 'فعّل' })) run(post('/agents/memory/' + m.id + '/decide', { accept: true, note: '' }), 'صار فعّال', again)
    } else {
      const note = await askInput('رفض الدرس', 'ليش؟')
      if (note) run(post('/agents/memory/' + m.id + '/decide', { accept: false, note }), 'انرفض', again)
    }
  }
  return (
    <div className="stack">
      <form className="card stack" onSubmit={add}>
        <b>درس جديد منك (فعّال فوراً)</b>
        <div className="grid2">
          <Field label="الوكيل">
            <select className="input" value={f.agentId} onChange={(e) => setF({ ...f, agentId: e.target.value })}>
              <option value="">— اختار —</option>
              {agents.map((a) => <option key={a.id} value={a.id}>{a.nameAr}</option>)}
            </select>
          </Field>
          <Field label="النوع">
            <div className="seg" role="radiogroup" aria-label="النوع" style={{ width: '100%' }}>
              <button type="button" className={f.kind === 'lesson' ? 'on' : ''} onClick={() => setF({ ...f, kind: 'lesson' })}>📘 درس</button>
              <button type="button" className={f.kind === 'guide' ? 'on' : ''} onClick={() => setF({ ...f, kind: 'guide' })}>🧭 تعليمة شاشة</button>
            </div>
          </Field>
          {f.kind === 'guide' && <Field label="الشاشة" hint="مسار الصفحة، مثل /admin/bookings"><input className="input" dir="ltr" value={f.route} onChange={(e) => setF({ ...f, route: e.target.value })} /></Field>}
        </div>
        <Field label="النص" hint="5 لـ1000 حرف — لا تكتب رواتب ولا أرقام تلفونات"><textarea className="input" rows={3} value={f.text} onChange={(e) => setF({ ...f, text: e.target.value })} /></Field>
        <div className="row"><SaveButton disabled={!f.agentId || f.text.trim().length < 5}>حفظ الدرس</SaveButton></div>
      </form>
      <div className="card row">
        <select className="input" style={{ maxWidth: 220 }} value={agent} onChange={(e) => setAgent(e.target.value)} aria-label="الوكيل">
          <option value="">كل الوكلاء</option>
          {agents.map((a) => <option key={a.id} value={a.id}>{a.nameAr}</option>)}
        </select>
        <select className="input" style={{ maxWidth: 200 }} value={status} onChange={(e) => setStatus(e.target.value)} aria-label="الحالة">
          <option value="">كل الحالات</option>
          <option value="proposed">ينتظرك</option>
          <option value="active">فعّال</option>
          <option value="rejected">مرفوض</option>
          <option value="retired">متقاعد</option>
        </select>
      </div>
      <ErrorBox error={mem.error} />
      {!mem.data ? <Loading /> : mem.data.list.length === 0 ? <Empty icon="📘" title="ماكو دروس" reason={agent || status ? 'بهالفلتر ماكو شي — غيّر الوكيل أو الحالة' : 'اكتب أول درس من فوگ، أو تنتظر دروس القديم من الاستيراد'} /> : (
        <div className="table-wrap">
          <table className="table">
            <thead><tr><th>الدرس</th><th>الوكيل</th><th>المصدر</th><th>الحالة</th><th>التاريخ</th><th /></tr></thead>
            <tbody>{mem.data.list.map((m) => {
              const [st, cls] = STATUS_AR[m.status] ?? [m.status, '']
              return (
                <tr key={m.id} className={m.status === 'retired' || m.status === 'rejected' ? 'inactive' : ''}>
                  <td><span>{m.kind === 'guide' ? '🧭 ' : '📘 '}{m.text}</span>{m.route && <span className="code"> {m.route}</span>}</td>
                  <td>{m.agent}</td>
                  <td>{SOURCE_AR[m.source] ?? m.source}{m.legacyId && <span className="hint"> ({m.legacyId})</span>}</td>
                  <td><Badge tone={cls} title={m.note ?? m.retiredReason ?? ''}>{st}</Badge></td>
                  <td className="num">{fmtDate(m.createdAt)}</td>
                  <td><div className="row">
                    {m.status === 'proposed' && <><ApproveButton sm onClick={() => decide(m, true)}>✓ فعّل</ApproveButton><RejectButton sm onClick={() => decide(m, false)}>✕ ارفض</RejectButton></>}
                    {m.status === 'active' && <DeleteButton label="⏹ تقاعد" ok="تقاعد" confirm="تقاعد الدرس" reason="ليش؟ (ما ينحذف — يبقى بالسجل)" onConfirm={(reason) => run(post('/agents/memory/' + m.id + '/retire', { reason }), 'تقاعد', again)} />}
                  </div></td>
                </tr>
              )
            })}</tbody>
          </table>
        </div>
      )}
    </div>
  )
}

function SpendTab() {
  const sp = useLoad(() => api<{ list: Spend[] }>('/agents/spend?days=30'), [])
  const total = (sp.data?.list ?? []).reduce((s, x) => s + x.usd, 0)
  return (
    <div className="stack">
      <div className="hint">كل طلب للمزوّد ينكتب قبل ما يطلع (حجز الكلفة المتوقعة) وبعده (الكلفة الحقيقية). المرفوض (سقف، خصوصية، إيقاف) كلفته صفر وينكتب سببه بس، مو محتواه.</div>
      <ErrorBox error={sp.error} />
      {!sp.data ? <Loading /> : sp.data.list.length === 0 ? <Empty icon="💸" title="ماكو صرف بآخر 30 يوم" reason="ماكو مزوّد ذكاء مشغّل بعد — ولا طلب طلع برّا السيرفر." /> : (
        <>
          <div className="stats"><Stat label="آخر 30 يوم" value={<span className="num">{usd(total)}</span>} tone="blue" icon="💸" /></div>
          <div className="table-wrap">
            <table className="table">
              <thead><tr><th>اليوم</th><th>الوكيل</th><th>الكلفة</th><th>طلبات</th><th>مرفوضة</th></tr></thead>
              <tbody>{sp.data.list.map((x) => (
                <tr key={x.day + x.agentId}>
                  <td className="num">{x.day}</td>
                  <td>{x.agent}</td>
                  <td className="num">{usd(x.usd)}</td>
                  <td className="num">{x.calls}</td>
                  <td className="num">{x.refused || '—'}</td>
                </tr>
              ))}</tbody>
            </table>
          </div>
        </>
      )}
    </div>
  )
}

function Settings({ c, reload }: { c: Config; reload: () => void }) {
  const [f, setF] = useState({ dailyUsd: c.dailyUsd, monthlyUsd: c.monthlyUsd, kamalNames: c.kamalNames, gateDecided: c.gateDecided, gatePct: c.gatePct, autoPerDay: c.autoPerDay, demoteAfter: c.demoteAfter })
  const num = (k: keyof typeof f) => (e: React.ChangeEvent<HTMLInputElement>) => setF({ ...f, [k]: Number(e.target.value) })
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    if (f.kamalNames !== c.kamalNames && f.kamalNames !== 'none' && !(await askConfirm('كمال راح يشوف ' + (f.kamalNames === 'staff' ? 'أسماء الموظفين' : 'أسماء الموظفين والزبائن') + ' (إذا مفعّل بملفه). الرواتب والصور تبقى ممنوعة. متأكد؟', { danger: true, ok: 'نعم' }))) return
    run(put('/agents/config', f), 'انحفظ', reload)
  }
  return (
    <form className="stack" onSubmit={save}>
      <div className="card stack">
        <b>💸 سقف كل الوكلاء سوا</b>
        <div className="grid2">
          <Field label="اليوم ($)" hint="القديم: 3$ (الداخلي 2 + الخارجي 1)"><input className="input" type="number" step="0.5" min={0.01} dir="ltr" value={f.dailyUsd} onChange={num('dailyUsd')} /></Field>
          <Field label="الشهر ($)"><input className="input" type="number" step="1" min={0.01} dir="ltr" value={f.monthlyUsd} onChange={num('monthlyUsd')} /></Field>
        </div>
      </div>
      <div className="card stack">
        <b>🪜 البوابة</b>
        <div className="grid2">
          <Field label="أقل عدد قرارات (30 يوم)"><input className="input" type="number" min={5} max={500} dir="ltr" value={f.gateDecided} onChange={num('gateDecided')} /></Field>
          <Field label="أقل نسبة قبول ٪"><input className="input" type="number" min={50} max={100} dir="ltr" value={f.gatePct} onChange={num('gatePct')} /></Field>
          <Field label="حد التلقائي باليوم لكل نوع"><input className="input" type="number" min={1} max={100} dir="ltr" value={f.autoPerDay} onChange={num('autoPerDay')} /></Field>
          <Field label="ينزل بعد كم رفض/تراجع بالشهر"><input className="input" type="number" min={1} max={20} dir="ltr" value={f.demoteAfter} onChange={num('demoteAfter')} /></Field>
        </div>
      </div>
      <div className="card stack">
        <b>🔒 أسماء كمال</b>
        <div className="hint">كل الوكلاء يشوفون «موظف#1» و«زبون#1» بدل الأسماء. كمال بس ممكن يشوفها — بشرطين: هنا، و«يشوف الأسماء» بملفه. الرواتب والصور والتواقيع ما تطلع أبداً، حتى لكمال.</div>
        <select className="input" style={{ maxWidth: 320 }} value={f.kamalNames} onChange={(e) => setF({ ...f, kamalNames: e.target.value })} aria-label="أسماء كمال">
          <option value="none">ولا اسم</option>
          <option value="staff">أسماء الموظفين</option>
          <option value="staff_customers">أسماء الموظفين والزبائن</option>
        </select>
      </div>
      <div className="row"><SaveButton /></div>
    </form>
  )
}
