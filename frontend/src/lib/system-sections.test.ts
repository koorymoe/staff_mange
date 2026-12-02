import assert from "node:assert/strict";
import { test } from "node:test";

import { PERMISSIONS } from "./permissions.ts";
import { canSeeSystem } from "./system-sections.ts";

test("the settings are shown to an active superuser or a holder of system.administration only", () => {
  assert.equal(canSeeSystem(null), false);
  assert.equal(canSeeSystem(new Set(["contact_types.view_contactmethod"])), false);
  assert.equal(canSeeSystem(new Set([PERMISSIONS.systemAdministration])), true);
  assert.equal(canSeeSystem(null, true), true);
});
