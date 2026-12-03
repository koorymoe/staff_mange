import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { useSession } from '../lib/session'
import { ErrorBox, Loading, Modal, PageHead, fmtDateTime, today } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { money } from './Finance'

type Item = { code: string; label: string; weight: number; score: number | null; evidence: string }
type Result = {
  accountId: string; name: string; group: string; groupAr: string; suggested: boolean; items: Item[]; itemsScore: number | null; notes: { text: string; minus: number }[]; notesScore: number
  base: number | null; attendancePct: number | null; attendanceFactor: number; extra: number; final: number | null; rank: number; of: number
  money: { target: number; brought: number; ratio: number; factor: number; bonus: number; grace: boolean } | null
}
type Group = { code: string; name: string; money: boolean }
type WeightsView = { group: Group; from: string; items: Item[]; members: number }

const color = (v: number | null) => (v == null ? '' : v >= 80 ? 'ok' : v >= 50 ? 'warn' : 'danger')

// تفصيل التقييم: كل بند ينضغط ويطلع حسبته ودليله (٠.٨ / ٠.١٣ — نفس الرقم للكل).
export function ScoreCard({ r, onObject }: { r: Result; onObject?: (item: Item) => void }) {
  const shown = r.items.filter((i) => i.score != null)
  const w = shown.reduce((t, i) => t + i.weight, 0)
  return (
    <div className="stack">
      <div className="spread"><span>{r.groupAr} {r.suggested && <span className="badge">مقترحة</span>}</span>
        {r.final != null ? <span><span className={'badge ' + color(r.final)} style={{ fontSize: 18 }}>{r.final}</span>{r.of > 0 && <span className="hint"> · الترتيب {r.rank} من {r.of}</span>}</span> : <span className="badge">ماكو بيانات</span>}</div>
      <table className="table">
        <thead><tr><th>البند</th><th>الوزن</th><th>الدرجة</th><th>منين</th>{onObject && <th />}</tr></thead>
        <tbody>{r.items.map((i) => <tr key={i.code} style={i.score == null ? { opacity: 0.55 } : undefined}>
          <td>{i.label}</td><td>{i.weight}{i.score != null && w !== 80 && <span className="hint"> ← {Math.round((i.weight * 800) / w) / 10}</span>}</td>
          <td>{i.score != null ? <span className={'badge ' + color(i.score)}>{i.score}</span> : <span className="hint">ماكو بيانات — وزنه يتوزع</span>}</td>
          <td className="hint">{i.evidence}</td>{onObject && <td>{i.score != null && <button className="btn ghost sm" onClick={() => onObject(i)}>اعتراض</button>}</td>}</tr>)}</tbody>
      </table>
      <ol className="hint">
        <li>البنود: <b>{r.itemsScore ?? '—'}</b> × 80٪</li>
        <li>ملاحظات التحسين: <b>{r.notesScore}</b> × 20٪ {r.notes.length > 0 && <ul>{r.notes.map((n, i) => <li key={i}>{n.text} (−{n.minus})</li>)}</ul>}</li>
        <li>= <b>{r.base ?? '—'}</b></li>
        {r.attendanceFactor < 1 && <li>الدوام {r.attendancePct}٪ (تحت 80٪) ← × {Math.round(r.attendanceFactor * 100) / 100}</li>}
        {r.money && <li>الفلوس: {r.money.target > 0 ? <>دخّل {money(r.money.brought)} من هدف {money(r.money.target)} </> : 'من الهدف '}({r.money.ratio}٪) {r.money.grace ? '— أول 7 أيام: تنعرض بس' : r.money.factor < 1 ? '← × ' + Math.round(r.money.factor * 100) / 100 : r.money.bonus > 0 ? '← +' + r.money.bonus : ''}</li>}
        {r.extra > 0 && <li>شغل إضافي +{r.extra}</li>}
        <li>النهائي: <b>{r.final ?? '—'}</b></li>
      </ol>
    </div>
  )
}

// «تقييمي» (٠.٨): بالتفصيل، وترتيبي بمجموعتي بلا أسماء.
type MonthInfo = { month: string; status: string; deadline: string | null; lockedAt: string | null }
type Objection = { id: string; month: string; item: string; itemAr: string; reason: string; status: string; note: string | null }
const OBJ: Record<string, [string, string]> = { pending: ['ينتظر المدير', 'warn'], accepted: ['انقبل — البند طلع', 'ok'], rejected: ['انرفض', 'danger'] }

