import { Link } from 'react-router-dom'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { Badge, Empty, ErrorBox, Loading, PageHead, fmtDate } from '../ui/kit'
import { Bidi } from '../ui/Bidi'
import { toast } from '../ui/toast'

type Notification = {
  id: string
  category: string
  title: string
  body: string | null
  link: string | null
  priority: 'normal' | 'high'
  createdAt: string
  readAt: string | null
}

const dayKey = (d: Date) => d.toLocaleDateString('en-CA', { timeZone: 'Asia/Baghdad' })
const fmtTime = (iso: string) => new Date(iso).toLocaleTimeString('ar-IQ-u-nu-latn', { timeZone: 'Asia/Baghdad', hour: 'numeric', minute: '2-digit' })

// تجميع: اليوم / أمس / بعدين حسب التاريخ — حتى يبين الجديد من أول نظرة.
function groups(list: Notification[]): [string, Notification[]][] {
  const today = dayKey(new Date())
  const yest = dayKey(new Date(Date.now() - 864e5))
  const out = new Map<string, Notification[]>()
  for (const n of list) {
    const k = dayKey(new Date(n.createdAt))
    const g = k === today ? 'اليوم' : k === yest ? 'أمس' : fmtDate(n.createdAt)
    out.set(g, [...(out.get(g) ?? []), n])
  }
  return [...out]
}

// إشعاراتي — تبليغاته هو بس (السيرفر يفلتر). الضغط على تبليغ بيه رابط يأشّره مقروء ويفتح الصفحة.
export default function Notifications() {
  const { data, error, reload } = useLoad(() => api<{ list: Notification[]; unread: number }>('/me/notifications'), [])
  const read = async (n: Notification) => {
    if (n.readAt) return
    try {
      await post('/me/notifications/' + n.id + '/read')
      reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const readAll = async () => {
    try {
      await post('/me/notifications/read-all')
      reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  return (
    <>
      <PageHead title="إشعاراتي" sub={data ? (data.unread ? `${data.unread} غير مقروء` : 'كلها مقروءة') : undefined}>
        {data && data.unread > 0 && <button type="button" className="btn" onClick={readAll}>✓ تأشير الكل مقروء</button>}
      </PageHead>
      <ErrorBox error={error} />
      {!data ? !error && <Loading /> : data.list.length === 0 ? <Empty icon="🔔" title="ماكو إشعارات بعد" reason="أي شي يخصك (موافقة، طلب، تبليغ) يوصلك هنا." /> : (
        <div className="stack">
          {groups(data.list).map(([g, list]) => (
            <section key={g} className="stack gap-2">
              <h3 className="hint mt-1">{g}</h3>
              {list.map((n) => (
                <div key={n.id} className={'notif' + (n.readAt ? '' : ' unread') + (n.priority === 'high' ? ' high' : '')} onClick={() => read(n)}>
                  <span className="dot" aria-label={n.readAt ? undefined : 'غير مقروء'} />
                  <div className="body">
                    <div className="spread">
                      <b><Bidi text={n.title} /></b>
                      <span className="hint" style={{ whiteSpace: 'nowrap' }}>{fmtTime(n.createdAt)}</span>
                    </div>
                    {n.body && <div className="muted"><Bidi text={n.body} /></div>}
                    {(n.priority === 'high' || n.link) && (
                      <div className="row mt-2">
                        {n.priority === 'high' && <Badge tone="danger">مهم</Badge>}
                        {n.link && <Link className="btn sm" to={n.link} onClick={() => read(n)}>فتح ←</Link>}
                      </div>
                    )}
                  </div>
                </div>
              ))}
            </section>
          ))}
        </div>
      )}
    </>
  )
}
