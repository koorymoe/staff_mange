import { describe, expect, it } from 'vitest'
import type { Employee } from '../api'
import { isNavVisible, isPathAllowed, navItems, type NavContext, type NavItem } from './navTree'

const ctx = (e: Partial<Employee>, permissions: string[] = []): NavContext =>
  ({ employee: { id: 'e', name: 'x', role: 'SALES', ...e } as Employee, permissions, gpsServiceId: null })
const item = (x: Partial<NavItem>): NavItem => ({ to: '/credits', label: 'الآجل', icon: null, ...x })

describe('isNavVisible', () => {
  const credits = item({ capability: 'credits', roles: ['ADMIN', 'FINANCE', 'MONITOR'], unlockAnyPermission: ['finance'] })
  it('capability: جدول السيرفر يحسم إذا موجود', () => {
    expect(isNavVisible(credits, ctx({ can: { credits: true } }))).toBe(true)
    expect(isNavVisible(credits, ctx({ role: 'FINANCE', can: { credits: false } }))).toBe(false)
  })
  it('capability: بلا جدول يرجع للفحوصات القديمة', () => {
    expect(isNavVisible(credits, ctx({}, ['finance']))).toBe(true)
  })
  it('ownerOnly يمنع غير المالك حتى لو الجدول يگول إي', () => {
    const own = item({ capability: 'credits', ownerOnly: true })
    expect(isNavVisible(own, ctx({ can: { credits: true } }))).toBe(false)
  })
  it('hideForRoles قبل كلشي', () => {
    const hidden = item({ capability: 'credits', hideForRoles: ['SALES'] })
    expect(isNavVisible(hidden, ctx({ can: { credits: true } }))).toBe(false)
  })
})

describe('isPathAllowed: صفحات عرض السعر', () => {
  const pages = ['/quotations/new', '/quotations/x/edit', '/quotations/x/profile', '/quotations/project/new', '/quotations/project/x']
  it('ممنوعة بلا صلاحية عرض سعر، حتى لليدر أو صاحب المشاريع الموجّهة', () => {
    for (const p of pages) expect(isPathAllowed(p, ctx({ isLeader: true }, ['delegated_projects']))).toBe(false)
  })
  it('تنفتح بأي صلاحية عرض سعر، وللمدير', () => {
    for (const p of pages) {
      for (const perm of ['quotation_create', 'quotation_edit_own', 'quotation_manage_all', 'quotation_system'])
        expect(isPathAllowed(p, ctx({}, [perm]))).toBe(true)
      expect(isPathAllowed(p, ctx({ role: 'ADMIN' }))).toBe(true)
    }
  })
})

describe('عهدة الأدوات لكل الموظفين', () => {
  const ROLES = ['ADMIN', 'SALES', 'HR_COORDINATOR', 'TECHNICIAN', 'TECHNICAL', 'SERVICE_MANAGER', 'SERVICE_DEVELOPER', 'CAR_WASHER', 'MONITOR',
    'FINANCE', 'GPS_ADMIN', 'QUALITY_ENGINEER', 'PROCUREMENT_ADMIN', 'PROJECT_MANAGER', 'ENGINEER', 'DESIGNER', 'IT_SUPPORT', 'MEDIA'] as Employee['role'][]
  const shown = (c: NavContext) => {
    const walk = (items: NavItem[], granted: boolean): boolean => items.some((i) => isNavVisible(i, c, granted) && (i.children
      ? walk(i.children, granted || (!!i.unitPermission && c.permissions.includes(i.unitPermission)))
      : i.to === '/tool-custody'))
    return walk(navItems, false)
  }
  it('تطلع بالقائمة وينفتح رابطها لكل دور، بوحدة العدد وبلاها', () => {
    for (const role of ROLES) for (const perms of [[], ['unit_fleet']]) {
      expect(shown(ctx({ role }, perms)), `${role} ${perms}`).toBe(true)
      expect(isPathAllowed('/tool-custody', ctx({ role }, perms)), `${role} ${perms}`).toBe(true)
    }
  })
})
