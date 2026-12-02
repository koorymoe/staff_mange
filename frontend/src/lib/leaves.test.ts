import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";

import { amount, dashboardApi, eligible, monthGrid, fieldError, leaveBody, leavesApi, matches, period, routingNotice, statusTone, toCsv } from "./leaves.ts";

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
    return new Response(JSON.stringify([]), { status: 200, headers: { "Content-Type": "application/json" } });
  };
});

test("body is JSON without files and multipart with them; empty fields are dropped", () => {
  assert.deepEqual(leaveBody({ leave_type: 1, start_date: "2031-01-06", hours: "", reason: "" }), { leave_type: 1, start_date: "2031-01-06" });
  const form = leaveBody({ leave_type: 1, files: [new File(["x"], "a.pdf")] });
  assert.ok(form instanceof FormData);
  assert.equal(form.get("leave_type"), "1");
  assert.equal(form.getAll("files").length, 1);
});

test("calls go to the leaves API with the right box", async () => {
  await leavesApi.mine();
  await leavesApi.team({ status: "PENDING" });
  assert.match(calls[0].url, /\/api\/leaves\/requests\?box=mine$/);
  assert.match(calls[1].url, /box=team&status=PENDING/);
  await leavesApi.withdraw(4, "x");
  assert.match(calls[2].url, /\/api\/leaves\/requests\/4\/withdraw$/);
  assert.equal(calls[2].init.method, "POST");
});

test("display helpers", () => {
  assert.equal(amount("2.00"), "2");
  assert.equal(amount("0.50"), "0.5");
  assert.equal(amount(null), "");
  assert.equal(period({ start_date: "2031-01-06", end_date: "2031-01-06" }), "2031-01-06");
  assert.equal(statusTone("APPROVED"), "success");
  assert.equal(statusTone("RETURNED"), "warning");
  assert.equal(fieldError({ a: ["x", "y"], b: "z" }, "a"), "x");
  assert.equal(fieldError({ b: "z" }, "b"), "z");
  assert.equal(fieldError(undefined, "a"), undefined);
  assert.ok(eligible({ eligibility: "" }));
  assert.ok(!eligible({ eligibility: "سبب" }));
});

test("routing notice is separate from the request status and never shown once decided", () => {
  assert.equal(routingNotice({ status: "PENDING", routing: "routine" }), null);
  assert.equal(routingNotice({ status: "PENDING", routing: undefined }), null);
  assert.equal(routingNotice({ status: "PENDING", routing: "needs_intervention" }), "needs_intervention");
  assert.equal(routingNotice({ status: "PENDING", routing: "no_actor" }), "no_actor");
  assert.equal(routingNotice({ status: "APPROVED", routing: "no_actor" }), null);
  assert.equal(statusTone("PENDING"), "info");
});

test("dashboard call, csv and search helpers", async () => {
  await dashboardApi("month", 4);
  assert.match(calls.at(-1)!.url, /\/api\/leaves\/dashboard\?period=month&unit=4$/);
  const csv = toCsv(["a", "b"], [["x,y", 1], ['q"t', null]]);
  assert.ok(csv.startsWith("﻿"));
  assert.equal(csv.slice(1), 'a,b\n"x,y",1\n"q""t",');
  const row = { person: { id: 1, name: "Alice" }, unit: "المالية", leave_type: "اعتيادية" };
  assert.ok(matches(row, "ali"));
  assert.ok(matches(row, "مالية"));
  assert.ok(!matches(row, "bob"));
  assert.ok(matches(row, "  "));
});

test("month grid starts the week on Saturday", () => {
  // 1 تشرين الأول 2026 يوم خميس (weekday = 3) ⇒ خمس خانات فارغة: سبت، أحد، اثنين، ثلاثاء، أربعاء.
  const grid = monthGrid([{ weekday: 3 }, { weekday: 4 }]);
  assert.equal(grid.filter((cell) => cell === null).length, 5);
  assert.equal(monthGrid([{ weekday: 5 }])[0]?.weekday, 5);
  assert.deepEqual(monthGrid([]), []);
});
