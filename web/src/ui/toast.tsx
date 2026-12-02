import { useSyncExternalStore } from 'react'

type T = { id: number; text: string; error: boolean }
let items: T[] = []
let seq = 0
const subs = new Set<() => void>()
const emit = () => subs.forEach((f) => f())

export function toast(text: string, error = false) {
  const id = ++seq
  items = [...items, { id, text, error }]
  emit()
  setTimeout(() => {
    items = items.filter((x) => x.id !== id)
    emit()
  }, error ? 6000 : 3000)
}

export function Toasts() {
  const list = useSyncExternalStore(
    (f) => {
      subs.add(f)
      return () => subs.delete(f)
    },
    () => items,
  )
  return (
    <div className="toasts" role="status">
      {list.map((t) => <div key={t.id} className={'toast' + (t.error ? ' error' : '')}>{t.text}</div>)}
    </div>
  )
}
