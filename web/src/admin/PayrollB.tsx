import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Field, Loading, Modal, PageHead, today } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { money } from './Finance'

type Profile = { accountId: string; name: string; salary: number; kind: string; shift: string | null; hoursPerDay: number; daysPerMonth: number; dailyTarget: number | null; suggested: boolean }
type Target = Profile & { kindAr: string; leaveDays: number; workDays: number; overhead: number; shiftShare: number; target: number; daily: number; hourly: number; manual: boolean; brought: number; jobs: number; pct: number; remaining: number; forecast: number; dailyNeeded: number }
type Targets = { month: string; marginPct: number; downtimeDays: number; elapsed: number; finance: number; fixed: number; adminSalaries: number; pool: number; earners: Target[]; others: Profile[]; totalTarget: number; totalBrought: number }
type Config = { marginPct: number; leaderPct: number; techPct: number; noLeaderPct: number; updatedBy: string | null; updatedAt: string | null }
type Downtime = { id: string; from: string; to: string; reason: string; by: string; stoppedAt: string | null; stopReason: string | null }
type Fixed = { id: string; nameAr: string; amount: number; from: string; to: string | null; reason: string; by: string }

const KIND: Record<string, string> = { earner: 'يدخّل فلوس', admin: 'إداري', booking_admin: 'إداري حجوزات' }
const SHIFT: Record<string, string> = { morning: 'صباحي', evening: 'مسائي' }
const pctBar = (p: number) => <div style={{ background: 'var(--border)', borderRadius: 4, height: 6, minWidth: 60 }}><div style={{ width: Math.min(100, p) + '%', height: 6, borderRadius: 4, background: p >= 100 ? 'var(--ok, #16a34a)' : 'var(--accent, #2563eb)' }} /></div>

async function run(p: Promise<unknown>, ok: string, after?: () => void) {
  try {
    await p
    toast(ok)
    after?.()
  } catch (e) {
    toast(errMsg(e), true)
  }
}

// «التكاليف والأهداف» (٧.١٠ / ٧.١٣ / ٧.١٤) — للمالك. الهدف مؤشّر بس: الراتب ما ينقص بيه.
export function TargetsTab() {
  const [month, setMonth] = useState(today().slice(0, 7))
  const d = useLoad(() => api<Targets>('/payroll/targets?month=' + month), [month])
  const [edit, setEdit] = useState<Profile | null>(null)
  const v = d.data
  const all: Profile[] = v ? [...v.earners, ...v.others] : []
  return (
    <div className="stack">
      <div className="row">
        <input className="input" type="month" style={{ maxWidth: 180 }} value={month} onChange={(e) => setMonth(e.target.value)} aria-label="الشهر" />
        {v && <span className="hint">مضى {Math.round(v.elapsed * 100)}٪ من الشهر · نسبة الربح {v.marginPct}٪ · أيام توقف {v.downtimeDays}</span>}
      </div>
      <ErrorBox error={d.error} />
      {!v ? <Loading /> : <>
        <div className="grid2">
          <div className="card"><div className="hint">اللي يتوزع على الأهداف</div><div style={{ fontSize: 20, fontWeight: 700 }}>{money(v.pool)}</div>
            <div className="hint">رواتب الإداريين {money(v.adminSalaries)} + مصاريف الشهر اللي فات {money(v.finance)} + الثابتة {money(v.fixed)}</div></div>
          <div className="card"><div className="hint">الفريق: دخّل من الهدف</div><div style={{ fontSize: 20, fontWeight: 700 }}>{money(v.totalBrought)} <span className="hint">من {money(v.totalTarget)}</span></div>
            {pctBar(v.totalTarget ? (v.totalBrought * 100) / v.totalTarget : 0)}</div>
        </div>
        <h2>اللي يدخّلون فلوس</h2>
        {v.earners.length === 0 ? <div className="card empty">ماكو — حدد التصنيف من الجدول اللي جوه</div> : (
          <table className="table">
            <thead><tr><th>الموظف</th><th>أيام الشغل</th><th>الهدف</th><th>باليوم</th><th>دخّل</th><th>النسبة</th><th>يحتاج باليوم</th><th /></tr></thead>
            <tbody>{v.earners.map((t) => (
              <tr key={t.accountId}>
                <td>{t.name}{t.shift && <span className="hint"> · {SHIFT[t.shift]}</span>}{t.suggested && <span className="badge">مقترح</span>}
                  <div className="hint">راتب {money(t.salary)} + حصة {money(t.overhead)}{t.shiftShare ? ' + شفت ' + money(t.shiftShare) : ''}</div></td>
                <td>{t.workDays}{t.leaveDays > 0 && <div className="hint">إجازات {t.leaveDays}</div>}</td>
                <td><b>{money(t.target)}</b>{t.manual && <span className="badge">يدوي</span>}</td>
                <td>{money(t.daily)}<div className="hint">{money(t.hourly)}/ساعة</div></td>
                <td>{money(t.brought)}<div className="hint">{t.jobs} حجز</div></td>
                <td style={{ minWidth: 90 }}>{t.pct}٪{pctBar(t.pct)}</td>
                <td>{t.remaining > 0 ? money(t.dailyNeeded) : <span className="badge ok">وصل</span>}</td>
                <td><button className="btn ghost sm" onClick={() => setEdit(t)}>تعديل</button></td>
              </tr>
            ))}</tbody>
          </table>
        )}
        {v.others.length > 0 && <>
          <h2>الإداريين</h2>
          <ul>{v.others.map((p) => <li key={p.accountId} className="spread"><span>{p.name} — {KIND[p.kind]}{p.shift ? ' (' + SHIFT[p.shift] + ')' : ''} {p.suggested && <span className="badge">مقترح</span>} <span className="hint">{money(p.salary)}</span></span>
            <button className="btn ghost sm" onClick={() => setEdit(p)}>تعديل</button></li>)}</ul>
        </>}
        <div className="hint">الموظف بلا راتب مسجل ما يطلع هنا. «مقترح» = ما محدد بعد — من منصبه (الفني والليدر يدخّلون).</div>
      </>}
      <Settings onChange={d.reload} />
      {edit && <ProfileForm p={edit} all={all} onClose={() => setEdit(null)} onDone={() => { setEdit(null); d.reload() }} />}
    </div>
  )
}

