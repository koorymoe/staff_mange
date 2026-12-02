import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";

import { api, apiUrl, download, isPaginated, toFieldErrors } from "./api.ts";

type Call = { url: string; init: RequestInit };

class MemoryStorage {
  private items = new Map<string, string>();
  getItem(key: string) {
    return this.items.get(key) ?? null;
  }
  setItem(key: string, value: string) {
    this.items.set(key, value);
  }
  removeItem(key: string) {
    this.items.delete(key);
  }
}

const globals = globalThis as unknown as Record<string, unknown>;
let calls: Call[] = [];

function respond(...responses: (Response | Error)[]) {
  calls = [];
  globals.fetch = async (url: string, init: RequestInit = {}) => {
    calls.push({ url, init });
    const next = responses.shift();
    if (!next) throw new Error("unexpected request");
    if (next instanceof Error) throw next;
    return next;
  };
}

const json = (status: number, body: unknown, headers: Record<string, string> = {}) =>
  new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json", ...headers } });

const header = (call: Call, name: string) => (call.init.headers as Record<string, string> | undefined)?.[name];

beforeEach(() => {
  globals.localStorage = new MemoryStorage();
  globals.sessionStorage = new MemoryStorage();
  (globals.localStorage as MemoryStorage).setItem("asbat.tokens", JSON.stringify({ access: "A1", refresh: "R1" }));
});

test("attaches the session's access token", async () => {
  respond(json(200, { id: 1 }));
  const result = await api.get<{ id: number }>("/api/documents/1");
  assert.deepEqual(result, { ok: true, status: 200, data: { id: 1 } });
  assert.equal(calls[0].url, "/api/documents/1");
  assert.equal(header(calls[0], "Authorization"), "Bearer A1");
});

test("sends JSON with its content type", async () => {
  respond(json(201, { id: 2 }));
  const result = await api.post("/api/contact-methods", { value: "x" });
  assert.equal(result.ok, true);
  assert.equal(calls[0].init.method, "POST");
  assert.equal(calls[0].init.body, JSON.stringify({ value: "x" }));
  assert.equal(header(calls[0], "Content-Type"), "application/json");
});

test("sends FormData as it is, leaving the content type to the browser", async () => {
  respond(json(201, { id: 3 }));
  const form = new FormData();
  form.append("title", "passport");
  await api.post("/api/documents", form);
  assert.equal(calls[0].init.body, form);
  assert.equal(header(calls[0], "Content-Type"), undefined);
  assert.equal(header(calls[0], "Authorization"), "Bearer A1");
});

test("PATCH, PUT and DELETE use their methods; 204 has no data", async () => {
  respond(json(200, {}), json(200, {}), new Response(null, { status: 204 }));
  await api.patch("/api/contact-methods/1", { value: "y" });
  await api.put("/api/contact-methods/1", { value: "z" });
  const removed = await api.delete("/api/contact-methods/1");
  assert.deepEqual(calls.map((call) => call.init.method), ["PATCH", "PUT", "DELETE"]);
  assert.deepEqual(removed, { ok: true, status: 204, data: undefined });
});

test("builds the query string and drops a trailing slash", () => {
  assert.equal(apiUrl("/api/documents/", { mine: true, page: 2, status: null, missing: undefined }), "/api/documents?mine=true&page=2");
  assert.equal(apiUrl("/api/geo/countries"), "/api/geo/countries");
});

test("400 keeps every field's messages, the detail and the rule's code", async () => {
  respond(json(400, { subject: ["Too long."], non_field_errors: ["Bad pair."], nested: { value: ["Required."] } }));
  const result = await api.post("/api/correspondence/letters", {});
  assert.deepEqual(result, {
    ok: false,
    error: {
      kind: "validation",
      status: 400,
      fields: { subject: ["Too long."], non_field_errors: ["Bad pair."], nested: ["Required."] },
      detail: undefined,
      code: undefined,
    },
  });

  respond(json(400, { detail: "Same position.", code: "same_position" }));
  const rule = await api.post("/api/correspondence/letters", {});
  assert.deepEqual(rule.ok ? null : rule.error, { kind: "validation", status: 400, fields: {}, detail: "Same position.", code: "same_position" });
});

test("a 400 detail given as a list of messages is kept", async () => {
  respond(json(400, { detail: ["Give either a value or a phone.", "Exactly one."], code: "value_or_phone" }));
  const result = await api.post("/api/contact-methods", {});
  assert.deepEqual(result.ok ? null : result.error, {
    kind: "validation", status: 400, fields: {}, detail: "Give either a value or a phone. Exactly one.", code: "value_or_phone",
  });
});

