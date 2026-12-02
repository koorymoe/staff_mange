import { Link } from 'react-router-dom'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Loading, PageHead, fmtDateTime } from '../ui/kit'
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
        {data && data.unread > 0 && <button className="btn" onClick={readAll}>تأشير الكل مقروء</button>}
      </PageHead>
      <ErrorBox error={error} />
      {!data ? !error && <Loading /> : data.list.length === 0 ? <div className="card empty">ماكو إشعارات</div> : (
        <div className="stack">
          {data.list.map((n) => (
            <div key={n.id} className={'card' + (n.readAt ? ' inactive' : '')} onClick={() => read(n)}>
              <div className="row">
                {!n.readAt && <span className="badge primary">جديد</span>}
                {n.priority === 'high' && <span className="badge danger">مهم</span>}
                <strong>{n.title}</strong>
              </div>
              {n.body && <div className="hint">{n.body}</div>}
              <div className="row">
                <span className="hint">{fmtDateTime(n.createdAt)}</span>
                {n.link && <Link className="btn sm" to={n.link} onClick={() => read(n)}>فتح</Link>}
              </div>
            </div>
          ))}
        </div>
      )}
    </>
  )
}
