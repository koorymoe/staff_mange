import { describe, expect, it } from 'vitest'
import { amBookingLeader, canListInternalBookings, invoiceLinkFor } from './bookingPaperwork'

// (12-04 بلاغ #69) ليدر الحجز يسوي ورقه، والحجز الداخلي فاتورته «شغل داخل الشركة»
describe('bookingPaperwork', () => {
  it('ليدر هذا الحجز بس', () => {
    expect(amBookingLeader({ leaderId: 'tech' }, 'tech')).toBe(true)
    expect(amBookingLeader({ leaderId: 'other' }, 'tech')).toBe(false)
    expect(amBookingLeader({ leaderId: null }, 'tech')).toBe(false)
    expect(amBookingLeader(undefined, 'tech')).toBe(false)
    expect(amBookingLeader({ leaderId: 'tech' }, undefined)).toBe(false)
  })
  it('رابط الفاتورة حسب نوع الحجز', () => {
    expect(invoiceLinkFor({ id: 'b1', bookingType: 'INTERNAL' })).toBe('/leader-invoices/new?internal=1&bookingId=b1')
    expect(invoiceLinkFor({ id: 'b2', bookingType: 'REGULAR' })).toBe('/leader-invoices/new?mode=booking&bookingId=b2')
  })
  it('قائمة الداخلي بنفس قاعدة الخادم — الفني لا (٤٠٣ = مخالفة)', () => {
    expect(canListInternalBookings('TECHNICIAN', [])).toBe(false)
    expect(canListInternalBookings('TECHNICIAN', ['invoice_internal'])).toBe(true)
    expect(canListInternalBookings('HR_COORDINATOR', [])).toBe(true)
    expect(canListInternalBookings('OWNER', [])).toBe(true)
  })
})
