import assert from "node:assert/strict";
import { test } from "node:test";

import { byDay, describeReminder, monthRange, readReminder } from "./reminders.ts";

test("a reminder's kind, time, lead and notes round-trip through the description", () => {
  const text = describeReminder({ kind: "meeting", time: "10:30", before: 30, notes: "  قاعة 2 " });
  assert.deepEqual(readReminder(text), { kind: "meeting", time: "10:30", before: 30, notes: "قاعة 2" });
});

test("a plain description reads as a personal reminder with no time", () => {
  assert.deepEqual(readReminder("ملاحظة عادية"), { kind: "personal", time: "", before: 0, notes: "ملاحظة عادية" });
});

test("items group by their due day and undated ones are dropped", () => {
  const groups = byDay([{ id: 1, due_date: "2026-11-03" }, { id: 2, due_date: null }, { id: 3, due_date: "2026-11-03" }]);
  assert.deepEqual([...groups.keys()], ["2026-11-03"]);
  assert.equal(groups.get("2026-11-03")?.length, 2);
});

test("the month range covers the first to the last day", () => {
  assert.deepEqual(monthRange(new Date(2026, 1, 10)), { due_from: "2026-02-01", due_to: "2026-02-28" });
});
