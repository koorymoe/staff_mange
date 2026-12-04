import { useEffect, useState } from 'react'
import { apiBlob } from '../lib/api'

// صورتي الشخصية (تنشاف لصاحبها بس). مخزن صغير مشترك بين الدائرة و«ملفي» — يتحدّث بحدث myphoto.
let cached: string | null | undefined // undefined = بعد ما انجابت · null = ماكو صورة
let loading: Promise<void> | null = null

async function load() {
  const b = await apiBlob('/me/photo')
  if (cached) URL.revokeObjectURL(cached)
  cached = b ? URL.createObjectURL(b) : null
}

// clearMyPhoto عند الخروج — حتى الداخل الجاي بنفس المتصفح ما يشوف صورة اللي قبله.
export function clearMyPhoto() {
  if (cached) URL.revokeObjectURL(cached)
  cached = undefined
  loading = null
  window.dispatchEvent(new Event('myphoto'))
}

export function refreshMyPhoto() {
  loading = load().catch(() => { cached = null }).finally(() => window.dispatchEvent(new Event('myphoto')))
}

export function useMyPhoto(enabled: boolean): string | null {
  const [url, setUrl] = useState<string | null>(cached ?? null)
  useEffect(() => {
    if (!enabled) return
    const on = () => setUrl(cached ?? null)
    window.addEventListener('myphoto', on)
    if (cached === undefined && !loading) refreshMyPhoto()
    return () => window.removeEventListener('myphoto', on)
  }, [enabled])
  return enabled ? url : null
}
