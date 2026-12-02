import assert from "node:assert/strict";
import { test } from "node:test";

import { randomPassword } from "./password.ts";

test("a random password is 10 clear characters and differs each time", () => {
  const first = randomPassword();
  assert.equal(first.length, 10);
  assert.match(first, /^[A-HJ-NP-Za-km-z2-9]+$/);
  assert.notEqual(first, randomPassword());
});
