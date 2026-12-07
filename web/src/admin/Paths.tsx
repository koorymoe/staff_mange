import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, fmtDate, type Tone } from '../ui/kit'
import { AddButton, CancelButton, DeleteButton, EditButton, SaveButton } from '../ui/buttons'
import { askConfirm } from '../ui/dialogs'
import { toast } from '../ui/toast'

type Opt = { code: string; label: string }
type Options = { seats: Opt[]; kinds: Opt[]; positions: Opt[]; units: Opt[]; flows: { code: string; label: string }[] }
type Step = { name: string; seat: string; kind?: string; position?: string; unit?: string }
type Path = { id: string; flow: string; code: string; version: number; nameAr: string; steps: Step[]; status: 'draft' | 'active' | 'archived' | 'discarded'; createdAt: string; publishedAt: string | null; reason?: string | null }

const STATUS: Record<Path['status'], [string, Tone | '']> = { draft: ['مسودة', 'warn'], active: ['منشور', 'ok'], archived: ['مؤرشف', ''], discarded: ['مطروح', 'danger'] }

// مسارات الموافقة (مثل نظام الجامعة): خطوات بالترتيب، كل خطوة كرسي لازم يوافق.
// مسودة ← منشور (ما يتعدل) — والتعديل = نسخة جديدة، والطلبات المفتوحة تكمل على نسختها.
export default function Paths() {
  const opts = useLoad(() => api<Options>('/workflow/paths/options'), [])
  const paths = useLoad(() => api<Path[]>('/workflow/paths'), [])
  const [edit, setEdit] = useState<Path | 'new' | null>(null)
  const [showOld, setShowOld] = useState(false)
  const flowLabel = (c: string) => opts.data?.flows.find((f) => f.code === c)?.label ?? c
  const seatText = (s: Step) => {
    const o = opts.data
    if (!o) return s.seat
    const seat = o.seats.find((x) => x.code === s.seat)?.label ?? s.seat
    if (s.seat === 'kind') return seat + ': ' + (o.kinds.find((k) => k.code === s.kind)?.label ?? s.kind)
    if (s.seat === 'position') return o.positions.find((p) => p.code === s.position)?.label ?? 'منصب'
    if (s.seat === 'unit') return seat + ': ' + (o.units.find((u) => u.code === s.unit)?.label ?? s.unit)
    return seat
  }
  const run = async (p: Promise<unknown>, ok: string) => {
    try {
      await p
      toast(ok)
      paths.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const publish = async (p: Path) => {
    if (await askConfirm('تنشر «' + p.nameAr + '»؟ النسخة المنشورة قبلها تنأرشف، والطلبات المفتوحة تكمل على نسختها.', { ok: 'نشر' })) run(post('/workflow/paths/' + p.id + '/publish'), 'انتشر')
  }
  const discard = async (p: Path, reason?: string) => {
    if (reason) await run(post('/workflow/paths/' + p.id + '/discard', { reason }), 'انطرحت')
  }
  const list = (paths.data ?? []).filter((p) => showOld || p.status === 'draft' || p.status === 'active')
  return (
    <>
      <PageHead title="مسارات الموافقة" sub="كل خطوة كرسي لازم يوافق، بالترتيب. الكرسي الشاغر أو اللي صاحب الطلب ماسكه يصعد للي فوگه.">
        <div className="row">
          <label className="check"><input type="checkbox" checked={showOld} onChange={(e) => setShowOld(e.target.checked)} /><span>المؤرشف والمطروح</span></label>
          <AddButton what="مسار" onClick={() => setEdit('new')} disabled={!opts.data} />
        </div>
      </PageHead>
      <ErrorBox error={opts.error ?? paths.error} />
      {!paths.data ? !paths.error && <Loading /> : list.length === 0 ? <Empty title="ماكو مسارات" reason={showOld ? 'ما انرسم أي مسار بعد.' : 'الطلبات تمشي بالسلسلة التلقائية — «+ إضافة مسار» يرسم مسار خاص.'} /> : (
        <div className="stack">
          {list.map((p) => {
            const [label, tone] = STATUS[p.status]
            return (
              <div key={p.id} className={'card' + (p.status === 'archived' || p.status === 'discarded' ? ' inactive' : '')}>
                <div className="spread">
                  <div className="row">
                    <Badge tone={tone}>{label}</Badge>
                    <strong>{p.nameAr}</strong>
                    <span className="hint">{flowLabel(p.flow)} · <code>{p.code}</code> · نسخة {p.version}{p.publishedAt && ' · نُشر ' + fmtDate(p.publishedAt)}</span>
                  </div>
                  {p.status === 'draft' && (
                    <div className="row">
                      <EditButton onClick={() => setEdit(p)} />
                      <button className="btn sm primary" onClick={() => publish(p)}>🚀 نشر</button>
                      <DeleteButton label="🗑️ طرح" ok="طرح" confirm="طرح المسودة" reason="السبب" onConfirm={(r) => discard(p, r)} />
                    </div>
                  )}
                </div>
                {p.steps.length === 0 ? <Empty bare title="بلا خطوات بعد" reason="«✏️ تعديل» يضيف الخطوات للمسودة." /> : (
                  <ol className="mt-2 mb-0" style={{ paddingInlineStart: 20 }}>
                    {p.steps.map((s, i) => <li key={i}><b>{s.name}</b> — <span className="hint">{seatText(s)}</span></li>)}
                  </ol>
                )}
                {p.reason && <div className="hint">سبب الطرح: {p.reason}</div>}
              </div>
            )
          })}
        </div>
      )}
      {edit && opts.data && <Editor opts={opts.data} path={edit === 'new' ? null : edit} onClose={() => setEdit(null)} onDone={paths.reload} />}
    </>
  )
}

function Editor({ opts, path, onClose, onDone }: { opts: Options; path: Path | null; onClose: () => void; onDone: () => void }) {
  const [flow, setFlow] = useState(path?.flow ?? '')
  const [code, setCode] = useState(path?.code ?? '')
  const [name, setName] = useState(path?.nameAr ?? '')
  const [steps, setSteps] = useState<Step[]>(path?.steps ?? [])
  const [err, setErr] = useState('')
  const set = (i: number, s: Step) => setSteps(steps.map((x, j) => (j === i ? s : x)))
  const move = (i: number, d: number) => {
    const j = i + d
    if (j < 0 || j >= steps.length) return
    const out = [...steps]
    ;[out[i], out[j]] = [out[j], out[i]]
    setSteps(out)
  }
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      if (path) await put('/workflow/paths/' + path.id, { nameAr: name, steps })
      else await post('/workflow/paths', { flow, code, nameAr: name, steps })
      toast('انحفظت المسودة — انشرها حتى تشتغل')
      onDone()
      onClose()
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  return (
    <Modal title={path ? 'تعديل مسودة: ' + path.nameAr : 'مسار جديد (مسودة)'} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        {!path && (
          <div className="grid2">
            <Field label="لأي طلبات"><select className="input" value={flow} onChange={(e) => setFlow(e.target.value)}>
              <option value="">— اختار —</option>
              {opts.flows.map((f) => <option key={f.code} value={f.code}>{f.label}</option>)}
            </select></Field>
            <Field label="الرمز" hint="ثابت — نسخة جديدة بنفس الرمز تحل محل القديمة"><input className="input" dir="ltr" value={code} onChange={(e) => setCode(e.target.value)} placeholder="leave_default" /></Field>
          </div>
        )}
        <Field label="الاسم"><input className="input" value={name} onChange={(e) => setName(e.target.value)} placeholder="مثلاً: الإجازة الاعتيادية" /></Field>
        <div className="hint">الخطوات بالترتيب:</div>
        {steps.map((s, i) => (
          <div key={i} className="card mb-0">
            <div className="grid2">
              <Field label={'الخطوة ' + (i + 1)}><input className="input" value={s.name} onChange={(e) => set(i, { ...s, name: e.target.value })} placeholder="مثلاً: موافقة مدير الإدارة" /></Field>
              <Field label="الكرسي"><select className="input" value={s.seat} onChange={(e) => set(i, { name: s.name, seat: e.target.value })}>
                {opts.seats.map((o) => <option key={o.code} value={o.code}>{o.label}</option>)}
              </select></Field>
              {s.seat === 'kind' && (
                <Field label="نوع المنصب" hint="بوحدة صاحب الطلب أو أقرب وحدة فوگها"><select className="input" value={s.kind ?? ''} onChange={(e) => set(i, { ...s, kind: e.target.value })}>
                  <option value="">— اختار —</option>
                  {opts.kinds.map((o) => <option key={o.code} value={o.code}>{o.label}</option>)}
                </select></Field>
              )}
              {s.seat === 'unit' && (
                <Field label="الوحدة" hint="أعلى كرسي بيها — يبقى صحيح بنسخ الهيكل الجديدة لأن رمز الوحدة ثابت"><select className="input" value={s.unit ?? ''} onChange={(e) => set(i, { ...s, unit: e.target.value })}>
                  <option value="">— اختار —</option>
                  {opts.units.map((o) => <option key={o.code} value={o.code}>{o.label}</option>)}
                </select></Field>
              )}
              {s.seat === 'position' && (
                <Field label="المنصب"><select className="input" value={s.position ?? ''} onChange={(e) => set(i, { ...s, position: e.target.value })}>
                  <option value="">— اختار —</option>
                  {opts.positions.map((o) => <option key={o.code} value={o.code}>{o.label}</option>)}
                </select></Field>
              )}
            </div>
            <div className="row">
              <button type="button" className="btn sm" onClick={() => move(i, -1)} disabled={i === 0} aria-label="فوگ">↑</button>
              <button type="button" className="btn sm" onClick={() => move(i, 1)} disabled={i === steps.length - 1} aria-label="جوه">↓</button>
              <DeleteButton label="🗑️ شيل الخطوة" ok="شيل" confirm={'تشيل الخطوة ' + (i + 1) + '؟'} onConfirm={() => setSteps(steps.filter((_, j) => j !== i))} />
            </div>
          </div>
        ))}
        {steps.length < 10 && <button type="button" className="btn soft sm" onClick={() => setSteps([...steps, { name: '', seat: 'division_head' }])}>+ خطوة</button>}
        <ErrorBox error={err} />
        <div className="actions"><SaveButton>حفظ المسودة</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}
