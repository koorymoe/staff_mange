import assert from "node:assert/strict";
import test from "node:test";
import { code128Widths, encodable } from "./code128.ts";

test("only printable ASCII can be encoded", () => {
  assert.equal(encodable("13401-001"), true);
  assert.equal(encodable(""), false);
  assert.equal(encodable("مادة"), false);
  assert.throws(() => code128Widths("مادة"));
});

test("a barcode is start, characters, checksum and stop, each symbol 11 modules and stop 13", () => {
  const widths = code128Widths("AB");
  // start + A + B + checksum = 4 symbols of 6 widths, then stop with 7.
  assert.equal(widths.length, 4 * 6 + 7);
  assert.equal(widths.reduce((sum, width) => sum + width, 0), 4 * 11 + 13);
  // start B is 211214; checksum (104 + 33*1 + 34*2) % 103 = 102 → 411131.
  assert.deepEqual(widths.slice(0, 6), [2, 1, 1, 2, 1, 4]);
  assert.deepEqual(widths.slice(18, 24), [4, 1, 1, 1, 3, 1]);
});
