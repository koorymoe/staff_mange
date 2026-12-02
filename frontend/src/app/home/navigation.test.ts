import assert from "node:assert/strict";
import { test } from "node:test";

import { CONTACT_METHOD_CODES } from "../../lib/contact-methods.ts";
import { PERMISSIONS, permissionsOf } from "../../lib/permissions.ts";
import { USER_CODES } from "../../lib/users.ts";
import { isSoon, navItems, quickActions, searchHint, searchItems, visibleItems } from "./navigation.ts";

const keys = (items: readonly { key: string }[]) => items.map((item) => item.key);

const SOON_NAV = ["courses", "students", "teachingStaff", "employees", "reports"];
// «الطلبات» و«الإجازات» و«دليل التحويلات» تعمل لكل مستخدم، وموضعها في القائمة بين العناصر القادمة.
const TAIL = ["courses", "students", "teachingStaff", "employees", "requests", "achievements", "leaves", "extensions", "reports"];
const PERSONAL = ["tasks", "referrals"];
const WORKING_TAIL = TAIL.filter((key) => !SOON_NAV.includes(key));
const SOON_ACTIONS = ["adminOrder", "addStudent", "addTeachingStaff", "addEmployee"];

test("items not built yet are listed as soon only to a superuser, and lead nowhere", () => {
  assert.deepEqual(keys(visibleItems(navItems, null)), ["home", "notifications", "administration", "profile", ...PERSONAL, ...WORKING_TAIL]);
  assert.deepEqual(keys(visibleItems(quickActions, null)), ["sendNotice", "leaveRequest"]);
  assert.ok(keys(visibleItems(navItems, null, true)).includes("courses"));
  assert.ok(keys(visibleItems(quickActions, null, true)).includes("adminOrder"));
  assert.deepEqual(keys(navItems.filter(isSoon)), SOON_NAV);
  assert.deepEqual(keys(quickActions.filter(isSoon)), SOON_ACTIONS);
  for (const item of [...navItems, ...quickActions].filter(isSoon)) assert.equal(item.permission, undefined, item.key);
});

test("a working item needs its code: contact methods only with the view code", () => {
  assert.ok(!keys(visibleItems(navItems, null)).includes("contactMethods"));
  assert.ok(!keys(visibleItems(navItems, new Set([CONTACT_METHOD_CODES.add, CONTACT_METHOD_CODES.change]))).includes("contactMethods"));
  assert.deepEqual(keys(visibleItems(navItems, new Set([CONTACT_METHOD_CODES.view]))), ["home", "notifications", "contactMethods", "administration", "profile", ...PERSONAL, ...WORKING_TAIL]);
});

test("the structure is listed only to a superuser and to holders of its view code", () => {
  assert.ok(!keys(visibleItems(navItems, new Set([USER_CODES.view]))).includes("structure"));
  assert.ok(!keys(visibleItems(navItems, new Set(["organisation.assign_position"]))).includes("structure"));
  assert.ok(keys(visibleItems(navItems, new Set(["organisation.view_structure"]))).includes("structure"));
  assert.ok(keys(visibleItems(navItems, null, true)).includes("structure"));
});

test("roles and permissions are listed only to an account /me reports as a superuser", () => {
  const everything = new Set([PERMISSIONS.systemAdministration, USER_CODES.view, USER_CODES.add]);
  assert.ok(!keys(visibleItems(navItems, everything)).includes("roles"));
  assert.ok(!keys(visibleItems(navItems, everything, false)).includes("roles"));
  assert.ok(keys(visibleItems(navItems, null, true)).includes("roles"));
  // إعدادات النظام لها مدخل واحد فقط: قائمة الإعدادات في الشريط العلوي، لا القائمة الجانبية.
  assert.ok(!keys(visibleItems(navItems, null, true)).includes("settings"));
  for (const key of ["policies", "audit"]) {
    assert.ok(!keys(visibleItems(navItems, everything)).includes(key), key);
    assert.ok(keys(visibleItems(navItems, null, true)).includes(key), key);
  }
});

test("users and adding a user are listed only with their codes", () => {
  assert.ok(!keys(visibleItems(navItems, new Set())).includes("users"));
  assert.ok(keys(visibleItems(navItems, new Set([USER_CODES.view]))).includes("users"));
  assert.ok(!keys(visibleItems(quickActions, new Set([USER_CODES.view]))).includes("addUser"));
  assert.deepEqual(keys(visibleItems(quickActions, new Set([USER_CODES.add]))), ["addUser", "sendNotice", "leaveRequest"]);
});

