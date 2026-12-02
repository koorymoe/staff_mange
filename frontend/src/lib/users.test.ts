import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";

import { USER_CODES, canViewUsers, createPayload, userFieldErrors, userMessage, userOffers, usersApi, type NewUser } from "./users.ts";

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

function respond(...bodies: [number, unknown][]) {
  calls = [];
  globals.fetch = async (url: string, init: RequestInit = {}) => {
    calls.push({ url, init });
    const [status, body] = bodies.shift()!;
    return new Response(body === undefined ? null : JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
  };
}

beforeEach(() => {
  globals.localStorage = storage();
  globals.sessionStorage = storage();
  (globals.localStorage as ReturnType<typeof storage>).setItem("asbat.tokens", JSON.stringify({ access: "A", refresh: "R" }));
});

const TEXTS = { denied: "D", notFound: "N", throttled: "T", serverError: "S", unavailable: "U", failed: "F" };
const BLANK: NewUser = {
  username: "u", email: "", first_name: "", last_name: "", display_name: "", student_number: "", employee_number: "", user_types: [], phone: "", phone_country: null,
};

test("calls the real accounts routes with their methods", async () => {
  const page = { count: 0, next: null, previous: null, results: [] };
  respond([200, page], [200, []], [201, {}], [204, undefined], [200, {}], [200, {}]);
  await usersApi.page({ page: 2, search: "ali" });
  await usersApi.types();
  await usersApi.create(BLANK);
  await usersApi.setPassword(7, "secret-value");
  await usersApi.activate(7);
  await usersApi.deactivate(7);
  assert.deepEqual(calls.map(({ url, init }) => `${init.method} ${url}`), [
    "GET /api/accounts/users?page=2&search=ali",
    "GET /api/accounts/user-types",
    "POST /api/accounts/users",
    "POST /api/accounts/users/7/set-password",
    "POST /api/accounts/users/7/activate",
    "POST /api/accounts/users/7/deactivate",
  ]);
  assert.deepEqual(JSON.parse(String(calls[3].init.body)), { password: "secret-value" });
});

test("a creation never sends staff or superuser flags, nor a blank password", () => {
  const payload = createPayload({ ...BLANK, username: "  new.user ", password: "", email: " a@example.com ", user_types: ["student"] });
  assert.equal(payload.username, "new.user");
  assert.equal(payload.email, "a@example.com");
  assert.equal("password" in payload, false);
  assert.equal("is_staff" in payload || "is_superuser" in payload, false);
});

test("offers follow /me's codes; nothing without them", () => {
  assert.equal(canViewUsers(null), false);
  assert.deepEqual(userOffers(null), { add: false, setPassword: false, activation: false });
  assert.deepEqual(userOffers(new Set([USER_CODES.view])), { add: false, setPassword: false, activation: true });
  assert.deepEqual(userOffers(new Set([USER_CODES.view, USER_CODES.add, USER_CODES.setPassword])), {
    add: true, setPassword: true, activation: true,
  });
});

test("a refusal shows the backend's reason when it gives one", () => {
  assert.equal(userMessage({ kind: "forbidden", status: 403, detail: "An active superuser only." }, TEXTS), "An active superuser only.");
  assert.equal(userMessage({ kind: "forbidden", status: 403 }, TEXTS), "D");
  assert.equal(userMessage({ kind: "not_found", status: 404 }, TEXTS), "N");
  assert.equal(userMessage({ kind: "unavailable", status: null }, TEXTS), "U");
});

test("field messages land on the form's fields; the rest is general", async () => {
  respond([400, { username: ["Taken."], password: ["Too short."], user_types: ["No such type: x"], non_field_errors: ["Bad."] }]);
  const result = await usersApi.create({ ...BLANK, user_types: ["x"] });
  assert.ok(!result.ok);
  assert.deepEqual(userFieldErrors(result.error), {
    fields: { username: "Taken.", password: "Too short.", user_types: "No such type: x" },
    general: ["Bad."],
  });
});
