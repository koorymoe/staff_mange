import { useState } from 'react'
import { api } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Field } from './kit'

export type PickedCustomer = { id: string; code: string; name: string; phone: string }

// اختيار الزبون بفورم إنشاء. مراجعة الهجوم C9/C17: كل فورم يبحث بمسار فعله هو (via) —
// مو /customers (customers.view) اللي ممكن صاحب الفورم ما يحمله. الهاتف: آخر ٤ بس، والبحث بالهاتف الكامل.
export function CustomerPick({ via, initial = '', hint, onPick }: {
  via: '/bookings/customers' | '/quotations/customers' | '/projects/customers'
  initial?: string
  hint?: string
  onPick: (c: PickedCustomer) => void
}) {
  const [q, setQ] = useState(initial)
  const found = useLoad(() => (q.trim().length >= 2 ? api<{ list: PickedCustomer[] }>(via + '?q=' + encodeURIComponent(q)) : Promise.resolve({ list: [] as PickedCustomer[] })), [q])
  const none = q.trim().length >= 2 && found.data && found.data.list.length === 0
  return (
    <Field label="الزبون" hint={hint ?? 'بحث بالاسم أو الكود أو رقم الهاتف كامل — الزبون الجديد ينضاف من صفحة الزبائن'}>
      <input className="input" value={q} onChange={(e) => setQ(e.target.value)} autoFocus />
      <ErrorBox error={found.error} />
      <div className="stack">
        {found.data?.list.map((c) => (
          <button type="button" key={c.id} className="btn ghost sm" style={{ justifyContent: 'flex-start' }} onClick={() => onPick(c)}>{c.code} — {c.name} <span dir="ltr">{c.phone}</span></button>
        ))}
        {none && <span className="hint">ماكو زبون بهالبحث</span>}
      </div>
    </Field>
  )
}
