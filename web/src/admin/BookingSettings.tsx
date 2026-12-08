import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, PageHead, fmtDateTime } from '../ui/kit'
import { AddButton, SaveButton } from '../ui/buttons'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

type Key = { id: string; name: string; hint: string; active: boolean; reason?: string | null; createdAt: string; leads: number }
type Data = { config: { companyLat: number | null; companyLng: number | null; shiftSplit: string }; keys: Key[] }

// إعدادات الحجوزات: موقع الشركة («رتّب مسار اليوم» ٧.٥) ومفاتيح شركاء البروشور (٢.٦).
export default function BookingSettings() {
  const d = useLoad(() => api<Data>('/bookings/settings'), [])
  const [loc, setLoc] = useState('')
  const [split, setSplit] = useState('')
  const [shown, setShown] = useState<{ name: string; key: string } | null>(null)
  const run = async (p: Promise<unknown>, ok: string) => {
    try {
      await p
      toast(ok)
      d.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const saveLoc = (e: React.FormEvent) => {
    e.preventDefault()
    const c = d.data?.config
    const m = loc.match(/(-?\d+(?:\.\d+)?)\s*[,،]\s*(-?\d+(?:\.\d+)?)/)
    if (loc.trim() && !m) return toast('اكتب الرقمين بينهم فارزة (مثلاً 33.31, 44.36)', true)
    run(put('/bookings/settings', {
      companyLat: m ? Number(m[1]) : c?.companyLat ?? null, companyLng: m ? Number(m[2]) : c?.companyLng ?? null, shiftSplit: split || c?.shiftSplit,
    }), 'انحفظ')
  }
  const newKey = async () => {
    const name = await askInput('مفتاح شريك جديد', 'اسم الشريك (مثلاً: بروشور الموقع)', 2)
    if (!name) return
    try {
      const r = await post<{ key: string }>('/bookings/partner-keys', { name })
      setShown({ name, key: r.key })
      d.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const c = d.data?.config
  return (
    <>
      <PageHead title="إعدادات الحجوزات" sub="موقع الشركة (بداية مسار الفني) ومفاتيح شركاء البروشور." />
      <ErrorBox error={d.error} />
      {!d.data ? <Loading /> : (
        <>
          <form className="card row mb-4" style={{ alignItems: 'flex-end' }} onSubmit={saveLoc}>
            <Field label="موقع الشركة" hint={c?.companyLat != null ? 'الحالي: ' + c.companyLat + ', ' + c.companyLng : 'ما محدد — مسار اليوم يمشي بالوردية بس'}>
              <input className="input" dir="ltr" placeholder="33.31, 44.36" value={loc} onChange={(e) => setLoc(e.target.value)} />
            </Field>
            <Field label="حد الوردية" hint={'الحجز اللي يبدي قبله صباحي، وبعده مسائي (للعرض) — الحالي ' + (c?.shiftSplit ?? '')}>
              <input className="input" type="time" value={split || c?.shiftSplit || ''} onChange={(e) => setSplit(e.target.value)} />
            </Field>
            <SaveButton disabled={!loc.trim() && !split} />
          </form>
          <div className="spread mb-3"><h2>مفاتيح الشركاء</h2><AddButton what="مفتاح" onClick={newKey} /></div>
          {shown && (
            <div className="card is-warn mb-3">
              <b>مفتاح «{shown.name}»</b> — انسخه هسه، <b>ما راح ينعرض مرة ثانية</b> (النظام يخزن بصمته بس):
              <div className="mt-2"><code dir="ltr" style={{ userSelect: 'all' }}>{shown.key}</code></div>
              <div className="actions"><button className="btn sm" onClick={() => setShown(null)}>نسخته</button></div>
            </div>
          )}
          <details className="card mb-3">
            <summary><strong>شلون يربط موقع الشريك (للمبرمج مالته)</strong></summary>
            <div className="stack mt-2 hint">
              <div>كل طلب يحمل المفتاح بالرأس <code dir="ltr">X-Partner-Key</code> — حد 10 طلبات بالدقيقة.</div>
              <div><code dir="ltr">GET /api/v1/partner/services</code> — أسماء الخدمات ورموزها (بلا أسعار).</div>
              <div><code dir="ltr">GET /api/v1/partner/governorates</code> — المحافظات ورموزها.</div>
              <div><code dir="ltr">POST /api/v1/partner/bookings</code> — <span dir="ltr">{'{ name, phone, services: [id], governorate, address, notes }'}</span>: الهاتف عراقي 07، من خدمة وحدة لـ5، والمحافظة باسمها («كربلاء») أو برمزها. الرد رقم الطلب <code dir="ltr">BR-…</code>، ونفس الهاتف والخدمات خلال 24 ساعة يرجّع نفس الرقم.</div>
            </div>
          </details>
          {d.data.keys.length === 0 ? <Empty title="ماكو مفاتيح" reason="المفتاح يخلي موقع الشريك (البروشور) يرفع حجوزات — سوّيه بـ«إضافة مفتاح»." /> : (
            <div className="table-wrap"><table className="table">
              <thead><tr><th>الشريك</th><th>المفتاح</th><th>الطلبات</th><th>من</th><th /></tr></thead>
              <tbody>{d.data.keys.map((k) => (
                <tr key={k.id} className={k.active ? '' : 'inactive'}>
                  <td>{k.name}</td><td dir="ltr">pk_…{k.hint}</td><td>{k.leads}</td><td>{fmtDateTime(k.createdAt)}</td>
                  <td>{k.active ? <button className="btn del" onClick={async () => {
                    const reason = await askInput('إيقاف مفتاح «' + k.name + '»', 'السبب')
                    if (reason) run(post('/bookings/partner-keys/' + k.id + '/stop', { reason }), 'انوقف')
                  }}>⏹ إيقاف</button> : <Badge tone="danger" title={k.reason ?? ''}>موقوف</Badge>}</td>
                </tr>
              ))}</tbody>
            </table></div>
          )}
        </>
      )}
    </>
  )
}
