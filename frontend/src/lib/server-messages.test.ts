import assert from "node:assert/strict";
import test from "node:test";
import { localizeServerMessage } from "./server-messages.ts";

test("a known english server message reads in arabic", () => {
  assert.equal(localizeServerMessage("The subject's unit has no active leadership position.", "ar"), "لا يوجد منصب قيادي فعّال في وحدة صاحب الطلب.");
});

test("an unknown english message gets a general arabic line, keeping the original for support", () => {
  assert.equal(localizeServerMessage("Something odd happened.", "ar"), "تعذّر تنفيذ الطلب. (Something odd happened.)");
});

test("arabic messages and the english interface stay as they are", () => {
  assert.equal(localizeServerMessage("لا تملك صلاحية", "ar"), "لا تملك صلاحية");
  assert.equal(localizeServerMessage("Something odd happened.", "en"), "Something odd happened.");
});

test("role messages read in Arabic", () => {
  assert.equal(localizeServerMessage("Nobody can give a role to themselves, or change a role they hold.", "ar"), "لا يمكن لأحد أن يمنح نفسه دوراً أو يغيّر دوراً يحمله؛ يكلّفه به مسؤول آخر.");
  assert.equal(localizeServerMessage("Only an active superuser can manage roles and permissions.", "ar"), "إدارة الأدوار والصلاحيات لمدير النظام الفعّال فقط.");
});
