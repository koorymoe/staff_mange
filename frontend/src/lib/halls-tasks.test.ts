import assert from "node:assert/strict";
import test from "node:test";
import { bookingTasks } from "./halls-tasks.ts";

const task = (id: number, subject_type: string, subject_id: number, opened_at = "2026-11-16T08:00:00Z") =>
  ({ id, opened_at, run: { id: id * 10, subject_type, subject_id, status: "ACTIVE", definition: { code: "x", name_en: "x", name_ar: null } } });

test("only hall-booking tasks are kept, each with its booking number, oldest first", () => {
  const rows = [
    task(1, "requests.administrativerequest", 5),
    task(2, "halls.hallbooking", 7, "2026-11-16T09:00:00Z"),
    task(3, "halls.hallbooking", 8, "2026-11-15T09:00:00Z"),
  ];
  assert.deepEqual(bookingTasks(rows).map((row) => [row.task.id, row.booking]), [[3, 8], [2, 7]]);
  assert.deepEqual(bookingTasks([]), []);
});
