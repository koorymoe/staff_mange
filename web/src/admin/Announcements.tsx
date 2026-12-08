import { useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useSession } from '../lib/session'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Field, Loading, Modal, PageHead, Tabs, fmtDate, fmtDateTime } from '../ui/kit'
import { DeleteButton, SaveButton } from '../ui/buttons'
import { toast } from '../ui/toast'

// الإعلانات (rules/ANNOUNCEMENTS.md — مسودة ت٦٥): الإدارة تنشر للكل أو لوحدة، والمهم يحتاج «قريت».

type Ann = {
  id: string; body: string; unitId: string | null; unit: string | null; important: boolean; expiresAt: string | null; active: boolean; expired?: boolean
  hiddenNote?: string | null; by: string; createdAt: string; readAt?: string | null; reads?: number; audience?: number
}
type Opt = { id: string; label: string }

const HOME_ANN = 2 // كم إعلان يطلع بالرئيسية قبل «باقي الإعلانات»

// HomeAnnouncements شريط الإعلانات بالرئيسية — بس للي عنده الصلاحية (حتى ما ينطلب راوت مرفوض).
export function HomeAnnouncements() {
  const s = useSession()
  const can = s.can('announcements.view')
  const [all, setAll] = useState(false)
  const d = useLoad(() => (can ? api<{ list: Ann[] }>('/me/announcements') : Promise.resolve({ list: [] as Ann[] })), [can])
  const read = async (a: Ann) => {
    try { await post('/me/announcements/' + a.id + '/read'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  if (!d.data || d.data.list.length === 0) return null
  // قبول professional: الإعلانات ما تتكدّس فوگ الشغل — المهم اللي ما انقرا أول، وأول HOME_ANN بس، والباقي بزر
  const list = [...d.data.list].sort((x, y) => Number(y.important && !y.readAt) - Number(x.important && !x.readAt))
  const shown = all ? list : list.slice(0, HOME_ANN)
  return (
    <section className="items mb-4" aria-label="الإعلانات">
      {shown.map((a) => (
        <div key={a.id} className={'card mt-0 is-' + (a.important && !a.readAt ? 'warn' : 'info')}>
          <div className="spread"><b>📢 {a.important ? 'إعلان مهم' : 'إعلان'}{a.unit && <span className="hint"> · {a.unit}</span>}</b><span className="hint">{a.by} · {fmtDate(a.createdAt)}</span></div>
          <div className="mt-2" style={{ whiteSpace: 'pre-wrap' }}>{a.body}</div>
          {a.important && (a.readAt ? <div className="hint mt-2">✓ قريته {fmtDateTime(a.readAt)}</div> : <div className="actions"><button className="btn primary" onClick={() => read(a)}>✓ قريت</button></div>)}
        </div>
      ))}
      {list.length > HOME_ANN && <div className="actions"><button type="button" className="btn sm" aria-expanded={all} onClick={() => setAll(!all)}>{all ? '▴ أقل' : '📢 باقي الإعلانات (' + (list.length - HOME_ANN) + ')'}</button></div>}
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
  // الإخفاء بشكل الحذف ويسأل السبب (DeleteButton)، والإرجاع خفيف بلا سؤال
  const setActive = async (a: Ann, active: boolean, note = '') => {
    try { await post('/announcements/' + a.id + '/active', { active, note }); toast(active ? 'رجع' : 'انخفى'); d.reload() } catch (e) { toast(errMsg(e), true) }
  }
  return (
    <>
      <PageHead title="📢 الإعلانات" sub="تطلع للموظفين بالرئيسية. المهم يوصل تبليغ ويحتاج «قريت» — وتشوف منو قرا." />
      <form className="card stack mt-0" onSubmit={publish}>
        <Field label="الإعلان"><textarea className="input" rows={3} maxLength={1000} value={f.body} onChange={(e) => setF({ ...f, body: e.target.value })} /></Field>
        <Field label="لمنو">
          <select className="input" value={f.unitId} onChange={(e) => setF({ ...f, unitId: e.target.value })}>
            <option value="">كل الموظفين</option>
            {units.data?.list.map((u) => <option key={u.id} value={u.id}>{u.label}</option>)}
          </select>
        </Field>
        <Field label="يبقى">
          <Tabs label="المدة" value={String(f.days)} onChange={(k) => setF({ ...f, days: Number(k) })}
            items={([[0, 'بلا انتهاء'], [1, 'يوم'], [3, '3 أيام'], [7, 'أسبوع'], [30, 'شهر']] as const).map(([k, l]) => ({ key: String(k), label: l }))} />
        </Field>
        <label className="check"><input type="checkbox" checked={f.important} onChange={(e) => setF({ ...f, important: e.target.checked })} /><span>مهم — يوصل تبليغ ويحتاج «قريت»</span></label>
        <div className="actions"><SaveButton disabled={f.body.trim().length < 3}>📢 نشر</SaveButton></div>
      </form>
      <h2 className="mt-6 mb-3">المنشورة</h2>
      <ErrorBox error={d.error ?? units.error} />
      {!d.data ? !d.error && <Loading /> : d.data.list.length === 0 ? <Empty title="ماكو إعلانات بعد" reason="اكتب أول إعلان من فوگ واختار لمنو يطلع." /> : (
        <div className="items">{d.data.list.map((a) => (
          <div key={a.id} className={'card mt-0 is-' + (!a.active || a.expired ? 'muted' : a.important ? 'warn' : 'info')}>
            <div className="spread">
              <span className="hint">{a.unit ?? 'الكل'} · {fmtDate(a.createdAt)}{a.expiresAt && ' ← ' + fmtDate(a.expiresAt)}</span>
              <span className="row gap-1">{a.important && <Badge tone="warn">مهم</Badge>}{!a.active ? <Badge>مخفي</Badge> : a.expired ? <Badge>انتهى</Badge> : <Badge tone="ok">شغّال</Badge>}</span>
            </div>
            <div className="mt-2" style={{ whiteSpace: 'pre-wrap' }}>{a.body}</div>
            {a.hiddenNote && <div className="hint">سبب الإخفاء: {a.hiddenNote}</div>}
            <div className="actions">
              {a.important && <button className="btn" onClick={() => setReaders(a)}>👁️ قرا {a.reads} من {a.audience}</button>}
              {!a.expired && (a.active
                ? <DeleteButton label="⏹ إخفاء" ok="إخفاء" confirm="إخفاء الإعلان" reason="السبب" onConfirm={(why) => setActive(a, false, why)} />
                : <button className="btn soft sm" onClick={() => setActive(a, true)}>▶ إرجاع</button>)}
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
