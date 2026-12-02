import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";

import { currentMembers, defaultVersion, moveTargets, organisationApi, unitTree, type Membership, type Unit, type Version } from "./organisation.ts";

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
    return new Response("[]", { status: 200, headers: { "Content-Type": "application/json" } });
  };
});

const unit = (id: number, parent: number | null, name: string): Unit => ({
  id, parent, name_en: name, name_ar: null, code: name.toLowerCase(), structure_version: 1, unit_type: 1, is_active: true, sort_order: 0,
  requires_head: false, requires_official_email: false, official_email: "",
});

test("calls the real organisation routes with their methods", async () => {
  await organisationApi.units(3);
  await organisationApi.createUnit({ structure_version: 3, unit_type: 1, parent: null, code: "x", name_en: "X", name_ar: "" });
  await organisationApi.renameUnit(5, { name_en: "Y" });
  await organisationApi.setUnitActive(5, false);
  await organisationApi.moveUnit(5, 2);
  await organisationApi.activateVersion(3);
  await organisationApi.assign({ user: 9, position: 4, start_date: "2026-10-01", assignment_type: "REGULAR" });
  await organisationApi.endAssignment(8, "2026-12-31");
  await organisationApi.cancelAssignment(8, "Error.");
  assert.deepEqual(calls.map(({ url, init }) => `${init.method} ${url}`), [
    "GET /api/organisation/units?structure_version=3",
    "POST /api/organisation/units",
    "PATCH /api/organisation/units/5",
    "POST /api/organisation/units/5/deactivate",
    "POST /api/organisation/units/5/move",
    "POST /api/organisation/versions/3/activate",
    "POST /api/organisation/assignments",
    "POST /api/organisation/assignments/8/end",
    "POST /api/organisation/assignments/8/cancel",
  ]);
  assert.deepEqual(JSON.parse(String(calls[4].init.body)), { parent: 2 });
});

test("the tree puts each parent before its children, siblings by display order then entry order", () => {
  const rows = unitTree([unit(3, 1, "Science"), unit(1, null, "Root"), unit(2, 1, "Arts"), unit(4, 3, "Physics"), unit(5, 99, "Orphan")]);
  assert.deepEqual(rows.map((row) => `${row.depth}:${row.unit.name_en}`), ["0:Root", "1:Arts", "1:Science", "2:Physics", "0:Orphan"]);
  const reordered = unitTree([{ ...unit(2, 1, "Arts"), sort_order: 20 }, { ...unit(3, 1, "Science"), sort_order: 10 }, unit(1, null, "Root")]);
  assert.deepEqual(reordered.map((row) => row.unit.name_en), ["Root", "Science", "Arts"]);
});

test("a unit is never moved under itself or its own subtree", () => {
  const units = [unit(1, null, "Root"), unit(2, 1, "College"), unit(3, 2, "Dept"), unit(4, 1, "Other")];
  assert.deepEqual(moveTargets(units, 2).map((row) => row.id), [1, 4]);
});

test("the active version is shown first, else the newest", () => {
  const version = (id: number, is_active: boolean): Version => ({ id, organisation: 1, name_en: "v", name_ar: null, effective_from: "2026-01-01", effective_to: null, is_active });
  assert.equal(defaultVersion([version(2, false), version(1, true)])?.id, 1);
  assert.equal(defaultVersion([version(2, false)])?.id, 2);
  assert.equal(defaultVersion([]), null);
});


test("current members: active, started, not ended, unique and sorted", () => {
  const row = (id: number, name: string, extra: Partial<Membership> = {}): Membership => ({
    id, person: { user_id: id, username: name, name }, organisation_unit: { id: 1, code: "u", name_en: "U", name_ar: null },
    membership_type: { id: 1, code: "p", name_en: "P", name_ar: null, is_primary: true }, start_date: "2026-01-01", end_date: null,
    note: "", is_active: true, cancelled_at: null, cancellation_reason: "", ...extra,
  });
  const rows = [row(1, "zaid"), row(2, "ali"), row(1, "zaid"), row(3, "ended", { end_date: "2026-02-01" }),
    row(4, "future", { start_date: "2027-01-01" }), row(5, "cancelled", { is_active: false })];
  assert.deepEqual(currentMembers(rows, "2026-06-01").map((person) => person.name), ["ali", "zaid"]);
});
