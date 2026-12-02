import assert from "node:assert/strict";
import { test } from "node:test";

import { fetchHealth } from "./health.ts";

const globals = globalThis as unknown as Record<string, unknown>;

function answer(response: Response | Error) {
  const calls: { url: string; init?: RequestInit }[] = [];
  globals.fetch = async (url: string, init?: RequestInit) => {
    calls.push({ url, init });
    if (response instanceof Error) throw response;
    return response;
  };
  return calls;
}

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

test("asks the public health check, uncached and without a token", async () => {
  const calls = answer(json(200, { status: "ok", database: "ok" }));
  assert.deepEqual(await fetchHealth(), { status: "ok" });
  assert.equal(calls[0].url, "/api/health");
  assert.equal(calls[0].init?.cache, "no-store");
  assert.equal((calls[0].init?.headers as Record<string, string> | undefined)?.Authorization, undefined);
});

test("503 with the database unavailable is degraded", async () => {
  answer(json(503, { status: "degraded", database: "unavailable" }));
  assert.deepEqual(await fetchHealth(), { status: "degraded" });
});

test("no answer at all is unreachable", async () => {
  answer(new TypeError("fetch failed"));
  assert.deepEqual(await fetchHealth(), { status: "unreachable" });
});

test("an answer that is not the health check's is unreachable, never ok", async () => {
  answer(new Response("<html>Bad Gateway</html>", { status: 502 }));
  assert.deepEqual(await fetchHealth(), { status: "unreachable" });
  answer(json(500, { detail: "error" }));
  assert.deepEqual(await fetchHealth(), { status: "unreachable" });
  answer(json(200, { unexpected: true }));
  assert.deepEqual(await fetchHealth(), { status: "unreachable" });
  answer(json(503, { status: "ok" }));
  assert.deepEqual(await fetchHealth(), { status: "unreachable" });
});
