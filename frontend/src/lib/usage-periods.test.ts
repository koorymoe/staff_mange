import assert from "node:assert/strict";
import { test } from "node:test";

import { addPeriod, firstPeriods, formatDay, parseDay, spanText } from "./usage-periods.ts";

// --- متابعة الرصيد: الفترات المعروضة في الشرح الحي تطابق حساب الخادم ---

const day = (text: string) => formatDay(parseDay(text));

test("five days every three months from 1 January: two quarters, each checked the next day", () => {
  const [first, second] = firstPeriods("2026-01-01", "MONTH", 3);
  assert.deepEqual([formatDay(first.from), formatDay(first.last), formatDay(first.check)], ["2026/1/1", "2026/3/31", "2026/4/1"]);
  assert.deepEqual([formatDay(second.from), formatDay(second.last), formatDay(second.check)], ["2026/4/1", "2026/6/30", "2026/7/1"]);
});

test("a shorter month clamps the day, as the server does", () => {
  assert.equal(formatDay(addPeriod(parseDay("2026-01-31"), "MONTH", 1)), "2026/2/28");
  assert.equal(formatDay(addPeriod(parseDay("2028-01-31"), "MONTH", 1)), "2028/2/29");
  assert.equal(formatDay(addPeriod(parseDay("2024-02-29"), "YEAR", 1)), "2025/2/28");
});

test("days and weeks, and the year boundary", () => {
  assert.equal(formatDay(addPeriod(parseDay("2026-12-30"), "DAY", 3)), "2027/1/2");
  assert.equal(formatDay(addPeriod(parseDay("2026-03-01"), "WEEK", 2)), "2026/3/15");
  assert.equal(formatDay(addPeriod(parseDay("2026-11-15"), "MONTH", 3)), "2027/2/15");
  assert.equal(day("2026-03-29"), "2026/3/29");
});

test("the span reads naturally", () => {
  assert.equal(spanText(1, "YEAR"), "سنة");
  assert.equal(spanText(3, "MONTH"), "3 أشهر");
});
