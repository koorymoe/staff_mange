import assert from "node:assert/strict";
import test from "node:test";
import { relativeTime } from "./relative-time.ts";

const NOW = new Date("2026-01-10T12:00:00Z");

test("relative time picks the largest fitting unit, past and future", () => {
  assert.equal(relativeTime("2026-01-10T11:59:30Z", "en", NOW), "30 seconds ago");
  assert.equal(relativeTime("2026-01-10T10:00:00Z", "en", NOW), "2 hours ago");
  assert.equal(relativeTime("2026-01-09T12:00:00Z", "en", NOW), "yesterday");
  assert.equal(relativeTime("2026-01-13T12:00:00Z", "en", NOW), "in 3 days");
});

test("relative time speaks Arabic for the Arabic locale", () => {
  assert.equal(relativeTime("2026-01-09T12:00:00Z", "ar", NOW), new Intl.RelativeTimeFormat("ar", { numeric: "auto" }).format(-1, "day"));
});
