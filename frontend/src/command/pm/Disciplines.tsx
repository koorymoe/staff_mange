import { useState } from 'react'
import { Badge, ErrorBox, Field, Loading, Modal } from '../kit'
import { api, errMsg, post, put, toast, today, useLoad } from '../kitlib'
import type { Discipline, Project } from './types'

// الاختصاصات ومكتبة القوالب (الوحدة ١٣): المكتبة من الخادم، والقالب لا يضع أي رقم —
// المدة والكمية والسعر يكتبها المهندس، والبند بلا كمية لا يُضاف.

let cache: Promise<Discipline[]> | null = null
const loadLib = () => (cache ??= api<Discipline[]>('/pm/disciplines').catch((e) => { cache = null; throw e }))
const n = (s: string | undefined) => Number(String(s ?? '').replace(/,/g, '')) || 0

export function DisciplineChips({ project, onSaved }: { project: Project; onSaved: () => void }) {
  const lib = useLoad(loadLib, [])
  const [edit, setEdit] = useState<string[] | null>(null)
  const [err, setErr] = useState<string | null>(null)
  const cur = project.disciplines ?? []
  const byKey = new Map((lib.data ?? []).map((d) => [d.key, d]))
  const save = async () => {
    try { await put('/pm/projects/' + project.id + '/disciplines', { disciplines: edit }); toast('حُفظت الاختصاصات'); setEdit(null); onSaved() } catch (e) { setErr(errMsg(e)) }
  }
  return (
    <div className="row" style={{ gap: 6, marginTop: 8, flexWrap: 'wrap' }}>
      {cur.length === 0 && <span className="hint">لم تُحدَّد اختصاصات المشروع بعد</span>}
      {cur.map((k) => <Badge key={k} tone="info">{byKey.get(k)?.icon} {byKey.get(k)?.name ?? k}</Badge>)}
      <button className="btn sm" onClick={() => setEdit(cur)}>✎ الاختصاصات</button>
      {edit && (
        <Modal title="اختصاصات المشروع" onClose={() => setEdit(null)}
          footer={<><button className="btn primary" onClick={save}>حفظ</button><button className="btn" onClick={() => setEdit(null)}>إلغاء</button></>}>
          <ErrorBox error={err ?? lib.error} />
          <div className="grid" style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fill, minmax(200px, 1fr))', gap: 8 }}>
            {(lib.data ?? []).map((d) => (
              <label key={d.key} className="row" style={{ gap: 6 }}>
                <input type="checkbox" checked={edit.includes(d.key)} onChange={(e) => setEdit(e.target.checked ? [...edit, d.key] : edit.filter((x) => x !== d.key))} />
                {d.icon} {d.name}
              </label>
            ))}
          </div>
        </Modal>
      )}
    </div>
  )
}

type PhaseSel = Record<string, string> // رمز المرحلة ← المدة بالأيام
type ItemSel = Record<string, { qty: string; price: string; cost: string }>

