// الأنواع كما يرجعها السيرفر (server/internal/apps/*/model.go)

export interface Account {
  id: string
  kind: 'staff' | 'customer' | 'agent' | 'partner'
  username: string
  displayName: string
  phone: string | null
  email: string | null
  isOwner: boolean
  active: boolean
  deactivatedAt: string | null
  deactivationReason: string | null
  lastLoginAt: string | null
  createdAt: string
}

export interface Capability { action: string; label: string; scopes: string[] }
export interface MenuItem { key: string; label: string; icon: string; path: string; order: number }

export interface Profile {
  accountId: string
  username: string
  displayName: string
  fullName: string
  gender: 'male' | 'female' | null
  birthDate: string | null
  emergencyName: string | null
  emergencyPhone: string | null
  governorateCode: string | null
  districtCode: string | null
  subdistrictCode: string | null
  localityId: string | null
  addressText: string | null
  bio: string | null
  theme: 'light' | 'dark' | 'system'
  updatedAt: string
}

export interface Version {
  id: string
  name: string
  status: 'draft' | 'active' | 'archived' | 'discarded'
  effectiveFrom: string | null
  effectiveTo: string | null
  clonedFrom: string | null
  createdAt: string
}
export interface Holder { assignmentId: string; accountId: string; displayName: string; type: 'regular' | 'acting' }
export interface Position {
  id: string
  unitId: string
  kindCode: string
  kindName: string
  isLeadership: boolean
  code: string
  nameAr: string
  authorityRank: number
  allowsMultiple: boolean
  reportsTo: string | null
  active: boolean
  holders: Holder[]
}
export interface Unit {
  id: string
  versionId: string
  parentId: string | null
  typeCode: string
  typeName: string
  code: string
  nameAr: string
  active: boolean
  positions: Position[]
  children: Unit[]
}
export interface Assignment {
  id: string
  accountId: string
  displayName: string
  positionId: string
  positionName: string
  unitName: string
  type: 'regular' | 'acting'
  startDate: string
  endDate: string | null
  active: boolean
  cancelReason: string | null
}
export interface Kind { code: string; nameAr: string; isLeadership: boolean; active: boolean }

// نافذة وقت الدور (توقيت بغداد): to قبل from = تعبر نص الليل. days: 0=الأحد … 6=السبت، فاضي = كل الأيام.
export interface RoleWindow { from: string; to: string; days: number[] }
export interface Role { id: string; code: string; nameAr: string; description: string | null; active: boolean; actions: string[]; window: RoleWindow | null }
export interface GrantableAction { code: string; label: string; globalOnly: boolean }
export interface PositionRole {
  id: string
  positionId: string | null
  positionName: string | null
  kindCode: string | null
  kindName: string | null
  roleId: string
  roleName: string
  scope: 'unit' | 'subtree' | 'self'
}
export interface DirectGrant {
  id: string
  accountId: string
  displayName: string
  roleId: string
  roleName: string
  scope: 'global' | 'unit' | 'subtree' | 'self'
  unitId: string | null
  unitName: string | null
  startDate: string
  endDate: string | null
  reason: string
}
export interface Division { code: string; level: number; parentCode: string | null; nameAr: string; nameEn: string }
export interface Locality { id: string; divisionCode: string; nameAr: string; active: boolean; reason?: string | null }

export const SCOPE_LABEL: Record<string, string> = {
  global: 'الشركة كلها',
  unit: 'وحدته',
  subtree: 'وحدته وما تحتها',
  self: 'شغله هو',
}
