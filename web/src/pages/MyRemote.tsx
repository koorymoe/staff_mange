import { useEffect, useState } from 'react'
import { api, post, errMsg } from '../lib/api'
import { useLoad } from '../lib/useLoad'
import { ErrorBox, Loading, PageHead } from '../ui/kit'
import { toast } from '../ui/toast'
import { thisMonth, shiftMonth } from '../ui/attendance'
import { RemoteSummary, Sessions, type RMonth } from '../ui/remote'

const clock = (ms: number) => {
  const s = Math.max(0, Math.floor(ms / 1000))
  return [Math.floor(s / 3600), Math.floor((s % 3600) / 60), s % 60].map((x) => String(x).padStart(2, '0')).join(':')
}

// ساعات البيت (٧): «أني من أشتغل أحسب وقتي» — العدّاد يمشي لحظياً.
export default function MyRemote() {
  const [month, setMonth] = useState(thisMonth())
  const v = useLoad(() => api<RMonth>('/me/remote?month=' + month), [month])
  const [note, setNote] = useState('')
  const [tick, setTick] = useState(() => Date.now())
  useEffect(() => {
    const id = setInterval(() => setTick(Date.now()), 1000)
    return () => clearInterval(id)
  }, [])
  const act = async (what: 'start' | 'stop') => {
    try {
      await post('/me/remote/' + what, { note })
      setNote('')
      toast(what === 'start' ? 'بدا العدّاد' : 'وقف العدّاد')
      v.reload()
    } catch (e) {
      toast(errMsg(e), true)
    }
  }
  const running = v.data?.running
  const current = month === thisMonth()
  return (
    <>
      <PageHead title="ساعات البيت" sub="شغّل العدّاد من تبدي، ووقفه من تخلص. الشهر ينسكر بموعد يحدده المالك.">
        <div className="row">
          <button className="btn sm" onClick={() => setMonth(shiftMonth(month, -1))}>→</button><strong>{month}</strong>
          <button className="btn sm" onClick={() => setMonth(shiftMonth(month, 1))} disabled={current}>←</button>
        </div>
      </PageHead>
      <ErrorBox error={v.error} />
      {!v.data ? !v.error && <Loading /> : (
        <>
          {current && (
            <div className="card row" style={{ marginBottom: 12 }}>
              <strong style={{ fontSize: '1.6rem', fontVariantNumeric: 'tabular-nums' }} dir="ltr">
                {running ? clock(tick - new Date(running.startedAt).getTime()) : '00:00:00'}
              </strong>
              <input className="input" style={{ maxWidth: 260 }} placeholder="ملاحظة (اختياري)" value={note} onChange={(e) => setNote(e.target.value)} />
              {running ? <button className="btn danger" onClick={() => act('stop')}>⏹ إيقاف</button> : <button className="btn primary" onClick={() => act('start')}>▶ بدء</button>}
            </div>
          )}
          <RemoteSummary m={v.data} />
          <Sessions list={v.data.sessions} />
        </>
      )}
    </>
  )
}
