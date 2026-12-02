import assert from "node:assert/strict";
import { test } from "node:test";

import type { PermissionSection } from "./authorization.ts";
import { outside, searchSections, sectionState, toggleSection } from "./permission-tree.ts";

const perm = (id: number, code: string, name_ar: string) => ({ id, code, name_en: code, name_ar, description: "", is_active: true });
const SECTIONS: PermissionSection[] = [
  { section: "inventory", label: "المخزن", count: 2, permissions: [perm(1, "inventory.view_stock", "عرض الرصيد"), perm(2, "inventory.approve_document", "اعتماد مستند")] },
  { section: "archive", label: "الأرشيف", count: 1, permissions: [perm(3, "archive.view_letter", "عرض كتاب")] },
];

test("a section is all, some or none of what is chosen", () => {
  assert.equal(sectionState(SECTIONS[0], ["inventory.view_stock", "inventory.approve_document"]), "all");
  assert.equal(sectionState(SECTIONS[0], ["inventory.view_stock"]), "some");
  assert.equal(sectionState(SECTIONS[0], ["archive.view_letter"]), "none");
});

test("choosing a whole section adds its codes once, and clearing it keeps the others", () => {
  assert.deepEqual(toggleSection(["inventory.view_stock", "archive.view_letter"], SECTIONS[0], true),
    ["inventory.view_stock", "archive.view_letter", "inventory.approve_document"]);
  assert.deepEqual(toggleSection(["inventory.view_stock", "archive.view_letter"], SECTIONS[0], false), ["archive.view_letter"]);
});

test("search matches the Arabic name, the code or the section, and drops empty sections", () => {
  assert.deepEqual(searchSections(SECTIONS, "اعتماد").map((s) => [s.section, s.permissions.map((p) => p.code)]), [["inventory", ["inventory.approve_document"]]]);
  assert.deepEqual(searchSections(SECTIONS, "VIEW_LETTER").map((s) => s.section), ["archive"]);
  assert.deepEqual(searchSections(SECTIONS, "المخزن")[0].permissions.length, 2);
  assert.equal(searchSections(SECTIONS, "  ").length, 2);
});

test("codes the role holds outside every section are kept, so an inactive one never disappears", () => {
  assert.deepEqual(outside(SECTIONS, ["inventory.view_stock", "old.retired_code"]), ["old.retired_code"]);
});