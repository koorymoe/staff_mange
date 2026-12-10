import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { useSession } from '../lib/session'
import { TZ } from '../lib/time'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, fmtDateTime } from '../ui/kit'
import { AddButton, CancelButton, SaveButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

// الحسابات والصلاحيات — بنظام المولدات المستقل بس (حساباته غير حسابات الشركة).
// ثلاث أدوار ثابتة؛ المدير يفتح الحساب ويختار دوره، وكلشي يمر على نفس محرك الصلاحيات والتدقيق.

type Account = { id: string; username: string; displayName: string; phone: string | null; isOwner: boolean; active: boolean; lastLoginAt: string | null }
type Role = { id: string; code: string; nameAr: string; active: boolean }
type Grant = { id: string; accountId: string; roleId: string; roleName: string; active: boolean; endDate: string | null }

export const POWER_ROLES = [
  { code: 'power_sup', nameAr: 'مشرف المولدات والكهرباء', hint: 'يشوف كلشي، يدير الأجهزة والخطط، يوزّع المهام ويقبل التقارير', actions: ['power.view', 'power.dispatch', 'power.manage'] },
  { code: 'power_supply', nameAr: 'التوريد', hint: 'الموردين والفنيين المصلحين، طلبات القطع والوقود، ومخزن القطع', actions: ['power.view', 'power.supply'] },
  { code: 'power_field', nameAr: 'فني ميداني', hint: 'يستلم مهامه، يفحص ويرفع التقارير بالصور، يسجّل القراءات والوقود والأعطال', actions: ['power.field'] },
] as const

const today = () => new Intl.DateTimeFormat('en-CA', { timeZone: TZ }).format(new Date())

export default function Accounts() {
  const s = useSession()
  const d = useLoad(async () => {
    const [accounts, roles, grants] = await Promise.all([api<Account[]>('/accounts'), api<Role[]>('/authz/roles'), api<Grant[]>('/authz/grants')])
    return { accounts, roles, grants }
  }, [])
  const [adding, setAdding] = useState(false)
  const [busy, setBusy] = useState('')

  if (d.error) return <ErrorBox error={d.error} />
  if (!d.data) return <Loading />
  const { accounts, roles, grants } = d.data
  const byCode = new Map(roles.map((r) => [r.code, r]))
  const missing = POWER_ROLES.filter((r) => !byCode.get(r.code))
  const powerRoleIds = new Set(POWER_ROLES.map((r) => byCode.get(r.code)?.id).filter(Boolean) as string[])
  const live = grants.filter((g) => g.active && powerRoleIds.has(g.roleId))

  const setupRoles = async () => {
    setBusy('roles')
    try {
      for (const r of missing) await post('/authz/roles', { code: r.code, nameAr: r.nameAr, description: r.hint, actions: r.actions })
      toast('✅ تجهّزت الأدوار')
      d.reload()
    } catch (e) { toast(errMsg(e), true) } finally { setBusy('') }
  }
  const grant = async (a: Account, roleId: string) => {
    setBusy(a.id)
    try {
      await post('/authz/grants', { accountId: a.id, roleId, scope: 'global', startDate: today(), reason: 'صلاحية بنظام المولدات والكهرباء' })
      toast('✅ انضاف الدور')
      d.reload()
    } catch (e) { toast(errMsg(e), true) } finally { setBusy('') }
  }
  const revoke = async (g: Grant) => {
    const why = await askInput('تشيل الدور «' + g.roleName + '»', 'السبب')
    if (!why) return
    try { await post('/authz/grants/' + g.id + '/revoke', { reason: why }); toast('انشال الدور'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  const setActive = async (a: Account, active: boolean) => {
    const why = active ? 'رجوع للشغل' : await askInput('توقف حساب ' + a.displayName, 'السبب')
    if (!why) return
    try { await post('/accounts/' + a.id + '/active', { active, reason: why }); toast(active ? 'رجع الحساب' : 'توقف الحساب'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  const resetPw = async (a: Account) => {
    const pw = await askInput('كلمة سر جديدة لـ ' + a.displayName, 'كلمة السر الجديدة (10 أحرف أو أكثر)', 10)
    if (!pw) return
    try { await post('/accounts/' + a.id + '/password', { password: pw }); toast('✅ تغيّرت كلمة السر') } catch (e) { toast(errMsg(e), true) }
  }

  return (
    <>
      <PageHead icon="👥" title="الحسابات والصلاحيات" sub="حسابات نظام المولدات والكهرباء — منفصلة عن نظام الشركة. كل حساب إله دور: مشرف، توريد، أو فني ميداني.">
        {missing.length === 0 && <AddButton what="حساب" onClick={() => setAdding(true)} />}
      </PageHead>

      {missing.length > 0 && (
        <div className="card stack">
          <b>أول خطوة: جهّز أدوار النظام</b>
          <ul className="hint">{POWER_ROLES.map((r) => <li key={r.code}><b>{r.nameAr}</b>: {r.hint}</li>)}</ul>
          <div><button className="btn primary" onClick={setupRoles} disabled={busy === 'roles'}>{busy === 'roles' ? 'يجهّز…' : '⚙️ جهّز الأدوار'}</button></div>
        </div>
      )}

      <div className="pw-roles">
        {POWER_ROLES.map((r) => {
          const id = byCode.get(r.code)?.id
          const n = live.filter((g) => g.roleId === id).length
          return <div key={r.code} className="card"><b>{r.nameAr}</b> <Badge tone="info">{n}</Badge><div className="hint">{r.hint}</div></div>
        })}
      </div>

      {accounts.length === 0 ? <Empty title="ماكو حسابات بعد" reason="افتح أول حساب من «+ إضافة حساب»." /> : (
        <div className="card">
          <table className="table">
            <thead><tr><th>الشخص</th><th>الدور</th><th>آخر دخول</th><th>الحالة</th><th></th></tr></thead>
            <tbody>
              {accounts.map((a) => {
                const mine = live.filter((g) => g.accountId === a.id)
                const free = POWER_ROLES.map((r) => byCode.get(r.code)).filter((r): r is Role => !!r && !mine.some((g) => g.roleId === r.id))
                return (
                  <tr key={a.id}>
                    <td><b>{a.displayName}</b><div className="hint" dir="ltr">{a.username}</div></td>
                    <td>
                      {a.isOwner ? <Badge tone="violet">👑 مدير النظام</Badge> : mine.length === 0 ? <span className="hint">بلا دور</span> : mine.map((g) => (
                        <span key={g.id} className="row" style={{ gap: 4, display: 'inline-flex', marginInlineEnd: 6 }}>
                          <Badge tone="ok">{g.roleName}</Badge>
                          {a.id !== s.me.id && <button className="btn ghost sm" onClick={() => revoke(g)} aria-label={'شيل ' + g.roleName}>✕</button>}
                        </span>
                      ))}
                      {!a.isOwner && a.active && free.length > 0 && a.id !== s.me.id && (
                        <select className="input sm" style={{ width: "auto", minWidth: 120, marginTop: 4 }} value="" disabled={busy === a.id} onChange={(e) => e.target.value && grant(a, e.target.value)} aria-label="أضف دور">
                          <option value="">+ دور</option>
                          {free.map((r) => <option key={r.id} value={r.id}>{r.nameAr}</option>)}
                        </select>
                      )}
                    </td>
                    <td className="hint">{a.lastLoginAt ? fmtDateTime(a.lastLoginAt) : '—'}</td>
                    <td>{a.active ? <Badge tone="ok">فعّال</Badge> : <Badge tone="danger">موقوف</Badge>}</td>
                    <td className="row" style={{ gap: 6 }}>
                      {!a.isOwner && a.id !== s.me.id && <>
                        <button className="btn soft sm" onClick={() => resetPw(a)}>🔑 كلمة سر</button>
                        <button className="btn soft sm" onClick={() => setActive(a, !a.active)}>{a.active ? '⏸ إيقاف' : '▶ إرجاع'}</button>
                      </>}
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
      {adding && <NewAccount roles={POWER_ROLES.map((r) => ({ ...r, id: byCode.get(r.code)?.id ?? '' }))} onClose={() => setAdding(false)} onDone={() => { setAdding(false); d.reload() }} />}
    </>
  )
}

function NewAccount({ roles, onClose, onDone }: { roles: { id: string; nameAr: string; hint: string }[]; onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ username: '', displayName: '', phone: '', password: '', roleId: roles[roles.length - 1]?.id ?? '' })
  const [busy, setBusy] = useState(false)
  const [err, setErr] = useState('')
  const set = (k: keyof typeof f) => (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement>) => setF({ ...f, [k]: e.target.value })
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setErr('')
    try {
      const a = await post<{ id: string }>('/accounts', { username: f.username.trim().toLowerCase(), displayName: f.displayName, phone: f.phone, email: '', password: f.password })
      if (f.roleId) await post('/authz/grants', { accountId: a.id, roleId: f.roleId, scope: 'global', startDate: today(), reason: 'حساب جديد بنظام المولدات والكهرباء' })
      toast('✅ انفتح الحساب')
      onDone()
    } catch (e) { setErr(errMsg(e)) } finally { setBusy(false) }
  }
  return (
    <Modal title="حساب جديد" onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="الاسم"><input className="input" value={f.displayName} onChange={set('displayName')} autoFocus /></Field>
        <Field label="اسم المستخدم (إنكليزي صغير)"><input className="input" dir="ltr" autoCapitalize="none" spellCheck={false} value={f.username} onChange={set('username')} /></Field>
        <Field label="الموبايل"><input className="input" dir="ltr" inputMode="tel" value={f.phone} onChange={set('phone')} /></Field>
        <Field label="كلمة السر (10 أحرف أو أكثر)"><input className="input" dir="ltr" type="text" autoComplete="new-password" value={f.password} onChange={set('password')} /></Field>
        <Field label="الدور">
          <select className="input" value={f.roleId} onChange={set('roleId')}>
            {roles.map((r) => <option key={r.id} value={r.id}>{r.nameAr} — {r.hint}</option>)}
          </select>
        </Field>
        <ErrorBox error={err} />
        <div className="row"><SaveButton busy={busy} disabled={!f.username || !f.displayName || f.password.length < 10}>فتح الحساب</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}
