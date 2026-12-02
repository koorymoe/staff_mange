import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";

import { anchorFor, assignmentPayload, authorizationApi, conditionParams, label, permissionChanges } from "./authorization.ts";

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

test("calls the real authorization routes with their methods", async () => {
  await authorizationApi.permissions();
  await authorizationApi.roles();
  await authorizationApi.createRole({ code: "registry", name_en: "Registry", name_ar: "", description: "" });
  await authorizationApi.grant(3, 9);
  await authorizationApi.withdraw(3, 9);
  await authorizationApi.setRoleActive(3, false);
  await authorizationApi.setRoleActive(3, true);
  await authorizationApi.assignments({ user: 5, is_active: true });
  await authorizationApi.assign({ role: 3, user: 5, scope_type: "SELF" });
  await authorizationApi.revoke(11, "Left.");
  await authorizationApi.anchors();
  assert.deepEqual(calls.map(({ url, init }) => `${init.method} ${url}`), [
    "GET /api/authorization/permissions",
    "GET /api/authorization/roles",
    "POST /api/authorization/roles",
    "POST /api/authorization/roles/3/grant",
    "POST /api/authorization/roles/3/withdraw",
    "POST /api/authorization/roles/3/deactivate",
    "POST /api/authorization/roles/3/activate",
    "GET /api/authorization/assignments?user=5&is_active=true",
    "POST /api/authorization/assignments",
    "POST /api/authorization/assignments/11/revoke",
    "GET /api/authorization/scope-anchors",
  ]);
  assert.deepEqual(JSON.parse(String(calls[3].init.body)), { permission: 9 });
  assert.deepEqual(JSON.parse(String(calls[9].init.body)), { reason: "Left." });
});

test("an assignment sends only the anchor its scope takes", () => {
  assert.equal(anchorFor("SELF"), null);
  assert.equal(anchorFor("GLOBAL"), null);
  assert.equal(anchorFor("ORGANISATION"), "organisation");
  assert.equal(anchorFor("SUBTREE"), "unit");
  assert.deepEqual(assignmentPayload({ role: 1, user: 2, scopeType: "SELF", anchor: 7, validUntil: "" }), { role: 1, user: 2, scope_type: "SELF" });
  assert.deepEqual(assignmentPayload({ role: 1, user: 2, scopeType: "UNIT", anchor: 7, validUntil: "2027-01-31" }), {
    role: 1, user: 2, scope_type: "UNIT", organisation_unit: 7, valid_until: "2027-01-31",
  });
  assert.deepEqual(assignmentPayload({ role: 1, user: 2, scopeType: "ORGANISATION", anchor: 4, validUntil: "" }), {
    role: 1, user: 2, scope_type: "ORGANISATION", organisation: 4,
  });
});

test("saving a role's permissions grants the new and withdraws the removed only", () => {
  assert.deepEqual(permissionChanges(["a", "b"], ["b", "c"]), { grant: ["c"], withdraw: ["a"] });
  assert.deepEqual(permissionChanges(["a"], ["a"]), { grant: [], withdraw: [] });
});

test("names follow the language, falling back to English", () => {
  assert.equal(label({ name_en: "Registry", name_ar: "التسجيل" }, "ar"), "التسجيل");
  assert.equal(label({ name_en: "Registry", name_ar: "" }, "ar"), "Registry");
  assert.equal(label({ name_en: "Registry", name_ar: "التسجيل" }, "en"), "Registry");
});

test("conditionParams builds what the server validates and drops empty limits", () => {
  const base = { relation: "same_unit", field: " profile ", owner: "user", allowed: "draft, ,sent", startTime: "", endTime: "", startDate: "", endDate: "", weekdays: [] };
  assert.deepEqual(conditionParams({ ...base, type: "ORG_RELATION" }), { relation: "same_unit" });
  assert.deepEqual(conditionParams({ ...base, type: "OWNERSHIP" }), { field: "profile", owner: "user" });
  assert.deepEqual(conditionParams({ ...base, type: "RESOURCE_STATE" }), { field: "profile", allowed: ["draft", "sent"] });
  assert.deepEqual(conditionParams({ ...base, type: "TIME_WINDOW", startTime: "08:00", weekdays: [3, 0] }), { start_time: "08:00", weekdays: [0, 3] });
});

test("sections and templates call their routes, and a template sends its section", async () => {
  await authorizationApi.sections();
  await authorizationApi.setTemplate(3, true, "inventory");
  assert.deepEqual(calls.map(({ url, init }) => `${init.method} ${url}`), [
    "GET /api/authorization/permissions/sections",
    "POST /api/authorization/roles/3/template",
  ]);
  assert.deepEqual(JSON.parse(String(calls[1].init.body)), { is_template: true, section: "inventory" });
});