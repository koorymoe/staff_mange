import assert from "node:assert/strict";
import test from "node:test";
import { savedLoginRole } from "./user-types.ts";

test("the login page opens on the last user type, and on employee the first time", () => {
  assert.equal(savedLoginRole(null), "employee");
  assert.equal(savedLoginRole("student"), "student");
  assert.equal(savedLoginRole("hacker"), "employee");
});