function ProfileForm({ p, onClose, onDone }: { p: Profile; all: Profile[]; onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ kind: p.kind, shift: p.shift ?? '', hoursPerDay: p.hoursPerDay, daysPerMonth: p.daysPerMonth, dailyTarget: p.dailyTarget ?? 0 })
  return (
    <Modal title={'تصنيف ' + p.name} onClose={onClose}>
      <form className="stack" onSubmit={(e) => { e.preventDefault(); run(put('/payroll/profiles/' + p.accountId, f), 'انحفظ', onDone) }}>
        <div className="grid2">
          <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => setF({ ...f, kind: e.target.value })}>{Object.entries(KIND).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
          <Field label="الشفت" hint={f.kind === 'booking_admin' ? 'راتبه يتوزع على اللي يدخّلون بشفته' : undefined}><select className="input" value={f.shift} onChange={(e) => setF({ ...f, shift: e.target.value })}>
            <option value="">—</option>{Object.entries(SHIFT).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select></Field>
          <Field label="ساعات يومه"><input className="input" type="number" min={1} max={16} step={0.5} value={f.hoursPerDay} onChange={(e) => setF({ ...f, hoursPerDay: Number(e.target.value) })} /></Field>
          <Field label="أيام شهره"><input className="input" type="number" min={1} max={31} step={0.5} value={f.daysPerMonth} onChange={(e) => setF({ ...f, daysPerMonth: Number(e.target.value) })} /></Field>
          {f.kind === 'earner' && <Field label="هدف يومي يدوي (صفر = تلقائي)"><input className="input" type="number" min={0} value={f.dailyTarget || ''} onChange={(e) => setF({ ...f, dailyTarget: Number(e.target.value) })} /></Field>}
        </div>
        <div className="actions"><button className="btn primary">حفظ</button></div>
      </form>
    </Modal>
  )
}

