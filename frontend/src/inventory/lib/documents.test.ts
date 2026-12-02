import assert from "node:assert/strict";
import test from "node:test";
import { KINDS, usableLocations } from "./documents.ts";

const place = (id: number, warehouse: number, is_active = true, is_approved = true) => ({ id, warehouse, code: `L${id}`, name: `موقع ${id}`, is_active, is_approved });

test("a line can only be put in an active, approved location of the document's own warehouse", () => {
  const places = [place(1, 1), place(2, 2), place(3, 1, false), place(4, 1, true, false), place(5, 1)];
  assert.deepEqual(usableLocations(places, "1").map((row) => row.id), [1, 5]);
  assert.deepEqual(usableLocations(places, ""), []);
});

test("only the documents that bring stock into a warehouse ask where it goes", () => {
  const asking = KINDS.filter((kind) => kind.columns.includes("location")).map((kind) => kind.slug);
  assert.deepEqual(asking, ["receipt", "return"]);
});
