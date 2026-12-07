import { useState } from 'react'
import { api, put, post, upload, errMsg } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { SCOPE_LABEL, type Assignment, type Capability, type Profile } from '../lib/types'
import { Badge, Empty, ErrorBox, Field, Loading, PageHead, fmtDate } from '../ui/kit'
import { CancelButton, DeleteButton, SaveButton } from '../ui/buttons'
import { useBack } from '../ui/back'
import { AddressPicker, type Address } from '../ui/AddressPicker'
import { toast } from '../ui/toast'
import { refreshMyPhoto, useMyPhoto } from '../ui/myPhoto'

const GENDER: Record<string, string> = { male: 'ذكر', female: 'أنثى' }

export function MyProfile() {
  const s = useSession()
  const { data: p, error, reload } = useLoad(() => api<Profile>('/me/profile'), [])
  const [edit, setEdit] = useState(false)
  const canPhoto = s.can('profile.photo')
  const photo = useMyPhoto(canPhoto)
  const [busy, setBusy] = useState(false)
  useBack(edit ? () => setEdit(false) : null)
  const pick = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const f = e.target.files?.[0]
    e.target.value = ''
    if (!f) return
    const form = new FormData()
    form.append('photo', f)
    setBusy(true)
    try { await upload('/me/photo', form); refreshMyPhoto(); toast('انحفظت صورتك') } catch (er) { toast(errMsg(er), true) } finally { setBusy(false) }
  }
  const removePhoto = async () => {
    await post('/me/photo/remove')
    refreshMyPhoto()
    toast('انشالت')
  }
  if (error) return <ErrorBox error={error} />
  if (!p) return <Loading />
  return (
    <>
      <PageHead title="ملفي" sub="الاسم والجنس والميلاد يعدّلها قسم الموارد البشرية — الباقي تعدّله إنت.">
        {/* بالترويسة (فوگ خلفية الصفحة) ثانوي أبيض — «soft» الرمادي للسطر جوّا البطاقة بس */}
        {!edit && <button className="btn" onClick={() => setEdit(true)}>✏️ تعديل</button>}
      </PageHead>
      {edit ? <EditOwn p={p} done={() => { setEdit(false); reload() }} /> : (
        <div className="stack">
          <div className="card profile-head mt-0">
            <span className="avatar xl" aria-hidden style={photo ? { padding: 0, overflow: 'hidden' } : undefined}>{photo ? <img src={photo} alt="" style={{ width: '100%', height: '100%', objectFit: 'cover' }} /> : (p.fullName || p.username).trim().charAt(0)}</span>
            <div>
              <h2>{p.fullName}</h2>
              <div className="hint" dir="ltr" style={{ textAlign: 'start' }}>@{p.username}</div>
              {canPhoto && (
                <div className="row mt-2 gap-2">
                  <label className={'btn sm' + (busy ? ' disabled' : '')}>📷 {photo ? 'تغيير الصورة' : 'حط صورة'}<input type="file" accept="image/jpeg,image/png,image/webp" hidden disabled={busy} onChange={pick} /></label>
                  {photo && <DeleteButton label="🗑️ شيل الصورة" ok="شيل" confirm="تشيل صورتك؟" onConfirm={removePhoto} />}
                  <span className="hint">تشوفها إنت بس</span>
                </div>
              )}
            </div>
          </div>
          <div className="grid2">
            <section className="card mt-0">
              <h3>👤 المعلومات الأساسية <span className="hint">(تعدّلها الموارد البشرية)</span></h3>
              <dl className="facts">
                <Info label="الجنس" v={p.gender ? GENDER[p.gender] : null} />
                <Info label="الميلاد" v={p.birthDate} />
              </dl>
            </section>
            <section className="card mt-0">
              <h3>📞 للطوارئ</h3>
              <dl className="facts">
                <Info label="الاسم" v={p.emergencyName} />
                <Info label="الرقم" v={p.emergencyPhone} ltr />
              </dl>
            </section>
            <section className="card mt-0">
              <h3>📍 العنوان</h3>
              <div>{p.addressText || <span className="muted">ما مكتوب بعد</span>}</div>
            </section>
            <section className="card mt-0">
              <h3>✍️ نبذة</h3>
              <div style={{ whiteSpace: 'pre-wrap' }}>{p.bio || <span className="muted">ما مكتوبة بعد</span>}</div>
            </section>
          </div>
          {s.can('profile.update_own') && (
            <section className="card spread mt-0">
              <div><h3>🌗 شكل الشاشة</h3><div className="hint">«حسب الجهاز» يقلب غامق لما تلفونك يقلب بالليل</div></div>
              <div className="seg" role="radiogroup" aria-label="شكل الشاشة">
                {([['light', '☀️ فاتح'], ['dark', '🌙 غامق'], ['system', '📱 حسب الجهاز']] as const).map(([k, v]) => (
                  <button key={k} role="radio" aria-checked={s.theme === k} className={s.theme === k ? 'on' : ''} onClick={() => s.setTheme(k)}>{v}</button>
                ))}
              </div>
            </section>
          )}
          <div className="hint">آخر تعديل: {fmtDate(p.updatedAt)}</div>
        </div>
      )}
    </>
  )
}

