import assert from "node:assert/strict";
import { test } from "node:test";

import { latin, shownExtensions, type ExtensionRow } from "./extensions.ts";

// --- دليل التحويلات: البحث بالاسم أو الرقم (بالأرقام العربية أيضاً) والترتيب ---

const rows: ExtensionRow[] = [
  { id: 1, number: "1100", name: "السيد العميد", notes: "" },
  { id: 2, number: "1005", name: "مكتب العميد", notes: "" },
  { id: 3, number: "1001", name: "أمانة مجلس الكلية", notes: "" },
  { id: 4, number: "1020", name: "معاون العميد للشؤون العلمية", notes: "" },
];
const numbers = (list: ExtensionRow[]) => list.map((row) => row.number);

test("sorted by number ascending by default, and by name on request", () => {
  assert.deepEqual(numbers(shownExtensions(rows, "", "number")), ["1001", "1005", "1020", "1100"]);
  const names = shownExtensions(rows, "", "name").map((row) => row.name);
  assert.equal(names.length, rows.length);
  for (let i = 1; i < names.length; i += 1) assert.ok(names[i - 1].localeCompare(names[i], "ar") <= 0, `${names[i - 1]} / ${names[i]}`);
});

test("search matches the name or the number, and Arabic-Indic digits count as Latin", () => {
  assert.equal(latin("١٠٠٥"), "1005");
  assert.deepEqual(numbers(shownExtensions(rows, "العميد", "number")), ["1005", "1020", "1100"]);
  assert.deepEqual(numbers(shownExtensions(rows, "١٠٠", "number")), ["1001", "1005", "1100"]);
  assert.deepEqual(numbers(shownExtensions(rows, "١٠٢", "number")), ["1020"]);
  assert.deepEqual(numbers(shownExtensions(rows, "  ", "number")), ["1001", "1005", "1020", "1100"]);
  assert.deepEqual(shownExtensions(rows, "لا شيء", "number"), []);
});

test("the input list is never reordered in place", () => {
  const before = numbers(rows);
  shownExtensions(rows, "", "number");
  assert.deepEqual(numbers(rows), before);
});
