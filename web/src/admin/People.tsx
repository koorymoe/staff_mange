import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import type { Account, Profile } from '../lib/types'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, fmtDateTime, today } from '../ui/kit'
import { AddButton, CancelButton, DetailsButton, EditButton, SaveButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

// «الموظفين والحسابات» بشكل «إدارة الكوادر» القديم (12-10): قائمة بطاقات ويا العدّ بجهة، وتفاصيل المختار بالجهة الثانية.
export default function People() {
  const s = useSession()
  const { data, error, reload } = useLoad(() => api<Account[]>('/accounts'), [])
  const [creating, setCreating] = useState(false)
  const [resetFor, setResetFor] = useState<Account | null>(null)
  const [editFor, setEditFor] = useState<Account | null>(null)
  const [profileFor, setProfileFor] = useState<Account | null>(null)
  const [q, setQ] = useState('')
  const [tab, setTab] = useState<'all' | 'active' | 'off'>('all')
  const [picked, setPicked] = useState<string | null>(null)

  const toggle = async (a: Account) => {
    try {
      if (a.active) {
        const reason = await askInput('إيقاف ' + a.displayName, 'سبب الإيقاف (ينسجل، والحساب ما ينحذف، وجلساته تنقطع فوراً)')
        if (!reason) return
        await post('/accounts/' + a.id + '/active', { active: false, reason })
      } else {
        await post('/accounts/' + a.id + '/active', { active: true })
      }
      toast(a.active ? 'انوقف الحساب' : 'رجع الحساب')
      reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }

  const list = (data ?? []).filter((a) => (!q || (a.displayName + ' ' + a.username + ' ' + (a.phone ?? '')).includes(q)) && (tab === 'all' || (tab === 'active' ? a.active : !a.active)))
  const sel = (data ?? []).find((a) => a.id === picked) ?? null
  const day = today()
  const loggedToday = (data ?? []).filter((a) => a.lastLoginAt && new Date(a.lastLoginAt).toLocaleDateString('en-CA', { timeZone: 'Asia/Baghdad' }) === day).length
  return (
    <>
      <div className="spread">
        <PageHead title="الموظفين والحسابات" sub="إدارة بيانات الموظفين: فتح الحسابات وإيقافها. الصلاحيات ما تنعطى هنا — تجي من المنصب." />
        <div className="row">
          <input className="input pp-search" placeholder="🔍 ابحث عن موظف بالاسم أو الرقم" aria-label="بحث" value={q} onChange={(e) => setQ(e.target.value)} />
          <button type="button" className={'btn sm' + (tab === 'off' ? ' primary' : '')} onClick={() => setTab(tab === 'off' ? 'all' : 'off')}>🗄️ الموقوفين</button>
          {s.can('accounts.create_staff') && <AddButton what="حساب موظف" onClick={() => setCreating(true)} />}
        </div>
      </div>
      <ErrorBox error={error} />
      {!data ? <Loading /> : (
        <div className="pp-split">
          <aside className="pp-side">
            <div className="card pp-stats">
              <div className="pp-tabs" role="tablist">
                {([['all', 'الكل'], ['active', 'الفعّالين'], ['off', 'الموقوفين']] as const).map(([k, l]) => (
                  <button key={k} type="button" role="tab" aria-selected={tab === k} className={tab === k ? 'on' : ''} onClick={() => setTab(k)}>{l}</button>
                ))}
              </div>
              <div className="pp-nums">
                <div><small>كل الموظفين</small><b>{data.length}</b></div>
                <div><small>فعّالين</small><b className="ok">{data.filter((a) => a.active).length}</b></div>
                <div><small>موقوفين</small><b className="off">{data.filter((a) => !a.active).length}</b></div>
                <div><small>دخلوا اليوم</small><b className="in">{loggedToday}</b></div>
              </div>
            </div>
            <p className="hint">{list.length} موظف</p>
            <div className="pp-list">
              {list.length === 0 && <Empty bare icon="🔍" title="ماكو نتائج" reason={q ? 'ماكو موظف يطابق البحث — امسحه وجرّب.' : 'ماكو حسابات بهالقائمة.'} />}
              {list.map((a, k) => (
                <button key={a.id} type="button" className={'pp-card' + (picked === a.id ? ' on' : '') + (a.active ? '' : ' inactive')} onClick={() => setPicked(a.id)}>
                  <span className={'pp-av c' + (k % 5)} aria-hidden>{a.displayName.trim().charAt(0)}<i className={a.active ? 'on' : ''} /></span>
                  <span className="pp-who"><b>{a.displayName}</b><small>{a.isOwner ? '👑 المالك' : a.username}</small></span>
                </button>
              ))}
            </div>
          </aside>
          <section className="card pp-detail">
            {!sel ? <Empty icon="👤" title="اختر موظفاً لعرض التفاصيل" reason="اختار موظف من القائمة حتى تشوف ملفه وكل تفاصيله." /> : (
              <div className="stack">
                <div className="pp-head">
                  <span className="pp-av big c0" aria-hidden>{sel.displayName.trim().charAt(0)}</span>
                  <div><h2>{sel.displayName} {sel.isOwner && <Badge tone="primary">👑 المالك</Badge>}</h2>
                    {sel.active ? <Badge tone="ok">فعّال</Badge> : <Badge tone="danger" title={sel.deactivationReason ?? ''}>موقوف</Badge>}</div>
                </div>
                <dl className="pp-info">
                  <dt>اسم المستخدم</dt><dd dir="ltr">{sel.username}</dd>
                  <dt>الهاتف</dt><dd dir="ltr">{sel.phone ?? '—'}</dd>
                  <dt>آخر دخول</dt><dd>{fmtDateTime(sel.lastLoginAt)}</dd>
                  {!sel.active && <><dt>سبب الإيقاف</dt><dd>{sel.deactivationReason ?? '—'}</dd></>}
                </dl>
                {!sel.isOwner && sel.id !== s.me.id && (
                  <div className="row">
                    {s.can('profile.view') && <DetailsButton onClick={() => setProfileFor(sel)} />}
                    {s.can('accounts.edit_contact') && <EditButton onClick={() => setEditFor(sel)} />}
                    {s.can('accounts.reset_password') && sel.active && <button className="btn soft sm" onClick={() => setResetFor(sel)}>🔑 كلمة سر</button>}
                    {s.can('accounts.set_active') && <button className={sel.active ? 'btn del' : 'btn sm soft'} onClick={() => toggle(sel)}>{sel.active ? '⏹ إيقاف' : '▶ إرجاع'}</button>}
                  </div>
                )}
              </div>
            )}
          </section>
        </div>
      )}
      {creating && <CreateStaff onClose={() => setCreating(false)} onDone={() => { setCreating(false); reload() }} />}
      {resetFor && <ResetPassword a={resetFor} onClose={() => setResetFor(null)} />}
      {editFor && <EditContact a={editFor} onClose={(saved) => { setEditFor(null); if (saved) reload() }} />}
      {profileFor && <StaffProfile a={profileFor} canEdit={s.can('profile.manage')} onClose={() => setProfileFor(null)} />}
    </>
  )
}

function CreateStaff({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ username: '', displayName: '', phone: '', email: '', password: '' })
  const [err, setErr] = useState('')
  const set = (k: keyof typeof f) => (e: React.ChangeEvent<HTMLInputElement>) => setF({ ...f, [k]: e.target.value })
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/accounts', f)
      toast('انفتح الحساب — عيّنه بمنصب من «الهيكل والمناصب» حتى ياخذ صلاحياته')
      onDone()
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  return (
    <Modal title="حساب موظف جديد" onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="الاسم الظاهر"><input className="input" value={f.displayName} onChange={set('displayName')} /></Field>
        <Field label="اسم المستخدم" hint="أحرف إنكليزية صغيرة أو أرقام أو _ أو ."><input className="input" dir="ltr" value={f.username} onChange={set('username')} /></Field>
        <div className="grid2">
          <Field label="الهاتف (اختياري)"><input className="input" dir="ltr" value={f.phone} onChange={set('phone')} /></Field>
          <Field label="الإيميل (اختياري)"><input className="input" dir="ltr" value={f.email} onChange={set('email')} /></Field>
        </div>
        <Field label="كلمة سر أولية" hint="10 أحرف أو أكثر — الموظف يغيّرها بعدين"><input className="input" dir="ltr" type="password" autoComplete="new-password" value={f.password} onChange={set('password')} /></Field>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton>فتح الحساب</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

// الاسم الظاهر والهاتف والإيميل (بالسجل) — اسم الدخول ما يتغير.
function EditContact({ a, onClose }: { a: Account; onClose: (saved: boolean) => void }) {
  const [f, setF] = useState({ displayName: a.displayName, phone: a.phone ?? '', email: a.email ?? '' })
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await put('/accounts/' + a.id + '/contact', f)
      toast('انحفظ')
      onClose(true)
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  return (
    <Modal title={'تعديل ' + a.displayName} onClose={() => onClose(false)}>
      <form className="stack" onSubmit={save}>
        <Field label="الاسم الظاهر"><input className="input" maxLength={80} value={f.displayName} onChange={(e) => setF({ ...f, displayName: e.target.value })} autoFocus /></Field>
        <Field label="الهاتف" hint="07xxxxxxxxx — فاضي يشيله"><input className="input" dir="ltr" inputMode="tel" value={f.phone} onChange={(e) => setF({ ...f, phone: e.target.value })} /></Field>
        <Field label="الإيميل" hint="اختياري"><input className="input" dir="ltr" type="email" value={f.email} onChange={(e) => setF({ ...f, email: e.target.value })} /></Field>
        <div className="hint">اسم الدخول ({a.username}) ما يتغير.</div>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton disabled={f.displayName.trim().length < 2} /><CancelButton onClick={() => onClose(false)} /></div>
      </form>
    </Modal>
  )
}

function ResetPassword({ a, onClose }: { a: Account; onClose: () => void }) {
  const [pw, setPw] = useState('')
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/accounts/' + a.id + '/password', { password: pw })
      toast('تغيّرت كلمة السر وانقطعت جلساته')
      onClose()
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  return (
    <Modal title={'كلمة سر جديدة — ' + a.displayName} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="كلمة السر الجديدة"><input className="input" dir="ltr" type="password" autoComplete="new-password" value={pw} onChange={(e) => setPw(e.target.value)} autoFocus /></Field>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton /><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}

function StaffProfile({ a, canEdit, onClose }: { a: Account; canEdit: boolean; onClose: () => void }) {
  const { data: p, error } = useLoad(() => api<Profile>('/profiles/' + a.id), [a.id])
  const [f, setF] = useState<{ fullName?: string; gender?: string; birthDate?: string }>({})
  const [err, setErr] = useState('')
  const save = async () => {
    try {
      await put('/profiles/' + a.id, f)
      toast('انحفظ الملف')
      onClose()
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  return (
    <Modal title={'ملف ' + a.displayName} onClose={onClose}>
      <ErrorBox error={error} />
      {!p ? !error && <Loading /> : (
        <div className="stack">
          <Field label="الاسم الكامل"><input className="input" disabled={!canEdit} defaultValue={p.fullName} onChange={(e) => setF({ ...f, fullName: e.target.value })} /></Field>
          <div className="grid2">
            <Field label="الجنس">
              <select className="input" disabled={!canEdit} defaultValue={p.gender ?? ''} onChange={(e) => setF({ ...f, gender: e.target.value })}>
                <option value="">—</option><option value="male">ذكر</option><option value="female">أنثى</option>
              </select>
            </Field>
            <Field label="تاريخ الميلاد"><input className="input" type="date" disabled={!canEdit} defaultValue={p.birthDate ?? ''} onChange={(e) => setF({ ...f, birthDate: e.target.value })} /></Field>
          </div>
          <div className="hint">الطوارئ: {p.emergencyName ? p.emergencyName + ' — ' + p.emergencyPhone : '—'} · العنوان: {p.addressText ?? '—'}</div>
          <ErrorBox error={err} />
          {canEdit && <div className="actions"><button type="button" className="btn primary" onClick={save} disabled={Object.keys(f).length === 0}>حفظ</button><CancelButton onClick={onClose} /></div>}
        </div>
      )}
    </Modal>
  )
}
