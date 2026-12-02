import assert from "node:assert/strict";
import { beforeEach, test } from "node:test";

import { changeText, commendationsApi, searchQuery, toFormData, type FormInput } from "./commendations.ts";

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
    return new Response("{}", { status: 200, headers: { "Content-Type": "application/json" } });
  };
});

const input: FormInput = {
  kind: "1", title: " شكر ", reason: " سبب ", issuer_type: "party", issuer_unit: "9", issuer_party: "4", reference_number: " ١٢٣ ", archive_reference: " IN/55 ",
  letter_date: "2026-10-01", received_on: "", registering_unit: "2", recipients: [5, 6],
  recipient_scope: "specific", recipient_unit: "", include_subunits: false, file: null, acknowledge: false, duplicate_note: "x",
};

test("calls the commendation routes, never DELETE", async () => {
  await commendationsApi.list({ state: "APPROVED" });
  await commendationsApi.mine();
  await commendationsApi.check(new FormData(), 3);
  await commendationsApi.submit(3);
  await commendationsApi.cancel(3, "سبب");
  await commendationsApi.correct(3);
  assert.deepEqual(calls.map(({ url, init }) => `${init.method} ${url}`), [
    "GET /api/commendations?state=APPROVED",
    "GET /api/commendations/mine",
    "POST /api/commendations/check?exclude=3",
    "POST /api/commendations/3/submit",
    "POST /api/commendations/3/cancel",
    "POST /api/commendations/3/correct",
  ]);
});

test("one issuer only, trimmed values, recipients as JSON, acknowledgement only when chosen", () => {
  const form = toFormData(input);
  assert.equal(form.get("issuer_party"), "4");
  assert.equal(form.get("issuer_unit"), null);
  assert.equal(form.get("title"), "شكر");
  assert.equal(form.get("reference_number"), "١٢٣");
  assert.equal(form.get("recipients"), "[5,6]");
  assert.equal(form.get("archive_reference"), "IN/55");
  assert.equal(form.get("acknowledge"), null);
  assert.equal(form.get("received_on"), null);
  const unit = toFormData({ ...input, issuer_type: "unit", acknowledge: true });
  assert.equal(unit.get("issuer_unit"), "9");
  assert.equal(unit.get("issuer_party"), null);
  assert.equal(unit.get("acknowledge"), "true");
  assert.equal(unit.get("duplicate_note"), "x");
});

test("all staff or a whole unit send no names: the server expands them within your scope", () => {
  const all = toFormData({ ...input, recipient_scope: "all" });
  assert.equal(all.get("recipient_scope"), "all");
  assert.equal(all.get("recipients"), null);
  const unit = toFormData({ ...input, recipient_scope: "unit", recipient_unit: "7", include_subunits: true });
  assert.equal(unit.get("recipient_unit"), "7");
  assert.equal(unit.get("include_subunits"), "true");
  assert.equal(unit.get("recipients"), null);
});

test("reports, people and export call their routes", async () => {
  await commendationsApi.report({ year: "2026" });
  await commendationsApi.people({ q: "a" });
  await commendationsApi.person(4);
  assert.deepEqual(calls.map(({ url, init }) => `${init.method} ${url}`), [
    "GET /api/commendations/reports?year=2026",
    "GET /api/commendations/people?q=a",
    "GET /api/commendations/people/4",
  ]);
});

test("searchQuery drops empty criteria and trims the rest", () => {
  assert.deepEqual(searchQuery({ q: " ", number: " 45/ج ", year: "", employee: "علي" }), { number: "45/ج", employee: "علي" });
});

test("changeText renders empty, list and plain values", () => {
  assert.equal(changeText(null), "—");
  assert.equal(changeText(""), "—");
  assert.equal(changeText([3, 4]), "3، 4");
  assert.equal(changeText("عنوان"), "عنوان");
});
