import { useState } from 'react'
import { api } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import type { Account, Capability } from '../lib/types'
import { Empty, ErrorBox, Field, Loading, PageHead } from '../ui/kit'
import { CapTable } from '../pages/Me'

export default function Preview() {
  const people = useLoad(() => api<Account[]>('/accounts'), [])
  const [id, setId] = useState('')
  const caps = useLoad(() => (id ? api<Capability[]>('/authz/accounts/' + id + '/capabilities') : Promise.resolve(null)), [id])
  return (
    <>
      <PageHead title="معاينة صلاحيات موظف" sub="شنو يملك الموظف بالضبط اليوم — من مناصبه واستثناءاته. استعملها قبل وبعد أي تعيين." />
      <div className="filters">
        <Field label="الموظف">
          <select className="input" value={id} onChange={(e) => setId(e.target.value)}>
            <option value="">اختار…</option>
            {people.data?.map((a) => <option key={a.id} value={a.id}>{a.displayName}{a.active ? '' : ' (موقوف)'}</option>)}
          </select>
        </Field>
      </div>
      <ErrorBox error={caps.error || people.error} />
      {!id ? <Empty icon="👤" title="اختار موظف" reason="اختار موظف من فوگ حتى تشوف كل صلاحياته اليوم ومنين جاية." /> : caps.data ? <CapTable caps={caps.data} /> : <Loading />}
    </>
  )
}
