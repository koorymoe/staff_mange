import assert from "node:assert/strict";
import test from "node:test";
import { canAddItem, canEditDraft, canSeeCost } from "./access.ts";

const me = { id: 7, permissions: new Set(["inventory.create_document"]), superuser: false };
const head = { id: 9, permissions: new Set(["inventory.approve_document", "inventory.view_stock"]), superuser: false };
const employee = { id: 11, permissions: new Set<string>(["procurement.request_purchase"]), superuser: false };
const draft = { state: "DRAFT", source: "", created_by: 7 };

test("prices show only to a holder of an inventory permission", () => {
  assert.equal(canSeeCost(me), true);
  assert.equal(canSeeCost(employee), false);
  assert.equal(canSeeCost({ id: 1, permissions: null, superuser: true }), true);
});

test("adding an item needs manage_catalogue", () => {
  assert.equal(canAddItem(head), false);
  assert.equal(canAddItem({ ...head, permissions: new Set(["inventory.manage_catalogue"]) }), true);
});

test("a draft is edited or deleted only by its writer, while it is a draft from no other source", () => {
  assert.equal(canEditDraft(draft, me), true);
  assert.equal(canEditDraft(draft, head), false);
  assert.equal(canEditDraft({ ...draft, state: "APPROVED" }, me), false);
  assert.equal(canEditDraft({ ...draft, source: "PO-12" }, me), false);
  assert.equal(canEditDraft(draft, { ...me, permissions: new Set<string>() }), false);
});

test("can is true for any one of the codes, and always for a superuser", async () => {
  const { can } = await import("./access.ts");
  assert.equal(can(head, "inventory.create_document", "inventory.approve_document"), true);
  assert.equal(can(employee, "inventory.create_document"), false);
  assert.equal(can({ id: 1, permissions: null, superuser: true }, "anything"), true);
});
