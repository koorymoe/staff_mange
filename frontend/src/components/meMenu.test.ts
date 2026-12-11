import { describe, expect, it } from 'vitest'
import { ME_MENU_PERMS, meMenuGrant } from './meMenu'

describe('بنود «أنا» بالصلاحية (دازاي 12-11)', () => {
  it('الممنوح يظهر وغير الممنوح يُخفى', () => {
    expect(meMenuGrant('/attendance', 'TECHNICIAN', ['me_attendance'])).toBe(true)
    expect(meMenuGrant('/attendance', 'TECHNICIAN', [])).toBe(false)
  })
  it('المالك والبنود الأخرى: القاعدة القديمة تحسم', () => {
    expect(meMenuGrant('/attendance', 'OWNER', [])).toBeNull()
    expect(meMenuGrant('/bookings', 'TECHNICIAN', [])).toBeNull()
  })
  it('عشرون بنداً بلا تكرار للصلاحية', () => {
    const perms = Object.values(ME_MENU_PERMS)
    expect(perms).toHaveLength(20)
    expect(new Set(perms).size).toBe(20)
  })
})