function Info({ label, v, ltr }: { label: string; v: string | null | undefined; ltr?: boolean }) {
  return (
    <>
      <dt>{label}</dt>
      <dd dir={ltr && v ? 'ltr' : undefined} style={ltr ? { textAlign: 'end' } : undefined}>{v || <span className="muted">—</span>}</dd>
    </>
  )
}

function EditOwn({ p, done }: { p: Profile; done: () => void }) {
  const [en, setEn] = useState(p.emergencyName ?? '')
  const [ep, setEp] = useState(p.emergencyPhone ?? '')
  const [bio, setBio] = useState(p.bio ?? '')
  const [addr, setAddr] = useState<Address>({ governorateCode: p.governorateCode ?? '', districtCode: p.districtCode ?? '', subdistrictCode: p.subdistrictCode ?? '', localityId: p.localityId ?? '', text: p.addressText ?? '' })
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      await put('/me/profile', { emergencyName: en, emergencyPhone: ep, bio, address: addr })
      toast('انحفظ ملفك')
      done()
    } catch (er) {
      setErr(errMsg(er))
    } finally {
      setBusy(false)
    }
  }
  return (
    <form className="card stack" onSubmit={save}>
      <h2>الطوارئ</h2>
      <div className="grid2">
        <Field label="الاسم"><input className="input" value={en} onChange={(e) => setEn(e.target.value)} /></Field>
        <Field label="الرقم" hint="07xxxxxxxxx — أي صيغة تنقبل"><input className="input" dir="ltr" value={ep} onChange={(e) => setEp(e.target.value)} /></Field>
      </div>
      <h2>العنوان</h2>
      <AddressPicker value={addr} onChange={setAddr} />
      <Field label="نبذة"><textarea className="input" maxLength={500} value={bio} onChange={(e) => setBio(e.target.value)} /></Field>
      <ErrorBox error={err} />
      <div className="actions">
        <SaveButton busy={busy} />
        <CancelButton onClick={done} />
      </div>
    </form>
  )
}

