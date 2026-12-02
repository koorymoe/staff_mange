import {
  ArrowDownToLine,
  ArrowLeftRight,
  ArrowUpFromLine,
  Barcode,
  Bell,
  Boxes,
  Building,
  CalendarDays,
  ClipboardCheck,
  Clock,
  FileText,
  MapPin,
  House,
  LayoutDashboard,
  LayoutGrid,
  ListChecks,
  Lock,
  Package,
  Printer,
  Ruler,
  Settings2,
  ShieldCheck,
  ShoppingCart,
  Tags,
  Trash2,
  Truck,
  Undo2,
  UserRound,
  Warehouse,
  ChartPie,
  type LucideIcon,
} from "lucide-react";

// --- أقسام «المخزن والمشتريات»: عناصر القائمة المنسدلة في الشريط الجانبي، وعنوان كل صفحة وأيقونتها، من مصدر واحد ---

export const INVENTORY_PATH = "/inventory";

type Label = { ar: string; en: string };
export type InventoryPage = { href: string; icon: LucideIcon; label: Label; description: Label };
export type InventoryGroup = { key: string; icon: LucideIcon; label: Label; pages: InventoryPage[] };

const p = (path: string, icon: LucideIcon, ar: string, en: string, descAr: string, descEn: string): InventoryPage => ({
  href: path ? `${INVENTORY_PATH}/${path}` : INVENTORY_PATH,
  icon,
  label: { ar, en },
  description: { ar: descAr, en: descEn },
});

