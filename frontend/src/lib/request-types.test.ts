import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";

import { canManageRequestTypes, requestTypesApi, typeName, typeValues } from "./request-types.ts";

const globals = globalThis as unknown as Record<string, unknown>;
let calls: { url: string; init: RequestInit }[] = [];

function storage() {
  const items = new Map<string, string>();
  return {
    getItem: (key: string) => items.get(key) ?? null,
    setItem: (key: string, value: string) => void items.set(key, value),
    removeItem: (key: string) => void items.delete(key),
  };
}

beforeEach(() => {
  globals.localStorage = storage();
  globals.sessionStorage = storage();
  (globals.localStorage as ReturnType<typeof storage>).setItem("asbat.tokens", JSON.stringify({ access: "A", refresh: "R" }));
  calls = [];
  globals.fetch = async (url: string, init: RequestInit = {}) => {
    calls.push({ url, init });
    return new Response("[]", { status: 200, headers: { "Content-Type": "application/json" } });
  };
});

test("calls the manage routes, never DELETE", async () => {
  await requestTypesApi.list();
  await requestTypesApi.workflows();
  await requestTypesApi.create({ code: "leave", name_en: "Leave", workflow_code: "general-request" });
  await requestTypesApi.update(3, { is_active: false });
  assert.deepEqual(calls.map(({ url, init }) => `${init.method} ${url}`), [
    "GET /api/requests/manage/types",
    "GET /api/requests/manage/workflows",
    "POST /api/requests/manage/types",
    "PATCH /api/requests/manage/types/3",
  ]);
});

test("the code is sent only when creating, values are trimmed", () => {
  const input = { code: " leave ", name_ar: " إجازة ", name_en: "Leave ", workflow_code: " general-request" };
  assert.deepEqual(typeValues(input, true), {
    code: "leave", name_ar: "إجازة", name_en: "Leave", workflow_code: "general-request",
    allowed_user_types: [], allowed_units: [], include_descendants: false, asks_for_items: false,
  });
  assert.deepEqual(typeValues({ ...input, allowed_units: [4], include_descendants: true }, false).allowed_units, [4]);
  assert.equal("code" in typeValues(input, false), false);
  assert.equal(typeValues({ ...input, asks_for_items: true }, false).asks_for_items, true);
});

test("the card shows for the superuser or the holder of the code only", () => {
  assert.equal(canManageRequestTypes(null, true), true);
  assert.equal(canManageRequestTypes(new Set(["requests.manage_requesttype"]), false), true);
  assert.equal(canManageRequestTypes(new Set(["workflow.act"]), false), false);
  assert.equal(canManageRequestTypes(null, false), false);
});

test("names fall back by locale, then to the code", () => {
  assert.equal(typeName({ code: "g", name_ar: "عام", name_en: "General" }, "ar"), "عام");
  assert.equal(typeName({ code: "g", name_ar: null, name_en: "General" }, "ar"), "General");
  assert.equal(typeName({ code: "g", name_ar: "", name_en: "" }, "en"), "g");
});
