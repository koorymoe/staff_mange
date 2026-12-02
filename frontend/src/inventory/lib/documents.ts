// The six document screens share one form. What differs between them is listed here: the type sent to
// Django, the fields in the header, and the columns of each line. The rules themselves (is there enough
// stock, does the method need a supplier) stay in the backend services; the form only shows what they say.

export type LineColumn = "location" | "unit_cost" | "holder" | "to_holder" | "condition";

export type DocumentKind = {
  slug: string;
  docType: string;
  title: string;
  /** What the person filling the form is doing, in one line. */
  hint: string;
  receipt?: boolean;
  toWarehouse?: boolean;
  columns: LineColumn[];
};

export const KINDS: DocumentKind[] = [
  {
    slug: "receipt",
    docType: "RECEIPT",
    title: "سند إدخال",
    hint: "مواد واردة إلى المخزن. تُحدَّد طريقة الإدخال، ومعها المورِّد ورقم الفاتورة إذا اشترطتهما.",
    receipt: true,
    columns: ["location", "unit_cost"],
  },
  {
    slug: "issue",
    docType: "ISSUE",
    title: "سند إخراج",
    hint: "صرف مواد لموظف، فتدخل في ذمته.",
    columns: ["holder"],
  },
  {
    slug: "custody-transfer",
    docType: "CUSTODY_TRANSFER",
    title: "تحويل ذمة",
    hint: "نقل مواد من ذمة موظف إلى ذمة موظف آخر، دون أن تمر بالمخزن.",
    columns: ["holder", "to_holder"],
  },
  {
    slug: "return",
    docType: "RETURN",
    title: "إعادة للمخزن",
    hint: "إرجاع مواد من ذمة موظف. السليم يعود إلى الرصيد، والتالف يُسجَّل تالفًا.",
    columns: ["holder", "condition", "location"],
  },
  {
    slug: "stock-transfer",
    docType: "STOCK_TRANSFER",
    title: "تحويل بين المخازن",
    hint: "نقل مواد من مخزن إلى مخزن آخر.",
    toWarehouse: true,
    columns: [],
  },
  {
    slug: "write-off",
    docType: "WRITE_OFF",
    title: "شطب",
    hint: "إخراج مواد تالفة أو منتهية من السجلات بمستند رسمي.",
    columns: ["condition"],
  },
];

export type Place = { id: number; warehouse: number; code: string; name: string; is_active: boolean; is_approved: boolean };

/** Where a line may be put: an active, approved location (room, shelf) of the document's warehouse.
 * The server stores any location it is sent, so the form must offer only these. */
export const usableLocations = <T extends Place>(places: T[], warehouse: string): T[] =>
  places.filter((place) => String(place.warehouse) === warehouse && place.is_active && place.is_approved);

export const kindBySlug = (slug: string) => KINDS.find((kind) => kind.slug === slug);
export const kindByType = (docType: string) => KINDS.find((kind) => kind.docType === docType);

/** Django's field names, as the person reads them in an error. */
export const FIELD_LABELS: Record<string, string> = {
  warehouse: "المخزن",
  to_warehouse: "المخزن المستلم",
  date: "التاريخ",
  receipt_method: "طريقة الإدخال",
  supplier: "المورِّد",
  reference_number: "رقم الفاتورة",
  reference_date: "تاريخ الفاتورة",
  lines: "الأسطر",
  item: "المادة",
  quantity: "الكمية",
  unit_cost: "سعر الوحدة",
  holder: "الموظف",
  to_holder: "الموظف المستلم",
  condition: "الحالة",
  reason: "السبب",
};
