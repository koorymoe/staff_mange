import assert from "node:assert/strict";
import test from "node:test";
import { hasPermission, permissionsOf } from "./permissions.ts";

test("permissions come from the user's list, and a missing list means none known", () => {
  const known = permissionsOf({ permissions: ["hr.view_employee"] } as never);
  assert.equal(hasPermission(known, "hr.view_employee"), true);
  assert.equal(hasPermission(known, "hr.change_employee"), false);
  assert.equal(permissionsOf({} as never), null);
  assert.equal(hasPermission(null, "hr.view_employee"), false);
});
