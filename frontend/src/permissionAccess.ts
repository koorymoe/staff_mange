import { apiRequest } from './api'

export type AccessPermission = {
  name: string
  label: string
  grantable: boolean
  lockReason?: string
}
export type AccessGroup = {
  key: string
  title: string
  bundle?: string
  perms: AccessPermission[]
}
export type AccessItem = {
  name: string
  source: 'TEMPLATE' | 'MANUAL' | 'EXCEPTION' | 'ORG'
  expiresAt?: string
  reason?: string
}
export type AccessState = {
  employee: {
    id: string
    name: string
    role: string
    secondaryRoles: string[]
    isLeader: boolean
  }
  perms: AccessItem[]
  missingFromTemplate: string[]
  version: number
}
export type RoleDrift = {
  employeeId: string
  name: string
  role: string
  status: 'MATCH' | 'DIFF' | 'NO_TEMPLATE'
  extra: string[]
  missing: string[]
  exceptions: string[]
  version: number
}
export type AccessAudit = {
  id: string
  action: 'ADD' | 'REMOVE' | 'EXPIRE' | 'UNPIN'
  permission: string
  actorName: string | null
  reason: string | null
  createdAt: string
}
export type AccessAgent = {
  agent: 'MATRIX' | 'IRIS' | 'QUALITY' | 'BOOKING'
  name: string
  editable: boolean
}
// (المرحلة الأولى — 12-10) مطابقة الصلاحيات بالمناصب والمنح المباشرة (بناء v2)
export type ShadowPerm = { name: string; label: string }
export type ShadowEmployee = {
  id: string
  name: string
  role: string
  positions: string[]
  current: number
  fromPosition: ShadowPerm[]
  fromGrant: ShadowPerm[]
  missing: ShadowPerm[]
  extra: ShadowPerm[]
}
export type ShadowReport = {
  generatedAt: string
  summary: {
    employees: number
    withMissing: number
    missing: number
    extra: number
    current: number
    coveredByPosition: number
    coveredByGrant: number
    withPosition: number
    grantsBaseline: number
    grantsMirror: number
    grantsManual: number
    grantsRevoked: number
  }
  employees: ShadowEmployee[]
}
// (المرحلة ١ج — 12-10) الأدوار وأدوار المناصب والمنح المباشرة (بناء v2)
export type RolePositionLink = {
  id: string
  roleId: string
  divisionId: string | null
  unitId: string | null
  position: 'DIRECTOR' | 'DEPUTY' | 'MEMBER' | null
  includeUnits: boolean
  label: string
  holders: string[]
}
export type AuthzRole = {
  id: string
  name: string
  description: string
  createdAt: string
  permissions: ShadowPerm[]
  positions: RolePositionLink[]
}
export type OrgOption = {
  divisionId: string
  division: string
  unitId: string | null
  unit: string | null
}
// (المرحلة ١د — 12-10) معاينة نطاق البيانات على طريقة v2 — قراءة فقط
export type ScopeReport = {
  generatedAt: string
  employees: number
  holdings: number
  narrowed: number
  legacy: number
  perms: { permission: string; label: string; holders: number; narrowed: number }[]
  rows: {
    employeeId: string
    name: string
    permission: string
    label: string
    units: string[]
    self: boolean
    source: 'grant' | 'position'
  }[]
}
export type AuthzGrant = {
  id: string
  employeeId: string
  employeeName: string
  permission: string
  label: string
  source: 'BASELINE' | 'MIRROR' | 'MANUAL'
  reason: string
  validUntil: string | null
  createdAt: string
  createdBy: string | null
  coveredByPosition: boolean
}
const post = (body: unknown) => ({
  method: 'POST',
  body: JSON.stringify(body),
})
const employeePath = (id: string) =>
  `/employees/${encodeURIComponent(id)}/access`
export const accessApi = {
  catalog: () => apiRequest<AccessGroup[]>('/permissions/catalog'),
  get: (id: string) => apiRequest<AccessState>(employeePath(id)),
  save: (
    id: string,
    body: { add: string[]; remove: string[]; reason: string; version: number },
  ) =>
    apiRequest<AccessState>(employeePath(id), {
      method: 'PUT',
      body: JSON.stringify(body),
    }),
  drift: () => apiRequest<RoleDrift[]>('/permissions/role-drift'),
  align: (id: string, body: { reason: string; version: number }) =>
    apiRequest<RoleDrift>(
      `/permissions/role-drift/${encodeURIComponent(id)}/align`,
      { method: 'POST', body: JSON.stringify(body) },
    ),
  exception: (body: {
    employeeId: string
    permission: string
    reason: string
    expiresAt?: string
    version: number
  }) =>
    apiRequest('/permissions/exceptions', {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  removeException: (employeeId: string, permission: string, version: number) =>
    apiRequest(
      `/permissions/exceptions?${new URLSearchParams({ employeeId, permission, version: String(version) })}`,
      { method: 'DELETE' },
    ),
  audit: (employeeId: string) =>
    apiRequest<AccessAudit[]>(
      `/permissions/audit-log?${new URLSearchParams({ employeeId })}`,
    ),
  agents: () => apiRequest<AccessAgent[]>('/ai/agents'),
  roles: () =>
    apiRequest<{ roles: AuthzRole[]; org: OrgOption[] }>(
      '/permissions/v2/roles',
    ),
  saveRole: (
    id: string,
    body: { name: string; description: string; permissions: string[] },
  ) =>
    apiRequest<{ id: string }>(
      id
        ? `/permissions/v2/roles/${encodeURIComponent(id)}`
        : '/permissions/v2/roles',
      { method: id ? 'PUT' : 'POST', body: JSON.stringify(body) },
    ),
  retireRole: (id: string) =>
    apiRequest(`/permissions/v2/roles/${encodeURIComponent(id)}/retire`, post({})),
  attachRole: (
    id: string,
    body: {
      divisionId: string
      unitId: string
      position: string
      includeUnits: boolean
    },
  ) =>
    apiRequest(
      `/permissions/v2/roles/${encodeURIComponent(id)}/positions`,
      post(body),
    ),
  detachRole: (linkId: string, reason: string) =>
    apiRequest(
      `/permissions/v2/role-positions/${encodeURIComponent(linkId)}/end`,
      post({ reason }),
    ),
  grants: () => apiRequest<AuthzGrant[]>('/permissions/v2/grants'),
  grant: (body: {
    employeeId: string
    permission: string
    reason: string
    validUntil: string | null
  }) => apiRequest<{ id: string }>('/permissions/v2/grants', post(body)),
  adoptCovered: (reason: string) =>
    apiRequest<{ adopted: number }>(
      '/permissions/v2/grants/adopt-covered',
      post({ reason }),
    ),
  revokeGrant: (id: string, reason: string) =>
    apiRequest(
      `/permissions/v2/grants/${encodeURIComponent(id)}/revoke`,
      post({ reason }),
    ),
  scopeReport: () => apiRequest<ScopeReport>('/permissions/v2/scope-report'),
  positionsShadow: () =>
    apiRequest<ShadowReport>('/permissions/positions-shadow'),
  positionsShadowReconcile: () =>
    apiRequest<{ added: number; revoked: number }>(
      '/permissions/positions-shadow/reconcile',
      { method: 'POST' },
    ),
  renameAgent: (agent: string, name: string) =>
    apiRequest(`/ai/agents/${encodeURIComponent(agent)}`, {
      method: 'PUT',
      body: JSON.stringify({ name }),
    }),
}
