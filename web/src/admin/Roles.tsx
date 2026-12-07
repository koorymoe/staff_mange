import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import type { GrantableAction, Role, RoleWindow } from '../lib/types'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead } from '../ui/kit'
import { AddButton, CancelButton, DetailsButton, SaveButton } from '../ui/buttons'
import { toast } from '../ui/toast'
import { askConfirm } from '../ui/dialogs'

// تجميع الصلاحيات حسب التطبيق (البادئة قبل النقطة)
const APP_LABEL: Record<string, string> = {
  accounts: 'الحسابات', org: 'الهيكل والمناصب', profile: 'الملفات', geo: 'المناطق', system: 'النظام',
  settings: 'القوائم المرجعية', workflow: 'الموافقات', authz: 'الصلاحيات',
}
const DAYS = ['الأحد', 'الاثنين', 'الثلاثاء', 'الأربعاء', 'الخميس', 'الجمعة', 'السبت']
const windowText = (w: RoleWindow) =>
  w.from + ' – ' + w.to + (w.to < w.from ? ' (تعبر نص الليل)' : '') + (w.days.length ? ' · ' + w.days.map((d) => DAYS[d]).join('، ') : ' · كل الأيام')
const group = (acts: GrantableAction[]) => {
  const m = new Map<string, GrantableAction[]>()
  acts.forEach((a) => {
    const app = a.code.split('.')[0]
    m.set(app, [...(m.get(app) ?? []), a])
  })
  return [...m.entries()]
}