export const INVENTORY_GROUPS: InventoryGroup[] = [
  {
    key: "dashboard", icon: LayoutDashboard, label: { ar: "اللوحة", en: "Dashboard" },
    pages: [p("", LayoutDashboard, "لوحة المخزن", "Inventory dashboard", "نظرة سريعة على المخزن، وأهم ما يحتاج إلى متابعتك اليوم.", "The store at a glance, and what needs your attention today.")],
  },
  {
    key: "catalogue", icon: Package, label: { ar: "الكتالوج", en: "Catalogue" },
    pages: [
      p("items", Package, "المواد", "Items", "كل المواد وأرصدتها.", "Every item and its balance."),
      p("categories", LayoutGrid, "الفئات", "Categories", "الفئات العشرون ونوع كل فئة وطريقة تتبعها.", "The categories, their kind and how they are tracked."),
    ],
  },
  {
    key: "movements", icon: ArrowLeftRight, label: { ar: "الحركة المخزنية", en: "Stock movements" },
    pages: [
      p("documents/receipt", ArrowDownToLine, "سند إدخال", "Receipt", "مواد واردة إلى المخزن، مع الفاتورة والمبلغ.", "Goods coming into the store, with invoice and amount."),
      p("documents/issue", ArrowUpFromLine, "سند إخراج", "Issue", "صرف مواد لموظف، فتدخل في ذمته.", "Issue goods to an employee's custody."),
      p("documents/custody-transfer", ArrowLeftRight, "تحويل ذمة", "Custody transfer", "نقل مواد من ذمة موظف إلى موظف آخر.", "Move goods from one employee's custody to another."),
      p("documents/return", Undo2, "إعادة للمخزن", "Return", "إرجاع الذمة: السليم يعود إلى الرصيد، والتالف يبقى ملكًا للكلية.", "Return custody: sound goods back to stock, damaged kept apart."),
      p("documents/stock-transfer", Truck, "تحويل بين المخازن", "Stock transfer", "نقل مواد من مخزن إلى آخر.", "Move goods between stores."),
      p("documents/write-off", Trash2, "شطب", "Write-off", "إخراج التالف أو المنتهي رسميًا بمستند.", "Formally remove damaged or expired goods."),
      p("documents", FileText, "سجل المستندات", "Documents", "كل المستندات، واعتمادها، وإلغاؤها بمستند عكسي.", "All documents, their approval and reversal."),
    ],
  },
  {
    key: "procurement", icon: ShoppingCart, label: { ar: "المشتريات", en: "Procurement" },
    pages: [
      p("procurement/requests", ListChecks, "طلبات الشراء", "Purchase requests", "يطلب الموظف ما لا يجده في المخزن، ويُحوَّل الطلب الموافق عليه إلى أمر شراء.", "Ask for what the store lacks; approved requests become orders."),
      p("procurement/orders", ShoppingCart, "أوامر الشراء", "Purchase orders", "أمر شراء، وتجهيز جزئي أو كامل ينشئ سند إدخال تلقائيًا.", "Orders, and receipts that create stock entries."),
      p("suppliers", Building, "الجهات المورِّدة", "Suppliers", "الشركات والمتبرعون والجهات الحكومية.", "Companies, donors and government bodies."),
    ],
  },
  {
    key: "control", icon: ShieldCheck, label: { ar: "الرقابة", en: "Control" },
    pages: [
      p("counts", ClipboardCheck, "الجرد", "Stocktake", "صورة من الرصيد، وعد فعلي، وتسوية معتمدة للفرق.", "Snapshot, physical count and approved adjustment."),
      p("periods", Lock, "إغلاق الفترات", "Period close", "بعد الإغلاق لا يُسجَّل أي مستند بتاريخ سابق.", "No document may be dated before a closed period."),
    ],
  },
  {
    key: "reports", icon: ChartPie, label: { ar: "التقارير", en: "Reports" },
    pages: [
      p("reports/assets", House, "مجموع الممتلكات", "Total assets", "المخزن + غير الاستهلاكي بذمة الموظفين + التالف.", "Stock, non-consumables in custody, and damaged."),
      p("reports/custody", UserRound, "ذمة الموظف", "Employee custody", "ما في ذمة كل موظف وسجل حركاتها.", "What each employee holds and its history."),
      p("reports/journal", Printer, "سجل الأرشيف الورقي", "Paper archive log", "سجل حركات الفترة للطباعة والتوقيع والحفظ، مع بصمة تكشف أي تغيير.", "A printable, signed movements log with a fingerprint."),
      p("reports/daily", CalendarDays, "السجل اليومي", "Daily log", "الحركات حسب اليوم.", "Movements by day."),
      p("reports/reorder", Bell, "تنبيهات النفاد", "Reorder alerts", "مواد بلغت حد إعادة الطلب، مع الكمية المقترحة.", "Items at their reorder level, with a suggested quantity."),
      p("reports/expiry", Clock, "قرب الانتهاء", "Expiring soon", "دفعات تنتهي قريبًا أو انتهت.", "Lots expiring soon or expired."),
      p("reports/locations", MapPin, "رصيد المواقع", "Stock by location", "كمية كل مادة في كل رف أو غرفة من المخزن.", "Each item's quantity on each shelf or room."),
      p("reports/serials", Barcode, "القطع بالأرقام", "Serial numbers", "مكان كل قطعة برقمها التسلسلي، وتاريخها.", "Where each serialised piece is, and its history."),
    ],
  },
  {
    key: "settings", icon: Settings2, label: { ar: "الإعدادات", en: "Settings" },
    pages: [
      p("settings/warehouses", Warehouse, "المخازن والمواقع", "Stores and locations", "المخازن، وأمناؤها، والغرف والرفوف.", "Stores, their keepers, rooms and shelves."),
      p("settings/receipt-methods", Tags, "طرق الإدخال", "Receipt methods", "شراء، وهبة... وشروط كل طريقة.", "Purchase, donation… and each one's rules."),
      p("settings/units", Ruler, "وحدات القياس", "Units", "قطعة، وكغم، ولتر...", "Piece, kg, litre…"),
      p("settings/barcodes", Boxes, "طباعة الباركود", "Barcode labels", "ملصقات للطابعة الحرارية.", "Labels for the thermal printer."),
    ],
  },
];

const ALL_PAGES = INVENTORY_GROUPS.flatMap((group) => group.pages);

