// --- ما يظهر داخل صفحات المخزن حسب صلاحية المستخدم؛ الخادم يرفض ما لا يحق له على كل حال ---

export type InventoryAccess = { id: number; permissions: ReadonlySet<string> | null; superuser: boolean };

const holds = (access: InventoryAccess, code: string) => access.superuser || (access.permissions?.has(code) ?? false);

/** يملك واحداً على الأقل من هذه الرموز (المدير العام يملكها كلها). */
export const can = (access: InventoryAccess, ...codes: string[]) => codes.some((code) => holds(access, code));

/** الأسعار (متوسط الكلفة) لمن يملك أي صلاحية مخزن فقط. */
export function canSeeCost(access: InventoryAccess) {
  return access.superuser || [...(access.permissions ?? [])].some((code) => code.startsWith("inventory."));
}

export function canAddItem(access: InventoryAccess) {
  return holds(access, "inventory.manage_catalogue");
}

/** تعديل المسودة وحذفها لكاتبها وحده، ما دامت مسودة لم تصدر من مكان آخر (أمر شراء مثلاً). */
export function canEditDraft(document: { state: string; source: string; created_by: number }, access: InventoryAccess) {
  return document.state === "DRAFT" && !document.source && document.created_by === access.id && holds(access, "inventory.create_document");
}
