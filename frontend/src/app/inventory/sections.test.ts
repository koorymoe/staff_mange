import assert from "node:assert/strict";
import test from "node:test";
import { INVENTORY_GROUPS, INVENTORY_NEEDS, inventoryGroupsFor } from "./sections.ts";

const pages = (codes: string[], superuser = false) => inventoryGroupsFor(codes, superuser).flatMap((group) => group.pages.map((page) => page.href));

test("every inventory page except the dashboard names the codes that open it", () => {
  for (const page of INVENTORY_GROUPS.flatMap((group) => group.pages).slice(1)) {
    assert.ok(INVENTORY_NEEDS[page.href.slice("/inventory/".length)]?.length, page.href);
  }
});

test("a viewer sees items, documents and reports, not settings, counts or movements", () => {
  const shown = pages(["inventory.view_stock"]);
  assert.ok(shown.includes("/inventory/items"));
  assert.ok(shown.includes("/inventory/reports/assets"));
  assert.ok(!shown.includes("/inventory/settings/warehouses"));
  assert.ok(!shown.includes("/inventory/counts"));
  assert.ok(!shown.includes("/inventory/documents/receipt"));
});

test("a purchase requester sees only the dashboard and requests, and empty groups drop", () => {
  assert.deepEqual(pages(["procurement.request_purchase"]), ["/inventory", "/inventory/procurement/requests"]);
  assert.deepEqual(inventoryGroupsFor(["procurement.request_purchase"]).map((group) => group.key), ["dashboard", "procurement"]);
});

test("a superuser sees every page", () => {
  assert.equal(pages([], true).length, INVENTORY_GROUPS.flatMap((group) => group.pages).length);
});

test("create and edit forms need the action's own code, even by direct link", async () => {
  const { canOpenInventoryForm } = await import("./sections.ts");
  assert.equal(canOpenInventoryForm("/inventory/items/new", ["inventory.view_stock"]), false);
  assert.equal(canOpenInventoryForm("/inventory/items/4/edit", ["inventory.manage_catalogue"]), true);
  assert.equal(canOpenInventoryForm("/inventory/procurement/orders/new", ["procurement.view_order"]), false);
  assert.equal(canOpenInventoryForm("/inventory/procurement/requests/new", ["procurement.request_purchase"]), true);
  assert.equal(canOpenInventoryForm("/inventory/items", []), true);
  assert.equal(canOpenInventoryForm("/inventory/procurement/orders/new", [], true), true);
});
