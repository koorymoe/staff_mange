import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { SCOPE_LABEL, roleScopeNotes, type Account, type DirectGrant, type Role } from '../lib/types'
import { Badge, ErrorBox, Field, Loading, Modal, PageHead, today } from '../ui/kit'
import { AddButton, CancelButton, DeleteButton, SaveButton } from '../ui/buttons'
import { toast } from '../ui/toast'
import { activeTree, flatUnits } from './orgUtil'

export default function Grants() {
  const s = useSession()
  const manage = s.can('authz.manage')
  const list = useLoad(() => api<DirectGrant[]>('/authz/grants'), [])
  const [adding, setAdding] = useState(false)
  const revoke = async (g: DirectGrant, reason?: string) => {
    if (!reason) return
    await post('/authz/grants/' + g.id + '/revoke', { reason })
    toast('انسحب')
    list.reload()
  }
  return (
    <>
      <PageHead title="الاستثناءات" sub="صلاحية لشخص برّا منصبه — بسبب مكتوب وتاريخ. القائمة هذي لازم تبقى قصيرة.">
        {manage && <AddButton what="استثناء" onClick={() => setAdding(true)} />}
      </PageHead>
      <ErrorBox error={list.error} />
      {!list.data ? <Loading /> : (
        <div className="table-wrap">
          <table className="table">
            <thead><tr><th>الموظف</th><th>الدور</th><th>النطاق</th><th>الفترة</th><th>السبب</th><th></th></tr></thead>
            <tbody>
              {list.data.length === 0 && <tr><td colSpan={6}><div className="empty has-icon"><span className="empty-icon" aria-hidden>✅</span><span>ماكو استثناءات</span><p className="empty-reason">كل الصلاحيات جاية من المناصب — هذا الوضع الصح.</p></div></td></tr>}
              {list.data.map((g) => (
                <tr key={g.id}>
                  <td><strong>{g.displayName}</strong></td>
                  <td>{g.roleName}</td>
                  <td><Badge tone={g.scope === 'global' ? 'warn' : ''}>{SCOPE_LABEL[g.scope]}{g.unitName ? ': ' + g.unitName : ''}</Badge></td>
                  <td>{g.startDate} ← {g.endDate ?? <Badge tone="warn">مفتوح</Badge>}</td>
                  <td className="muted">{g.reason}</td>
                  <td>{manage && <DeleteButton label="⏹ سحب" ok="سحب" confirm={'سحب استثناء ' + g.displayName} reason="السبب" onConfirm={(r) => revoke(g, r)} />}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {adding && <AddGrant onClose={() => setAdding(false)} onDone={list.reload} />}
    </>
  )
}

function AddGrant({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const s = useSession()
  const people = useLoad(() => api<Account[]>('/accounts'), [])
  const roles = useLoad(() => api<Role[]>('/authz/roles'), [])
  const tree = useLoad(activeTree, [])
  const [f, setF] = useState({ accountId: '', roleId: '', scope: 'unit', unitId: '', startDate: today(), endDate: '', reason: '' })
  const [err, setErr] = useState('')
  const needsUnit = f.scope === 'unit' || f.scope === 'subtree'
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/authz/grants', { ...f, unitId: needsUnit ? f.unitId : '' })
      toast('انضاف الاستثناء')
      onDone()
      onClose()
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  return (
    <Modal title="استثناء جديد" onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="الموظف">
          <select className="input" value={f.accountId} onChange={(e) => setF({ ...f, accountId: e.target.value })}>
            <option value="">اختار…</option>
            {people.data?.filter((a) => a.active && !a.isOwner && a.id !== s.me.id).map((a) => <option key={a.id} value={a.id}>{a.displayName}</option>)}
          </select>
        </Field>
        <Field label="الدور">
          <select className="input" value={f.roleId} onChange={(e) => setF({ ...f, roleId: e.target.value })}>
            <option value="">اختار…</option>
            {roles.data?.filter((r) => r.active).map((r) => <option key={r.id} value={r.id}>{r.nameAr}</option>)}
          </select>
        </Field>
        <div className="grid2">
          <Field label="النطاق">
            <select className="input" value={f.scope} onChange={(e) => setF({ ...f, scope: e.target.value })}>
              {Object.entries(SCOPE_LABEL).map(([k, l]) => <option key={k} value={k}>{l}</option>)}
            </select>
          </Field>
          {needsUnit && (
            <Field label="الوحدة">
              <select className="input" value={f.unitId} onChange={(e) => setF({ ...f, unitId: e.target.value })}>
                <option value="">اختار…</option>
                {flatUnits(tree.data).filter(({ unit }) => unit.active).map(({ unit, depth }) => <option key={unit.id} value={unit.id}>{'— '.repeat(depth)}{unit.nameAr}</option>)}
              </select>
            </Field>
          )}
        </div>
        <div className="grid2">
          <Field label="من"><input className="input" type="date" value={f.startDate} onChange={(e) => setF({ ...f, startDate: e.target.value })} /></Field>
          <Field label="إلى" hint="الأفضل تحط نهاية"><input className="input" type="date" value={f.endDate} onChange={(e) => setF({ ...f, endDate: e.target.value })} /></Field>
        </div>
        <Field label="السبب (إجباري)"><input className="input" value={f.reason} onChange={(e) => setF({ ...f, reason: e.target.value })} /></Field>
        {roleScopeNotes(roles.data?.find((r) => r.id === f.roleId), f.scope, false).map((n) => <div key={n} className="alert warn">{n}</div>)}
        <ErrorBox error={err} />
        <div className="actions"><SaveButton disabled={!f.accountId || !f.roleId}>إضافة</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}