export function TemplateModal({ project, onClose, onSaved }: { project: Project; onClose: () => void; onSaved: () => void }) {
  const lib = useLoad(loadLib, [])
  const [key, setKey] = useState(project.disciplines?.[0] ?? '')
  const [start, setStart] = useState(project.startDate ?? today())
  const [ph, setPh] = useState<PhaseSel>({})
  const [it, setIt] = useState<ItemSel>({})
  const [err, setErr] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  if (!lib.data) return <Modal title="من قوالب الاختصاصات" onClose={onClose}>{lib.error ? <ErrorBox error={lib.error} /> : <Loading />}</Modal>
  const d = lib.data.find((x) => x.key === key)
  const pick = (k: string) => { setKey(k); setPh({}); setIt({}); setErr(null) }
  const phases = Object.entries(ph)
  const items = Object.entries(it)
  const apply = async () => {
    setBusy(true); setErr(null)
    try {
      const r = await post<{ phases: number; items: number }>('/pm/projects/' + project.id + '/apply-template', {
        discipline: key, start,
        phases: (d?.phases ?? []).filter((p) => ph[p.code] !== undefined).map((p) => ({ code: p.code, days: n(ph[p.code]) })),
        items: (d?.items ?? []).filter((x) => it[x.code] !== undefined).map((x) => ({ code: x.code, qty: n(it[x.code].qty), unitPrice: n(it[x.code].price), unitCost: n(it[x.code].cost) })),
      })
      toast(`أُضيفت ${r.phases} مرحلة و${r.items} بند`); onSaved(); onClose()
    } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  return (
    <Modal size="xl" title="من قوالب الاختصاصات" onClose={onClose}
      footer={<><button className="btn primary" disabled={busy || !d || (phases.length === 0 && items.length === 0)} onClick={apply}>أضف المختار ({phases.length} مرحلة · {items.length} بند)</button><button className="btn" onClick={onClose}>إغلاق</button></>}>
      <ErrorBox error={err} />
      <p className="hint">اختر الاختصاص، ثم علّم المراحل والبنود التي تريدها. القالب لا يضع أي رقم: اكتب مدة كل مرحلة وكمية كل بند وسعره. المراحل تُربط بالتسلسل (كل مرحلة تبدأ بعد التي قبلها)، وأرقام البنود تأخذ بادئة الاختصاص.</p>
      <div className="row" style={{ gap: 6, flexWrap: 'wrap', marginBottom: 12 }}>
        {lib.data.map((x) => <button key={x.key} className={'btn sm' + (x.key === key ? ' primary' : '')} onClick={() => pick(x.key)}>{x.icon} {x.name}</button>)}
      </div>
      {!d ? <p className="hint">اختر اختصاصاً من الأعلى.</p> : (
        <>
          <h4>المراحل — {d.name}</h4>
          <Field label="بداية أول مرحلة مختارة"><input className="input" type="date" value={start} onChange={(e) => setStart(e.target.value)} /></Field>
          <div className="card table-wrap" style={{ padding: 0, marginTop: 8 }}>
            <table className="table"><thead><tr><th></th><th>الرقم</th><th>المرحلة</th><th>المدة (يوم)</th></tr></thead>
              <tbody>{d.phases.map((p) => {
                const on = ph[p.code] !== undefined
                return (
                  <tr key={p.code}>
                    <td><input type="checkbox" aria-label={'اختر ' + p.name} checked={on} onChange={(e) => { const c = { ...ph }; if (e.target.checked) c[p.code] = ''; else delete c[p.code]; setPh(c) }} /></td>
                    <td className="num">{d.prefix}-{p.code}</td><td>{p.name}</td>
                    <td>{on && <input className="input num" inputMode="numeric" style={{ width: 90 }} value={ph[p.code]} onChange={(e) => setPh({ ...ph, [p.code]: e.target.value })} />}</td>
                  </tr>
                )
              })}</tbody></table>
          </div>
          <h4 style={{ marginTop: 16 }}>بنود جدول الكميات — {d.name}</h4>
          <div className="card table-wrap" style={{ padding: 0 }}>
            <table className="table"><thead><tr><th></th><th>الرقم</th><th>القسم</th><th>الوصف</th><th>الوحدة</th><th>الكمية</th><th>سعر الوحدة</th><th>كلفة الوحدة</th></tr></thead>
              <tbody>{d.items.map((x) => {
                const v = it[x.code]
                const set = (f: 'qty' | 'price' | 'cost', val: string) => setIt({ ...it, [x.code]: { ...v, [f]: val } })
                return (
                  <tr key={x.code}>
                    <td><input type="checkbox" aria-label={'اختر ' + x.description} checked={!!v} onChange={(e) => { const c = { ...it }; if (e.target.checked) c[x.code] = { qty: '', price: '', cost: '' }; else delete c[x.code]; setIt(c) }} /></td>
                    <td className="num">{d.prefix}-{x.code}</td><td className="hint">{x.section}</td><td>{x.description}</td><td>{x.unit}</td>
                    <td>{v && <input className="input num" inputMode="decimal" style={{ width: 90 }} value={v.qty} onChange={(e) => set('qty', e.target.value)} />}</td>
                    <td>{v && <input className="input num" inputMode="numeric" style={{ width: 110 }} value={v.price} onChange={(e) => set('price', e.target.value)} />}</td>
                    <td>{v && <input className="input num" inputMode="numeric" style={{ width: 110 }} value={v.cost} onChange={(e) => set('cost', e.target.value)} />}</td>
                  </tr>
                )
              })}</tbody></table>
          </div>
        </>
      )}
    </Modal>
  )
}
