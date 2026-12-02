import assert from "node:assert/strict";
import test from "node:test";
import { safeLink } from "./notification-links.ts";

test("a notification only links inside the system", () => {
  assert.equal(safeLink("/halls/bookings/12"), "/halls/bookings/12");
  assert.equal(safeLink("/halls/5?tab=x"), "/halls/5?tab=x");
  assert.equal(safeLink(""), null);
  assert.equal(safeLink(undefined), null);
  assert.equal(safeLink("https://evil.example"), null);
  assert.equal(safeLink("//evil.example/x"), null);
  assert.equal(safeLink("/\\evil.example"), null);
  assert.equal(safeLink("javascript:alert(1)"), null);
});
