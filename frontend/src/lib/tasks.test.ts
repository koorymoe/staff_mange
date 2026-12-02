import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";

import { actionProblem, isOverdue, requestIdOf, tasksApi, type TaskRow } from "./tasks.ts";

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

test("calls the workflow task routes, the inbox without start tasks", async () => {
  await tasksApi.inbox();
  await tasksApi.get(3);
  await tasksApi.act(3, "REJECT", "سبب");
  await tasksApi.reassign(3, { reason: "اختصاص", unit: null, position: 9 });
  await tasksApi.retry(3);
  await tasksApi.cancelRun(7, "خطأ");
  assert.deepEqual(calls.map(({ url, init }) => `${init.method} ${url}`), [
    "GET /api/workflow/tasks?inbox=true&page=1",
    "GET /api/workflow/tasks/3",
    "POST /api/workflow/tasks/3/act",
    "POST /api/workflow/tasks/3/reassign",
    "POST /api/workflow/tasks/3/retry",
    "POST /api/workflow/runs/7/cancel",
  ]);
  assert.deepEqual(JSON.parse(String(calls[2].init.body)), { action: "REJECT", comment: "سبب" });
});

test("a comment is required only where the transition asks for it", () => {
  assert.equal(actionProblem({ requires_comment: true }, "  "), "comment_required");
  assert.equal(actionProblem({ requires_comment: true }, "سبب"), null);
  assert.equal(actionProblem({ requires_comment: false }, ""), null);
});

test("overdue is past the due time; no due time is never overdue", () => {
  const now = new Date("2026-10-23T12:00:00Z");
  assert.equal(isOverdue({ due_at: "2026-10-22T12:00:00Z" }, now), true);
  assert.equal(isOverdue({ due_at: "2026-10-24T12:00:00Z" }, now), false);
  assert.equal(isOverdue({ due_at: null }, now), false);
});

test("a request task links to its request page; others do not", () => {
  const run = (subject_type: string) => ({ run: { id: 1, subject_type, subject_id: 42, status: "ACTIVE", definition: { code: "c", name_en: "C", name_ar: null } } }) as Pick<TaskRow, "run">;
  assert.equal(requestIdOf(run("requests.administrativerequest")), 42);
  assert.equal(requestIdOf(run("document.document")), null);
});