/** الصفحة التي ينتمي إليها المسار: المطابقة نفسها أو أقرب أصل (/inventory/items/7 → المواد). */
export function inventoryPageFromPath(pathname: string): InventoryPage | null {
  if (pathname !== INVENTORY_PATH && !pathname.startsWith(`${INVENTORY_PATH}/`)) return null;
  return (
    [...ALL_PAGES]
      .sort((a, b) => b.href.length - a.href.length)
      .find((page) => (page.href === INVENTORY_PATH ? pathname === INVENTORY_PATH : pathname === page.href || pathname.startsWith(`${page.href}/`))) ??
    ALL_PAGES[0]
  );
}

export function inventoryGroupFromPath(pathname: string): InventoryGroup | null {
  const page = inventoryPageFromPath(pathname);
  return page ? INVENTORY_GROUPS.find((group) => group.pages.includes(page)) ?? null : null;
}

// --- من يرى أي صفحة: يكفي رمز واحد من رموزها؛ اللوحة لكل من دخل المخزن. المدير العام يرى الكل ---

const VIEW = "inventory.view_stock";
const CATALOGUE = "inventory.manage_catalogue";
const CREATE = "inventory.create_document";
const ORDERS = ["procurement.view_order", "procurement.approve_order", "procurement.receive_order", "procurement.cancel_order"];

export const INVENTORY_NEEDS: Record<string, string[]> = {
  items: [VIEW, CATALOGUE],
  categories: [CATALOGUE],
  "documents/receipt": [CREATE],
  "documents/issue": [CREATE],
  "documents/custody-transfer": [CREATE],
  "documents/return": [CREATE],
  "documents/stock-transfer": [CREATE],
  "documents/write-off": [CREATE],
  documents: [VIEW, CREATE, "inventory.approve_document", "inventory.cancel_document"],
  "procurement/requests": ["procurement.request_purchase", "procurement.review_request"],
  "procurement/orders": ORDERS,
  suppliers: [...ORDERS, CATALOGUE],
  counts: ["inventory.count_stock"],
  periods: ["inventory.close_period", "inventory.reopen_period"],
  "reports/assets": [VIEW],
  "reports/custody": [VIEW],
  "reports/journal": [VIEW],
  "reports/daily": [VIEW],
  "reports/reorder": [VIEW],
  "reports/expiry": [VIEW],
  "reports/locations": [VIEW],
  "reports/serials": [VIEW],
  "settings/warehouses": [CATALOGUE],
  "settings/receipt-methods": [CATALOGUE],
  "settings/units": [CATALOGUE],
  "settings/barcodes": [CATALOGUE, VIEW],
};

const needOf = (page: InventoryPage) => INVENTORY_NEEDS[page.href.slice(INVENTORY_PATH.length + 1)] ?? [];

export function canSeeInventoryPage(page: InventoryPage, codes: Iterable<string> | null | undefined, superuser = false) {
  const held = new Set(codes ?? []);
  const need = needOf(page);
  return superuser || !need.length || need.some((code) => held.has(code));
}

/** المجموعات بما يحق للمستخدم من صفحاتها؛ المجموعة التي لا يبقى فيها شيء تختفي. */
export function inventoryGroupsFor(codes: Iterable<string> | null | undefined, superuser = false): InventoryGroup[] {
  const held = [...(codes ?? [])];
  return INVENTORY_GROUPS.map((group) => ({ ...group, pages: group.pages.filter((page) => canSeeInventoryPage(page, held, superuser)) }))
    .filter((group) => group.pages.length > 0);
}

// --- نماذج الإنشاء والتعديل: تحتاج صلاحية الإجراء نفسه، لا مجرد الاطلاع على القسم، وإن فُتحت برابطها ---
const FORMS: [RegExp, string[]][] = [
  [/^\/inventory\/items\/(new|\d+\/edit)\/?$/, [CATALOGUE]],
  [/^\/inventory\/procurement\/orders\/new\/?$/, ["procurement.approve_order", "procurement.review_request"]],
  [/^\/inventory\/procurement\/requests\/new\/?$/, ["procurement.request_purchase"]],
];

export function canOpenInventoryForm(pathname: string, codes: Iterable<string> | null | undefined, superuser = false) {
  const need = FORMS.find(([pattern]) => pattern.test(pathname))?.[1];
  if (!need || superuser) return true;
  const held = new Set(codes ?? []);
  return need.some((code) => held.has(code));
}
