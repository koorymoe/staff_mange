import { useState } from 'react'
import { post, errMsg } from '../lib/api'
import { ErrorBox, Field, Modal, today } from './kit'
import { toast } from './toast'
import { CancelButton, SaveButton } from './buttons'

// مشترك: نموذج طلب الإجازة (الموظف من «دوامي»، والمسؤول بالنيابة) وعرض الطلبات.
export type LeaveType = { id: string; code: string; nameAr: string; unit: 'day' | 'hour'; hasBalance: boolean; unpaid: boolean; allowsPast: boolean; pathCode: string | null; sortOrder: number; active: boolean; reason?: string | null }
export type Leave = { id: string; accountId: string; name: string; typeName: string; unit: string; start: string; end: string; from?: string; to?: string; amount: number; reason: string | null; status: 'pending' | 'approved' | 'rejected' | 'withdrawn'; byOther: boolean; createdAt: string }
export type Balance = { accountId: string; name?: string; typeId: string; typeName: string; year: number; entitlement: number; used: number; pending: number; available: number }

export const LEAVE_STATUS: Record<Leave['status'], [string, string]> = {
  pending: ['بانتظار الموافقة', 'warn'],
  approved: ['معتمدة', 'ok'],
  rejected: ['مرفوضة', 'danger'],
  withdrawn: ['مسحوبة', ''],
}

export const leaveWhen = (l: Leave) =>
  l.from ? l.start + ' (' + l.from + ' – ' + l.to + ')' : l.start === l.end ? l.start : l.start + ' ← ' + l.end

export const leaveAmount = (l: Leave) => l.amount + ' ' + (l.unit === 'hour' ? 'ساعة' : 'يوم')

export function LeaveForm({ types, url, title, onClose, onDone }: { types: LeaveType[]; url: string; title: string; onClose: () => void; onDone: () => void }) {
  const [f, setF] = useState({ typeId: types[0]?.id ?? '', start: today(), end: today(), from: '08:00', to: '10:00', reason: '' })
  const [err, setErr] = useState('')
  const t = types.find((x) => x.id === f.typeId)
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      const body = t?.unit === 'hour' ? { typeId: f.typeId, start: f.start, from: f.from, to: f.to, reason: f.reason } : { typeId: f.typeId, start: f.start, end: f.end, reason: f.reason }
      const r = await post<{ status: string }>(url, body)
      toast(r.status === 'approved' ? 'انقبلت' : 'انقدّمت — راح توصل للموافقة')
      onDone()
      onClose()
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  return (
    <Modal title={title} onClose={onClose}>
      <form className="stack" onSubmit={save}>
        <Field label="النوع"><select className="input" value={f.typeId} onChange={(e) => setF({ ...f, typeId: e.target.value })}>
          {types.map((x) => <option key={x.id} value={x.id}>{x.nameAr}{x.unpaid ? ' (بلا راتب)' : ''}</option>)}
        </select></Field>
        <div className="grid2">
          <Field label={t?.unit === 'hour' ? 'اليوم' : 'من'}><input className="input" type="date" value={f.start} onChange={(e) => setF({ ...f, start: e.target.value, end: f.end < e.target.value ? e.target.value : f.end })} /></Field>
          {t?.unit === 'hour' ? (<>
            <Field label="من الساعة"><input className="input" type="time" dir="ltr" value={f.from} onChange={(e) => setF({ ...f, from: e.target.value })} /></Field>
            <Field label="لحد الساعة"><input className="input" type="time" dir="ltr" value={f.to} onChange={(e) => setF({ ...f, to: e.target.value })} /></Field>
          </>) : (
            <Field label="لحد (داخل)"><input className="input" type="date" value={f.end} min={f.start} onChange={(e) => setF({ ...f, end: e.target.value })} /></Field>
          )}
        </div>
        <Field label="السبب (اختياري)"><input className="input" value={f.reason} onChange={(e) => setF({ ...f, reason: e.target.value })} /></Field>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton disabled={!f.typeId}>تقديم</SaveButton><CancelButton onClick={onClose} /></div>
      </form>
    </Modal>
  )
}
