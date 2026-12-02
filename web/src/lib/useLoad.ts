import { useCallback, useEffect, useState } from 'react'
import { errMsg } from './api'

// تحميل بيانات بأمان: جواب قديم ما يطمس الجديد (alive)، والتحديث برفع عدّاد.
export function useLoad<T>(load: () => Promise<T>, deps: unknown[]) {
  const [n, setN] = useState(0)
  const key = JSON.stringify(deps) + '#' + n
  const [state, setState] = useState<{ key: string; data?: T; error?: string }>({ key: '' })
  useEffect(() => {
    let alive = true
    load().then(
      (data) => alive && setState({ key, data }),
      (e) => alive && setState({ key, error: errMsg(e) }),
    )
    return () => {
      alive = false
    }
    // المفتاح يجمع كل الاعتماديات + العدّاد
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key])
  const reload = useCallback(() => setN((x) => x + 1), [])
  return { data: state.data, error: state.error, loading: state.key !== key, reload }
}
