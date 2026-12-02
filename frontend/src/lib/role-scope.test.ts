import assert from "node:assert/strict";
import test from "node:test";
import { selfScopeMisses } from "./role-scope.ts";

test("a self scope warns when the role holds hall permissions, which only a unit scope covers", () => {
  assert.equal(selfScopeMisses(["halls.book_hall", "halls.view_booking"], "SELF"), true);
  assert.equal(selfScopeMisses(["halls.book_hall"], "UNIT"), false);
  assert.equal(selfScopeMisses(["halls.book_hall"], "GLOBAL"), false);
  assert.equal(selfScopeMisses(["workflow.start", "workflow.act"], "SELF"), false);
  assert.equal(selfScopeMisses([], "SELF"), false);
});
