import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";

import {
  CONTACT_METHOD_CODES,
  canView,
  changesFrom,
  contactMethodsApi,
  failureOf,
  fieldErrors,
  listLoad,
  messageFor,
  offersFor,
  sortMethods,
  typeName,
  type ContactMethod,
} from "./contact-methods.ts";

const globals = globalThis as unknown as Record<string, unknown>;
let calls: { url: string; init: RequestInit }[] = [];

function storage() {
  const items = new Map<string, string>();
  return { getItem: (key: string) => items.get(key) ?? null, setItem: (key: string, value: string) => void items.set(key, value), removeItem: (key: string) => void items.delete(key) };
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

const EMAIL = { id: 1, code: "email", name_en: "Email", name_ar: "بريد", is_active: true };
const OTHER = { id: 2, code: "telegram", name_en: "Telegram", name_ar: null, is_active: true };

function method(overrides: Partial<ContactMethod> = {}): ContactMethod {
  return {
    id: 10, profile: 3, contact_method_type: EMAIL, value: "a@example.com", phone_number: null,
    resolved_value: "a@example.com", is_active: true, created_at: "", updated_at: "", ...overrides,
  };
}

test("calls the real contact_types routes with their methods", async () => {
  respond([200, []], [200, []], [201, method()], [200, method()], [200, method({ is_active: false })], [200, method()]);
  await contactMethodsApi.list();
  await contactMethodsApi.types();
  await contactMethodsApi.create({ contact_method_type: 1, value: "a@example.com" });
  await contactMethodsApi.update(10, { value: "b@example.com" });
  await contactMethodsApi.deactivate(10);
  await contactMethodsApi.reactivate(10);
  assert.deepEqual(
    calls.map(({ url, init }) => `${init.method} ${url}`),
    [
      "GET /api/contact-methods",
      "GET /api/contact-methods/types",
      "POST /api/contact-methods",
      "PATCH /api/contact-methods/10",
      "DELETE /api/contact-methods/10",
      "POST /api/contact-methods/10/reactivate",
    ],
  );
  assert.deepEqual(JSON.parse(String(calls[2].init.body)), { contact_method_type: 1, value: "a@example.com" });
});

test("offers only what /me reports, and nothing when it reports nothing", () => {
  assert.deepEqual(offersFor(null), { add: false, change: false, deactivate: false });
  assert.deepEqual(offersFor(new Set([CONTACT_METHOD_CODES.view])), { add: false, change: false, deactivate: false });
  assert.deepEqual(
    offersFor(new Set([CONTACT_METHOD_CODES.add, CONTACT_METHOD_CODES.change, CONTACT_METHOD_CODES.deactivate])),
    { add: true, change: true, deactivate: true },
  );
});

test("an edit sends only what changed, and never a phone-linked value", () => {
  assert.deepEqual(changesFrom(method(), { contact_method_type: 1, value: "a@example.com" }), {});
  assert.deepEqual(changesFrom(method(), { contact_method_type: 2, value: " b@example.com " }), { contact_method_type: 2, value: "b@example.com" });
  const phone = method({ value: "", phone_number: 5, resolved_value: "07801234567" });
  assert.deepEqual(changesFrom(phone, { contact_method_type: 2, value: "typed" }), { contact_method_type: 2 });
});

test("type names follow the language, falling back to English", () => {
  assert.equal(typeName(EMAIL, "ar"), "بريد");
  assert.equal(typeName(OTHER, "ar"), "Telegram");
  assert.equal(typeName(EMAIL, "en"), "Email");
});

test("active methods come first, keeping the backend's order within each group", () => {
  const rows = [method({ id: 1, is_active: false }), method({ id: 2 }), method({ id: 3, is_active: false }), method({ id: 4 })];
  assert.deepEqual(sortMethods(rows).map((row) => row.id), [2, 4, 1, 3]);
});

const TEXTS = { denied: "D", notFound: "N", throttled: "T", serverError: "S", unavailable: "U", failed: "F" };

test("each failure has its sentence; a 400 shows the backend's own message", () => {
  assert.equal(messageFor({ kind: "validation", status: 400, fields: {}, detail: "Exactly one.", code: "value_or_phone" }, TEXTS), "Exactly one.");
  assert.equal(messageFor({ kind: "validation", status: 400, fields: {} }, TEXTS), "F");
  assert.equal(messageFor({ kind: "forbidden", status: 403 }, TEXTS), "D");
  assert.equal(messageFor({ kind: "not_found", status: 404 }, TEXTS), "N");
  assert.equal(messageFor({ kind: "throttled", status: 429, retryAfter: 3 }, TEXTS), "T");
  assert.equal(messageFor({ kind: "server", status: 500 }, TEXTS), "S");
  assert.equal(messageFor({ kind: "unavailable", status: null }, TEXTS), "U");
});

test("field messages land on their fields; the rest is general", () => {
  assert.deepEqual(
    fieldErrors({ kind: "validation", status: 400, fields: { value: ["Enter a valid email address."], contact_method_type: ["No such type."], phone_number: ["Not yours."] } }),
    { type: "No such type.", value: "Enter a valid email address.", general: ["Not yours."] },
  );
  assert.deepEqual(fieldErrors({ kind: "forbidden", status: 403 }), { general: [] });
  assert.deepEqual(fieldErrors(null), { general: [] });
});

test("a refused deactivation comes back as forbidden, a vanished row as not found", async () => {
  respond([403, { detail: "Refused." }], [404, { detail: "Not found." }]);
  const refused = await contactMethodsApi.deactivate(10);
  const missing = await contactMethodsApi.reactivate(11);
  assert.equal(refused.ok ? null : refused.error.kind, "forbidden");
  assert.equal(missing.ok ? null : missing.error.kind, "not_found");
});

test("a 400 from the contact_types rules keeps its fields and message", async () => {
  respond([400, { value: ["Enter a valid email address."] }], [400, { detail: ["Give either a value or a phone."], code: "value_or_phone" }]);
  const invalid = await contactMethodsApi.create({ contact_method_type: 1, value: "nope" });
  const rule = await contactMethodsApi.create({ contact_method_type: 1, value: "" });
  assert.deepEqual(invalid.ok ? null : fieldErrors(invalid.error).value, "Enter a valid email address.");
  assert.equal(rule.ok ? null : messageFor(rule.error, TEXTS), "Give either a value or a phone.");
});


test("without the view code the page asks nothing and says so, rather than showing an empty list", () => {
  assert.equal(canView(null), false);
  assert.equal(canView(new Set()), false);
  assert.equal(canView(new Set([CONTACT_METHOD_CODES.add])), false);
  assert.equal(canView(new Set([CONTACT_METHOD_CODES.view])), true);
});

test("an empty list is ready with no rows, and no active types still loads", async () => {
  respond([200, []], [200, []]);
  const state = listLoad(await contactMethodsApi.list(), await contactMethodsApi.types(), TEXTS);
  assert.deepEqual(state, { status: "ready", methods: [], types: [] });
});

test("the list's first failure decides the page state", async () => {
  respond([403, { detail: "Refused." }], [200, []]);
  assert.deepEqual(listLoad(await contactMethodsApi.list(), await contactMethodsApi.types(), TEXTS), { status: "denied" });
  respond([200, []], [503, {}]);
  assert.deepEqual(listLoad(await contactMethodsApi.list(), await contactMethodsApi.types(), TEXTS), { status: "unavailable", message: "S" });
});

test("a failed token renewal while loading sends the page to sign-in", async () => {
  respond([401, {}], [401, {}], [200, []]);
  const methods = await contactMethodsApi.list();
  const types = await contactMethodsApi.types();
  assert.deepEqual(listLoad(methods, types, TEXTS), { status: "signedOut" });
  assert.equal(calls[1].url, "/api/auth/token/refresh");
  assert.equal((globals.localStorage as ReturnType<typeof storage>).getItem("asbat.tokens"), null);
});

test("a refused action shows its sentence; an ended session goes to sign-in", async () => {
  respond([403, { detail: "Refused." }], [401, {}], [401, {}]);
  const refused = await contactMethodsApi.update(10, { value: "x" });
  assert.deepEqual(refused.ok ? null : failureOf(refused.error, TEXTS), { signedOut: false, text: "D" });
  const ended = await contactMethodsApi.deactivate(10);
  assert.deepEqual(ended.ok ? null : failureOf(ended.error, TEXTS), { signedOut: true });
});

test("a 400 on an action keeps the backend's field messages for the form", async () => {
  respond([400, { value: ["Enter a valid email address."], non_field_errors: ["This person already has this contact method."] }]);
  const result = await contactMethodsApi.create({ contact_method_type: 1, value: "nope" });
  assert.ok(!result.ok);
  assert.deepEqual(fieldErrors(result.error), {
    type: undefined, value: "Enter a valid email address.", general: ["This person already has this contact method."],
  });
});
