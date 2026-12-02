import assert from "node:assert/strict";
import test from "node:test";
import { applyFormat, parseRich, splitAlign } from "./rich-text.ts";

test("bold, italic and underline wrap the selection", () => {
  assert.deepEqual(applyFormat("مرحبا بك", 0, 5, "bold"), { text: "**مرحبا** بك", start: 2, end: 7 });
  assert.deepEqual(applyFormat("abc", 0, 3, "italic"), { text: "_abc_", start: 1, end: 4 });
  assert.deepEqual(applyFormat("abc", 0, 3, "underline"), { text: "__abc__", start: 2, end: 5 });
});

test("lists prefix every selected line", () => {
  assert.equal(applyFormat("أ\nب", 0, 3, "bullets").text, "• أ\n• ب");
  assert.equal(applyFormat("أ\nب", 0, 3, "numbers").text, "1. أ\n2. ب");
});

test("a link uses the selection as its text", () => {
  assert.equal(applyFormat("الموقع", 0, 6, "link", "https://x.iq").text, "[الموقع](https://x.iq)");
});

test("the message is read back as safe pieces", () => {
  assert.deepEqual(parseRich("**مهم** و _مائل_ و __تحته__"), [[
    { kind: "bold", text: "مهم" }, { kind: "text", text: " و " }, { kind: "italic", text: "مائل" },
    { kind: "text", text: " و " }, { kind: "underline", text: "تحته" },
  ]]);
  assert.deepEqual(parseRich("[هنا](https://x.iq)"), [[{ kind: "link", text: "هنا", href: "https://x.iq" }]]);
  // روابط غير آمنة تبقى نصاً عادياً
  assert.deepEqual(parseRich("[x](javascript:alert(1))"), [[{ kind: "text", text: "[x](javascript:alert(1))" }]]);
  assert.equal(parseRich("أ\nب").length, 2);
});

test("centering marks the selected lines, and start removes the mark", () => {
  assert.equal(applyFormat("أ\nب", 0, 3, "center").text, "^^ أ\n^^ ب");
  assert.equal(applyFormat("^^ أ", 0, 4, "start").text, "أ");
  assert.deepEqual(splitAlign("^^ مرحبا"), { center: true, text: "مرحبا" });
  assert.deepEqual(splitAlign("مرحبا"), { center: false, text: "مرحبا" });
});
