import { useState } from 'react'
import { Badge, ErrorBox, Field, Kpi, Loading, Modal } from '../kit'
import { api, askText, errMsg, fmtDate, post, toast, today, useLoad } from '../kitlib'
import type { Party, Portfolio } from './types'

// ═══ ⭐ تقييم مقاولي الباطن والموردين (الموجة الثانية ٢٢) ═══
// درجات من 1 إلى 5، وأي درجة 2 أو أقل تحتاج ملاحظة. تقييم فقط — لا غرامات.
// وبجانبها أرقام النظام على عقودهم (عدم المطابقة والنواقص والسلامة).

type Rating = {
  id: string; projectId: string | null; projectName: string | null; subCode: string | null; ratedOn: string
  quality: number; schedule: number; safety: number | null; cooperation: number; overall: number; note: string | null; createdByName: string
}
type Profile = {
  ratings: Rating[]
  score: { count: number; overall: number | null; quality: number | null; schedule: number | null; safety: number | null; cooperation: number | null; last: string | null }
  facts: { subcontracts: number; ncr: number; ncrOpen: number; punch: number; hse: number; projects: number }
}

const CRIT = [['quality', 'الجودة'], ['schedule', 'الالتزام بالوقت'], ['safety', 'السلامة'], ['cooperation', 'التعاون والتواصل']] as const
type Crit = (typeof CRIT)[number][0]

/** نجوم الدرجة (للعرض). */
export function Stars({ v }: { v: number | null | undefined }) {
  if (v == null) return <span className="hint">بلا تقييم</span>
  const full = Math.round(v)
  return <span title={v.toFixed(2) + ' من 5'} style={{ color: '#e0245e', letterSpacing: 1, whiteSpace: 'nowrap' }}>{'★'.repeat(full)}<span style={{ opacity: 0.25 }}>{'★'.repeat(5 - full)}</span> <span className="hint" dir="ltr">{v.toFixed(1)}</span></span>
}

function ScorePick({ value, onChange, na }: { value: number | null; onChange: (v: number | null) => void; na?: boolean }) {
  return (
    <span className="row" style={{ gap: 4 }}>
      {[1, 2, 3, 4, 5].map((n) => <button key={n} type="button" className={'btn sm' + (value === n ? ' primary' : '')} onClick={() => onChange(n)}>{n}</button>)}
      {na && <button type="button" className={'btn sm' + (value === null ? ' primary' : '')} onClick={() => onChange(null)}>لا تنطبق</button>}
    </span>
  )
}

