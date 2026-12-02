import assert from "node:assert/strict";
import test from "node:test";
import { csvCell, toCsv } from "./csv.ts";

test("a CSV starts with a byte-order mark and quotes every cell", () => {
  assert.equal(toCsv([["المادة", "الكمية"], ["ورق A4", 12]]), '﻿"المادة","الكمية"\r\n"ورق A4","12"');
});

test("quotes inside a cell are doubled and blanks stay empty", () => {
  assert.equal(csvCell('قال "نعم"'), '"قال ""نعم"""');
  assert.equal(csvCell(null), '""');
});

test("a cell that Excel would run as a formula is kept as text, negative numbers are not", () => {
  assert.equal(csvCell("=HYPERLINK(1)"), `"'=HYPERLINK(1)"`);
  assert.equal(csvCell("@cmd"), `"'@cmd"`);
  assert.equal(csvCell("-5"), '"-5"');
});