export function MyScore() {
  const s = useSession()
  if (s.me.isOwner) return <><PageHead title="تقييمي" /><div className="card hint">👑 المالك ما ينقيّم (القواعد ٠.٩) — شوف «تقييمات الوحدة».</div></>
  return <MyScoreInner />
}

function MyScoreInner() {
  const q = new URLSearchParams(location.search).get('month')
  const [month, setMonth] = useState(q ?? today().slice(0, 7))
  const d = useLoad(() => api<Result>('/me/evaluation/score?month=' + month), [month])
  const mi = useLoad(() => api<MonthInfo>('/me/evaluation/month?month=' + month), [month])
  const ob = useLoad(() => api<{ list: Objection[] }>('/me/evaluation/objections'), [])
  const open = mi.data?.status === 'objections' && mi.data.deadline != null && new Date(mi.data.deadline) > new Date()
  const object = async (i: Item) => {
    const reason = await askInput('اعتراض على «' + i.label + '»', 'ليش؟ (مدير إدارتك يقرر)')
    if (!reason) return
    try { await post('/me/evaluation/objections', { month, item: i.code, reason }); toast('انرسل الاعتراض'); ob.reload() } catch (e) { toast(errMsg(e), true) }
  }
  const mine = ob.data?.list.filter((o) => o.month === month) ?? []
  return (
    <>
      <PageHead title="تقييمي" sub="80٪ بنود + 20٪ ملاحظات بقواعد ثابتة، وبعدها الدوام والفلوس والشغل الإضافي. نفس الرقم اللي يشوفه مسؤولك." />
      <div className="row" style={{ marginBottom: 8 }}>
        <input className="input" type="month" style={{ maxWidth: 180 }} value={month} onChange={(e) => setMonth(e.target.value)} aria-label="الشهر" />
        {mi.data && (mi.data.status === 'locked' ? <span className="badge ok">🔒 مقفول</span> : open ? <span className="badge warn">تگدر تعترض لحد {fmtDateTime(mi.data.deadline)}</span> : mi.data.status === 'open' ? <span className="badge">الشهر بعده شغال — الرقم يتغير</span> : <span className="badge">انتهت مهلة الاعتراض</span>)}
      </div>
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : <div className="card"><ScoreCard r={d.data} onObject={open ? object : undefined} /></div>}
      {mine.length > 0 && <><h2>اعتراضاتي</h2><ul>{mine.map((o) => <li key={o.id}>{o.itemAr}: {o.reason} <span className={'badge ' + OBJ[o.status][1]}>{OBJ[o.status][0]}</span>{o.note && <span className="hint"> {o.note}</span>}</li>)}</ul></>}
    </>
  )
}

// «تقييمات الوحدة» (٠.٨): المدير وحداته · بنطاق عام الكل. كل مجموعة ترتيبها وحدها.
export function EvalResults() {
  const [month, setMonth] = useState(today().slice(0, 7))
  const d = useLoad(() => api<{ list: Result[] }>('/evaluation/results?month=' + month), [month])
  const [open, setOpen] = useState<Result | null>(null)
  const groups: Record<string, Result[]> = {}
  d.data?.list.forEach((r) => { (groups[r.groupAr] ??= []).push(r) })
  return (
    <>
      <PageHead title="التقييمات" sub="كل مجموعة ترتيبها وحدها. اضغط على الموظف تطلع الحسبة كاملة." />
      <input className="input" type="month" style={{ maxWidth: 180, marginBottom: 8 }} value={month} onChange={(e) => setMonth(e.target.value)} aria-label="الشهر" />
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.list.length === 0 ? <div className="card empty">ماكو موظفين</div> : Object.entries(groups).map(([g, rs]) => (
        <div key={g} className="card" style={{ marginBottom: 8 }}>
          <b>{g}</b>
          <table className="table"><tbody>{[...rs].sort((a, b) => (b.final ?? -1) - (a.final ?? -1)).map((r) => (
            <tr key={r.accountId} onClick={() => setOpen(r)} style={{ cursor: 'pointer' }}>
              <td>{r.rank || '—'}</td><td>{r.name}</td>
              <td>{r.final != null ? <span className={'badge ' + color(r.final)}>{r.final}</span> : <span className="hint">ماكو بيانات</span>}</td>
              <td className="hint">{r.notes.map((n) => n.text).join(' · ')}</td>
            </tr>))}</tbody></table>
        </div>
      ))}
      {open && <Modal title={open.name + ' — ' + month} onClose={() => setOpen(null)}><ScoreCard r={open} /></Modal>}
    </>
  )
}

