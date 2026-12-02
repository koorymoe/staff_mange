import assert from "node:assert/strict";
import test from "node:test";
import { clearAllDrafts, clearDraft, draftKey, readDraft, writeDraft } from "./drafts.ts";

// تخزين بسيط بدل متصفح للاختبار.
const store = new Map<string, string>();
const storage = {
  getItem: (key: string) => store.get(key) ?? null,
  setItem: (key: string, value: string) => void store.set(key, value),
  removeItem: (key: string) => void store.delete(key),
  key: (index: number) => [...store.keys()][index] ?? null,
  get length() {
    return store.size;
  },
};
globalThis.window = { localStorage: storage } as never;

test("a draft is kept per form and per user, and read back", () => {
  writeDraft(draftKey("task", 3), { title: "تقرير" }, 1000);
  assert.deepEqual(readDraft(draftKey("task", 3), 2000), { title: "تقرير" });
  assert.equal(readDraft(draftKey("task", 4), 2000), null);
});

test("an old draft is dropped after a week", () => {
  writeDraft(draftKey("task", 5), { title: "قديم" }, 0);
  assert.equal(readDraft(draftKey("task", 5), 8 * 24 * 60 * 60 * 1000), null);
  assert.equal(store.has(draftKey("task", 5)), false);
});

test("clearing one draft, then all drafts on sign-out, leaves other storage alone", () => {
  writeDraft(draftKey("task", 6), { title: "أ" });
  writeDraft(draftKey("letter", 6), { title: "ب" });
  store.set("theme", "dark");
  clearDraft(draftKey("task", 6));
  assert.equal(readDraft(draftKey("task", 6)), null);
  clearAllDrafts();
  assert.equal(readDraft(draftKey("letter", 6)), null);
  assert.equal(store.get("theme"), "dark");
});
