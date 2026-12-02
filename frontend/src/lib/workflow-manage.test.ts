import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";

import { canSeeWorkflows, families, seatNeeds, stepValues, workflowApi, type DefinitionSummary } from "./workflow-manage.ts";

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

test("calls the manage routes", async () => {
  await workflowApi.list();
  await workflowApi.publish(4);
  await workflowApi.newVersion(4);
  await workflowApi.addStep(4, { code: "s" });
  await workflowApi.deleteTransition(4, 9);
  assert.deepEqual(calls.map(({ url, init }) => `${init.method} ${url}`), [
    "GET /api/workflow/manage/definitions",
    "POST /api/workflow/manage/definitions/4/publish",
    "POST /api/workflow/manage/definitions/4/new-version",
    "POST /api/workflow/manage/definitions/4/steps",
    "DELETE /api/workflow/manage/definitions/4/transitions/9",
  ]);
});

test("a step sends only the seat fields its strategy needs, and its code only when created", () => {
  const input = { code: " review ", name_en: "Review", name_ar: "", step_type: "APPROVAL", assignment_strategy: "SUBJECT_HEAD",
    unit: "3", position: "7", due_days: "5", order: "2" };
  const created = stepValues(input, true);
  assert.equal(created.code, "review");
  assert.equal(created.unit, null);
  assert.equal(created.position, null);
  assert.equal(created.due_days, 5);
  assert.equal("code" in stepValues(input, false), false);
  assert.equal(stepValues({ ...input, assignment_strategy: "POSITION" }, false).position, 7);
  assert.deepEqual(seatNeeds("UNIT"), { unit: true, position: false, kind: false });
  assert.deepEqual(seatNeeds("SUBJECT_KIND"), { unit: false, position: false, kind: true });
  assert.equal(stepValues({ ...input, assignment_strategy: "SUBJECT_KIND", position_kind: "3" }, false).position_kind, 3);
  assert.equal(stepValues({ ...input, position_kind: "3" }, false).position_kind, null);
  assert.equal(created.escalate_own, false);
  assert.equal(stepValues({ ...input, escalate_own: "true" }, false).escalate_own, true);
  assert.equal(stepValues({ ...input, assignment_strategy: "POSITION", escalate_own: "true" }, false).escalate_own, false);
});

test("versions are grouped by subject and code, newest first", () => {
  const row = (id: number, code: string, version: number) =>
    ({ id, code, version, subject_type: "s", name_en: code, name_ar: null, status: "DRAFT", activated_at: null, predecessor: null }) as DefinitionSummary;
  const grouped = families([row(1, "a", 1), row(2, "b", 1), row(3, "a", 2)]);
  assert.deepEqual(grouped.map((versions) => versions.map((v) => v.id)), [[3, 1], [2]]);
});

test("the card shows for the superuser or a holder of manage or publish", () => {
  assert.equal(canSeeWorkflows(null, true), true);
  assert.equal(canSeeWorkflows(new Set(["workflow.publish_definition"]), false), true);
  assert.equal(canSeeWorkflows(new Set(["workflow.act"]), false), false);
});
