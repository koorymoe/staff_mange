import { apiRequest } from './api'

// ═══ المخزن بالرصيد (المرحلة ٧ — 12-11، INVENTORY ٢ بـv2) ═══
// الرصيد من الحركات فقط: استلام، صرف، إرجاع، نقل، تسوية بسبب. الحركة لا تُعدَّل ولا تُحذف.

export type StockLocation = { id: string; name: string; active: boolean; reason: string | null; products: number; createdAt: string }
export type StockBalance = {
  productId: string; name: string; model: string | null; unit: string | null
  minQty: number; total: number; below: boolean; byLocation: Record<string, number>
}
export type StockMoveKind = 'receive' | 'issue' | 'return' | 'transfer_out' | 'transfer_in' | 'adjust'
export type StockMove = {
  id: string; at: string; kind: StockMoveKind; qty: number; product: string; location: string
  target: string | null; booking: string | null; employee: string | null; ref: string | null
  transferId: string | null; unitCost: number | null; reason: string | null; by: string
}
export type StockPick = { id: string; name: string; model?: string | null; unit?: string | null }
export type StockMoveInput = {
  kind: 'receive' | 'issue' | 'return' | 'transfer' | 'adjust'
  productId: string; locationId: string; toLocationId?: string; qty: number
  target?: string; bookingId?: string; employeeId?: string; ref?: string; unitCost?: number | null; reason?: string
}

export const STOCK_KIND_LABELS: Record<StockMoveKind, string> = {
  receive: '📥 استلام',
  issue: '📤 صرف',
  return: '↩️ إرجاع',
  transfer_out: '🔀 نقل (خروج)',
  transfer_in: '🔀 نقل (دخول)',
  adjust: '⚖️ تسوية',
}
export const STOCK_TARGET_LABELS: Record<string, string> = {
  booking: 'حجز', project: 'مشروع', employee: 'موظف', other: 'جهة أخرى',
}

const post = (body: unknown) => ({ method: 'POST', body: JSON.stringify(body) })
const put = (body: unknown) => ({ method: 'PUT', body: JSON.stringify(body) })

export const stockApi = {
  locations: () => apiRequest<StockLocation[]>('/stock/locations'),
  balances: () => apiRequest<StockBalance[]>('/stock/balances'),
  moves: (productId = '', locationId = '') =>
    apiRequest<StockMove[]>(`/stock/moves?productId=${encodeURIComponent(productId)}&locationId=${encodeURIComponent(locationId)}`),
  products: () => apiRequest<StockPick[]>('/stock/products'),
  people: () => apiRequest<StockPick[]>('/stock/people'),
  move: (data: StockMoveInput) => apiRequest<{ id: string }>('/stock/moves', post(data)),
  createLocation: (name: string) => apiRequest<{ id: string }>('/stock/locations', post({ name })),
  renameLocation: (id: string, name: string) => apiRequest<{ ok: boolean }>(`/stock/locations/${id}`, put({ name })),
  setLocationActive: (id: string, active: boolean, reason: string) =>
    apiRequest<{ ok: boolean }>(`/stock/locations/${id}/active`, post({ active, reason })),
  setMinimum: (productId: string, minQty: number) => apiRequest<{ ok: boolean }>(`/stock/minimums/${productId}`, put({ minQty })),
}

export const fmtQty = (v: number) => (Number.isInteger(v) ? String(v) : v.toFixed(2).replace(/0+$/, '').replace(/\.$/, ''))
