import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { SCOPE_LABEL, roleScopeNotes, type Kind, type PositionRole, type Role } from '../lib/types'
import { Badge, ErrorBox, Field, Loading, Modal, PageHead } from '../ui/kit'
import { AddButton, CancelButton, DeleteButton, SaveButton } from '../ui/buttons'
import { toast } from '../ui/toast'
import { activeTree, flatPositions } from './orgUtil'

export default function PositionRoles() {
  const s = useSession()
  const manage = s.can('authz.manage')
  const list = useLoad(() => api<PositionRole[]>('/authz/position-roles'), [])
  const [adding, setAdding] = useState(false)
  const withdraw = async (p: PositionRole, reason?: string) => {
    if (!reason) return
    await post('/authz/position-roles/' + p.id + '/withdraw', { reason })
    toast('انسحب')
    list.reload()
  }
  return (
    <>
      <PageHead title="صلاحيات المناصب" sub="المصدر الأساسي للصلاحيات: المنصب (أو كل مناصب نوع) ياخذ دور بنطاق — وحدة الماسك، أو وحدته وما تحتها، أو شغله هو.">
        {manage && <AddButton what="دور لمنصب" onClick={() => setAdding(true)} />}
      </PageHead>
      <ErrorBox error={list.error} />
      {!list.data ? <Loading /> : (
        <div className="table-wrap">
          <table className="table">
            <thead><tr><th>المنصب</th><th>الدور</th><th>النطاق</th><th></th></tr></thead>
            <tbody>
              {list.data.length === 0 && <tr><td colSpan={4}><div className="empty has-icon"><span className="empty-icon" aria-hidden>🔐</span><span>ماكو صلاحيات مناصب</span><p className="empty-reason">المناصب بلا صلاحيات لحد ما تنطيها — «+ إضافة دور لمنصب» من فوگ.</p></div></td></tr>}
              {list.data.map((p) => (
                <tr key={p.id}>
                  <td>{p.positionName ? <strong>{p.positionName}</strong> : <span>كل <strong>{p.kindName}</strong> <Badge>نوع</Badge></span>}</td>
                  <td>{p.roleName}</td>
                  <td><Badge tone="primary">{SCOPE_LABEL[p.scope]}</Badge></td>
                  <td>{manage && <DeleteButton label="⏹ سحب" ok="سحب" confirm={'سحب «' + p.roleName + '» من ' + (p.positionName ?? 'كل ' + p.kindName)} reason="السبب (تنسحب من كل الماسكين فوراً)" onConfirm={(r) => withdraw(p, r)} />}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {adding && <AddModal onClose={() => setAdding(false)} onDone={list.reload} />}
    </>
  )
}

function AddModal({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const roles = useLoad(() => api<Role[]>('/authz/roles'), [])
  const kinds = useLoad(() => api<Kind[]>('/org/position-kinds'), [])
  const tree = useLoad(activeTree, [])
  const [by, setBy] = useState<'kind' | 'position'>('kind')
  const [f, setF] = useState({ kindCode: '', positionId: '', roleId: '', scope: 'unit' })
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/authz/position-roles', { roleId: f.roleId, scope: f.scope, ...(by === 'kind' ? { kindCode: f.kindCode } : { positionId: f.positionId }) })
      toast('انضاف — كل ماسك هسه ياخذه فوراً')
      onDone()
      onClose()
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  return (
    <Modal title="دور لمنصب" onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <div className="row">
          <label className="check"><input type="radio" checked={by === 'kind'} onChange={() => setBy('kind')} /> كل مناصب نوع (مثل كل الليدرية)</label>
          <label className="check"><input type="radio" checked={by === 'position'} onChange={() => setBy('position')} /> منصب محدد</label>
        </div>
        {by === 'kind' ? (
          <Field label="نوع المنصب">
            <select className="input" value={f.kindCode} onChange={(e) => setF({ ...f, kindCode: e.target.value })}>
              <option value="">اختار…</option>
              {kinds.data?.filter((k) => k.active).map((k) => <option key={k.code} value={k.code}>{k.nameAr}</option>)}
            </select>
          </Field>
        ) : (
          <Field label="المنصب (بالهيكل الفعّال)">
            <select className="input" value={f.positionId} onChange={(e) => setF({ ...f, positionId: e.target.value })}>
              <option value="">اختار…</option>
              {flatPositions(tree.data).filter((p) => p.active).map((p) => <option key={p.id} value={p.id}>{p.nameAr} — {p.unitName}</option>)}
            </select>
          </Field>
        )}
        <Field label="الدور">
          <select className="input" value={f.roleId} onChange={(e) => setF({ ...f, roleId: e.target.value })}>
            <option value="">اختار…</option>
            {roles.data?.filter((r) => r.active).map((r) => <option key={r.id} value={r.id}>{r.nameAr}</option>)}
          </select>
        </Field>
        <Field label="النطاق" hint="المنصب ما ياخذ «الشركة كلها» — هذا للاستثناءات بس">
          <select className="input" value={f.scope} onChange={(e) => setF({ ...f, scope: e.target.value })}>
            <option value="unit">{SCOPE_LABEL.unit}</option>
            <option value="subtree">{SCOPE_LABEL.subtree}</option>
            <option value="self">{SCOPE_LABEL.self}</option>
          </select>
        </Field>
        {roleScopeNotes(roles.data?.find((r) => r.id === f.roleId), f.scope, true).map((n) => <div key={n} className="alert warn">{n}</div>)}
        <ErrorBox error={err} />
        <div className="actions"><SaveButton disabled={!f.roleId || (by === 'kind' ? !f.kindCode : !f.positionId)}>إضافة</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}
