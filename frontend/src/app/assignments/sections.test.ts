import assert from "node:assert/strict";
import test from "node:test";
import { taskSectionFromPath, visibleTaskSections } from "./sections.ts";

const keys = (rows: { key: string }[]) => rows.map((row) => row.key);

test("every employee sees receiving and follow-up, the rest follow their permission", () => {
  assert.deepEqual(keys(visibleTaskSections(new Set(), false)), ["dashboard", "mine", "review", "workflow", "calendar"]);
  assert.ok(keys(visibleTaskSections(new Set(["assignments.create_assignment"]), false)).includes("outgoing"));
  assert.equal(visibleTaskSections(null, true).length, 9);
});

test("the section follows the path", () => {
  assert.equal(taskSectionFromPath("/assignments"), "dashboard");
  assert.equal(taskSectionFromPath("/assignments/12"), "dashboard");
  assert.equal(taskSectionFromPath("/assignments/mine"), "mine");
  assert.equal(taskSectionFromPath("/assignments/recurring/3"), "outgoing");
  assert.equal(taskSectionFromPath("/archive"), null);
});
