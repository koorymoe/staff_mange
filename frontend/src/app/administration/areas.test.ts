import assert from "node:assert/strict";
import { test } from "node:test";

import { areasFor } from "./areas.ts";

const keys = (items: readonly { key: string }[]) => items.map((item) => item.key);

test("an employee with no codes sees no administration card", () => {
  assert.deepEqual(keys(areasFor(new Set<string>(), false)), []);
  assert.deepEqual(keys(areasFor(null, false)), []);
});

test("each card follows its section's codes", () => {
  assert.deepEqual(keys(areasFor(new Set(["hr.view_personalrecord"]), false)), ["hr"]);
  assert.deepEqual(keys(areasFor(new Set(["commendations.view_commendation"]), false)), ["hr"]);
  assert.deepEqual(keys(areasFor(new Set(["assignments.view_assignment"]), false)), ["tasks"]);
  assert.deepEqual(keys(areasFor(new Set(["archive.view_letter"]), false)), ["archive"]);
  assert.deepEqual(keys(areasFor(new Set(["procurement.request_purchase"]), false)), ["inventory"]);
  assert.deepEqual(keys(areasFor(new Set(["inventory.view_stock"]), false)), ["inventory"]);
  assert.deepEqual(keys(areasFor(new Set(["organisation.view_structure"]), false)), ["structure"]);
  // صلاحيات تعديل الهيكل وحدها لا تُظهره؛ يلزم «عرض الهيكل التنظيمي».
  assert.deepEqual(keys(areasFor(new Set(["organisation.assign_position", "organisation.view_organisationunit"]), false)), []);
});

test("a superuser sees every section card without holding its codes", () => {
  const shown = keys(areasFor(new Set<string>(), true));
  for (const key of ["hr", "tasks", "archive", "inventory", "structure"]) assert.ok(shown.includes(key), key);
});