test("holding codes never turns a soon item into a working one", () => {
  const everything = new Set([PERMISSIONS.systemAdministration, CONTACT_METHOD_CODES.view, USER_CODES.view, USER_CODES.add, "students.view"]);
  const listed = visibleItems([...navItems, ...quickActions], everything);
  assert.deepEqual(keys(listed.filter((item) => !isSoon(item))), ["home", "notifications", "contactMethods", "administration", "users", "profile", "tasks", "referrals", "requests", "achievements", "leaves", "extensions", "addUser", "manageUsers", "sendNotice", "leaveRequest"]);
});

test("no item asks for a code the backend catalogue does not have", () => {
  const known = new Set<string>([PERMISSIONS.systemAdministration, CONTACT_METHOD_CODES.view, USER_CODES.view, USER_CODES.add, "organisation.view_structure"]);
  for (const item of [...navItems, ...quickActions]) {
    if (item.permission) assert.ok(known.has(item.permission), `${item.key}: ${item.permission}`);
  }
});

test("permissionsOf reads /api/auth/me/'s list, and anything else as unknown", () => {
  const base = { id: 1, username: "u", email: "", display_name: "", user_types: [], has_pending_policies: false };
  assert.deepEqual(permissionsOf({ ...base, permissions: ["system.administration"] } as never), new Set(["system.administration"]));
  assert.equal(permissionsOf({ ...base } as never), null);
  assert.equal(permissionsOf({ ...base, permissions: "system.administration" } as never), null);
});

test("the search lists working pages as the text is typed, and nothing once it is cleared", () => {
  const labels: Record<string, string> = { home: "الرئيسية", users: "المستخدمون", roles: "الأدوار والصلاحيات", profile: "الملف الشخصي" };
  const label = (item: { key: string }) => labels[item.key] ?? item.key;
  const listed = visibleItems(navItems, new Set([USER_CODES.view]), true);
  assert.deepEqual(keys(searchItems(listed, label, "المستخدم")), ["users"]);
  assert.deepEqual(keys(searchItems(listed, label, "الادوار")), ["roles"]);
  assert.deepEqual(keys(searchItems(listed, label, "الملف")), ["profile"]);
  assert.deepEqual(searchItems(listed, label, "  "), []);
});

test("archive links follow archive codes: the menu for any code, a new letter only for a register code", () => {
  assert.ok(!keys(visibleItems(navItems, new Set())).includes("archive"));
  assert.ok(keys(visibleItems(navItems, new Set(["archive.view_letter"]))).includes("archive"));
  assert.ok(!keys(visibleItems(quickActions, new Set(["archive.view_letter"]))).includes("newLetter"));
  assert.ok(keys(visibleItems(quickActions, new Set(["archive.register_outgoing"]))).includes("newLetter"));
});

test("administration is listed only when at least one of its cards is", () => {
  assert.ok(keys(visibleItems(navItems, new Set(["hr.view_personal_record"]), false, true)).includes("administration"));
  assert.ok(!keys(visibleItems(navItems, new Set(["hr.view_personal_record"]), false, false)).includes("administration"));
});

test("my tasks in the menu opens the inbox of records waiting for the user", () => {
  assert.equal(navItems.find((item) => item.key === "tasks")?.href, "/tasks");
});

test("the search hint names only pages the account can open", () => {
  const label = (item: { key: string }) => ({ home: "الرئيسية", leaves: "الإجازات", requests: "الطلبات", structure: "الهيكل" } as Record<string, string>)[item.key] ?? item.key;
  const items = [{ key: "home" }, { key: "leaves" }, { key: "requests" }];
  assert.equal(searchHint(items, label, "ar"), "ابحث في صفحاتك: الإجازات، الطلبات…");
  assert.equal(searchHint([{ key: "home" }], label, "ar"), "ابحث في صفحاتك…");
  assert.equal(searchHint(items, label, "en"), "Search your pages: الإجازات, الطلبات…");
});

test("an employee granted nothing sees only the home page and their profile, and no quick services", () => {
  assert.deepEqual(keys(visibleItems(navItems, new Set<string>())), ["home", "profile"]);
  assert.deepEqual(keys(visibleItems(quickActions, new Set<string>())), []);
  assert.equal(searchItems(visibleItems(navItems, new Set<string>()), (item) => item.key, "leaves").length, 0);
  // أول صلاحية تُمنح تعيد ما يخصها وما هو للجميع
  assert.ok(keys(visibleItems(navItems, new Set(["halls.book_hall"]))).includes("halls"));
  assert.ok(keys(visibleItems(navItems, new Set(["halls.book_hall"]))).includes("leaves"));
  // المدير العام يرى كل شيء حتى بلا رموز
  assert.ok(keys(visibleItems(navItems, new Set<string>(), true)).includes("roles"));
});
