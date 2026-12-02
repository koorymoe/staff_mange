import assert from "node:assert/strict";
import test from "node:test";
import { codeChannel } from "./login-channel.ts";

test("an email signs in with the password; only a phone number asks for a code", () => {
  const on = { phoneLogin: true };
  assert.equal(codeChannel("zeena@college.edu.iq", on), null);
  assert.equal(codeChannel("07701234567", on), "phone");
  assert.equal(codeChannel("+964 770 123 4567", on), "phone");
  assert.equal(codeChannel("07701234567", { phoneLogin: false }), null);
  assert.equal(codeChannel("12345", on), null);
});
