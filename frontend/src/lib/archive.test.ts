import assert from "node:assert/strict";
import { test } from "node:test";
import { acceptList, archiveMessage, fieldErrors, fileProblem, fileSize, holds, registerCode, renderNumber, uploadForm, type ArchiveErrorTexts } from "./archive.ts";

const texts = Object.fromEntries(
  ["denied", "notFound", "throttled", "serverError", "unavailable", "failed", "notConfigured", "duplicateNumber", "fileGone", "tooLarge"].map((key) => [key, key]),
) as ArchiveErrorTexts;
const policy = { max_file_bytes: 10, max_pages: 5, accept_images: true };

test("renderNumber follows the backend format", () => {
  const base = { parts: ["PREFIX", "YEAR", "SEQUENCE"] as const, prefix: "IN", separator: "-" as const, padding: 4 };
  assert.equal(renderNumber({ ...base, parts: [...base.parts] }, 2026, 7), "IN-2026-0007");
  assert.equal(renderNumber({ ...base, parts: ["SEQUENCE"], separator: "" }, 2026, 12345), "12345");
  assert.equal(renderNumber({ ...base, parts: ["YEAR", "SEQUENCE"], separator: "/", padding: 0 }, 2026, 3), "2026/3");
});

test("fileProblem checks type, images and size before upload", () => {
  assert.equal(fileProblem(new File(["x"], "a.pdf"), policy), null);
  assert.equal(fileProblem(new File(["x"], "a.PNG"), policy), null);
  assert.equal(fileProblem(new File(["x"], "a.docx"), policy), "type");
  assert.equal(fileProblem(new File(["x"], "a.jpg"), { ...policy, accept_images: false }), "image");
  assert.equal(fileProblem(new File(["x".repeat(11)], "a.pdf"), policy), "size");
  assert.equal(fileProblem(new File(["x".repeat(11)], "a.pdf"), null), null);
  assert.equal(acceptList({ ...policy, accept_images: false }), ".pdf,application/pdf");
});

test("uploadForm carries one file, the upload id and an optional reason", () => {
  const form = uploadForm(new File(["%PDF-"], "a.pdf"), "id-1");
  assert.equal((form.get("file") as File).name, "a.pdf");
  assert.equal(form.get("upload_id"), "id-1");
  assert.equal(form.has("reason"), false);
  assert.equal(uploadForm(new File(["x"], "a.pdf"), "id-2", "سبب").get("reason"), "سبب");
});

test("archiveMessage maps every archive status", () => {
  assert.equal(archiveMessage({ kind: "not_found", status: 404 }, texts), "notFound");
  assert.equal(archiveMessage({ kind: "forbidden", status: 403 }, texts), "denied");
  assert.equal(archiveMessage({ kind: "http", status: 409 }, texts), "notConfigured");
  assert.equal(archiveMessage({ kind: "http", status: 409 }, texts, "duplicateNumber"), "duplicateNumber");
  assert.equal(archiveMessage({ kind: "http", status: 409, detail: "x" }, texts), "x");
  assert.equal(archiveMessage({ kind: "http", status: 410 }, texts), "fileGone");
  assert.equal(archiveMessage({ kind: "http", status: 413 }, texts), "tooLarge");
  assert.equal(archiveMessage({ kind: "validation", status: 400, fields: { reason: ["مطلوب"] } }, texts), "مطلوب");
  assert.deepEqual(fieldErrors({ kind: "validation", status: 400, fields: { subject: ["a", "b"] } }), { subject: "a b" });
});

test("helpers", () => {
  assert.equal(registerCode("OUT"), "archive.register_outgoing");
  assert.ok(holds(["archive.view_letter"], "archive.add_file", "archive.view_letter"));
  assert.ok(!holds([], "archive.view_letter"));
  assert.equal(fileSize(2048, "en"), "2.0 KB");
});
