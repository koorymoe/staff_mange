import { api } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import type { Division, Locality } from '../lib/types'
import { Field } from './kit'

export interface Address { governorateCode: string; districtCode: string; subdistrictCode: string; localityId: string; text: string }

// العنوان المتسلسل: المحافظة ← القضاء ← الناحية ← المنطقة. تغيير مستوى يمسح اللي تحته.
export function AddressPicker({ value, onChange }: { value: Address; onChange: (a: Address) => void }) {
  const govs = useLoad(() => api<Division[]>('/geo/divisions'), [])
  const dists = useLoad(() => (value.governorateCode ? api<Division[]>('/geo/divisions?parent=' + value.governorateCode) : Promise.resolve([])), [value.governorateCode])
  const subs = useLoad(() => (value.districtCode ? api<Division[]>('/geo/divisions?parent=' + value.districtCode) : Promise.resolve([])), [value.districtCode])
  const div = value.subdistrictCode || value.districtCode
  const locs = useLoad(() => (div ? api<Locality[]>('/geo/localities?division=' + div) : Promise.resolve([])), [div])
  const sel = (label: string, v: string, list: { code: string; nameAr: string }[] | undefined, set: (v: string) => void, disabled = false) => (
    <Field label={label}>
      <select className="input" value={v} onChange={(e) => set(e.target.value)} disabled={disabled}>
        <option value="">—</option>
        {list?.map((d) => <option key={d.code} value={d.code}>{d.nameAr}</option>)}
      </select>
    </Field>
  )
  return (
    <div className="stack">
      <div className="grid2">
        {sel('المحافظة', value.governorateCode, govs.data, (v) => onChange({ ...value, governorateCode: v, districtCode: '', subdistrictCode: '', localityId: '' }))}
        {sel('القضاء', value.districtCode, dists.data, (v) => onChange({ ...value, districtCode: v, subdistrictCode: '', localityId: '' }), !value.governorateCode)}
        {sel('الناحية (اختياري)', value.subdistrictCode, subs.data, (v) => onChange({ ...value, subdistrictCode: v, localityId: '' }), !value.districtCode)}
        {sel('المنطقة (اختياري)', value.localityId, locs.data?.map((l) => ({ code: l.id, nameAr: l.nameAr })), (v) => onChange({ ...value, localityId: v }), !div)}
      </div>
      <Field label="أقرب نقطة دالة / الشارع / الدار">
        <input className="input" value={value.text} maxLength={300} onChange={(e) => onChange({ ...value, text: e.target.value })} />
      </Field>
    </div>
  )
}