export default function Roles() {
  const s = useSession()
  const manage = s.can('authz.manage')
  const roles = useLoad(() => api<Role[]>('/authz/roles'), [])
  const actions = useLoad(() => api<GrantableAction[]>('/authz/actions'), [])
  const [creating, setCreating] = useState(false)
  const [open, setOpen] = useState('')
  const [timing, setTiming] = useState<Role | null>(null)

  const toggle = async (r: Role, code: string, granted: boolean) => {
    try {
      await post('/authz/roles/' + r.id + '/permissions', { action: code, granted })
      toast(granted ? 'انضافت الصلاحية — كل اللي عدهم الدور صارت إلهم' : 'انسحبت الصلاحية من كل اللي عدهم الدور')
      roles.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const setActive = async (r: Role) => {
    // الإيقاف بشكل الحذف — يسأل دائماً قبل
    if (r.active && !(await askConfirm('توقف دور «' + r.nameAr + '»؟', { danger: true, ok: 'إيقاف' }))) return
    try {
      await post('/authz/roles/' + r.id + '/active', { active: !r.active })
      roles.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }

  if (roles.error || actions.error) return <ErrorBox error={roles.error || actions.error} />
  if (!roles.data || !actions.data) return <Loading />
  return (
    <>
      <PageHead title="الأدوار" sub="الدور = مجموعة صلاحيات. ينعطى للمنصب من «صلاحيات المناصب»، أو استثناءً لشخص.">
        {manage && <AddButton what="دور" onClick={() => setCreating(true)} />}
      </PageHead>
      {roles.data.length === 0 && <Empty icon="🔐" title="ماكو أدوار بعد" reason="الدور يجمع صلاحيات — «+ إضافة دور» يسوي أول واحد." />}
      <div className="stack">
        {roles.data.map((r) => (
          <div key={r.id} className={'card mt-0' + (r.active ? '' : ' inactive')}>
            <div className="spread">
              <div className="row">
                <strong>{r.nameAr}</strong> <code>{r.code}</code>
                <Badge>{r.actions.length} صلاحية</Badge>
                {!r.active && <Badge tone="danger">موقوف</Badge>}
                {r.window && <Badge tone="warn" title="الدور يعطي صلاحياته بس بهالوقت (توقيت بغداد)">🕘 {windowText(r.window)}</Badge>}
              </div>
              <div className="row">
                <DetailsButton open={open === r.id} onClick={() => setOpen(open === r.id ? '' : r.id)}>{open === r.id ? '👁 إخفاء الصلاحيات' : '👁 الصلاحيات'}</DetailsButton>
                {manage && <button className="btn soft sm" onClick={() => setTiming(r)}>🕘 الوقت</button>}
                {manage && <button className={r.active ? 'btn del' : 'btn sm soft'} onClick={() => setActive(r)}>{r.active ? '⏹ إيقاف' : '▶ تشغيل'}</button>}
              </div>
            </div>
            {r.description && <p className="muted mt-2 mb-0">{r.description}</p>}
            {open === r.id && (
              <div className="stack mt-3">
                {group(actions.data!).map(([app, list]) => (
                  <div key={app}>
                    <div className="hint mb-2">{APP_LABEL[app] ?? app}</div>
                    {list.map((a) => (
                      <label key={a.code} className="check">
                        <input type="checkbox" disabled={!manage} checked={r.actions.includes(a.code)} onChange={(e) => toggle(r, a.code, e.target.checked)} />
                        <span>{a.label} {a.globalOnly && <Badge tone="warn">الشركة كلها بس</Badge>}{a.companyWide && <Badge tone="warn" title={a.unscoped}>يفتح الشركة كلها مهما كان النطاق</Badge>}<br /><code>{a.code}</code></span>
                      </label>
                    ))}
                  </div>
                ))}
              </div>
            )}
          </div>
        ))}
      </div>
      {timing && <WindowEditor role={timing} onClose={() => setTiming(null)} onDone={roles.reload} />}
      {creating && <CreateRole actions={actions.data} onClose={() => setCreating(false)} onDone={roles.reload} />}
    </>
  )
}

function CreateRole({ actions, onClose, onDone }: { actions: GrantableAction[]; onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ code: '', nameAr: '', description: '' })
  const [picked, setPicked] = useState<string[]>([])
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/authz/roles', { ...f, actions: picked })
      toast('انضاف الدور')
      onDone()
      onClose()
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  return (
    <Modal title="دور جديد" onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="الاسم"><input className="input" value={f.nameAr} onChange={(e) => setF({ ...f, nameAr: e.target.value })} placeholder="مثلاً: مشرف وحدة" autoFocus /></Field>
        <Field label="الرمز" hint="إنكليزي صغير — ثابت ما يتغير"><input className="input" dir="ltr" value={f.code} onChange={(e) => setF({ ...f, code: e.target.value })} /></Field>
        <Field label="الوصف (اختياري)"><input className="input" value={f.description} onChange={(e) => setF({ ...f, description: e.target.value })} /></Field>
        <div className="hint">الصلاحيات:</div>
        {group(actions).map(([app, list]) => (
          <div key={app}>
            <div className="hint">{APP_LABEL[app] ?? app}</div>
            {list.map((a) => (
              <label key={a.code} className="check">
                <input type="checkbox" checked={picked.includes(a.code)} onChange={(e) => setPicked(e.target.checked ? [...picked, a.code] : picked.filter((x) => x !== a.code))} />
                <span>{a.label} {a.globalOnly && <Badge tone="warn">الشركة كلها بس</Badge>}{a.companyWide && <Badge tone="warn" title={a.unscoped}>يفتح الشركة كلها مهما كان النطاق</Badge>}</span>
              </label>
            ))}
          </div>
        ))}
        <ErrorBox error={err} />
        <div className="actions"><SaveButton>إضافة</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

// نافذة الوقت: الدور يعطي صلاحياته بس بهالساعات والأيام. برّاها = كأن الشخص ما عنده الدور.
function WindowEditor({ role, onClose, onDone }: { role: Role; onClose: () => void; onDone: () => void }) {
  const w = role.window
  const [on, setOn] = useState(!!w)
  const [from, setFrom] = useState(w?.from ?? '08:00')
  const [to, setTo] = useState(w && w.to !== '24:00' ? w.to : '16:00')
  const [midnight, setMidnight] = useState(w?.to === '24:00')
  const [days, setDays] = useState<number[]>(w?.days ?? [])
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/authz/roles/' + role.id + '/window', { window: on ? { from, to: midnight ? '24:00' : to, days } : null })
      toast(on ? 'انحط الوقت — يمس كل اللي عدهم الدور' : 'الدور صار طول الوقت')
      onDone()
      onClose()
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  return (
    <Modal title={'وقت الدور: ' + role.nameAr} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <label className="check">
          <input type="checkbox" checked={on} onChange={(e) => setOn(e.target.checked)} />
          <span>الدور يشتغل بوقت محدد بس (توقيت بغداد)</span>
        </label>
        {on && (
          <>
            <div className="grid2">
              <Field label="من"><input className="input" type="time" dir="ltr" value={from} onChange={(e) => setFrom(e.target.value)} /></Field>
              <Field label="لحد" hint="إذا قبل «من» = تعبر نص الليل (نوبة ليلية)">
                <input className="input" type="time" dir="ltr" value={to} disabled={midnight} onChange={(e) => setTo(e.target.value)} />
              </Field>
            </div>
            <label className="check"><input type="checkbox" checked={midnight} onChange={(e) => setMidnight(e.target.checked)} /><span>لحد نص الليل (24:00)</span></label>
            <div className="hint">الأيام (بلا اختيار = كل الأيام). النوبة اللي تعبر نص الليل تتبع يوم بدايتها.</div>
            <div className="row">
              {DAYS.map((d, i) => (
                <label key={i} className="check">
                  <input type="checkbox" checked={days.includes(i)} onChange={(e) => setDays(e.target.checked ? [...days, i].sort() : days.filter((x) => x !== i))} />
                  <span>{d}</span>
                </label>
              ))}
            </div>
          </>
        )}
        <ErrorBox error={err} />
        <div className="actions"><SaveButton /><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}
