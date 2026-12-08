import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { useSession } from '../lib/session'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, fmtDateTime, shiftMonth, thisMonth, today, type Tone } from '../ui/kit'
import { CancelButton, EditButton, SaveButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { money } from './Finance'
import { MonthNav } from '../ui/attendance'

type Item = { code: string; label: string; weight: number; score: number | null; evidence: string }
type Result = {
  accountId: string; name: string; group: string; groupAr: string; suggested: boolean; items: Item[]; itemsScore: number | null; notes: { text: string; minus: number }[]; notesScore: number
  base: number | null; attendancePct: number | null; attendanceFactor: number; extra: number; final: number | null; rank: number; of: number
  money: { target: number | null; brought: number | null; ratio: number; factor: number; bonus: number; grace: boolean } | null
}
type Group = { code: string; name: string; money: boolean }
type WeightsView = { group: Group; from: string; items: Item[]; members: number }

const color = (v: number | null): Tone | '' => (v == null ? '' : v >= 80 ? 'ok' : v >= 50 ? 'warn' : 'danger')

// تفصيل التقييم (٠.٨ / ٠.١٣ — نفس الرقم للكل): الرقم النهائي كبير، وتحته الحسبة خطوة خطوة،
// وكل بند بطاقة بوزنه ودرجته (شريط) ومنين جاء — بلا جدول يضيق بالموبايل.
export function ScoreCard({ r, onObject }: { r: Result; onObject?: (item: Item) => void }) {
  const shown = r.items.filter((i) => i.score != null)
  const w = shown.reduce((t, i) => t + i.weight, 0)
  const tone = color(r.final)
  return (
    <div className="stack">
      <div className="score-hero">
        <div className={'ring ' + tone} style={{ ['--v' as string]: Math.min(100, r.final ?? 0) }}>
          <b>{r.final ?? '—'}</b><span>من 100</span>
        </div>
        <div className="stack gap-1">
          <span className="hint">المجموعة</span>
          <b>{r.groupAr} {r.suggested && <Badge>مقترحة</Badge>}</b>
          {r.final == null ? <Badge>ماكو بيانات بهالشهر</Badge>
            : r.of > 0 && <Badge tone="primary">الترتيب {r.rank} من {r.of}</Badge>}
        </div>
      </div>

      <div className="calc">
        <div><span>البنود × 80٪</span><b>{r.itemsScore ?? '—'}</b></div>
        <div><span>ملاحظات التحسين × 20٪</span><b>{r.notesScore}</b></div>
        <div className="sum"><span>الأساس</span><b>{r.base ?? '—'}</b></div>
        {r.attendanceFactor < 1 && <div className="minus"><span>الدوام {r.attendancePct}٪ (تحت 80٪)</span><b>× {Math.round(r.attendanceFactor * 100) / 100}</b></div>}
        {r.money && <div className={r.money.factor < 1 && !r.money.grace ? 'minus' : r.money.bonus > 0 ? 'plus' : ''}>
          <span>الفلوس: {r.money.target != null && r.money.brought != null ? <>دخّل {money(r.money.brought)} من {money(r.money.target)}</> : 'من الهدف'} ({r.money.ratio}٪){r.money.grace && ' — أول 7 أيام تنعرض بس'}</span>
          <b>{r.money.grace ? '—' : r.money.factor < 1 ? '× ' + Math.round(r.money.factor * 100) / 100 : r.money.bonus > 0 ? '+' + r.money.bonus : '—'}</b>
        </div>}
        {r.extra > 0 && <div className="plus"><span>شغل إضافي</span><b>+{r.extra}</b></div>}
        <div className="total"><span>النهائي</span><b>{r.final ?? '—'}</b></div>
      </div>
      {r.notes.length > 0 && (
        <div className="alert warn" style={{ display: 'block' }}>
          <b>ملاحظات تحسين:</b>
          <ul className="mt-1 mb-0" style={{ paddingInlineStart: 18 }}>{r.notes.map((n, i) => <li key={i}>{n.text} (−{n.minus})</li>)}</ul>
        </div>
      )}

      <h3>البنود</h3>
      <div className="items">
        {r.items.map((i) => (
          <div key={i.code} className={'item' + (i.score == null ? ' none' : '')}>
            <div className="spread">
              <b>{i.label}</b>
              <span className="row gap-1">
                <Badge>وزنه {i.weight}{i.score != null && w !== 80 && ' ← ' + Math.round((i.weight * 800) / w) / 10}</Badge>
                {i.score != null && <Badge tone={color(i.score)}>{i.score}</Badge>}
              </span>
            </div>
            {i.score != null ? <div className="bar"><i className={color(i.score)} style={{ width: Math.max(2, Math.min(100, i.score)) + '%' }} /></div>
              : <div className="hint">ماكو بيانات بهالشهر — وزنه يتوزع على الباقي</div>}
            {i.evidence && <div className="hint">{i.evidence}</div>}
            {onObject && i.score != null && <button className="btn soft sm" style={{ alignSelf: 'flex-start' }} onClick={() => onObject(i)}>✋ اعتراض</button>}
          </div>
        ))}
      </div>
    </div>
  )
}

// «تقييمي» (٠.٨): بالتفصيل، وترتيبي بمجموعتي بلا أسماء.
type MonthInfo = { month: string; status: string; deadline: string | null; lockedAt: string | null }
type Objection = { id: string; month: string; item: string; itemAr: string; reason: string; status: string; note: string | null }
const OBJ: Record<string, [string, Tone]> = { pending: ['ينتظر المدير', 'warn'], accepted: ['انقبل — البند طلع', 'ok'], rejected: ['انرفض', 'danger'] }

export function MyScore() {
  const s = useSession()
  if (s.me.isOwner) return <><PageHead title="تقييمي الشهري" /><Empty icon="👑" title="المالك ما ينقيّم" reason="المالك ومدير النظام ما يدخلون بالتقييم — تقييمات الموظفين بـ«تقييمات الوحدة»." /></>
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
      <PageHead title="تقييمي الشهري" sub="80٪ من البنود و20٪ من الملاحظات، وبعدها الدوام والفلوس والشغل الإضافي. نفس الرقم اللي يشوفه مسؤولك.">
        <MonthNav month={month} onChange={setMonth} />
      </PageHead>
      {mi.data && <div className="mb-3">{mi.data.status === 'locked' ? <Badge tone="ok">🔒 الشهر مقفول — الرقم نهائي</Badge> : open ? <Badge tone="warn">✋ تگدر تعترض على أي بند لحد {fmtDateTime(mi.data.deadline)}</Badge> : mi.data.status === 'open' ? <Badge>الشهر بعده شغال — الرقم يتغير لحد ما يخلص</Badge> : <Badge>انتهت مهلة الاعتراض</Badge>}</div>}
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : <div className="card"><ScoreCard r={d.data} onObject={open ? object : undefined} /></div>}
      {mine.length > 0 && <><h2 className="mt-6 mb-3">اعتراضاتي</h2><div className="stack">{mine.map((o) => (
        <div key={o.id} className={'card mt-0 is-' + (OBJ[o.status][1] === 'danger' ? 'danger' : OBJ[o.status][1] === 'ok' ? 'ok' : 'warn')}>
          <div className="spread"><b>{o.itemAr}</b><Badge tone={OBJ[o.status][1]}>{OBJ[o.status][0]}</Badge></div>
          <div className="muted">{o.reason}</div>{o.note && <div className="hint">ردّ المدير: {o.note}</div>}
        </div>))}</div></>}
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
      <PageHead title="التقييمات" sub="كل مجموعة ترتيبها وحدها. اضغط على الموظف تطلع الحسبة كاملة.">
        <MonthNav month={month} onChange={setMonth} />
      </PageHead>
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : d.data.list.length === 0 ? <Empty title="ماكو موظفين" reason="التقييم يطلع لموظفين وحداتك — إذا المجموعات فاضية، المالك يحدد مجموعة كل موظف من «بنود التقييم»." /> : Object.entries(groups).map(([g, rs]) => (
        <div key={g} className="card">
          <b>{g}</b>
          <table className="table"><tbody>{[...rs].sort((a, b) => (b.final ?? -1) - (a.final ?? -1)).map((r) => (
            <tr key={r.accountId} onClick={() => setOpen(r)} style={{ cursor: 'pointer' }}>
              <td>{r.rank || '—'}</td><td>{r.name}</td>
              <td>{r.final != null ? <Badge tone={color(r.final)}>{r.final}</Badge> : <span className="hint">ماكو بيانات</span>}</td>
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
          <div className="actions"><EditButton onClick={() => setEdit(w)}>✏️ تغيير الأوزان</EditButton></div>
        </div>
      ))}</div>}
      <h2 className="mt-6 mb-2">مجموعة كل موظف</h2>
      <div className="hint">«ما ينقيّم» لمدير النظام بس (قاعدة ثابتة: المالك ومدير النظام ما ينقيّمون) — ما يطلع بالحساب ولا بالتقييمات، وينسجل بالسجل.</div>
      {!mem.data ? <Loading /> : (
        <div className="table-wrap mt-3"><table className="table"><tbody>{mem.data.list.map((m) => <tr key={m.accountId}><td>{m.name}</td>
          <td><select className="input" value={m.group} onChange={async (e) => {
            try { await put('/evaluation/members/' + m.accountId, { group: e.target.value }); toast('انحفظ'); mem.reload(); d.reload() } catch (er) { toast(errMsg(er), true) }
          }} aria-label={'مجموعة ' + m.name}>{groups.map((g) => <option key={g.code} value={g.code}>{g.name}</option>)}<option value="exempt">ما ينقيّم (مدير النظام)</option></select></td>
          <td>{m.suggested && <Badge>مقترحة من المنصب</Badge>}</td></tr>)}</tbody></table></div>
      )}
      {edit && <WeightsForm w={edit} onClose={() => setEdit(null)} onDone={() => { setEdit(null); d.reload() }} />}
    </>
  )
}

function WeightsForm({ w, onClose, onDone }: { w: WeightsView; onClose: () => void; onDone: () => void }) {
  // الشهر الجاي ببغداد (مراجعة الهجوم L58)
  const [from, setFrom] = useState(shiftMonth(thisMonth(), 1))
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
        <div className="spread"><b>المجموع</b><b style={total === 80 ? undefined : { color: 'var(--danger-ink)' }}>{total} / 80</b></div>
        <Field label="يبدي من شهر"><input className="input w-sm" type="month" value={from} onChange={(e) => setFrom(e.target.value)} /></Field>
        <div className="actions"><SaveButton disabled={total !== 80} /><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}
