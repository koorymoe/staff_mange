import assert from "node:assert/strict";
import test from "node:test";
import { HR_SECTIONS, hrLinksFor, hrSectionsFor } from "./sections.ts";

const keys = (codes: string[], superuser = false) => hrSectionsFor(codes, superuser).map((row) => row.key);

test("each built section follows its codes, and none shows without them", () => {
  assert.deepEqual(keys([]), []);
  assert.deepEqual(keys(["hr.view_personal_record"]), ["personal", "documents", "education"]);
  assert.deepEqual(keys(["commendations.view_commendation"]), ["thanks"]);
  assert.deepEqual(keys(["activities.view_activity", "leaves.view_request"]), ["activities", "leaves"]);
});

test("soon sections show only to a superuser", () => {
  assert.equal(hrSectionsFor([], true).length, HR_SECTIONS.length);
  assert.ok(!keys(["hr.view_personal_record"]).includes("missions"));
});

test("hr quick links show only to whoever holds their code", () => {
  const links = (codes: string[], superuser = false) => hrLinksFor(new Set(codes), superuser);
  assert.deepEqual(links(["hr.view_personal_record"]), { changes: false, policy: false, roles: false });
  assert.deepEqual(links(["hr.approve_personal_record"]), { changes: true, policy: false, roles: false });
  assert.deepEqual(links(["hr.manage_profile_policy"]), { changes: false, policy: true, roles: false });
  assert.deepEqual(links([], true), { changes: true, policy: true, roles: true });
});
