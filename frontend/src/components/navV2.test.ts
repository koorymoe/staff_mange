import { describe, expect, it } from 'vitest'
import type { Employee } from '../api'
import { isNavVisible, navItems, orgUnitLabel, type DisplayNavItem, type NavContext, type NavItem } from './navTree'
import { organizeV2Navigation, V2_MAP, v2GroupForPath } from './navV2'

// (المرحلة ٣ — 12-10) قائمة v2 ترتيب فقط: كل بند ظاهر يبقى ظاهراً، ولا يظهر بند جديد.
const ctx = (e: Partial<Employee>, permissions: string[] = []): NavContext =>
  ({ employee: { id: 'e', name: 'x', role: 'SALES', ...e } as Employee, permissions, gpsServiceId: null })

const visible = (c: NavContext): DisplayNavItem[] => {
  const walk = (items: NavItem[], granted: boolean): DisplayNavItem[] => items.flatMap((i): DisplayNavItem[] => {
    if (!isNavVisible(i, c, granted)) return []
    if (!i.children) return [{ ...i, children: undefined, granted }]
    const kids = walk(i.children, granted || (!!i.unitPermission && c.permissions.includes(i.unitPermission)))
    return kids.length ? [{ ...i, children: kids, granted }] : []
  })
  return walk(navItems, false)
}
const leaves = (items: DisplayNavItem[]): string[] =>
  items.flatMap((i) => (i.divider ? [] : i.children ? leaves(i.children) : [i.to]))

const ROLES = ['ADMIN', 'SALES', 'HR_COORDINATOR', 'TECHNICIAN', 'TECHNICAL', 'SERVICE_MANAGER', 'CAR_WASHER', 'MONITOR',
  'FINANCE', 'GPS_ADMIN', 'QUALITY_ENGINEER', 'PROCUREMENT_ADMIN', 'PROJECT_MANAGER', 'ENGINEER', 'DESIGNER', 'IT_SUPPORT', 'MEDIA'] as Employee['role'][]

describe('قائمة v2', () => {
  it('نفس البنود الظاهرة لكل دور — لا يختفي بند ولا يظهر بند جديد', () => {
    for (const role of ROLES) for (const perms of [[], ['finance', 'monitoring', 'unit_fleet']]) {
      const c = ctx({ role }, perms)
      // (دازاي 12-11) خطط الوحدات تنطوي داخل «📋 الخطط» لمن يرى /org/plans
      const raw = leaves(visible(c))
      const before = new Set(raw.includes('/org/plans') ? raw.filter((p) => !(p.startsWith('/org/desk/') && p.includes('unit='))) : raw)
      const after = leaves(organizeV2Navigation(visible(c), c, orgUnitLabel))
      expect(new Set(after), `${role} ${perms}`).toEqual(before)
      expect(after.length, `${role}: بند مكرر`).toBe(new Set(after).size)
    }
  })
  it('كل مسار بالخريطة موجود بالقائمة الأصلية', () => {
    const all = new Set<string>()
    const walk = (items: NavItem[]) => items.forEach((i) => { all.add(i.to); if (i.children) walk(i.children) })
    walk(navItems)
    for (const p of Object.keys(V2_MAP)) expect(all.has(p), p).toBe(true)
  })
  it('المدير يشوف الأقسام بترتيبها الثابت، بلا قسم «أخرى»', () => {
    const c = ctx({ role: 'ADMIN', actualRole: 'OWNER' } as Partial<Employee>)
    const out = organizeV2Navigation(visible(c), c, orgUnitLabel)
    const groups = out.filter((i) => i.children).map((i) => i.to)
    expect(groups).not.toContain('/v2-nav/other')
    expect(groups.indexOf('/v2-nav/bookings')).toBeLessThan(groups.indexOf('/v2-nav/system'))
  })
  it('المالك: خيار واحد «الخطط» وقسم «مكتب الإدارة»', () => {
    const c = ctx({ role: 'ADMIN', actualRole: 'OWNER' } as Partial<Employee>)
    const out = organizeV2Navigation(visible(c), c, orgUnitLabel)
    const desk = out.find((i) => i.to === '/v2-nav/inbox')
    expect(desk?.label).toContain('مكتب الإدارة')
    const kids = (desk?.children ?? []).map((i) => i.label)
    expect(kids.filter((l) => l.includes('📋'))).toEqual(['📋 الخطط'])
  })
  it('(دازاي 12-13) الوحدات الـ١٥ بترتيب القائمة السابقة، وكل شاشة داخل وحدتها', () => {
    const c = ctx({ role: 'ADMIN', actualRole: 'OWNER' } as Partial<Employee>)
    const out = organizeV2Navigation(visible(c), c, orgUnitLabel)
    const labels = out.filter((i) => i.children).map((i) => i.label)
    expect(labels).toEqual(['أنا', 'مكتب الإدارة', 'مراقبة الوحدات', 'الحسابات', 'الرقابة', 'التدقيق', 'العُدد والمركبات',
      'إدارة الكوادر', 'الحجوزات والتنسيق', 'التقنيين والخدمات', 'التدريب', 'إدارة المشاريع', 'التصميم',
      'متابعة الجودة والشكاوي', 'المشتريات والمخزن', 'الإعلام والعلاقات العامة', 'التقنية IT', 'النظام والصلاحيات'])
    const kids = (label: string) => leaves(out.filter((i) => i.label === label))
    expect(kids('التصميم')).toContain('/design-sets')
    expect(kids('متابعة الجودة والشكاوي')).toContain('/quality-desk')
    expect(kids('المشتريات والمخزن')).toContain('/stock')
    expect(kids('التقنية IT')).toContain('/it-assets')
    expect(kids('التدريب')).toContain('/training-center')
    expect(kids('التدقيق')).toContain('/audit-issues')
  })
  it('من لا يرى «الخطط»: خطة الوحدة أول بند داخل وحدتها', () => {
    const c = ctx({ role: 'SALES' })
    const items: DisplayNavItem[] = [
      { to: '/org/desk/eng?tab=units&unit=eng.design', label: 'x', icon: null, granted: false },
      { to: '/design-sets', label: 'y', icon: null, granted: false },
    ]
    const out = organizeV2Navigation(items, c, orgUnitLabel)
    const design = out.find((i) => i.to === '/v2-nav/design')
    expect(design?.children?.map((i) => i.label)).toEqual(['📋 خطة الوحدة', '🏗️ مجموعة التصاميم'])
  })
  it('القسم الي بيه الصفحة الحالية', () => {
    expect(v2GroupForPath('/bookings/123')).toBe('/v2-nav/bookings')
    expect(v2GroupForPath('/audit-log')).toBe('/v2-nav/system')
    expect(v2GroupForPath('/design-gallery')).toBe('/v2-nav/design')
  })
})
