import type { PermissionSection } from "./authorization.ts";

// --- شجرة الصلاحيات في محرر الدور: البحث وحالة القسم واختياره كله (بلا واجهة، لتُختبر) ---

export type SectionState = "all" | "some" | "none";

export function sectionState(section: PermissionSection, chosen: readonly string[]): SectionState {
  const held = section.permissions.filter((permission) => chosen.includes(permission.code)).length;
  return held === 0 ? "none" : held === section.permissions.length ? "all" : "some";
}

export function toggleSection(chosen: readonly string[], section: PermissionSection, on: boolean): string[] {
  const codes = section.permissions.map((permission) => permission.code);
  return on ? [...chosen, ...codes.filter((code) => !chosen.includes(code))] : chosen.filter((code) => !codes.includes(code));
}

// اسم القسم يُظهره كله؛ وإلا تبقى الصلاحيات التي يطابق اسمها العربي أو الإنكليزي أو رمزها.
export function searchSections(sections: readonly PermissionSection[], query: string): PermissionSection[] {
  const wanted = query.trim().toLowerCase();
  if (!wanted) return [...sections];
  const matches = (text: string) => text.toLowerCase().includes(wanted);
  return sections
    .map((section) => matches(section.label) ? section
      : { ...section, permissions: section.permissions.filter((p) => matches(p.code) || matches(p.name_ar) || matches(p.name_en)) })
    .filter((section) => section.permissions.length > 0);
}

// الأقسام فيها الصلاحيات الفعّالة فقط؛ ما يحمله الدور خارجها (كالمعطّلة) يُعرض وحده حتى لا يضيع.
export function outside(sections: readonly PermissionSection[], chosen: readonly string[]): string[] {
  const known = new Set(sections.flatMap((section) => section.permissions.map((permission) => permission.code)));
  return chosen.filter((code) => !known.has(code));
}