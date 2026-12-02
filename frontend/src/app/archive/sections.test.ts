import assert from "node:assert/strict";
import test from "node:test";
import { archiveSectionFromPath, archiveSectionsFor } from "./sections.ts";

const keys = (rows: { key: string }[]) => rows.map((row) => row.key);

test("open sections for everyone, the rest need one of their codes", () => {
  assert.deepEqual(keys(archiveSectionsFor(null)), ["overview", "referrals", "search"]);
  assert.ok(keys(archiveSectionsFor(["archive.register_incoming"])).includes("letters"));
  assert.ok(!keys(archiveSectionsFor(["archive.register_incoming"])).includes("map"));
  assert.equal(archiveSectionsFor([], true).length, 7);
});

test("a letter page belongs to letters", () => {
  assert.equal(archiveSectionFromPath("/archive"), "overview");
  assert.equal(archiveSectionFromPath("/archive/12"), "letters");
  assert.equal(archiveSectionFromPath("/archive/referrals"), "referrals");
  assert.equal(archiveSectionFromPath("/assignments"), null);
});
