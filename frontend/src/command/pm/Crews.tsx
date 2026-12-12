import { useState } from 'react'
import { Badge, Empty, ErrorBox, Field, Kpi, Loading, Modal, PageHead } from '../kit'
import { api, askText, errMsg, fmtDate, post, toast, useLoad } from '../kitlib'
import type { Detail, Discipline, Party } from './types'

// ═══ 👷 توزيع الفرق على المواقع (الموجة الثانية ٣٦) ═══
// كل خانة = فرقة بيوم. الفرقة ما تنحجز بموقعين بنفس اليوم (الخادم والقاعدة يمنعان). الجمعة عطلة.

type Crew = { id: string; name: string; kind: 'internal' | 'subcontractor'; partyId: string | null; partyName: string | null; discipline: string | null; leader: string | null; size: number; note: string | null; upcoming: number; retiredAt: string | null; retireReason: string | null }
type Slot = { id: string; crewId: string; projectId: string; projectName: string; projectCode: string; workDate: string; headcount: number; taskId: string | null; taskName: string | null; note: string | null }
type Day = { date: string; friday: boolean }
type Site = { projectId: string; code: string; name: string; status: string; byDay: Record<string, number>; gaps: number }
type Plan = { from: string; days: Day[]; crews: Crew[]; slots: Slot[]; sites: Site[]; today: string }

const WD = ['الأحد', 'الاثنين', 'الثلاثاء', 'الأربعاء', 'الخميس', 'الجمعة', 'السبت']
const addDays = (d: string, n: number) => { const x = new Date(d + 'T00:00:00Z'); x.setUTCDate(x.getUTCDate() + n); return x.toISOString().slice(0, 10) }
const wd = (d: string) => WD[new Date(d + 'T00:00:00Z').getUTCDay()]
const nul = (s: string) => (s.trim() ? s.trim() : null)
// لون ثابت لكل مشروع من رمزه (بالقرمزي والسماوي فقط).
const tint = (code: string) => { let h = 0; for (const c of code) h = (h * 31 + c.charCodeAt(0)) % 7; return h % 2 ? 'var(--cmd-crimson)' : 'var(--cmd-cyan)' }

