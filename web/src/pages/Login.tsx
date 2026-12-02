import { useState } from 'react'
import { post, errMsg } from '../lib/api'
import { Field } from '../ui/kit'

export default function Login({ onDone }: { onDone: () => void }) {
  const [u, setU] = useState('')
  const [p, setP] = useState('')
  const [err, setErr] = useState('')
  const [busy, setBusy] = useState(false)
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
      <form className="card stack" onSubmit={submit}>
        <div>
          <h1>🏢 نظام الأماني</h1>
          <p className="muted" style={{ margin: '4px 0 0' }}>سجّل دخولك</p>
        </div>
        <Field label="اسم المستخدم">
          <input className="input" dir="ltr" autoComplete="username" value={u} onChange={(e) => setU(e.target.value)} autoFocus />
        </Field>
        <Field label="كلمة السر">
          <input className="input" dir="ltr" type="password" autoComplete="current-password" value={p} onChange={(e) => setP(e.target.value)} />
        </Field>
        {err && <div className="alert">{err}</div>}
        <button className="btn primary" disabled={busy || !u || !p}>{busy ? '…' : 'دخول'}</button>
      </form>
    </div>
  )
}