// «بنود التقييم» (٠.٣) — المالك: أوزان كل مجموعة من شهر (المجموع 80)، ومجموعة كل موظف.
export function EvalWeights() {
  const d = useLoad(() => api<{ list: WeightsView[] }>('/evaluation/weights'), [])
  const mem = useLoad(() => api<{ list: Result[] }>('/evaluation/members'), [])
  const [edit, setEdit] = useState<WeightsView | null>(null)
  const groups = d.data?.list.map((w) => w.group) ?? []
  return (
    <>
      <PageHead title="بنود التقييم" sub="الأوزان من 80 (والـ20 للملاحظات). التغيير يبدي من شهر — الأشهر اللي فاتت ما تتغير." />
      <ErrorBox error={d.error ?? mem.error} />
      {!d.data ? <Loading /> : <div className="grid2">{d.data.list.map((w) => (
        <div key={w.group.code} className="card">
          <div className="spread"><b>{w.group.name}</b><span className="hint">{w.members} موظف · من {w.from}</span></div>
          <ul>{w.items.map((i) => <li key={i.code} className="spread"><span>{i.label}</span><b>{i.weight}</b></li>)}</ul>
          <button className="btn sm" onClick={() => setEdit(w)}>تغيير الأوزان</button>
        </div>
      ))}</div>}
      <h2>مجموعة كل موظف</h2>
      {!mem.data ? <Loading /> : (
        <table className="table"><tbody>{mem.data.list.map((m) => <tr key={m.accountId}><td>{m.name}</td>
          <td><select className="input" value={m.group} onChange={async (e) => {
            try { await put('/evaluation/members/' + m.accountId, { group: e.target.value }); toast('انحفظ'); mem.reload(); d.reload() } catch (er) { toast(errMsg(er), true) }
          }} aria-label={'مجموعة ' + m.name}>{groups.map((g) => <option key={g.code} value={g.code}>{g.name}</option>)}</select></td>
          <td>{m.suggested && <span className="badge">مقترحة من المنصب</span>}</td></tr>)}</tbody></table>
      )}
      {edit && <WeightsForm w={edit} onClose={() => setEdit(null)} onDone={() => { setEdit(null); d.reload() }} />}
    </>
  )
}

function WeightsForm({ w, onClose, onDone }: { w: WeightsView; onClose: () => void; onDone: () => void }) {
  const next = new Date(today().slice(0, 7) + '-01T00:00:00')
  next.setMonth(next.getMonth() + 1)
  const [from, setFrom] = useState(next.toISOString().slice(0, 7))
  const [ws, setWs] = useState<Record<string, number>>(Object.fromEntries(w.items.map((i) => [i.code, i.weight])))
  const total = Object.values(ws).reduce((t, v) => t + (v || 0), 0)
  return (
    <Modal title={'أوزان ' + w.group.name} onClose={onClose}>
      <form className="stack" onSubmit={async (e) => {
        e.preventDefault()
        try { await post('/evaluation/weights/' + w.group.code, { from, weights: ws }); toast('انحفظت من ' + from); onDone() } catch (er) { toast(errMsg(er), true) }
      }}>
        {w.items.map((i) => <label key={i.code} className="spread"><span>{i.label}</span>
          <input className="input" style={{ width: 90 }} type="number" min={0} max={80} value={ws[i.code] ?? 0} onChange={(e) => setWs({ ...ws, [i.code]: Number(e.target.value) })} /></label>)}
        <div className="spread"><b>المجموع</b><b className={total === 80 ? '' : 'danger'}>{total} / 80</b></div>
        <label className="row">من شهر <input className="input" type="month" style={{ maxWidth: 180 }} value={from} onChange={(e) => setFrom(e.target.value)} /></label>
        <div className="actions"><button className="btn primary" disabled={total !== 80}>حفظ</button></div>
      </form>
    </Modal>
  )
}
