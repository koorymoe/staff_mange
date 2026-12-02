import assert from "node:assert/strict";
import { test } from "node:test";

import { locationFromPosition, locationStatusFromError } from "./login-location.ts";

test("a position becomes a ready location rounded to five decimals", () => {
  const location = locationFromPosition({ coords: { latitude: 32.6160123456, longitude: 44.0248987654, accuracy: 18.7 } });
  assert.deepEqual(location, { status: "ready", latitude: 32.61601, longitude: 44.0249, accuracy: 19 });
});

test("a refused permission is told apart from a device that cannot locate", () => {
  assert.equal(locationStatusFromError({ code: 1 }), "denied");
  assert.equal(locationStatusFromError({ code: 2 }), "unavailable");
  assert.equal(locationStatusFromError({ code: 3 }), "unavailable");
});
