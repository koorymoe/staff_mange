import { api } from "./api.ts";
import { authorizationApi, type Permission, type Role, type ScopeType } from "./authorization.ts";

// --- ملف الشخص: ما يملكه ومن أين (قراءة فقط؛ يطابق حكم المحرك) ---

export type Source = {
  via: "role" | "position";
  role: string;
  scope: { type: ScopeType; anchor: string | null };
  from_unit: string | null;
  conditions: number;
  active: boolean;
  inactive_reason: string | null;
};
export type HeldPermission = { code: string; name_ar: string; name_en: string; sources: Source[] };
export type PersonAccess = {
  user: { id: number; username: string; name: string; is_active: boolean; is_superuser: boolean; has_profile: boolean };
  memberships: { id: number; unit: { id: number; name: string }; type: string; start_date: string; end_date: string | null; current: boolean }[];
  positions: { id: number; position: { id: number; name: string }; unit: { id: number; name: string }; type: "REGULAR" | "ACTING";
    start_date: string; end_date: string | null; current: boolean }[];
  direct_roles: { id: number; role: { id: number; code: string; name: string }; scope: { type: ScopeType; anchor: string | null };
    valid_from: string; valid_until: string | null; is_active: boolean; current: boolean }[];
  permissions: HeldPermission[];
  current_memberships: number;
};
export type Holders = {
  permission: { code: string; name_ar: string; name_en: string; is_active: boolean };
  roles: { id: number; code: string; name: string }[];
  holders: { user: { id: number; name: string }; via: "role" | "position"; role: string; scope: { type: ScopeType; anchor: string | null };
    position?: string }[];
  superusers: { id: number; username: string }[];
};

const BASE = "/api/authorization";

export const accessApi = {
  person: (userId: number) => api.get<PersonAccess>(`${BASE}/people/${userId}/access`),
  holders: (code: string) => api.get<Holders>(`${BASE}/holders`, { code }),
};

// --- باقات جاهزة: دور واضح الغرض بصلاحياته ونطاقه المقترح. تُطبَّق بالواجهات المدقّقة القائمة (إنشاء دور، منح، تكليف). ---

export type BundleKey = "requester" | "unitApprover" | "followUp" | "canceller" | "hrLeaves" | "sensitive" | "leaveTypes" | "ruleDrafter"
  | "ruleApprover";
export type Bundle = { key: BundleKey; role: string; codes: string[]; scope: ScopeType; scopes: ScopeType[]; group: "everyone" | "approval" | "hr" | "admin" };

export const BUNDLES: readonly Bundle[] = [
  // workflow.act بنطاق ذاتي: يقدّم طلبه هو (مهمة البداية المسندة إليه) ويسحبه؛ لا يغطي مهام غيره.
  { key: "requester", role: "bundle-requester", codes: ["workflow.start", "workflow.act", "workflow.view"], scope: "SELF", scopes: ["SELF"], group: "everyone" },
  { key: "unitApprover", role: "bundle-unit-approver", codes: ["workflow.act", "workflow.view"], scope: "UNIT", scopes: ["UNIT", "SUBTREE"],
    group: "approval" },
  { key: "followUp", role: "bundle-follow-up", codes: ["workflow.reassign_task", "workflow.view"], scope: "SUBTREE",
    scopes: ["UNIT", "SUBTREE", "ORGANISATION"], group: "approval" },
  { key: "canceller", role: "bundle-canceller", codes: ["workflow.cancel_instance"], scope: "ORGANISATION", scopes: ["SUBTREE", "ORGANISATION"],
    group: "approval" },
  { key: "hrLeaves", role: "bundle-hr-leaves", codes: ["leaves.view_request", "leaves.manage_balances", "leaves.view_reports"], scope: "SUBTREE",
    scopes: ["UNIT", "SUBTREE", "ORGANISATION", "GLOBAL"], group: "hr" },
  { key: "sensitive", role: "bundle-leave-sensitive", codes: ["leaves.view_sensitive"], scope: "UNIT", scopes: ["UNIT", "SUBTREE", "ORGANISATION"],
    group: "hr" },
  { key: "leaveTypes", role: "bundle-leave-types", codes: ["leaves.manage_leavetype"], scope: "GLOBAL", scopes: ["GLOBAL"], group: "admin" },
  { key: "ruleDrafter", role: "bundle-rule-drafter", codes: ["leaves.manage_rules"], scope: "GLOBAL", scopes: ["GLOBAL"], group: "admin" },
  { key: "ruleApprover", role: "bundle-rule-approver", codes: ["leaves.approve_rules"], scope: "GLOBAL", scopes: ["GLOBAL"], group: "admin" },
];

