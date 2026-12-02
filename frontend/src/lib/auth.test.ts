import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";

// --- الجلسة: ما يُرفض حتى بعد التجديد يُعدّ خروجاً (يُعاد إلى الدخول)، لا «تعذّر الاتصال» ---

class MemoryStorage {
  private data = new Map<string, string>();
  getItem(key: string) { return this.data.get(key) ?? null; }
  setItem(key: string, value: string) { this.data.set(key, value); }
  removeItem(key: string) { this.data.delete(key); }
}

const globals = globalThis as unknown as Record<string, unknown>;
let calls: { url: string; auth?: string }[] = [];

function serve(handler: (url: string, auth: string | undefined) => Response) {
  globals.fetch = async (url: string, init: RequestInit = {}) => {
    const auth = (init.headers as Record<string, string> | undefined)?.Authorization;
    calls.push({ url, auth });
    return handler(url, auth);
  };
}
const json = (status: number, body: unknown = {}) => new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });

beforeEach(() => {
  globals.localStorage = new MemoryStorage();
  globals.sessionStorage = new MemoryStorage();
  (globals.localStorage as MemoryStorage).setItem("asbat.tokens", JSON.stringify({ access: "old", refresh: "r1" }));
  calls = [];
});

const { authorizedFetch, currentAccessToken, fetchCurrentUser } = await import("./auth.ts");

test("an expired access token is renewed once and the request retried with the new one", async () => {
  serve((url, auth) => (url.endsWith("/token/refresh") ? json(200, { access: "new", refresh: "r2" }) : auth === "Bearer new" ? json(200, { id: 1 }) : json(401)));
  const response = await authorizedFetch("/api/auth/me");
  assert.equal(response?.status, 200);
  assert.deepEqual(calls.map((call) => call.auth ?? call.url), ["Bearer old", "/api/auth/token/refresh", "Bearer new"]);
  assert.equal(currentAccessToken(), "new");
});

test("refused even after a successful renewal: the session ends and the user is sent to sign in", async () => {
  serve((url) => (url.endsWith("/token/refresh") ? json(200, { access: "still-bad", refresh: "r2" }) : json(401)));
  assert.equal(await authorizedFetch("/api/auth/me"), null);
  assert.equal(currentAccessToken(), null);
  serve((url) => (url.endsWith("/token/refresh") ? json(200, { access: "still-bad", refresh: "r2" }) : json(401)));
  (globals.localStorage as MemoryStorage).setItem("asbat.tokens", JSON.stringify({ access: "old", refresh: "r1" }));
  assert.deepEqual(await fetchCurrentUser(), { status: "unauthenticated" });
});

test("a refused renewal also ends the session", async () => {
  serve((url) => (url.endsWith("/token/refresh") ? json(401) : json(401)));
  assert.equal(await authorizedFetch("/api/auth/me"), null);
  assert.equal(currentAccessToken(), null);
});

test("other errors are passed through untouched", async () => {
  serve(() => json(503));
  assert.equal((await authorizedFetch("/api/auth/me"))?.status, 503);
  assert.equal(currentAccessToken(), "old");
});
