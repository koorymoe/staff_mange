import assert from "node:assert/strict";
import { test } from "node:test";

import { FONTS, fontStack, isRich, toRich } from "./fonts.ts";

// --- محرر نص الكتاب: التمييز بين النص المنسّق والقديم، وتحويل القديم إلى فقرات ---

test("rich text starts with a block tag; plain old text does not", () => {
  for (const html of ["<p>نص</p>", "  <h1>عنوان</h1>", "<table><tr><td>1</td></tr></table>", "<div class=\"page-break\"></div>", "<hr>"]) {
    assert.ok(isRich(html), html);
  }
  for (const text of ["", "نص عادي", "سطر\nسطر", "<b>غامق</b> بلا فقرة", "<pre>x</pre>"]) assert.ok(!isRich(text), text);
});

test("old plain text opens in the editor as one paragraph per line, escaped", () => {
  assert.equal(toRich(""), "");
  assert.equal(toRich("الأول\nالثاني"), "<p>الأول</p><p>الثاني</p>");
  assert.equal(toRich("a < b & c > d"), "<p>a &lt; b &amp; c &gt; d</p>");
  assert.equal(toRich("<p>منسّق</p>"), "<p>منسّق</p>");
});

test("every font has a stack, the embedded ones come first, and an unknown key falls back", () => {
  const firstLocal = FONTS.findIndex((font) => !font.embedded);
  assert.ok(firstLocal > 0 && FONTS.slice(firstLocal).every((font) => !font.embedded));
  assert.equal(new Set(FONTS.map((font) => font.key)).size, FONTS.length);
  assert.equal(fontStack("Amiri"), "'Amiri', serif");
  assert.equal(fontStack("غير موجود"), "inherit");
});
