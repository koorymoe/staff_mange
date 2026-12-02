import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";

import { assignmentsApi, cleanFilters, daysLeft, elapsed, toFormData, type FormInput } from "./assignments.ts";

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
  template: "", mode: "person", target_unit: "", team: [], stages: [],
  title: " جرد ", description: "", assignment_type: "", priority: "HIGH", unit: "3", reviewer: null, start_date: "", due_date: "2026-11-01",
  assignees: [4, 5], watchers: [6], files: [], parent: null, estimated_hours: "",
};

test("calls the assignment routes by box and action, never DELETE", async () => {
  await assignmentsApi.list("mine", { overdue: "true" });
  await assignmentsApi.act(7, "submit", { note: "تم" });
  await assignmentsApi.act(7, "return", { note: "عدّل" });
  await assignmentsApi.dashboard();
  assert.deepEqual(calls.map(({ url, init }) => `${init.method} ${url}`), [
    "GET /api/assignments?box=mine&overdue=true",
    "POST /api/assignments/7/submit",
    "POST /api/assignments/7/return",
    "GET /api/assignments/dashboard",
  ]);
});

test("form data: trimmed, people as JSON, optional fields cleared only when editing", () => {
  const created = toFormData(input);
  assert.equal(created.get("title"), "جرد");
  assert.deepEqual(JSON.parse(String(created.get("assignees"))), [4, 5]);
  assert.equal(created.get("reviewer"), null);
  assert.equal(created.get("start_date"), null);
  const edited = toFormData({ ...input, due_date: "" }, { editing: true });
  assert.equal(edited.get("due_date"), "");
  assert.equal(edited.get("reviewer"), "");
});

test("days left counts across months and goes negative when late", () => {
  assert.equal(daysLeft("2026-11-01", "2026-10-30"), 2);
  assert.equal(daysLeft("2026-10-29", "2026-10-30"), -1);
  assert.equal(daysLeft(null), null);
  assert.deepEqual(cleanFilters({ q: " ", status: "open" }), { status: "open" });
});

test("each mode sends its own shape: unit, team with parts, or ordered stages", () => {
  const unit = toFormData({ ...input, mode: "unit", target_unit: "9" });
  assert.equal(unit.get("target_unit"), "9");
  assert.equal(unit.get("assignees"), null);
  const team = toFormData({ ...input, mode: "team", team: [{ user: 4, lead: true, part: "جمع", due_date: "" }] });
  assert.deepEqual(JSON.parse(String(team.get("team"))), [{ user: 4, lead: true, part: "جمع", due_date: null }]);
  const staged = toFormData({ ...input, mode: "stages", stages: [{ title: " جمع ", assignee: 4, due_date: "", days: "2", reviewer: null }, { title: " ", assignee: null, due_date: "", days: "", reviewer: null }] });
  assert.deepEqual(JSON.parse(String(staged.get("stages"))), [{ title: "جمع", assignee: 4, due_date: null, days: 2, reviewer: null }]);
});

test("a draft is flagged only on creation, and elapsed time is bounded", () => {
  assert.equal(toFormData(input, { draft: true }).get("draft"), "true");
  assert.equal(toFormData(input, { draft: true, editing: true }).get("draft"), null);
  const start = Date.parse("2026-10-25T08:00:00");
  assert.equal(elapsed("2026-10-25T08:00:00", "2026-10-30", start), 0);
  assert.equal(elapsed("2026-10-25T08:00:00", "2026-10-30", Date.parse("2026-11-05T00:00:00")), 100);
  assert.equal(elapsed(null, "2026-10-30"), null);
});
