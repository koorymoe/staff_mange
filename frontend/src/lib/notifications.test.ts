import assert from "node:assert/strict";
import { test } from "node:test";
import { audienceKey, readRate, toggleAudience, type AudienceRow, type Compose } from "./notifications.ts";

const unit: AudienceRow = { kind: "UNIT", id: "4", include_descendants: true, label: "القسم" };
const person: AudienceRow = { kind: "USER", id: "9", label: "علي" };
const everyone: AudienceRow = { kind: "ALL", label: "الجميع" };

test("toggleAudience adds, removes and keeps everyone exclusive", () => {
  const picked = toggleAudience(toggleAudience([], unit), person);
  assert.deepEqual(picked.map(audienceKey), ["UNIT:4", "USER:9"]);
  assert.deepEqual(toggleAudience(picked, unit).map(audienceKey), ["USER:9"]);
  assert.deepEqual(toggleAudience(picked, everyone).map(audienceKey), ["ALL:"]);
  assert.deepEqual(toggleAudience([everyone], everyone), []);
  assert.deepEqual(toggleAudience([everyone], unit).map(audienceKey), ["UNIT:4"]);
});

test("readRate rounds and survives an empty audience", () => {
  assert.equal(readRate({ total: 3, read: 1 }), 33);
  assert.equal(readRate({ total: 0, read: 0 }), 0);
});

test("attachments switch the request to multipart and are checked before upload", async () => {
  const { acceptAttachment, composeBody } = await import("./notifications.ts");
  const base = { title: "t", body: "b", priority: "NORMAL", category: "ANNOUNCEMENT", sender_title: "", requires_acknowledgement: false,
    send_email: false, publish_at: null, expires_at: null, audiences: [unit] } satisfies Omit<Compose, "attachments">;
  assert.ok(!(composeBody({ ...base, attachments: [] }) instanceof FormData));
  const form = composeBody({ ...base, attachments: [new File(["%PDF-"], "letter.pdf")] }) as FormData;
  assert.equal(JSON.parse(String(form.get("payload"))).audiences[0].id, "4");
  assert.equal((form.get("attachments") as File).name, "letter.pdf");
  assert.equal(acceptAttachment({ name: "a.exe", size: 1 }), "type");
  assert.equal(acceptAttachment({ name: "a.PNG", size: 11 * 1024 * 1024 }), "size");
  assert.equal(acceptAttachment({ name: "كتاب.pdf", size: 1000 }), null);
});
