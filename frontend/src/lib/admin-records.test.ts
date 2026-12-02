import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";

import { auditApi, cleanFilters, groupPolicies, policiesApi, policyState, type ManagedPolicy } from "./admin-records.ts";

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

const policy = (id: number, code: string, version: number, extra: Partial<ManagedPolicy> = {}): ManagedPolicy => ({
  id, code, version, title: code, content: "", is_required: true, is_active: true, published_at: null, created_at: "", acceptance_count: 0, ...extra,
});

test("calls the real policy and audit routes with their methods", async () => {
  await policiesApi.list();
  await policiesApi.create({ code: "conduct", title: "C", content: "T", is_required: true });
  await policiesApi.edit(4, { title: "D" });
  await policiesApi.publish(4);
  await policiesApi.nextVersion(4);
  await policiesApi.suspend(4);
  await policiesApi.reactivate(4);
  await auditApi.entries({ action: "UPDATE", target_type: "", from: "2026-10-01", page: 2 });
  await auditApi.filters();
  assert.deepEqual(calls.map(({ url, init }) => `${init.method} ${url}`), [
    "GET /api/accounts/policies",
    "POST /api/accounts/policies",
    "PATCH /api/accounts/policies/4",
    "POST /api/accounts/policies/4/publish",
    "POST /api/accounts/policies/4/next-version",
    "POST /api/accounts/policies/4/suspend",
    "POST /api/accounts/policies/4/reactivate",
    "GET /api/audit/entries?action=UPDATE&from=2026-10-01&page=2",
    "GET /api/audit/filters",
  ]);
});

test("versions are grouped by policy, newest first", () => {
  const groups = groupPolicies([policy(1, "privacy", 1), policy(3, "conduct", 2), policy(2, "conduct", 1)]);
  assert.deepEqual(groups.map((group) => [group.code, group.versions.map((row) => row.version)]), [["conduct", [2, 1]], ["privacy", [1]]]);
});

test("a version is a draft, published, or suspended", () => {
  assert.equal(policyState(policy(1, "a", 1)), "draft");
  assert.equal(policyState(policy(1, "a", 1, { published_at: "2026-10-01T00:00:00Z" })), "published");
  assert.equal(policyState(policy(1, "a", 1, { is_active: false, published_at: "2026-10-01T00:00:00Z" })), "suspended");
});

test("empty filters are not sent", () => {
  assert.deepEqual(cleanFilters({ action: "", actor: undefined, from: "2026-01-01" }), { from: "2026-01-01" });
});

test("times read as relative to now", async () => {
  const { relativeTime } = await import("./relative-time.ts");
  const now = new Date("2026-10-13T12:00:00Z");
  assert.equal(relativeTime("2026-10-13T11:55:00Z", "en", now), "5 minutes ago");
  assert.equal(relativeTime("2026-10-12T12:00:00Z", "en", now), "yesterday");
  assert.ok(relativeTime("2026-10-13T11:00:00Z", "ar", now).length > 0);
});
