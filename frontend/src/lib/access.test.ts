import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";

import { BUNDLES, applyBundle, bundlePlan, filterPermissions, groupByApp, hasBundle, type HeldPermission } from "./access.ts";
import type { Permission, Role } from "./authorization.ts";

const globals = globalThis as unknown as Record<string, unknown>;
let calls: { url: string; body: unknown }[] = [];

function storage() {
  const items = new Map<string, string>();
  return {
    getItem: (key: string) => items.get(key) ?? null,
    setItem: (key: string, value: string) => void items.set(key, value),
    removeItem: (key: string) => void items.delete(key),
  };
}

const perm = (id: number, code: string): Permission => ({ id, code, name_en: code, name_ar: code, description: "", is_active: true });
const role = (code: string, permissions: string[], active = true): Role =>
  ({ id: 7, code, name_en: code, name_ar: code, description: "", is_active: active, permissions, active_assignments: 0, is_template: false, section: "" });

beforeEach(() => {
  globals.localStorage = storage();
  globals.sessionStorage = storage();
  (globals.localStorage as ReturnType<typeof storage>).setItem("asbat.tokens", JSON.stringify({ access: "A", refresh: "R" }));
  calls = [];
  globals.fetch = async (url: string, init: RequestInit = {}) => {
    calls.push({ url, body: init.body ? JSON.parse(String(init.body)) : null });
    return new Response(JSON.stringify({ ...role("bundle-requester", []), id: 9 }), { status: 200, headers: { "Content-Type": "application/json" } });
  };
});

const requester = BUNDLES.find((row) => row.key === "requester")!;
const perms = [perm(1, "workflow.start"), perm(4, "workflow.act"), perm(2, "workflow.view")];

test("plan: missing catalogue codes block, existing role grants only what it lacks", () => {
  assert.deepEqual(bundlePlan(requester, [], [perm(1, "workflow.start")]).missingCodes, ["workflow.act", "workflow.view"]);
  const plan = bundlePlan(requester, [role("bundle-requester", ["workflow.start"])], perms);
  assert.deepEqual([plan.ready, plan.toGrant], [true, ["workflow.act", "workflow.view"]]);
});

test("applying a new bundle creates the role, marks it a template under its section, grants each code, then assigns", async () => {
  const result = await applyBundle({ bundle: requester, labels: { name_ar: "مقدّم", name_en: "Requester", description: "" }, roles: [],
    permissions: perms, user: 5, scopeType: "SELF", organisation: null, unit: null, validUntil: "" });
  assert.equal(result.ok, true);
  assert.deepEqual(calls.map((call) => call.url.replace(/^.*\/api\/authorization/, "")),
    ["/roles", "/roles/9/template", "/roles/9/grant", "/roles/9/grant", "/roles/9/grant", "/assignments"]);
  assert.deepEqual(calls[1].body, { is_template: true, section: "workflow" });
  assert.deepEqual(calls.at(-1)!.body, { role: 9, user: 5, scope_type: "SELF", organisation: null, organisation_unit: null, valid_until: null });
});

test("applying with a missing code writes nothing", async () => {
  const result = await applyBundle({ bundle: requester, labels: { name_ar: "", name_en: "", description: "" }, roles: [],
    permissions: [perm(1, "workflow.start")], user: 5, scopeType: "SELF", organisation: null, unit: null, validUntil: "" });
  assert.deepEqual(result, { ok: false, missing: ["workflow.act", "workflow.view"] });
  assert.equal(calls.length, 0);
});

test("unit scopes send the unit, organisation scopes the organisation", async () => {
  const approver = BUNDLES.find((row) => row.key === "unitApprover")!;
  await applyBundle({ bundle: approver, labels: { name_ar: "", name_en: "", description: "" },
    roles: [{ ...role("bundle-unit-approver", ["workflow.act", "workflow.view"]), is_template: true, section: "workflow" }], permissions: [perm(3, "workflow.act"), perm(2, "workflow.view")],
    user: 5, scopeType: "SUBTREE", organisation: 1, unit: 4, validUntil: "2027-01-01" });
  assert.deepEqual(calls.map((call) => call.url.replace(/^.*\/api\/authorization/, "")), ["/assignments"]);
  assert.deepEqual(calls[0].body, { role: 7, user: 5, scope_type: "SUBTREE", organisation: null, organisation_unit: 4, valid_until: "2027-01-01" });
});

const held = (code: string, active = true): HeldPermission => ({ code, name_ar: code, name_en: code,
  sources: [{ via: "role", role: "r", scope: { type: "SELF", anchor: null }, from_unit: null, conditions: 0, active, inactive_reason: null }] });

test("grouping, search and bundle detection", () => {
  const rows = [held("workflow.start"), held("workflow.act"), held("leaves.view_request"), held("workflow.view")];
  assert.deepEqual(groupByApp(rows).map(([app, items]) => [app, items.length]), [["leaves", 1], ["workflow", 3]]);
  assert.deepEqual(filterPermissions(rows, "VIEW").map((row) => row.code), ["leaves.view_request", "workflow.view"]);
  assert.ok(hasBundle(requester, rows));
  assert.ok(!hasBundle(requester, [held("workflow.start"), held("workflow.view", false)]));
});

test("an existing bundle role not yet a template is tagged once, with its section", async () => {
  const leaves = BUNDLES.find((row) => row.key === "hrLeaves")!;
  await applyBundle({ bundle: leaves, labels: { name_ar: "", name_en: "", description: "" },
    roles: [role("bundle-hr-leaves", leaves.codes)], permissions: leaves.codes.map((code, index) => perm(index + 10, code)), user: 5, scopeType: "SUBTREE", organisation: 1, unit: 4, validUntil: "" });
  assert.deepEqual(calls.map((call) => call.url.replace(/^.*\/api\/authorization/, "")), ["/roles/7/template", "/assignments"]);
  assert.deepEqual(calls[0].body, { is_template: true, section: "leaves" });
});