export function MyPositions() {
  const { data, error } = useLoad(() => api<Assignment[]>('/me/positions'), [])
  return (
    <>
      <PageHead title="مناصبي" sub="المناصب اللي ماسكها هسه أو تبدي قريباً. صلاحياتك تجي منها." />
      <ErrorBox error={error} />
      {!data ? <Loading /> : data.length === 0 ? <Empty icon="🪑" title="ماكو مناصب" reason="ما ماسك منصب هسه ولا عندك تعيين يبدي قريباً — راجع المسؤول." /> : (
        <div className="table-wrap">
          <table className="table">
            <thead><tr><th>المنصب</th><th>الوحدة</th><th>النوع</th><th>من</th><th>إلى</th></tr></thead>
            <tbody>{data.map((a) => (
              <tr key={a.id}>
                <td><strong>{a.positionName}</strong></td>
                <td>{a.unitName}</td>
                <td>{a.type === 'acting' ? <Badge tone="warn">وكالة</Badge> : <Badge>أصلي</Badge>}</td>
                <td>{a.startDate}</td>
                <td>{a.endDate ?? 'مفتوح'}</td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
    </>
  )
}

export function MyCapabilities() {
  const { data, error } = useLoad(() => api<Capability[]>('/me/capabilities'), [])
  const s = useSession()
  return (
    <>
      <PageHead title="صلاحياتي" sub={s.me.isOwner ? 'إنت المالك — تملك كلشي.' : 'كل اللي تگدر تسويه، ومن وين: الشركة كلها، أو وحدتك، أو شغلك إنت.'} />
      <ErrorBox error={error} />
      {!data ? <Loading /> : <CapTable caps={data} />}
    </>
  )
}

export function CapTable({ caps }: { caps: Capability[] }) {
  return caps.length === 0 ? <Empty icon="🔐" title="ماكو صلاحيات" reason="الصلاحيات تجي من المنصب — بلا منصب ماكو صلاحيات." /> : (
    <div className="table-wrap">
      <table className="table">
        <thead><tr><th>الصلاحية</th><th>النطاق</th></tr></thead>
        <tbody>{caps.map((c) => (
          <tr key={c.action}>
            <td>{c.label || c.action} <div className="hint"><code>{c.action}</code></div></td>
            <td><div className="row">{c.scopes.map((x) => <Badge key={x} tone={x === 'global' ? 'primary' : ''}>{SCOPE_LABEL[x] ?? x}</Badge>)}</div></td>
          </tr>
        ))}</tbody>
      </table>
    </div>
  )
}

export function ChangePassword() {
  const [cur, setCur] = useState('')
  const [nw, setNw] = useState('')
  const [nw2, setNw2] = useState('')
  const [err, setErr] = useState('')
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    if (nw !== nw2) return setErr('الكلمتين الجديدات مو نفس الشي')
    try {
      await post('/me/password', { currentPassword: cur, newPassword: nw })
      toast('تغيّرت كلمة السر — انقطعت جلساتك بالأجهزة الثانية')
      setCur(''); setNw(''); setNw2(''); setErr('')
    } catch (e) {
      setErr(errMsg(e))
    }
  }
  return (
    <>
      <PageHead title="كلمة السر" sub="10 أحرف أو أكثر، وما تحتوي اسم المستخدم." />
      <form className="card stack" style={{ maxWidth: 420 }} onSubmit={save}>
        <Field label="الحالية"><input className="input" type="password" dir="ltr" autoComplete="current-password" value={cur} onChange={(e) => setCur(e.target.value)} /></Field>
        <Field label="الجديدة"><input className="input" type="password" dir="ltr" autoComplete="new-password" value={nw} onChange={(e) => setNw(e.target.value)} /></Field>
        <Field label="الجديدة مرة ثانية"><input className="input" type="password" dir="ltr" autoComplete="new-password" value={nw2} onChange={(e) => setNw2(e.target.value)} /></Field>
        <ErrorBox error={err} />
        <div className="actions"><SaveButton disabled={!cur || !nw}>تغيير كلمة السر</SaveButton></div>
      </form>
      <MyEmail />
    </>
  )
}

// إيميلي — القديم: «الموظف يضيفه بنفسه».
function MyEmail() {
  const s = useSession()
  const [v, setV] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  if (!s.can('accounts.change_own_email')) return null
  const cur = s.me.email ?? ''
  const val = v ?? cur
  const save = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      await put('/me/email', { email: val })
      toast(val.trim() ? 'انحفظ إيميلك' : 'انشال إيميلك')
      setV(null)
      s.refresh()
    } catch (er) { toast(errMsg(er), true) } finally { setBusy(false) }
  }
  return (
    <form className="card stack mt-4" style={{ maxWidth: 420 }} onSubmit={save}>
      <h2>إيميلي</h2>
      <Field label="الإيميل" hint="اختياري — فاضي يشيله"><input className="input" type="email" dir="ltr" autoComplete="email" value={val} onChange={(e) => setV(e.target.value)} /></Field>
      <div className="actions"><SaveButton busy={busy} disabled={val.trim().toLowerCase() === cur} /></div>
    </form>
  )
}
