import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";

import { activitiesApi, cleanFilters, monthGrid, monthRange, monthSpan, onDay, toFormData, type ActivitySummary, type FormInput } from "./activities.ts";

const globals = globalThis as unknown as Record<string, unknown>;
let calls: { url: string; init: RequestInit }[] = [];

function storage() {
  const items = new Map<string, string>();
  return {
    getItem: (key: string) => items.get(key) ?? null,
    setItem: (key: string, value: string) => void items.set(key, value),
    removeItem: (key: string) => void items.delete(key),
  };
}

beforeEach(() => {
  globals.localStorage = storage();
  globals.sessionStorage = storage();
  (globals.localStorage as ReturnType<typeof storage>).setItem("asbat.tokens", JSON.stringify({ access: "A", refresh: "R" }));
  calls = [];
  globals.fetch = async (url: string, init: RequestInit = {}) => {
    calls.push({ url, init });
    return new Response("{}", { status: 200, headers: { "Content-Type": "application/json" } });
  };
});

const input: FormInput = {
  activity_type: "1", title: " ورشة ", description: "", start_date: "2025-03-10", end_date: "", hours: " 4 ", location: " القاعة ",
  organizer: "", organizing_unit: "2", notes: "", participants: [{ user: 5, role: "SPEAKER" }, { user: 6, role: "ATTENDEE" }],
  files: [], acknowledge: false, duplicate_note: "x",
};

test("calls the activity routes with filters, never DELETE", async () => {
  await activitiesApi.list({ year: "2026", type: "3" });
  await activitiesApi.report({ unit: "4" });
  await activitiesApi.cancel(7, "سبب");
  await activitiesApi.person(9);
  assert.deepEqual(calls.map(({ url, init }) => `${init.method} ${url}`), [
    "GET /api/activities?year=2026&type=3",
    "GET /api/activities/reports?unit=4",
    "POST /api/activities/7/cancel",
    "GET /api/activities/people/9",
  ]);
});

test("form data: trimmed values, several participants as JSON, empty optional dates only cleared when editing", () => {
  const created = toFormData(input);
  assert.equal(created.get("title"), "ورشة");
  assert.equal(created.get("hours"), "4");
  assert.equal(created.get("end_date"), null);
  assert.deepEqual(JSON.parse(String(created.get("participants"))), input.participants);
  assert.equal(created.get("acknowledge"), null);
  const edited = toFormData({ ...input, hours: "", acknowledge: true }, { editing: true });
  assert.equal(edited.get("end_date"), "");
  assert.equal(edited.get("hours"), "");
  assert.equal(edited.get("duplicate_note"), "x");
});

test("cleanFilters drops empty values", () => {
  assert.deepEqual(cleanFilters({ q: " ", year: "2026", unit: "" }), { year: "2026" });
});

test("the calendar month starts on Saturday and spans multi-day activities", () => {
  const weeks = monthGrid(2026, 1); // 1 يناير 2026 خميس
  assert.deepEqual(weeks[0].slice(0, 6), [null, null, null, null, null, "2026-01-01"]);
  assert.equal(weeks.flat().filter(Boolean).length, 31);
  assert.deepEqual(monthRange(2024, 2), { from: "2024-02-01", to: "2024-02-29" });
  assert.deepEqual(monthSpan(2025, 12), { span_from: "2025-12-01", span_to: "2025-12-31" });
  const rows = [{ id: 1, start_date: "2026-01-30", end_date: "2026-02-02" }, { id: 2, start_date: "2026-02-01", end_date: null }] as ActivitySummary[];
  assert.deepEqual(onDay(rows, "2026-02-01").map((row) => row.id), [1, 2]);
  assert.deepEqual(onDay(rows, "2026-02-03").map((row) => row.id), []);
});