function Settings({ onChange }: { onChange: () => void }) {
  const cfg = useLoad(() => api<Config>('/payroll/config'), [])
  const dt = useLoad(() => api<{ list: Downtime[] }>('/payroll/downtime'), [])
  const fx = useLoad(() => api<{ list: Fixed[] }>('/payroll/fixed-costs'), [])
  const [margin, setMargin] = useState<number | null>(null)
  const [nd, setNd] = useState({ from: today(), to: today(), reason: '' })
  const [nf, setNf] = useState({ nameAr: '', amount: 0, from: today().slice(0, 7), reason: '' })
  const after = () => { cfg.reload(); dt.reload(); fx.reload(); onChange() }
  return (
    <details className="card">
      <summary><b>إعدادات الحساب</b> — نسبة الربح، أيام التوقف، والمصاريف الثابتة</summary>
      <div className="stack">
        <form className="row" onSubmit={(e) => { e.preventDefault(); run(put('/payroll/margin', { marginPct: margin }), 'انحفظت النسبة', after) }}>
          <label>نسبة ربح الشركة ٪</label>
          <input className="input" style={{ width: 100 }} type="number" min={0} max={500} value={margin ?? cfg.data?.marginPct ?? ''} onChange={(e) => setMargin(Number(e.target.value))} aria-label="نسبة الربح" />
          <button className="btn sm" disabled={margin == null}>حفظ</button>
        </form>
        <h3>أيام التوقف (ما يتحاسب عليها أحد)</h3>
        <ul>{dt.data?.list.map((x) => <li key={x.id} className="spread"><span style={x.stoppedAt ? { textDecoration: 'line-through' } : undefined}>{x.from} ← {x.to}: {x.reason} <span className="hint">{x.by}</span></span>
          {!x.stoppedAt ? <button className="btn ghost sm" onClick={async () => { const r = await askInput('إيقاف فترة التوقف', 'السبب'); if (r) run(post('/payroll/downtime/' + x.id + '/stop', { reason: r }), 'توقفت', after) }}>إيقاف</button> : <span className="hint">{x.stopReason}</span>}</li>)}</ul>
        <form className="row" onSubmit={(e) => { e.preventDefault(); run(post('/payroll/downtime', nd), 'انسجلت', () => { setNd({ ...nd, reason: '' }); after() }) }}>
          <input className="input" type="date" style={{ maxWidth: 160 }} value={nd.from} onChange={(e) => setNd({ ...nd, from: e.target.value })} aria-label="من" />
          <input className="input" type="date" style={{ maxWidth: 160 }} value={nd.to} onChange={(e) => setNd({ ...nd, to: e.target.value })} aria-label="لحد" />
          <input className="input" placeholder="السبب" value={nd.reason} onChange={(e) => setNd({ ...nd, reason: e.target.value })} aria-label="السبب" />
          <button className="btn sm" disabled={nd.reason.trim().length < 3}>+ توقف</button>
        </form>
        <h3>المصاريف الثابتة بالشهر</h3>
        <ul>{fx.data?.list.map((x) => <li key={x.id} className="spread"><span>{x.nameAr}: <b>{money(x.amount)}</b> من {x.from}{x.to ? ' لحد ' + x.to : ''} <span className="hint">{x.reason}</span></span>
          {!x.to && <button className="btn ghost sm" onClick={async () => { const m = await askInput('إيقاف ' + x.nameAr, 'آخر شهر (مثل 2026-12)', 7); if (m) run(post('/payroll/fixed-costs/' + x.id + '/stop', { last: m }), 'توقف', after) }}>إيقاف</button>}</li>)}</ul>
        <form className="row" onSubmit={(e) => { e.preventDefault(); run(post('/payroll/fixed-costs', nf), 'انضاف', () => { setNf({ ...nf, nameAr: '', amount: 0, reason: '' }); after() }) }}>
          <input className="input" placeholder="الاسم (إيجار…)" value={nf.nameAr} onChange={(e) => setNf({ ...nf, nameAr: e.target.value })} aria-label="الاسم" />
          <input className="input" style={{ width: 130 }} type="number" min={1} placeholder="المبلغ" value={nf.amount || ''} onChange={(e) => setNf({ ...nf, amount: Number(e.target.value) })} aria-label="المبلغ" />
          <input className="input" style={{ width: 160 }} type="month" value={nf.from} onChange={(e) => setNf({ ...nf, from: e.target.value })} aria-label="من شهر" />
          <input className="input" placeholder="السبب" value={nf.reason} onChange={(e) => setNf({ ...nf, reason: e.target.value })} aria-label="السبب" />
          <button className="btn sm" disabled={!nf.amount || nf.reason.trim().length < 3}>+ مصروف ثابت</button>
        </form>
      </div>
    </details>
  )
}