test("a 400 list or string body becomes non-field errors", () => {
  assert.deepEqual(toFieldErrors(["One.", "Two."]), { non_field_errors: ["One.", "Two."] });
  assert.deepEqual(toFieldErrors(undefined), {});
});

test("401: renews the token once through auth.ts, then retries", async () => {
  respond(json(401, {}), json(200, { access: "A2" }), json(200, { ok: 1 }));
  const result = await api.get("/api/workflow/tasks");
  assert.equal(result.ok, true);
  assert.equal(calls[1].url, "/api/auth/token/refresh");
  assert.equal(header(calls[2], "Authorization"), "Bearer A2");
});

test("401 with a refused renewal signs out and reports unauthenticated", async () => {
  respond(json(401, {}), json(401, {}));
  const result = await api.get("/api/workflow/tasks");
  assert.deepEqual(result, { ok: false, error: { kind: "unauthenticated", status: null } });
  assert.equal((globals.localStorage as MemoryStorage).getItem("asbat.tokens"), null);
});

test("no session: no request, unauthenticated", async () => {
  (globals.localStorage as MemoryStorage).removeItem("asbat.tokens");
  respond();
  const result = await api.get("/api/documents");
  assert.deepEqual(result, { ok: false, error: { kind: "unauthenticated", status: null } });
  assert.equal(calls.length, 0);
});

test("403, 404, 429 and 5xx each have their own kind", async () => {
  respond(
    json(403, { detail: "Refused." }),
    json(404, { detail: "Not found." }),
    json(429, { detail: "Slow down." }, { "Retry-After": "42" }),
    new Response("<html>oops</html>", { status: 502 }),
    json(405, { detail: "Method not allowed." }),
  );
  const errors = [];
  for (let index = 0; index < 5; index++) {
    const result = await api.get("/api/documents/1");
    errors.push(result.ok ? null : result.error);
  }
  assert.deepEqual(errors, [
    { kind: "forbidden", status: 403, detail: "Refused." },
    { kind: "not_found", status: 404 },
    { kind: "throttled", status: 429, retryAfter: 42 },
    { kind: "server", status: 502 },
    { kind: "http", status: 405, detail: "Method not allowed." },
  ]);
});

test("an unreachable server is reported, not thrown", async () => {
  respond(new TypeError("fetch failed"));
  assert.deepEqual(await api.get("/api/documents"), { ok: false, error: { kind: "unavailable", status: null } });
});

test("an unreachable server during the token renewal is reported too", async () => {
  respond(json(401, {}), new TypeError("fetch failed"));
  assert.deepEqual(await api.get("/api/documents"), { ok: false, error: { kind: "unavailable", status: null } });
});

test("a programming error is rethrown, never shown as an unreachable server", async () => {
  respond(json(200, {}));
  delete globals.localStorage;
  await assert.rejects(api.get("/api/documents"), ReferenceError);
});

test("a paginated list keeps its page fields and typed results", async () => {
  const page = { count: 3, next: "/api/documents?page=2", previous: null, results: [{ id: 1 }, { id: 2 }] };
  respond(json(200, page));
  const result = await api.page<{ id: number }>("/api/documents", { page: 1 });
  assert.ok(result.ok);
  assert.equal(calls[0].url, "/api/documents?page=1");
  assert.ok(isPaginated(result.data));
  assert.deepEqual(result.data.results.map((row) => row.id), [1, 2]);
  assert.equal(isPaginated([{ id: 1 }]), false);
});

test("download returns the file with its name and type", async () => {
  respond(
    new Response(new Uint8Array([37, 80, 68, 70]), {
      status: 200,
      headers: { "Content-Type": "application/pdf", "Content-Disposition": "attachment; filename*=UTF-8''%D9%87%D9%88%D9%8A%D8%A9.pdf" },
    }),
  );
  const result = await download("/api/documents/7/file");
  assert.ok(result.ok);
  assert.equal(result.data.filename, "هوية.pdf");
  assert.equal(result.data.contentType, "application/pdf");
  assert.equal(result.data.blob.size, 4);
  assert.equal(header(calls[0], "Authorization"), "Bearer A1");
});

test("a refused or missing download is an error, never a file", async () => {
  respond(json(403, { detail: "Refused." }), json(404, { detail: "Missing." }));
  const refused = await download("/api/documents/7/file");
  const missing = await download("/api/documents/8/file");
  assert.deepEqual(refused.ok ? null : refused.error.kind, "forbidden");
  assert.deepEqual(missing.ok ? null : missing.error.kind, "not_found");
});
