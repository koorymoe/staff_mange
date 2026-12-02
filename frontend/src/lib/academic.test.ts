import assert from "node:assert/strict";
import { test } from "node:test";

import { reportQuery, type AcademicReport } from "./academic.ts";

test("report query sends the period only for a calendar year and the sub-units flag only with a unit", () => {
  assert.deepEqual(reportQuery({}), { unit: undefined, subtree: undefined, specialization: undefined, period: undefined, year: undefined });
  assert.deepEqual(reportQuery({ period: "calendar", year: 2024, unit: 5, subtree: true, specialization: "حاسوب" }),
    { unit: 5, subtree: 1, specialization: "حاسوب", period: "calendar", year: 2024 });
  assert.equal(reportQuery({ period: "calendar" }).period, undefined);
  assert.equal(reportQuery({ subtree: true }).subtree, undefined);
});

test("the report type matches the server response shape", () => {
  const sample: AcademicReport = {
    filters: { unit: null, subtree: false, specialization: null },
    period: { mode: "last_365", year: null, start: "2025-10-29", end: "2026-10-28" },
    courses: { recorded: 4, verified: 2 },
    top_courses: [{ title: "Python", count: 2, verified: 1 }],
    top_fields: [{ field: "برمجة", count: 3, verified: 1 }],
    needs_development: [{ specialization: "Software", staff: 1, untrained: 1 }],
    people: 4, trained: 2, with_unverified_only: 1,
    unverified_courses: [{ id: 1, person: "x", user_id: 2, title: "Docker", start_date: "2026-09-28", verification: "UNVERIFIED" }],
  };
  assert.equal(sample.trained + sample.with_unverified_only, 3);
});