// ما ينقص لتطبيق الباقة: رموز غير موجودة في الفهرس (لا تُمنح)، ورموز ينقص الدور منحها.
export function bundlePlan(bundle: Bundle, roles: readonly Role[], permissions: readonly Permission[]) {
  const known = new Set(permissions.filter((row) => row.is_active).map((row) => row.code));
  const role = roles.find((row) => row.code === bundle.role) ?? null;
  const missingCodes = bundle.codes.filter((code) => !known.has(code));
  const toGrant = bundle.codes.filter((code) => known.has(code) && !(role?.permissions ?? []).includes(code));
  return { role, missingCodes, toGrant, ready: missingCodes.length === 0 };
}

// قسم الباقة: أول جزء من رموز صلاحياتها، مثل leaves.
export function bundleSection(bundle: Bundle) {
  return bundle.codes[0].split(".")[0];
}

export type BundleLabels = { name_ar: string; name_en: string; description: string };

// يطبّق الباقة: يُنشئ دورها إن لم يوجد، ويمنحه ما ينقصه، ثم يكلّف الشخص به في النطاق المختار. كل خطوة بخدمة مدقّقة.
export async function applyBundle(input: {
  bundle: Bundle; labels: BundleLabels; roles: readonly Role[]; permissions: readonly Permission[]; user: number; scopeType: ScopeType;
  organisation: number | null; unit: number | null; validUntil: string;
}) {
  const plan = bundlePlan(input.bundle, input.roles, input.permissions);
  if (!plan.ready) return { ok: false as const, missing: plan.missingCodes };
  let role = plan.role;
  if (role === null) {
    const created = await authorizationApi.createRole({ code: input.bundle.role, ...input.labels });
    if (!created.ok) return { ok: false as const, error: created.error };
    role = created.data;
  }
  if (!role.is_active) {
    const activated = await authorizationApi.setRoleActive(role.id, true);
    if (!activated.ok) return { ok: false as const, error: activated.error };
  }
  // نموذج جاهز تحت قسم صلاحياته (leaves أو workflow) في قائمة «اختر الدور».
  const section = bundleSection(input.bundle);
  if (!role.is_template || role.section !== section) {
    const tagged = await authorizationApi.setTemplate(role.id, true, section);
    if (!tagged.ok) return { ok: false as const, error: tagged.error };
  }
  const byCode = new Map(input.permissions.map((row) => [row.code, row.id]));
  for (const code of plan.role === null ? input.bundle.codes : plan.toGrant) {
    const granted = await authorizationApi.grant(role.id, byCode.get(code)!);
    if (!granted.ok) return { ok: false as const, error: granted.error };
  }
  const assigned = await authorizationApi.assign({
    role: role.id, user: input.user, scope_type: input.scopeType,
    organisation: input.scopeType === "ORGANISATION" ? input.organisation : null,
    organisation_unit: input.scopeType === "UNIT" || input.scopeType === "SUBTREE" ? input.unit : null,
    valid_until: input.validUntil || null,
  });
  if (!assigned.ok) return { ok: false as const, error: assigned.error };
  return { ok: true as const, assignment: assigned.data };
}

// --- عرض ---

// تجميع الصلاحيات حسب التطبيق (البادئة قبل النقطة)، مرتبة.
export function groupByApp(rows: readonly HeldPermission[]): [string, HeldPermission[]][] {
  const groups = new Map<string, HeldPermission[]>();
  for (const row of rows) {
    const app = row.code.split(".", 1)[0];
    groups.set(app, [...(groups.get(app) ?? []), row]);
  }
  return [...groups.entries()].sort(([a], [b]) => a.localeCompare(b));
}

export function filterPermissions(rows: readonly HeldPermission[], query: string): HeldPermission[] {
  const text = query.trim().toLowerCase();
  if (!text) return [...rows];
  return rows.filter((row) => [row.code, row.name_ar, row.name_en].some((value) => value.toLowerCase().includes(text)));
}

// هل يملك الشخص كل رموز الباقة الآن (بأي مصدر ونطاق)؟
export function hasBundle(bundle: Bundle, held: readonly HeldPermission[]): boolean {
  const codes = new Set(held.filter((row) => row.sources.some((source) => source.active)).map((row) => row.code));
  return bundle.codes.every((code) => codes.has(code));
}