// «توزيع الفلوس» (٧.١١): شلون ينقسم المستلم على كادر الحجز بـ«اللي دخّله». مؤشّر بس — مو فلوس للموظف.
export function SplitTab() {
  const d = useLoad(() => api<Config>('/payroll/config'), [])
  const [f, setF] = useState<{ leaderPct: number; techPct: number; noLeaderPct: number } | null>(null)
  const cur = f ?? (d.data ? { leaderPct: d.data.leaderPct, techPct: d.data.techPct, noLeaderPct: d.data.noLeaderPct } : null)
  return (
    <div className="stack">
      <ErrorBox error={d.error} />
      {!cur ? <Loading /> : (
        <form className="card stack" onSubmit={(e) => { e.preventDefault(); run(put('/payroll/split', cur), 'انحفظ', () => { setF(null); d.reload() }) }}>
          <div className="grid2">
            <Field label="الليدر ٪"><input className="input" type="number" min={0} max={100} value={cur.leaderPct} onChange={(e) => setF({ ...cur, leaderPct: Number(e.target.value) })} /></Field>
            <Field label="الفنيين ٪ (يتقاسموها)"><input className="input" type="number" min={0} max={100} value={cur.techPct} onChange={(e) => setF({ ...cur, techPct: Number(e.target.value) })} /></Field>
            <Field label="الحجز البلا ليدر: الفنيين ٪ (يتقاسموها)"><input className="input" type="number" min={0} max={100} value={cur.noLeaderPct} onChange={(e) => setF({ ...cur, noLeaderPct: Number(e.target.value) })} /></Field>
          </div>
          <div className="hint">من المستلم فعلاً بالتدقيق المعتمد ودفعات الآجل. الليدر + الفنيين ما يعبرون 100٪. {d.data?.updatedBy && 'آخر تعديل: ' + d.data.updatedBy}</div>
          <div className="actions"><button className="btn primary" disabled={!f}>حفظ</button></div>
        </form>
      )}
    </div>
  )
}

// «صافي الربح» (٧.١٢): المقبوض فعلاً − المصاريف الحقيقية. كل رقم من مصدره.
export function ProfitTab() {
  const [month, setMonth] = useState(today().slice(0, 7))
  const d = useLoad(() => api<Record<string, number | string>>('/payroll/profit?month=' + month), [month])
  const p = d.data
  const n = (k: string) => Number(p?.[k] ?? 0)
  const lines: [string, string, string][] = [
    ['الرواتب (إجمالي الكشف)', 'salaries', p?.salaryStatus === 'locked' ? 'مقفول' : p?.salaryStatus === 'draft' ? 'مسودة' : 'تقدير'],
    ['المصاريف الموافق عليها', 'expenses', ''], ['السندات (بلا المشاريع)', 'vouchers', ''], ['سندات المشاريع', 'projectVouchers', ''],
    ['صرف الدوّار المقبول', 'petty', ''], ['المشتريات اللي تمّت', 'purchases', ''], ['المصاريف الثابتة', 'fixed', ''],
  ]
  return (
    <div className="stack">
      <input className="input" type="month" style={{ maxWidth: 180 }} value={month} onChange={(e) => setMonth(e.target.value)} aria-label="الشهر" />
      <ErrorBox error={d.error} />
      {!p ? <Loading /> : (
        <table className="table">
          <tbody>
            <tr><td>الحجوزات المعتمدة</td><td>{money(n('bookings'))}</td></tr>
            <tr><td>دفعات الآجل</td><td>{money(n('credit'))}</td></tr>
            <tr><td>دفعات المشاريع المؤكدة</td><td>{money(n('projects'))}</td></tr>
            <tr><td><b>الإيراد (المقبوض فعلاً)</b></td><td><b>{money(n('revenue'))}</b></td></tr>
            {lines.map(([l, k, note]) => <tr key={k}><td>− {l} {note && <span className="badge">{note}</span>}</td><td>{money(n(k))}</td></tr>)}
            <tr><td><b>مجموع المصاريف</b></td><td><b>{money(n('costs'))}</b></td></tr>
          </tbody>
          <tfoot><tr><td><b>صافي الربح</b></td><td><b style={{ color: n('net') < 0 ? 'var(--danger, #dc2626)' : undefined }}>{money(n('net'))}</b></td></tr></tfoot>
        </table>
      )}
    </div>
  )
}

