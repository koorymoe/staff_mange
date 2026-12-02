import { beforeEach, describe, expect, it, vi } from 'vitest'

// (12-02 «النظام بطيء») نفس طلب القراءة ينطلب سوه يمشي مرة وحدة — وأي حفظ يمسح الذاكرة.
const store: Record<string, string> = { authToken: 't' }
vi.stubGlobal('localStorage', { getItem: (k: string) => store[k] ?? null, setItem: (k: string, v: string) => { store[k] = v }, removeItem: (k: string) => { delete store[k] } })
const fetchMock = vi.fn(async (_url: string, init?: RequestInit) => new Response(JSON.stringify(init?.method === 'POST' ? { ok: true } : [{ id: 'a', n: 1 }]), { status: 200 }))
vi.stubGlobal('fetch', fetchMock)

const { apiRequest, clearSharedGets } = await import('./api')

describe('طلبات القراءة المشتركة', () => {
  beforeEach(() => { fetchMock.mockClear(); clearSharedGets() })

  it('نفس المسار سوه = طلب واحد بالشبكة، وكل واحد نسخته', async () => {
    const [a, b] = await Promise.all([apiRequest<{ id: string; n: number }[]>('/x'), apiRequest<{ id: string; n: number }[]>('/x')])
    expect(fetchMock).toHaveBeenCalledTimes(1)
    expect(a).toEqual(b)
    a[0].n = 99 // تعديل نسخة ما يأثر على الثانية
    expect(b[0].n).toBe(1)
  })

  it('مسارات مختلفة تمشي كلها', async () => {
    await Promise.all([apiRequest('/x'), apiRequest('/y')])
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })

  it('الحفظ يمسح الذاكرة: القراءة بعده جديدة', async () => {
    await apiRequest('/x')
    await apiRequest('/x', { method: 'POST', body: '{}' })
    await apiRequest('/x')
    expect(fetchMock).toHaveBeenCalledTimes(3)
  })

  it('الطلب الفاشل ما ينحفظ', async () => {
    fetchMock.mockImplementationOnce(async () => new Response('{}', { status: 500 }))
    await expect(apiRequest('/x')).rejects.toThrow()
    await apiRequest('/x')
    expect(fetchMock).toHaveBeenCalledTimes(2)
  })
})
