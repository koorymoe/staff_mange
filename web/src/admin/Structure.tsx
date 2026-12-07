import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import type { Account, Assignment, Kind, Position, Unit, Version } from '../lib/types'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, today } from '../ui/kit'
import { CancelButton, DeleteButton, EditButton, SaveButton } from '../ui/buttons'
import { askConfirm, askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'
import { STATUS_LABEL } from './orgUtil'

const UNIT_TYPES = [
  ['division', 'إدارة'], ['department', 'قسم'], ['unit', 'وحدة'], ['branch', 'فرع'], ['team', 'فريق'],
] as const

type Ctx = {
  version: Version
  manage: boolean
  assign: boolean
  history: boolean
  reload: () => void
  open: (m: ModalState) => void
}
type ModalState =
  | { kind: 'unit'; parent: Unit }
  | { kind: 'position'; unit: Unit }
  | { kind: 'assign'; position: Position }
  | { kind: 'history'; position: Position }
  | null

async function run(p: Promise<unknown>, ok: string, reload: () => void) {
  try {
    await p
    toast(ok)
    reload()
  } catch (e) {
    toast(errMsg(e), true)
  }
}

const baghdadToday = () => new Date().toLocaleDateString('en-CA', { timeZone: 'Asia/Baghdad' })

export default function Structure() {
  const s = useSession()
  const manage = s.can('org.manage_structure')
  const versions = useLoad(() => api<Version[]>('/org/versions'), [])
  const [picked, setPicked] = useState('')
  const active = versions.data?.find((v) => v.status === 'active')
  const draft = versions.data?.find((v) => v.status === 'draft')
  const current = picked || active?.id || draft?.id || ''
  const tree = useLoad(() => (current ? api<{ version: Version; root: Unit }>('/org/tree?version=' + current) : Promise.resolve(null)), [current])
  const [modal, setModal] = useState<ModalState>(null)
  const reload = () => {
    versions.reload()
    tree.reload()
  }

  const newVersion = async (clone: boolean) => {
    const name = await askInput(clone ? 'نسخة هيكل جديدة من الحالي' : 'أول هيكل للشركة', 'اسم النسخة (مثلاً: هيكل 2027)', 2)
    if (!name) return
    try {
      const v = await post<Version>('/org/versions', clone && active ? { name, cloneFrom: active.id } : { name })
      setPicked(v.id)
      toast('انفتحت المسودة — عدّل براحتك، الموظفين ما يتأثرون لحد التفعيل')
      reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const blueprint = async () => {
    if (!(await askConfirm('نبني مسودة بالهيكل الجديد كامل: الإدارة وتحتها العمليات وتطوير الأعمال والهندسية والجودة وسلاسل التوريد والعقود والإعلام، وIT مستقلة — بكل إدارة مدير ونائب، وبكل وحدة رئيس ونائب وأعضاء. تراجعها وتعدّلها قبل التفعيل.', { ok: 'ابني المسودة' }))) return
    try {
      const r = await post<{ version: Version; divisions: number; units: number; positions: number }>('/org/versions/blueprint', { name: 'الهيكل الجديد' })
      setPicked(r.version.id)
      toast(`انبنت المسودة: ${r.divisions} إدارات، ${r.units} وحدة، ${r.positions} منصب`)
      reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const discard = async (v: Version, reason?: string) => {
    if (!reason) return
    await post('/org/versions/' + v.id + '/discard', { reason })
    toast('انطرحت المسودة')
    setPicked('')
    reload()
  }
  const activate = async (v: Version) => {
    if (!(await askConfirm('تفعيل «' + v.name + '» اليوم؟ الهيكل الحالي يتأرشف، وكل موظف ينتقل لمنصبه بالهيكل الجديد. المنصب اللي انشال (أو انوقف بالمسودة): تعيينه ينتهي. واللي انضاف للحالي بعد النسخ ينضاف للمسودة وياه.', { ok: 'فعّل' }))) return
    try {
      const r = await post<{ moved: number; ended: number; removed: number; synced: number }>('/org/versions/' + v.id + '/activate')
      toast(`انفعّل — انتقل ${r.moved} تعيين` + (r.synced ? `، وانضاف ${r.synced} (وحدة/منصب) من الحالي` : '') + (r.ended + r.removed ? `، وانتهى ${r.ended + r.removed} (مناصبهم انشالت — عيّنهم من جديد)` : ''))
      setPicked('')
      reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }

  if (versions.error) return <ErrorBox error={versions.error} />
  if (!versions.data) return <Loading />
  const v = versions.data.find((x) => x.id === current)
  // مراجعة الهجوم L31: الهيكل الحالي انفعّل اليوم = التفعيل الجاي من باچر (السيرفر يرفض) — الزر ينطفي ويگول ليش
  const activatedToday = !!active?.effectiveFrom && active.effectiveFrom === baghdadToday()
  const ctx: Ctx | null = v ? { version: v, manage: manage && (v.status === 'draft' || v.status === 'active'), assign: s.can('org.assign_position') && v.status === 'active', history: s.can('org.view_history'), reload, open: setModal } : null

  return (
    <>
      <PageHead title="الهيكل والمناصب" sub="الوحدات، والمناصب بكل وحدة، ومنو ماسكها اليوم. الصلاحية تنعطى للمنصب — مو للشخص.">
        {versions.data.length > 0 && (
          <select className="input" style={{ width: 240 }} value={current} onChange={(e) => setPicked(e.target.value)} aria-label="نسخة الهيكل">
            {versions.data.map((x) => <option key={x.id} value={x.id}>{x.name} — {STATUS_LABEL[x.status]}</option>)}
          </select>
        )}
        {manage && !draft && <button className="btn primary" onClick={blueprint}>📐 مسودة من الهيكل الجديد</button>}
        {manage && !draft && <button className="btn" onClick={() => newVersion(!!active)}>{active ? '📝 نسخة من الحالي للتعديل' : '+ هيكل فاضي'}</button>}
        {manage && v?.status === 'draft' && <DeleteButton label="🗑️ طرح المسودة" ok="طرح" confirm={'طرح «' + v.name + '»'} reason="السبب (المسودة ما تنحذف — تبقى بالسجل وما تتفعل)" onConfirm={(r) => discard(v, r)} />}
        {s.can('org.activate_version') && v?.status === 'draft' && (
          <button className="btn primary" onClick={() => activate(v)} disabled={activatedToday} title={activatedToday ? 'الهيكل الحالي انفعّل اليوم — التفعيل الجاي من باچر' : undefined}>✅ تفعيل المسودة</button>
        )}
      </PageHead>
      {versions.data.length === 0 && <Empty icon="🏛️" title="ماكو هيكل بعد" reason={manage ? 'اضغط «📐 مسودة من الهيكل الجديد» من فوگ، وراجعها قبل التفعيل.' : 'الهيكل ينبني من صاحب صلاحية إدارة الهيكل.'} />}
      {v?.status === 'draft' && <div className="alert info mb-3">📝 هذي مسودة — تگدر تنقل وتضيف وتوقف براحتك. ما تأثر على أحد لحد التفعيل.{activatedToday && ' الهيكل الحالي انفعّل اليوم — التفعيل من باچر.'}</div>}
      {v?.status === 'active' && draft && manage && <div className="alert warn mb-3">أكو مسودة مفتوحة («{draft.name}»). اللي تضيفه هنا (وحدة أو منصب) ينضاف للمسودة وقت التفعيل ويبقى تعيينه — إلا إذا وحدته موقوفة بالمسودة. تغيير الاسم والرتبة هنا ما يوصل للمسودة.</div>}
      {(v?.status === 'archived' || v?.status === 'discarded') && <div className="alert info mb-3">🗄️ نسخة {STATUS_LABEL[v.status]} — للقراءة بس.</div>}
      <ErrorBox error={tree.error} />
      {ctx && tree.data && <UnitCard u={tree.data.root} ctx={ctx} />}
      {modal?.kind === 'unit' && ctx && <NewUnit parent={modal.parent} onClose={() => setModal(null)} onDone={reload} />}
      {modal?.kind === 'position' && ctx && <NewPosition unit={modal.unit} onClose={() => setModal(null)} onDone={reload} />}
      {modal?.kind === 'assign' && <AssignModal position={modal.position} onClose={() => setModal(null)} onDone={reload} />}
      {modal?.kind === 'history' && <HistoryModal position={modal.position} onClose={() => setModal(null)} />}
    </>
  )
}

function UnitCard({ u, ctx }: { u: Unit; ctx: Ctx }) {
  const rename = async () => {
    const name = await askInput('اسم جديد لـ' + u.nameAr, 'الاسم', 2)
    if (name) run(put('/org/units/' + u.id, { nameAr: name }), 'تغيّر الاسم', ctx.reload)
  }
  const deactivate = (reason?: string) => reason ? run(post('/org/units/' + u.id + '/active', { active: false, reason }), 'انوقفت الوحدة', ctx.reload) : undefined
  return (
    <div className={'unit' + (u.active ? '' : ' inactive')}>
      <div className="unit-head">
        <div className="row">
          <Badge>{u.typeName}</Badge>
          <strong>{u.nameAr}</strong>
          {!u.active && <Badge tone="danger">موقوفة</Badge>}
        </div>
        {ctx.manage && u.active && (
          <div className="row">
            <button className="btn soft sm" onClick={() => ctx.open({ kind: 'unit', parent: u })}>+ إضافة وحدة</button>
            <button className="btn soft sm" onClick={() => ctx.open({ kind: 'position', unit: u })}>+ إضافة منصب</button>
            <EditButton onClick={rename} />
            {u.parentId && <DeleteButton label="⏹ إيقاف" ok="إيقاف" confirm={'إيقاف ' + u.nameAr} reason="السبب (الوحدة ما تنحذف)" onConfirm={deactivate} />}
          </div>
        )}
      </div>
      <div className="unit-body">
        {u.positions.length === 0 && <span className="hint">ماكو مناصب بهالوحدة{ctx.manage && u.active ? ' — «+ إضافة منصب» من فوگ' : ''}</span>}
        {u.positions.map((p) => <PositionRow key={p.id} p={p} ctx={ctx} />)}
        {u.children.length > 0 && <div className="children">{u.children.map((c) => <UnitCard key={c.id} u={c} ctx={ctx} />)}</div>}
      </div>
    </div>
  )
}

function PositionRow({ p, ctx }: { p: Position; ctx: Ctx }) {
  const deactivate = (reason?: string) => reason ? run(post('/org/positions/' + p.id + '/active', { active: false, reason }), 'انوقف المنصب', ctx.reload) : undefined
  const endOrCancel = async (assignmentId: string, name: string) => {
    const cancel = await askConfirm(`${name}: «إنهاء» = ترك المنصب اليوم. «إلغاء» = التعيين انسجل بالغلط (يبقى بالسجل).`, { ok: 'إنهاء اليوم' })
    if (cancel) return run(post('/org/assignments/' + assignmentId + '/end', { endDate: today() }), 'انتهى التعيين', ctx.reload)
    const reason = await askInput('إلغاء تعيين ' + name + '؟', 'إذا انسجل بالغلط: اكتب السبب (أو سد النافذة)')
    if (reason) run(post('/org/assignments/' + assignmentId + '/cancel', { reason }), 'انلغى التعيين', ctx.reload)
  }
  // الحساب الموقوف ما يملك شي، بس تعيينه يحجز الكرسي لحد ما ينتهي (مراجعة الهجوم C40)
  const canHoldMore = p.allowsMultiple || p.holders.length === 0
  const live = p.holders.filter((h) => !h.inactive)
  return (
    <div className={'position' + (p.active ? '' : ' inactive')}>
      <div className="row">
        <span>{p.isLeadership ? '⭐' : '•'}</span>
        <strong>{p.nameAr}</strong>
        <span className="hint">{p.kindName} · رتبة {p.authorityRank}{p.allowsMultiple ? ' · أكثر من شخص' : ''}</span>
        {!p.active && <Badge tone="danger">موقوف</Badge>}
      </div>
      <div className="row">
        {p.holders.map((h) => (
          <span key={h.assignmentId} className="row gap-1">
            <Badge tone={h.inactive ? 'danger' : h.type === 'acting' ? 'warn' : 'ok'} title={h.inactive ? 'حسابه موقوف — ما يملك صلاحيات المنصب، بس الكرسي محجوز إله لحد ما تنهي تعيينه' : undefined}>
              {h.displayName}{h.type === 'acting' ? ' (وكالة)' : ''}{h.inactive ? ' (موقوف)' : ''}
            </Badge>
            {ctx.assign && <button className="btn del" onClick={() => endOrCancel(h.assignmentId, h.displayName)} aria-label={'إنهاء تعيين ' + h.displayName}>⏹ إنهاء</button>}
          </span>
        ))}
        {ctx.version.status === 'active' && p.holders.length === 0 && p.active && <Badge>شاغر</Badge>}
        {ctx.version.status === 'active' && p.holders.length > 0 && live.length === 0 && p.active && <Badge tone="warn" title="الماسك حسابه موقوف — أنهِ تعيينه (⏹ إنهاء) حتى تعيّن غيره، أو عيّن وكيل">بلا ماسك فعّال</Badge>}
        {ctx.assign && p.active && <button className="btn soft sm" onClick={() => ctx.open({ kind: 'assign', position: p })}>{canHoldMore ? '+ تعيين' : '+ وكالة'}</button>}
        {ctx.history && <button className="btn soft sm" onClick={() => ctx.open({ kind: 'history', position: p })} title="تاريخ المنصب">🕘 التاريخ</button>}
        {ctx.manage && p.active && <DeleteButton label="⏹ إيقاف" ok="إيقاف" confirm={'إيقاف منصب ' + p.nameAr} reason="السبب" onConfirm={deactivate} />}
      </div>
    </div>
  )
}

function NewUnit({ parent, onClose, onDone }: { parent: Unit; onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ typeCode: 'division', code: '', nameAr: '' })
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/org/units', { ...f, parentId: parent.id })
      toast('انضافت الوحدة')
      onDone()
      onClose()
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  return (
    <Modal title={'وحدة جديدة تحت ' + parent.nameAr} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="النوع">
          <select className="input" value={f.typeCode} onChange={(e) => setF({ ...f, typeCode: e.target.value })}>
            {UNIT_TYPES.map(([c, l]) => <option key={c} value={c}>{l}</option>)}
          </select>
        </Field>
        <Field label="الاسم"><input className="input" value={f.nameAr} onChange={(e) => setF({ ...f, nameAr: e.target.value })} autoFocus /></Field>
        <Field label="الرمز" hint="إنكليزي صغير، فريد (مثلاً: maintenance)"><input className="input" dir="ltr" value={f.code} onChange={(e) => setF({ ...f, code: e.target.value })} /></Field>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton>إضافة</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function NewPosition({ unit, onClose, onDone }: { unit: Unit; onClose: () => void; onDone: () => void }) {
  const kinds = useLoad(() => api<Kind[]>('/org/position-kinds'), [])
  const [f, setF] = useState({ kindCode: 'employee', code: '', nameAr: '', authorityRank: 10, allowsMultiple: false, reportsTo: '' })
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/org/positions', { ...f, unitId: unit.id, authorityRank: Number(f.authorityRank) })
      toast('انضاف المنصب')
      onDone()
      onClose()
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  return (
    <Modal title={'منصب جديد بـ' + unit.nameAr} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="نوع المنصب">
          <select className="input" value={f.kindCode} onChange={(e) => setF({ ...f, kindCode: e.target.value })}>
            {kinds.data?.filter((k) => k.active).map((k) => <option key={k.code} value={k.code}>{k.nameAr}{k.isLeadership ? ' ⭐' : ''}</option>)}
          </select>
        </Field>
        <Field label="اسم المنصب"><input className="input" value={f.nameAr} onChange={(e) => setF({ ...f, nameAr: e.target.value })} placeholder="مثلاً: مدير وحدة الكاميرات" /></Field>
        <Field label="الرمز" hint="إنكليزي صغير، فريد"><input className="input" dir="ltr" value={f.code} onChange={(e) => setF({ ...f, code: e.target.value })} /></Field>
        <div className="grid2">
          <Field label="رتبة السلطة (1–100)" hint="الأعلى أقوى. ماحد يعيّن بمنصب أعلى من رتبته">
            <input className="input" type="number" min={1} max={100} value={f.authorityRank} onChange={(e) => setF({ ...f, authorityRank: Number(e.target.value) })} />
          </Field>
          <Field label="المسؤول المباشر">
            <select className="input" value={f.reportsTo} onChange={(e) => setF({ ...f, reportsTo: e.target.value })}>
              <option value="">—</option>
              {unit.positions.filter((p) => p.active).map((p) => <option key={p.id} value={p.id}>{p.nameAr}</option>)}
            </select>
          </Field>
        </div>
        <label className="check"><input type="checkbox" checked={f.allowsMultiple} onChange={(e) => setF({ ...f, allowsMultiple: e.target.checked })} /> يمسكه أكثر من شخص (مثل الفنيين)</label>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton>إضافة</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function AssignModal({ position, onClose, onDone }: { position: Position; onClose: () => void; onDone: () => void }) {
  const s = useSession()
  const people = useLoad(() => (s.can('accounts.list') ? api<Account[]>('/accounts') : Promise.resolve([] as Account[])), [])
  const single = !position.allowsMultiple && position.holders.length > 0
  const [f, setF] = useState({ accountId: '', type: single ? 'acting' : 'regular', startDate: today(), endDate: '' })
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/org/assignments', { ...f, positionId: position.id })
      toast('انعيّن — صلاحيات المنصب صارت إله')
      onDone()
      onClose()
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  return (
    <Modal title={'تعيين بـ' + position.nameAr} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        {single && <div className="alert info">المنصب بيه شاغل — تگدر تعيّن <strong>وكيل</strong> لفترة محددة (الأصلي يتوقف مؤقتاً).</div>}
        <Field label="الموظف">
          {people.data && people.data.length > 0 ? (
            <select className="input" value={f.accountId} onChange={(e) => setF({ ...f, accountId: e.target.value })}>
              <option value="">اختار…</option>
              {people.data.filter((a) => a.active && !a.isOwner && a.id !== s.me.id).map((a) => <option key={a.id} value={a.id}>{a.displayName} ({a.username})</option>)}
            </select>
          ) : <div className="hint">قائمة الموظفين تحتاج صلاحية «قائمة الحسابات».</div>}
        </Field>
        <Field label="النوع">
          <select className="input" value={f.type} onChange={(e) => setF({ ...f, type: e.target.value })} disabled={single}>
            <option value="regular">أصلي</option>
            {!position.allowsMultiple && <option value="acting">وكالة (لازم إلها نهاية)</option>}
          </select>
        </Field>
        <div className="grid2">
          <Field label="من"><input className="input" type="date" value={f.startDate} onChange={(e) => setF({ ...f, startDate: e.target.value })} /></Field>
          <Field label="إلى (اختياري للأصلي)"><input className="input" type="date" value={f.endDate} onChange={(e) => setF({ ...f, endDate: e.target.value })} /></Field>
        </div>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton disabled={!f.accountId}>تعيين</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function HistoryModal({ position, onClose }: { position: Position; onClose: () => void }) {
  const { data, error } = useLoad(() => api<Assignment[]>('/org/positions/' + position.id + '/assignments'), [position.id])
  return (
    <Modal title={'تاريخ ' + position.nameAr} onClose={onClose}>
      <ErrorBox error={error} />
      {!data ? !error && <Loading /> : data.length === 0 ? <Empty bare icon="🕘" title="ماحد مسكه بعد" reason="المنصب ما انعيّن بيه أحد من انفتح." /> : (
        <div className="stack">
          {data.map((a) => (
            <div key={a.id} className={'position' + (a.active ? '' : ' inactive')}>
              <div><strong>{a.displayName}</strong> <span className="hint">{a.type === 'acting' ? 'وكالة' : 'أصلي'}</span></div>
              <div className="hint">{a.startDate} ← {a.endDate ?? 'مفتوح'}{!a.active && ' · ملغى: ' + a.cancelReason}</div>
            </div>
          ))}
        </div>
      )}
    </Modal>
  )
}
