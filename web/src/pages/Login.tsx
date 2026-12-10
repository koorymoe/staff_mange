import { useState } from 'react'
import { post, errMsg } from '../lib/api'
import { Field } from '../ui/kit'

// brand: النظام المستقل (المولدات والكهرباء) يحط اسمه وشعاره بدل «نظام الأماني».
export default function Login({ onDone, brand }: { onDone: () => void; brand?: { icon: string; title: string; sub: string } }) {
  const [u, setU] = useState('')
  const [p, setP] = useState('')
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
  const [show, setShow] = useState(false)
  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setErr('')
    try {
      await post('/auth/login', { username: u, password: p })
      onDone()
    } catch (e) {
      setErr(errMsg(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="login">
      <form className="card stack login-card" onSubmit={submit}>
        <div className="login-brand">
          <span className="logo-lg" aria-hidden>{brand?.icon ?? '🏢'}</span>
          <h1>{brand?.title ?? 'نظام الأماني'}</h1>
          <p className="muted">{brand?.sub ?? 'أهلاً بيك — سجّل دخولك حتى تكمل شغلك'}</p>
        </div>
        <Field label="اسم المستخدم">
          <input className="input lg" dir="ltr" autoComplete="username" autoCapitalize="none" spellCheck={false} value={u} onChange={(e) => setU(e.target.value)} autoFocus />
        </Field>
        <Field label="كلمة السر">
          <div className="pass">
            <input className="input lg" dir="ltr" type={show ? 'text' : 'password'} autoComplete="current-password" value={p} onChange={(e) => setP(e.target.value)} />
            <button type="button" className="btn ghost sm" onClick={() => setShow(!show)} aria-label={show ? 'خفي كلمة السر' : 'أظهر كلمة السر'} aria-pressed={show}>{show ? '🙈' : '👁️'}</button>
          </div>
        </Field>
        {err && <div className="alert">{err}</div>}
        <button className="btn primary lg block" disabled={busy || !u || !p}>{busy ? 'دا يدخل…' : 'دخول'}</button>
      </form>
    </div>
  )
}