function CrewModal({ onClose, onSaved }: { onClose: () => void; onSaved: () => void }) {
  const parties = useLoad(() => api<Party[]>('/pm/parties'), [])
  const lib = useLoad(() => api<Discipline[]>('/pm/disciplines'), [])
  const [f, setF] = useState({ name: '', kind: 'internal', partyId: '', discipline: '', leader: '', size: '', note: '' })
  const [err, setErr] = useState<string | null>(null)
  const set = (k: keyof typeof f, v: string) => setF((o) => ({ ...o, [k]: v }))
  const save = async () => {
    try {
      await post('/pm/crews', { name: f.name, kind: f.kind, partyId: f.kind === 'subcontractor' ? nul(f.partyId) : null, discipline: nul(f.discipline), leader: nul(f.leader), size: Number(f.size) || 0, note: nul(f.note) })
      toast('أُضيفت الفرقة'); onSaved()
    } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title="فرقة عمل جديدة" onClose={onClose} footer={<><button className="btn primary" onClick={save}>حفظ</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err ?? parties.error ?? lib.error} />
      <div className="form">
        <Field label="اسم الفرقة"><input className="input" value={f.name} onChange={(e) => set('name', e.target.value)} placeholder="فرقة التركيب الأولى" /></Field>
        <Field label="النوع"><select className="input" value={f.kind} onChange={(e) => set('kind', e.target.value)}><option value="internal">من الشركة</option><option value="subcontractor">مقاول باطن</option></select></Field>
        {f.kind === 'subcontractor' && <Field label="المقاول"><select className="input" value={f.partyId} onChange={(e) => set('partyId', e.target.value)}>
          <option value="">اختر من السجل</option>{(parties.data ?? []).filter((p) => p.trade !== 'supplier').map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
        </select></Field>}
        <Field label="الاختصاص"><select className="input" value={f.discipline} onChange={(e) => set('discipline', e.target.value)}>
          <option value="">عام</option>{(lib.data ?? []).map((d) => <option key={d.key} value={d.key}>{d.icon} {d.name}</option>)}
        </select></Field>
        <Field label="الحجم المعتاد"><input className="input" type="number" min={1} max={200} value={f.size} onChange={(e) => set('size', e.target.value)} /></Field>
        <Field label="المسؤول"><input className="input" value={f.leader} onChange={(e) => set('leader', e.target.value)} /></Field>
        <Field label="ملاحظات" wide><input className="input" value={f.note} onChange={(e) => set('note', e.target.value)} /></Field>
      </div>
    </Modal>
  )
}

function AssignModal({ crews, sites, seed, onClose, onSaved }: { crews: Crew[]; sites: Site[]; seed: { crewId?: string; projectId?: string; date: string }; onClose: () => void; onSaved: () => void }) {
  const active = crews.filter((c) => !c.retiredAt)
  const [f, setF] = useState({ crewId: seed.crewId ?? active[0]?.id ?? '', projectId: seed.projectId ?? sites[0]?.projectId ?? '', from: seed.date, to: seed.date, headcount: '', note: '', fri: false })
  const [err, setErr] = useState<string | null>(null)
  const crew = active.find((c) => c.id === f.crewId)
  const save = async () => {
    try {
      const r = await post<{ days: number }>('/pm/projects/' + f.projectId + '/crew-assignments', {
        crewId: f.crewId, from: f.from, to: f.to, headcount: f.headcount.trim() ? Number(f.headcount) : null, note: nul(f.note), includeFridays: f.fri,
      })
      toast('حُجزت ' + r.days + ' يوماً'); onSaved()
    } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <Modal title="حجز فرقة بموقع" onClose={onClose} footer={<><button className="btn primary" onClick={save}>حجز</button><button className="btn" onClick={onClose}>إلغاء</button></>}>
      <ErrorBox error={err} />
      <div className="form">
        <Field label="الفرقة"><select className="input" value={f.crewId} onChange={(e) => setF({ ...f, crewId: e.target.value })}>{active.map((c) => <option key={c.id} value={c.id}>{c.name} ({c.size})</option>)}</select></Field>
        <Field label="الموقع"><select className="input" value={f.projectId} onChange={(e) => setF({ ...f, projectId: e.target.value })}>{sites.map((s) => <option key={s.projectId} value={s.projectId}>{s.code} · {s.name}</option>)}</select></Field>
        <Field label="من"><input className="input" type="date" value={f.from} onChange={(e) => setF({ ...f, from: e.target.value, to: f.to < e.target.value ? e.target.value : f.to })} /></Field>
        <Field label="إلى"><input className="input" type="date" value={f.to} min={f.from} onChange={(e) => setF({ ...f, to: e.target.value })} /></Field>
        <Field label="عدد الحاضرين" hint={crew ? 'فارغ = ' + crew.size : undefined}><input className="input" type="number" min={1} max={200} value={f.headcount} onChange={(e) => setF({ ...f, headcount: e.target.value })} /></Field>
        <Field label="ملاحظات"><input className="input" value={f.note} onChange={(e) => setF({ ...f, note: e.target.value })} placeholder="تركيب الهياكل، سحب الكيبلات" /></Field>
      </div>
      <label className="row" style={{ gap: 6 }}><input type="checkbox" checked={f.fri} onChange={(e) => setF({ ...f, fri: e.target.checked })} /> احجز أيام الجمعة أيضاً</label>
    </Modal>
  )
}

function Grid({ pid, onOpen }: { pid?: string; onOpen?: (id: string) => void }) {
  const [from, setFrom] = useState<string | null>(null)
  // الجدول كامل حتى بالمشروع: حجوزات المواقع الثانية تبين باهتة حتى ما ينحجز فوكها.
  const url = '/pm/crew-plan?days=14' + (from ? '&from=' + from : '')
  const d = useLoad(() => api<Plan>(url), [url])
  const [act, setAct] = useState<{ k: 'crew' } | { k: 'assign'; crewId?: string; date: string } | null>(null)
  if (d.loading && !d.data) return <Loading />
  if (!d.data) return <ErrorBox error={d.error} />
  const p = d.data
  const done = () => { setAct(null); d.reload() }
  const at = new Map(p.slots.map((s) => [s.crewId + '|' + s.workDate, s]))
  const cancel = async (s: Slot) => {
    const why = await askText('إلغاء ' + (p.crews.find((c) => c.id === s.crewId)?.name ?? '') + ' بـ' + s.projectName + ' يوم ' + fmtDate(s.workDate) + ' — السبب؟')
    if (!why) return
    try { await post('/pm/crew-assignments/cancel', { ids: [s.id], reason: why }); toast('أُلغي اليوم'); done() } catch (e) { toast(errMsg(e), true) }
  }
  const retire = async (c: Crew) => {
    const why = await askText('إيقاف ' + c.name + ' — السبب؟')
    if (!why) return
    try { await post('/pm/crews/' + c.id + '/retire', { reason: why }); toast('أُوقفت الفرقة'); done() } catch (e) { toast(errMsg(e), true) }
  }
  const crews = pid ? p.crews.filter((c) => !c.retiredAt) : p.crews
  const sites = pid ? p.sites.filter((s) => s.projectId === pid) : p.sites
  const head = p.slots.reduce((n, s) => n + (s.workDate === p.today ? s.headcount : 0), 0)
  const gaps = sites.reduce((n, s) => n + s.gaps, 0)
  const busy = new Set(p.slots.filter((s) => s.workDate === p.today).map((s) => s.crewId)).size
  return (
    <div className="stack">
      <div className="pm-kpis">
        <Kpi k="بالمواقع اليوم" v={head} h={busy + ' فرقة'} />
        <Kpi k="فرق بلا موقع اليوم" v={Math.max(0, p.crews.filter((c) => !c.retiredAt).length - busy)} />
        <Kpi k="أيام عمل بلا فرقة" v={gaps} h="بالمواقع القائمة خلال المدة" tone={gaps ? 'warn' : ''} />
      </div>
      <div className="spread">
        <div className="row" style={{ gap: 6 }}>
          <button className="btn sm" onClick={() => setFrom(addDays(p.from, -7))}>→ الأسبوع السابق</button>
          <button className="btn sm" onClick={() => setFrom(null)}>اليوم</button>
          <button className="btn sm" onClick={() => setFrom(addDays(p.from, 7))}>الأسبوع التالي ←</button>
          <span className="hint">{fmtDate(p.days[0].date)} إلى {fmtDate(p.days[p.days.length - 1].date)}</span>
        </div>
        <div className="row" style={{ gap: 6 }}>
          {!pid && <button className="btn sm" onClick={() => setAct({ k: 'crew' })}>＋ فرقة</button>}
          <button className="btn sm primary" disabled={!crews.some((c) => !c.retiredAt) || sites.length === 0} onClick={() => setAct({ k: 'assign', date: p.today < p.from ? p.from : p.today })}>＋ حجز</button>
        </div>
      </div>
      {crews.length === 0 ? <Empty icon="👷" title="لا فرق بعد" reason={pid ? 'أضف الفرق من صفحة «توزيع الفرق».' : 'أضف فرق الشركة وفرق مقاولي الباطن، ثم احجزها بالمواقع يوماً بيوم.'} /> : (
        <div className="table-wrap">
          <table className="table" style={{ minWidth: 980 }}>
            <thead><tr><th style={{ minWidth: 160 }}>الفرقة</th>{p.days.map((x) => (
              <th key={x.date} style={{ textAlign: 'center', opacity: x.friday ? 0.5 : 1, background: x.date === p.today ? 'var(--cmd-surface)' : undefined }}>
                <div>{wd(x.date)}</div><div className="hint">{x.date.slice(8)}/{x.date.slice(5, 7)}</div>
              </th>
            ))}</tr></thead>
            <tbody>
              {crews.map((c) => (
                <tr key={c.id} style={{ opacity: c.retiredAt ? 0.5 : 1 }}>
                  <td>
                    <b>{c.name}</b> {c.kind === 'subcontractor' && <Badge>باطن</Badge>}
                    <div className="hint">{c.size} أشخاص{c.leader ? ' · ' + c.leader : ''}{c.partyName ? ' · ' + c.partyName : ''}</div>
                    {!pid && !c.retiredAt && c.upcoming === 0 && <button className="btn sm ghost" onClick={() => retire(c)}>إيقاف</button>}
                    {c.retiredAt && <div className="hint">موقوفة: {c.retireReason}</div>}
                  </td>
                  {p.days.map((x) => {
                    const s = at.get(c.id + '|' + x.date)
                    if (s) {
                      const mine = !pid || s.projectId === pid
                      return (
                        <td key={x.date} style={{ textAlign: 'center', padding: 4 }}>
                          <button className="btn sm" title={s.projectName + (s.note ? ' · ' + s.note : '')} style={{ width: '100%', display: 'block', lineHeight: 1.2, padding: '4px 2px', borderColor: tint(s.projectCode), opacity: mine ? 1 : 0.45 }}
                            onClick={() => (mine ? cancel(s) : onOpen?.(s.projectId))}>
                            <b>{s.projectCode.replace(/^PRJ-0*/, '')}</b><div className="hint" style={{ fontSize: 11 }}>{s.headcount} أشخاص</div>
                          </button>
                        </td>
                      )
                    }
                    return (
                      <td key={x.date} style={{ textAlign: 'center', padding: 4, opacity: x.friday ? 0.4 : 1 }}>
                        {!c.retiredAt && <button className="btn sm ghost" aria-label={'حجز ' + c.name + ' ' + x.date} onClick={() => setAct({ k: 'assign', crewId: c.id, date: x.date })}>＋</button>}
                      </td>
                    )
                  })}
                </tr>
              ))}
              {sites.map((s) => (
                <tr key={s.projectId}>
                  <td>
                    {onOpen ? <button className="btn sm ghost" onClick={() => onOpen(s.projectId)}>{s.code}</button> : <b>{s.code}</b>} <span className="hint">{s.name}</span>
                    {s.gaps > 0 && <div><Badge tone="warn">{s.gaps} يوم عمل بلا فرقة</Badge></div>}
                  </td>
                  {p.days.map((x) => {
                    const n = s.byDay[x.date] ?? 0
                    const gap = !n && !x.friday && s.status === 'active' && x.date >= p.today
                    return <td key={x.date} style={{ textAlign: 'center', color: gap ? 'var(--cmd-crimson)' : undefined }}>{n || (gap ? '!' : '·')}</td>
                  })}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      <p className="hint">الصفوف الأولى: أين كل فرقة يومياً (الرقم = رقم المشروع وتحته عدد الحاضرين، واضغط عليه للإلغاء). الصفوف الأخيرة: عدد الحاضرين المخطط بكل موقع، و«!» يوم عمل بلا فرقة.</p>
      {act?.k === 'crew' && <CrewModal onClose={() => setAct(null)} onSaved={done} />}
      {act?.k === 'assign' && <AssignModal crews={p.crews} sites={sites} seed={{ crewId: act.crewId, projectId: pid, date: act.date }} onClose={() => setAct(null)} onSaved={done} />}
    </div>
  )
}

/** تبويب «الفرق» داخل المشروع. */
export function CrewsSheet({ x }: { x: Detail }) {
  return <Grid pid={x.project.id} />
}

/** صفحة «توزيع الفرق» لكل المواقع. */
export function CrewsPage({ onOpen }: { onOpen: (id: string) => void }) {
  return (
    <div className="edx stack">
      <PageHead title="توزيع الفرق على المواقع" sub="أين تعمل كل فرقة يوماً بيوم، وكم شخصاً بكل موقع، والمواقع القائمة بلا فرقة — الفرقة لا تُحجز بموقعين في اليوم نفسه" />
      <Grid onOpen={onOpen} />
    </div>
  )
}
