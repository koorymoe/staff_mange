// --- ملف CSV يفتحه Excel بالعربية: علامة BOM في أوله، وكل خانة بين علامتي تنصيص ---

// خانة تبدأ بـ = أو + أو - أو @ قد ينفّذها Excel كمعادلة؛ تُسبق بفاصلة عليا فتبقى نصاً.
const FORMULA = /^[=+\-@\t\r]/;

export function csvCell(value: unknown) {
  let text = value === null || value === undefined ? "" : String(value);
  if (FORMULA.test(text) && !/^-?\d+(\.\d+)?$/.test(text)) text = `'${text}`;
  return `"${text.replace(/"/g, '""')}"`;
}

export function toCsv(rows: unknown[][]) {
  return "﻿" + rows.map((row) => row.map(csvCell).join(",")).join("\r\n");
}

export function saveCsv(filename: string, rows: unknown[][]) {
  const link = document.createElement("a");
  link.href = URL.createObjectURL(new Blob([toCsv(rows)], { type: "text/csv;charset=utf-8" }));
  link.download = filename.endsWith(".csv") ? filename : `${filename}.csv`;
  link.click();
  URL.revokeObjectURL(link.href);
}

/** صفوف جدول معروض كما يراه المستخدم: العناوين ثم الخلايا بنصّها. */
export function tableRows(table: HTMLTableElement) {
  return [...table.rows].map((row) => [...row.cells].map((cell) => cell.innerText.replace(/\s+/g, " ").trim()));
}