// «هدفي والفريق» (٧.١٥): هدفي ووين وصلت، والفريق بلا أسماء ولا مبالغ. الهدف مؤشّر — الراتب ما ينقص بيه.
export function MyTarget() {
  const d = useLoad(() => api<{ month: string; earner: boolean; mine?: Target; teamPct: number; rank: number; of: number; pcts: number[] }>('/me/target'), [])
  const v = d.data
  const t = v?.mine
  return (
    <>
      <PageHead title="هدفي والفريق" sub="الهدف مؤشّر يبيّن شكد لازم ندخّل — الراتب ثابت وما ينقص بيه." />
      <ErrorBox error={d.error} />
      {!v ? <Loading /> : !v.earner || !t ? <div className="card empty">ما عندك هدف بهالشهر</div> : (
        <div className="stack">
          <div className="grid2">
            <div className="card"><div className="hint">هدفي لشهر {v.month}</div><div style={{ fontSize: 22, fontWeight: 700 }}>{money(t.target)}</div><div className="hint">باليوم {money(t.daily)} · بالساعة {money(t.hourly)}</div></div>
            <div className="card"><div className="hint">دخّلت</div><div style={{ fontSize: 22, fontWeight: 700 }}>{money(t.brought)} <span className="hint">({t.pct}٪)</span></div>{pctBar(t.pct)}
              <div className="hint">{t.remaining > 0 ? 'باقي ' + money(t.remaining) + ' — تحتاج ' + money(t.dailyNeeded) + ' باليوم' : 'وصلت الهدف 👏'}</div></div>
          </div>
          <div className="card">
            <div className="spread"><b>الفريق</b><span>وصل {v.teamPct}٪ · ترتيبك <b>{v.rank}</b> من {v.of}</span></div>
            <div className="row" style={{ alignItems: 'flex-end', gap: 4, height: 80, marginTop: 8 }} aria-label="نسب الفريق بلا أسماء">
              {v.pcts.map((p, i) => <div key={i} title={p + '٪'} style={{ flex: 1, height: Math.max(4, Math.min(100, p) * 0.8), background: i === v.rank - 1 ? 'var(--accent, #2563eb)' : 'var(--border)', borderRadius: 3 }} />)}
            </div>
            <div className="hint">كل عمود زميل (بلا أسماء) — الملوّن إنت.</div>
          </div>
        </div>
      )}
    </>
  )
}

// «مجموع الرواتب» (٧.١) للمحاسب: رقم الشهر بلا أسماء.
export function PayrollTotals() {
  const [month, setMonth] = useState(today().slice(0, 7))
  const d = useLoad(() => api<{ month: string; status: string; people: number; gross: number; net: number }>('/payroll/totals?month=' + month), [month])
  const v = d.data
  return (
    <>
      <PageHead title="مجموع الرواتب" sub="رقم الشهر بس — بلا أسماء ولا راتب أحد." />
      <input className="input" type="month" style={{ maxWidth: 180, marginBottom: 8 }} value={month} onChange={(e) => setMonth(e.target.value)} aria-label="الشهر" />
      <ErrorBox error={d.error} />
      {!v ? <Loading /> : v.status === 'none' ? <div className="card empty">بعده ما انسحب كشف لهالشهر</div> : (
        <div className="grid2">
          <div className="card"><div className="hint">الإجمالي ({v.people} موظف) {v.status === 'draft' && <span className="badge warn">مسودة</span>}</div><div style={{ fontSize: 22, fontWeight: 700 }}>{money(v.gross)}</div></div>
          <div className="card"><div className="hint">الصافي المدفوع (بعد أقساط السلف)</div><div style={{ fontSize: 22, fontWeight: 700 }}>{money(v.net)}</div></div>
        </div>
      )}
    </>
  )
}
