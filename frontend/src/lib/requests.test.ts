import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";

import { requestsApi, returnNote, stageOf, type HistoryEvent, type LiveStep } from "./requests.ts";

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

test("calls the requests routes", async () => {
  await requestsApi.mine(2);
  await requestsApi.units();
  await requestsApi.types();
  await requestsApi.submit({ organisation_unit: 1, request_type: 2, title: "t", body: "b" });
  await requestsApi.get(5);
  await requestsApi.resubmit(5, { title: "t", body: "b" });
  await requestsApi.withdraw(5, "");
  assert.deepEqual(calls.map(({ url, init }) => `${init.method} ${url}`), [
    "GET /api/requests?page=2",
    "GET /api/requests/units",
    "GET /api/requests/types",
    "POST /api/requests",
    "GET /api/requests/5",
    "POST /api/requests/5/resubmit",
    "POST /api/requests/5/withdraw",
  ]);
});

const live = (step_type: string, status: "OPEN" | "BLOCKED" = "OPEN") =>
  ({ task: 1, step: "s", step_type, name_en: "S", name_ar: null, status, unit: null, position: null, due_at: null }) as LiveStep;

test("the stage shown to the requester", () => {
  assert.equal(stageOf({ status: "ACTIVE", live_steps: [live("APPROVAL")] }), "with_handler");
  assert.equal(stageOf({ status: "ACTIVE", live_steps: [live("START")] }), "returned");
  assert.equal(stageOf({ status: "ACTIVE", live_steps: [live("APPROVAL", "BLOCKED")] }), "blocked");
  assert.equal(stageOf({ status: "COMPLETED", live_steps: [] }), "approved");
  assert.equal(stageOf({ status: "REJECTED", live_steps: [] }), "rejected");
  assert.equal(stageOf({ status: "CANCELLED", live_steps: [] }), "withdrawn");
});

test("the return note is the latest return's comment", () => {
  const event = (action: string, comment: string) => ({ event: "ACTION_TAKEN", action, actor: "x", comment, at: "", to_step: null, to_step_name: null }) as HistoryEvent;
  assert.equal(returnNote([event("RETURN", "أولاً"), event("SUBMIT", ""), event("RETURN", "ثانياً")]), "ثانياً");
  assert.equal(returnNote([event("SUBMIT", "")]), "");
});
