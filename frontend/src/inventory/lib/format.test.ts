import assert from "node:assert/strict";
import test from "node:test";
import { docTone, money, qty, requestTone } from "./format.ts";

test("numbers use Western digits with grouping, and blanks show a dash", () => {
  assert.equal(qty("85000"), "85,000");
  assert.equal(qty(1.23456), "1.235");
  assert.equal(money(1250.5), "1,250.5");
  assert.equal(qty(null), "—");
  assert.equal(money(""), "—");
});

test("each state has its tone", () => {
  assert.equal(docTone("APPROVED"), "green");
  assert.equal(docTone("CANCELLED"), "red");
  assert.equal(docTone("DRAFT"), "gold");
  assert.equal(requestTone("ORDERED"), "blue");
  assert.equal(requestTone("WITHDRAWN"), "gray");
});
