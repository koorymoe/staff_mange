import { useCallback, useMemo } from 'react'
import { useSearchParams } from 'react-router-dom'

// الفلاتر بالرابط (مثل use-url-state بنظام الجامعة): «→ رجوع» والتحديث والرابط المنسوخ يرجّعون نفس الفلتر.
// القيمة الفاضية ما تنكتب بالرابط، والتغيير يبدّل الرابط (replace) حتى الرجوع ما يمشي حرف حرف.
export function useUrlFilters<K extends string>(keys: readonly K[]) {
  const [params, setParams] = useSearchParams()
  const sig = keys.join(',')
  const values = useMemo(() => Object.fromEntries(sig.split(',').map((k) => [k, params.get(k) ?? ''])) as Record<K, string>, [params, sig])
  const set = useCallback((key: K, value: string) => {
    setParams((p) => {
      const n = new URLSearchParams(p)
      if (value.trim() === '') n.delete(key)
      else n.set(key, value)
      return n
    }, { replace: true })
  }, [setParams])
  return [values, set] as const
}
