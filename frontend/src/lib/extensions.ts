// --- دليل التحويلات الداخلية: البحث والترتيب (بلا واجهة، ليُختبر) ---

export type ExtensionRow = { id: number; number: string; name: string; notes: string };
export type ExtensionOrder = "number" | "name";

const DIGITS = "٠١٢٣٤٥٦٧٨٩";
// الأرقام العربية-الهندية تُبحث كالإنكليزية
export const latin = (text: string) => text.replace(/[٠-٩]/g, (digit) => String(DIGITS.indexOf(digit)));

export function shownExtensions(rows: readonly ExtensionRow[], query: string, order: ExtensionOrder): ExtensionRow[] {
  const wanted = latin(query.trim());
  const found = wanted ? rows.filter((row) => row.name.includes(wanted) || latin(row.number).includes(wanted)) : [...rows];
  return found.sort(order === "number"
    ? (a, b) => Number(latin(a.number)) - Number(latin(b.number)) || a.number.localeCompare(b.number)
    : (a, b) => a.name.localeCompare(b.name, "ar"));
}