export function PartyRatingsModal({ party, onClose, onChanged }: { party: Party; onClose: () => void; onChanged: () => void }) {
  const d = useLoad(() => api<Profile>('/pm/parties/' + party.id + '/ratings'), [party.id])
  const projects = useLoad(() => api<Portfolio>('/pm/portfolio').then((p) => p.projects), [])
  const supplier = party.trade === 'supplier'
  const [f, setF] = useState<Record<Crit, number | null>>({ quality: null, schedule: null, safety: supplier ? null : 0, cooperation: null })
  const [projectId, setProjectId] = useState('')
  const [ratedOn, setRatedOn] = useState(today())
  const [note, setNote] = useState('')
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState<string | null>(null)
  const save = async () => {
    setBusy(true); setErr(null)
    try {
      if (!f.quality || !f.schedule || !f.cooperation || f.safety === 0) throw new Error('اختر درجة لكل معيار')
      await post('/pm/parties/' + party.id + '/ratings', {
        projectId: projectId || null, subcontractId: null, ratedOn, quality: f.quality, schedule: f.schedule, safety: f.safety, cooperation: f.cooperation, note: note.trim() || null,
      })
      toast('سُجّل التقييم'); setF({ quality: null, schedule: null, safety: supplier ? null : 0, cooperation: null }); setNote(''); d.reload(); onChanged()
    } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  const voidR = async (r: Rating) => {
    const why = await askText('إلغاء تقييم ' + fmtDate(r.ratedOn) + ' — السبب؟')
    if (!why) return
    try { await post('/pm/party-ratings/' + r.id + '/void', { reason: why }); toast('أُلغي'); d.reload(); onChanged() } catch (e) { toast(errMsg(e), true) }
  }
  const low = (Object.values(f).filter((v): v is number => typeof v === 'number' && v > 0)).some((v) => v <= 2)
  return (
    <Modal title={'تقييم ' + party.name} size="xl" onClose={onClose} footer={<button className="btn" onClick={onClose}>إغلاق</button>}>
      {d.loading && !d.data ? <Loading /> : !d.data ? <ErrorBox error={d.error} /> : <>
        <div className="pm-kpis">
          <Kpi k="التقييم العام" v={<Stars v={d.data.score.overall} />} h={d.data.score.count + ' تقييم' + (d.data.score.last ? ' · آخره ' + fmtDate(d.data.score.last) : '')} />
          {CRIT.map(([k, l]) => <Kpi key={k} k={l} v={d.data!.score[k] == null ? '—' : d.data!.score[k]!.toFixed(1)} />)}
        </div>
        <p className="hint" style={{ marginTop: 0 }}>
          من النظام: {d.data.facts.subcontracts} عقد باطن بـ{d.data.facts.projects} مشروع · {d.data.facts.ncr} عدم مطابقة ({d.data.facts.ncrOpen} مفتوحة) · {d.data.facts.punch} نقص · {d.data.facts.hse} ملاحظة سلامة على عقودهم
        </p>
        <div className="card stack">
          <b>تقييم جديد</b>
          <ErrorBox error={err} />
          <div className="stack" style={{ gap: 6 }}>
            {CRIT.map(([k, l]) => (
              <div key={k} className="row" style={{ gap: 10 }}>
                <span style={{ width: 130 }}>{l}</span>
                <ScorePick value={f[k] === 0 ? -1 : f[k]} onChange={(v) => setF((o) => ({ ...o, [k]: v }))} na={k === 'safety'} />
              </div>
            ))}
          </div>
          <div className="form">
            <Field label="المشروع (اختياري)">
              <select className="input" value={projectId} onChange={(e) => setProjectId(e.target.value)}>
                <option value="">— عام —</option>{(projects.data ?? []).map((p) => <option key={p.id} value={p.id}>{p.code} {p.name}</option>)}
              </select>
            </Field>
            <Field label="التاريخ"><input className="input" type="date" value={ratedOn} onChange={(e) => setRatedOn(e.target.value)} /></Field>
            <Field label={low ? 'ملاحظة (مطلوبة: لماذا الدرجة منخفضة؟)' : 'ملاحظة'} wide><textarea className="input" value={note} onChange={(e) => setNote(e.target.value)} /></Field>
          </div>
          <button className="btn primary" style={{ alignSelf: 'flex-start' }} disabled={busy} onClick={save}>حفظ التقييم</button>
        </div>
        {d.data.ratings.length > 0 && (
          <table className="table">
            <thead><tr><th>التاريخ</th><th>المشروع</th>{CRIT.map(([k, l]) => <th key={k}>{l}</th>)}<th>العام</th><th>ملاحظة</th><th /></tr></thead>
            <tbody>{d.data.ratings.map((r) => (
              <tr key={r.id}>
                <td>{fmtDate(r.ratedOn)}</td><td>{r.projectName ?? '—'}{r.subCode && <div className="hint">{r.subCode}</div>}</td>
                {CRIT.map(([k]) => <td key={k}>{r[k] ?? <span className="hint">—</span>}</td>)}
                <td><Badge tone={r.overall >= 4 ? 'ok' : r.overall < 3 ? 'danger' : 'warn'}>{r.overall.toFixed(1)}</Badge></td>
                <td>{r.note ?? '—'}<div className="hint">{r.createdByName}</div></td>
                <td><button className="btn sm ghost" onClick={() => voidR(r)}>إلغاء</button></td>
              </tr>
            ))}</tbody>
          </table>
        )}
      </>}
    </Modal>
  )
}
