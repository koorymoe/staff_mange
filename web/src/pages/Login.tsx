import { useState } from 'react'
import { post, errMsg } from '../lib/api'
import { Field } from '../ui/kit'

// ═══ الدخول — وتحت الكارت «الستارة»: نفس اليوزر والباسورد، وتختار أي نظام ينفتح بعد الدخول ═══
// الأزرق = نظام الشركة، الأحمر = مركز المشاريع (المقاولات والعقارات والمشاريع). الشاشة ما تقرر صلاحية:
// السيرفر يحكم بكل طلب، واللي ما عنده شاشة بمركز المشاريع يشوف رسالة هناك.
const SYS_KEY = 'alamani:login-system'
export default function Login({ onDone }: { onDone: (to: string) => void }) {
  const [red, setRed] = useState(() => localStorage.getItem(SYS_KEY) === 'command')
  const flip = () => setRed((r) => { localStorage.setItem(SYS_KEY, r ? 'main' : 'command'); return !r })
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
      onDone(red ? '/command' : '/')
    } catch (e) {
      setErr(errMsg(e))
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className={'login' + (red ? ' login-red' : '')}>
      <form className="card stack login-card" onSubmit={submit}>
        <div className="login-brand">
          <span className="logo-lg" aria-hidden>{red ? '◆' : '🏢'}</span>
          <h1>{red ? 'مركز المشاريع' : 'نظام الأماني'}</h1>
          <p className="muted">{red ? 'المقاولات · العقارات · المشاريع — نفس حسابك' : 'أهلاً بيك — سجّل دخولك حتى تكمل شغلك'}</p>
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
      <button type="button" className={'login-curtain' + (red ? ' on' : '')} onClick={flip} aria-pressed={red}>
        {red ? '▼ نظام الشركة' : '▲ مركز المشاريع'}
      </button>
    </div>
  )
}
