import { useState } from 'react'
import { api, post, put, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Field, Loading, PageHead, fmtDateTime } from '../ui/kit'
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
          <form className="card row" style={{ marginBottom: 16 }} onSubmit={saveLoc}>
            <Field label="موقع الشركة" hint={c?.companyLat != null ? 'الحالي: ' + c.companyLat + ', ' + c.companyLng : 'ما محدد — مسار اليوم يمشي بالوردية بس'}>
              <input className="input" dir="ltr" placeholder="33.31, 44.36" value={loc} onChange={(e) => setLoc(e.target.value)} />
            </Field>
            <Field label="حد الوردية" hint={'الحجز اللي يبدي قبله صباحي، وبعده مسائي (للعرض) — الحالي ' + (c?.shiftSplit ?? '')}>
              <input className="input" type="time" value={split || c?.shiftSplit || ''} onChange={(e) => setSplit(e.target.value)} />
            </Field>
            <button className="btn primary" disabled={!loc.trim() && !split}>حفظ</button>
          </form>
          <div className="spread"><h2>مفاتيح الشركاء</h2><button className="btn" onClick={newKey}>+ مفتاح</button></div>
          {shown && (
            <div className="card" style={{ borderColor: 'var(--warn)' }}>
              <b>مفتاح «{shown.name}»</b> — انسخه هسه، <b>ما راح ينعرض مرة ثانية</b> (النظام يخزن بصمته بس):
              <div><code dir="ltr" style={{ userSelect: 'all' }}>{shown.key}</code></div>
              <button className="btn sm" onClick={() => setShown(null)}>نسخته</button>
            </div>
          )}
          {d.data.keys.length === 0 ? <div className="card empty">ماكو مفاتيح</div> : (
            <table className="table">
              <thead><tr><th>الشريك</th><th>المفتاح</th><th>الطلبات</th><th>من</th><th /></tr></thead>
              <tbody>{d.data.keys.map((k) => (
                <tr key={k.id} className={k.active ? '' : 'inactive'}>
                  <td>{k.name}</td><td dir="ltr">pk_…{k.hint}</td><td>{k.leads}</td><td>{fmtDateTime(k.createdAt)}</td>
                  <td>{k.active ? <button className="btn sm danger" onClick={async () => {
                    const reason = await askInput('إيقاف مفتاح «' + k.name + '»', 'السبب')
                    if (reason) run(post('/bookings/partner-keys/' + k.id + '/stop', { reason }), 'انوقف')
                  }}>إيقاف</button> : <span className="badge danger" title={k.reason ?? ''}>موقوف</span>}</td>
                </tr>
              ))}</tbody>
            </table>
          )}
        </>
      )}
    </>
  )
}
