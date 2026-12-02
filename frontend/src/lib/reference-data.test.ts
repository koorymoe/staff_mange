import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";

import { formValues, referenceApi, rowName } from "./reference-data.ts";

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

test("calls the real settings routes, never DELETE", async () => {
  await referenceApi.kinds();
  await referenceApi.rows("unit-types");
  await referenceApi.create("unit-types", { code: "college", name_en: "College" });
  await referenceApi.update("unit-types", 4, { is_active: false });
  assert.deepEqual(calls.map(({ url, init }) => `${init.method} ${url}`), [
    "GET /api/settings/lookups",
    "GET /api/settings/lookups/unit-types",
    "POST /api/settings/lookups/unit-types",
    "PATCH /api/settings/lookups/unit-types/4",
  ]);
});

test("a form sends its kind's fields, the code only when creating, trimmed", () => {
  const input = { code: " college ", name_en: " College ", name_ar: "كلية", is_active: true, stray: "x" };
  assert.deepEqual(formValues(["name_en", "name_ar"], input, true), { code: "college", name_en: "College", name_ar: "كلية" });
  assert.deepEqual(formValues(["name_en"], input, false), { name_en: "College" });
  assert.deepEqual(formValues(["is_leadership"], { is_leadership: true }, false), { is_leadership: true });
});

test("a row is named in the page's language, falling back sensibly", () => {
  assert.equal(rowName({ id: 1, code: "x", name_en: "College", name_ar: "كلية" }, "ar"), "كلية");
  assert.equal(rowName({ id: 1, code: "x", name_en: "College", name_ar: null }, "ar"), "College");
  assert.equal(rowName({ id: 1, code: "x", name: "طالب" }, "en"), "طالب");
  assert.equal(rowName({ id: 1, code: "x" }, "en"), "x");
});
