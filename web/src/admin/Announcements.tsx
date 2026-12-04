import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Field, Loading, Modal, PageHead, fmtDate, fmtDateTime } from '../ui/kit'
import { askInput } from '../ui/dialogs'
import { toast } from '../ui/toast'

// الإعلانات (rules/ANNOUNCEMENTS.md — مسودة ت٦٥): الإدارة تنشر للكل أو لوحدة، والمهم يحتاج «قريت».

type Ann = {
  id: string; body: string; unitId: string | null; unit: string | null; important: boolean; expiresAt: string | null; active: boolean; expired?: boolean
  hiddenNote?: string | null; by: string; createdAt: string; readAt?: string | null; reads?: number; audience?: number
}
type Opt = { id: string; label: string }

// HomeAnnouncements شريط الإعلانات بالرئيسية — بس للي عنده الصلاحية (حتى ما ينطلب راوت مرفوض).
export function HomeAnnouncements() {
  const s = useSession()
  const can = s.can('announcements.view')
  const d = useLoad(() => (can ? api<{ list: Ann[] }>('/me/announcements') : Promise.resolve({ list: [] as Ann[] })), [can])
  const read = async (a: Ann) => {
    try { await post('/me/announcements/' + a.id + '/read'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  if (!d.data || d.data.list.length === 0) return null
  return (
    <section className="items" style={{ marginBottom: 20 }} aria-label="الإعلانات">
      {d.data.list.map((a) => (
        <div key={a.id} className={'card is-' + (a.important && !a.readAt ? 'warn' : 'info')} style={{ margin: 0 }}>
          <div className="spread"><b>📢 {a.important ? 'إعلان مهم' : 'إعلان'}{a.unit && <span className="hint"> · {a.unit}</span>}</b><span className="hint">{a.by} · {fmtDate(a.createdAt)}</span></div>
          <div style={{ marginTop: 6, whiteSpace: 'pre-wrap' }}>{a.body}</div>
          {a.important && (a.readAt ? <div className="hint" style={{ marginTop: 6 }}>✓ قريته {fmtDateTime(a.readAt)}</div> : <div className="actions"><button className="btn primary" onClick={() => read(a)}>✓ قريت</button></div>)}
        </div>
      ))}
    </section>
  )
}

export default function Announcements() {
  const d = useLoad(() => api<{ list: Ann[] }>('/announcements'), [])
  const units = useLoad(() => api<{ list: Opt[] }>('/announcements/units'), [])
  const [f, setF] = useState({ body: '', unitId: '', important: false, days: 0 })
  const [readers, setReaders] = useState<Ann | null>(null)
  const publish = async (e: React.FormEvent) => {
    e.preventDefault()
    try {
      await post('/announcements', f)
      toast(f.important ? 'انتشر — والكل تبلّغ' : 'انتشر')
      setF({ body: '', unitId: '', important: false, days: 0 })
      d.reload()
    } catch (er) {
      toast(errMsg(er), true)
    }
  }
  const toggle = async (a: Ann) => {
    let note = ''
    if (a.active) {
      const v = await askInput('إخفاء الإعلان', 'السبب')
      if (!v) return
      note = v
    }
    try { await post('/announcements/' + a.id + '/active', { active: !a.active, note }); toast(a.active ? 'انخفى' : 'رجع'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <>
      <PageHead title="📢 الإعلانات" sub="تطلع للموظفين بالرئيسية. المهم يوصل تبليغ ويحتاج «قريت» — وتشوف منو قرا." />
      <form className="card stack" style={{ margin: 0 }} onSubmit={publish}>
        <Field label="الإعلان"><textarea className="input" rows={3} maxLength={1000} value={f.body} onChange={(e) => setF({ ...f, body: e.target.value })} /></Field>
        <Field label="لمنو">
          <select className="input" value={f.unitId} onChange={(e) => setF({ ...f, unitId: e.target.value })}>
            <option value="">كل الموظفين</option>
            {units.data?.list.map((u) => <option key={u.id} value={u.id}>{u.label}</option>)}
          </select>
        </Field>
        <Field label="يبقى">
          <div className="seg" role="radiogroup" aria-label="المدة" style={{ width: '100%' }}>
            {[[0, 'بلا انتهاء'], [1, 'يوم'], [3, '3 أيام'], [7, 'أسبوع'], [30, 'شهر']].map(([k, l]) => <button key={k} type="button" role="radio" aria-checked={f.days === k} className={f.days === k ? 'on' : ''} onClick={() => setF({ ...f, days: k as number })}>{l}</button>)}
          </div>
        </Field>
        <label className="check"><input type="checkbox" checked={f.important} onChange={(e) => setF({ ...f, important: e.target.checked })} /><span>مهم — يوصل تبليغ ويحتاج «قريت»</span></label>
        <div className="actions"><button className="btn primary" disabled={f.body.trim().length < 3}>نشر</button></div>
      </form>
      <h2 style={{ margin: '20px 0 10px' }}>المنشورة</h2>
      <ErrorBox error={d.error ?? units.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.length === 0 ? <div className="card empty">ماكو إعلانات بعد</div> : (
        <div className="items">{d.data.list.map((a) => (
          <div key={a.id} className={'card is-' + (!a.active || a.expired ? 'muted' : a.important ? 'warn' : 'info')} style={{ margin: 0 }}>
            <div className="spread">
              <span className="hint">{a.unit ?? 'الكل'} · {fmtDate(a.createdAt)}{a.expiresAt && ' ← ' + fmtDate(a.expiresAt)}</span>
              <span className="row" style={{ gap: 6 }}>{a.important && <span className="badge warn">مهم</span>}{!a.active ? <span className="badge">مخفي</span> : a.expired ? <span className="badge">انتهى</span> : <span className="badge ok">شغّال</span>}</span>
            </div>
            <div style={{ marginTop: 6, whiteSpace: 'pre-wrap' }}>{a.body}</div>
            {a.hiddenNote && <div className="hint">سبب الإخفاء: {a.hiddenNote}</div>}
            <div className="actions">
              {a.important && <button className="btn" onClick={() => setReaders(a)}>👁️ قرا {a.reads} من {a.audience}</button>}
              {!a.expired && <button className="btn ghost" onClick={() => toggle(a)}>{a.active ? 'إخفاء' : 'إرجاع'}</button>}
            </div>
          </div>
        ))}</div>
      )}
      {readers && <Readers a={readers} onClose={() => setReaders(null)} />}
    </>
  )
}

function Readers({ a, onClose }: { a: Ann; onClose: () => void }) {
  const d = useLoad(() => api<{ list: { name: string; readAt: string | null }[] }>('/announcements/' + a.id + '/readers'), [a.id])
  return (
    <Modal title="منو قرا" onClose={onClose}>
      <ErrorBox error={d.error} />
      {!d.data ? !d.error && <Loading /> : (
        <ul className="list-rows">{d.data.list.map((r) => (
          <li key={r.name} className="spread"><span>{r.name}</span>{r.readAt ? <span className="badge ok">✓ {fmtDateTime(r.readAt)}</span> : <span className="badge warn">بعد ما قرا</span>}</li>
        ))}</ul>
      )}
    </Modal>
  )
}
