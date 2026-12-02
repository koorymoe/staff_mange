import assert from "node:assert/strict";
import test from "node:test";
import { bookingCounts, bookingsBy, calendarEvents, dayOccupancy, decisionTrail, hallBadge, hallMatches, hallState, weekLabel, requestTrack, summary, upcoming, weekDays, weekStart } from "./week.ts";

const slot = (booking: number, day: string, from: string, to: string, status: "PENDING" | "APPROVED" = "APPROVED") =>
  ({ booking, day, from, to, status, starts_at: "", ends_at: "", purpose: "p", requester: "r" });

test("the week starts on saturday and has seven days", () => {
  assert.equal(weekStart("2026-11-15"), "2026-11-14"); // الأحد ← السبت قبله
  assert.equal(weekStart("2026-11-14"), "2026-11-14");
  assert.equal(weekStart("2026-11-20"), "2026-11-14"); // الجمعة
  assert.deepEqual(weekDays("2026-11-28").slice(-2), ["2026-12-03", "2026-12-04"]);
  assert.equal(weekDays("2026-11-14").length, 7);
});

test("a hall is busy now, booked later today, or free", () => {
  const slots = [slot(1, "2026-11-15", "09:00", "11:00"), slot(2, "2026-11-15", "13:00", "14:00")];
  assert.equal(hallState(slots, "2026-11-15", "10:00"), "busy");
  assert.equal(hallState(slots, "2026-11-15", "12:00"), "soon");
  assert.equal(hallState(slots, "2026-11-15", "15:00"), "free");
  assert.equal(hallState(slots, "2026-11-16", "10:00"), "free");
});

test("the summary counts only real data", () => {
  const halls = [{ is_active: true }, { is_active: false }, { is_active: true }];
  const slots = [slot(1, "2026-11-15", "09:00", "10:00"), slot(1, "2026-11-22", "09:00", "10:00", "PENDING"), slot(2, "2026-11-15", "11:00", "12:00", "PENDING"), slot(3, "2026-11-16", "08:00", "09:00")];
  assert.deepEqual(summary(halls, slots, "2026-11-15"), { total: 3, active: 2, today: 2, pending: 2 });
});

test("upcoming bookings start from now, in order, and stop at the limit", () => {
  const slots = [slot(3, "2026-11-17", "09:00", "10:00"), slot(1, "2026-11-15", "08:00", "09:00"), slot(2, "2026-11-15", "13:00", "14:00"), slot(4, "2026-11-18", "09:00", "10:00")];
  assert.deepEqual(upcoming(slots, "2026-11-15", "12:00", 2).map((row) => row.booking), [2, 3]);
  assert.deepEqual(upcoming(slots, "2026-11-15", "08:30", 9).map((row) => row.booking), [1, 2, 3, 4]); // الجاري الآن يبقى
});

test("a request's progress follows its status, without inventing steps", () => {
  assert.deepEqual(requestTrack("PENDING"), [{ key: "submitted", state: "done" }, { key: "waiting", state: "current" }, { key: "approved", state: "todo" }]);
  assert.deepEqual(requestTrack("APPROVED").map((row) => row.state), ["done", "done", "done"]);
  assert.deepEqual(requestTrack("REJECTED"), [{ key: "submitted", state: "done" }, { key: "rejected", state: "failed" }]);
  assert.deepEqual(requestTrack("CANCELLED"), [{ key: "submitted", state: "done" }, { key: "cancelled", state: "failed" }]);
});

test("the calendar gathers every hall's bookings, filtered by hall and status, in time order", () => {
  const halls = [{ id: 1, name_ar: "أ" }, { id: 2, name_ar: "ب" }];
  const slots = { 1: [slot(10, "2026-11-20", "10:00", "11:00"), slot(11, "2026-12-01", "09:00", "10:00")], 2: [slot(20, "2026-11-20", "08:00", "09:00", "PENDING")] };
  const all = calendarEvents(halls, slots, null, null, "2026-11-01", "2026-11-30");
  assert.deepEqual(all.map((row) => [row.booking, row.hall.name_ar]), [[20, "ب"], [10, "أ"]]);
  assert.deepEqual(calendarEvents(halls, slots, 1, null, "2026-11-01", "2026-12-31").map((row) => row.booking), [10, 11]);
  assert.deepEqual(calendarEvents(halls, slots, null, "PENDING", "2026-11-01", "2026-11-30").map((row) => row.booking), [20]);
});

test("the week label is short: english month abbreviation and a two-digit year", () => {
  assert.equal(weekLabel("2026-11-14"), "14 – 20 Nov 26");
  assert.equal(weekLabel("2026-11-28"), "28 Nov – 4 Dec 26");
  assert.equal(weekLabel("2026-12-26"), "26 Dec 26 – 1 Jan 27");
});

test("my bookings are counted by status, and the total includes every one", () => {
  const rows = ["APPROVED", "APPROVED", "PENDING", "CANCELLED", "REJECTED"].map((status) => ({ status }) as { status: "APPROVED" | "PENDING" | "CANCELLED" | "REJECTED" });
  assert.deepEqual(bookingCounts(rows), { total: 5, APPROVED: 2, PENDING: 1, CANCELLED: 1, REJECTED: 1 });
  assert.deepEqual(bookingCounts([]), { total: 0, APPROVED: 0, PENDING: 0, CANCELLED: 0, REJECTED: 0 });
});

test("each filter shows exactly its own bookings, newest first, and «all» shows every one", () => {
  const rows = [
    { id: 1, status: "APPROVED", date: "2026-11-10" }, { id: 2, status: "CANCELLED", date: "2026-11-20" },
    { id: 3, status: "PENDING", date: "2026-11-18" }, { id: 4, status: "APPROVED", date: "2026-11-25" }, { id: 5, status: "REJECTED", date: "2026-11-12" },
  ] as { id: number; status: "APPROVED" | "PENDING" | "CANCELLED" | "REJECTED"; date: string }[];
  assert.deepEqual(bookingsBy(rows, "ALL").map((row) => row.id), [4, 2, 3, 5, 1]);
  assert.deepEqual(bookingsBy(rows, "APPROVED").map((row) => row.id), [4, 1]);
  assert.deepEqual(bookingsBy(rows, "PENDING").map((row) => row.id), [3]);
  assert.deepEqual(bookingsBy(rows, "CANCELLED").map((row) => row.id), [2]);
});

test("today's occupancy is the booked share of the working day (8:00–16:00), capped at 100", () => {
  assert.equal(dayOccupancy([], "2026-11-16"), 0);
  assert.equal(dayOccupancy([slot(1, "2026-11-16", "09:00", "11:00")], "2026-11-16"), 25);
  assert.equal(dayOccupancy([slot(1, "2026-11-16", "07:00", "09:00"), slot(2, "2026-11-17", "09:00", "12:00")], "2026-11-16"), 13);
  assert.equal(dayOccupancy([slot(1, "2026-11-16", "08:00", "17:00")], "2026-11-16"), 100);
});

test("halls match the search (name, number or code), the unit and the capacity band", () => {
  const hall = { name_ar: "قاعة المؤتمرات", number: "H-001", code: "conf", capacity: 150, organisation_unit: { id: 3, name_ar: "x" } };
  assert.equal(hallMatches(hall, { query: "", unit: null, capacity: "" }), true);
  assert.equal(hallMatches(hall, { query: "المؤتمرات", unit: null, capacity: "" }), true);
  assert.equal(hallMatches(hall, { query: "h-001", unit: null, capacity: "" }), true);
  assert.equal(hallMatches(hall, { query: "مدرج", unit: null, capacity: "" }), false);
  assert.equal(hallMatches(hall, { query: "", unit: 3, capacity: "" }), true);
  assert.equal(hallMatches(hall, { query: "", unit: 4, capacity: "" }), false);
  assert.equal(hallMatches(hall, { query: "", unit: null, capacity: "101-200" }), true);
  assert.equal(hallMatches(hall, { query: "", unit: null, capacity: "0-50" }), false);
  assert.equal(hallMatches({ ...hall, capacity: null }, { query: "", unit: null, capacity: "201+" }), false);
});

test("a hall's badge: closed today shows its status, an inactive hall is inactive, otherwise busy, soon or free", () => {
  const slots = [slot(1, "2026-11-17", "09:00", "11:00")];
  assert.equal(hallBadge({ is_active: true, status: "MAINTENANCE", closed_today: true }, slots, "2026-11-17", "10:00"), "MAINTENANCE");
  assert.equal(hallBadge({ is_active: true, status: "PAUSED", closed_today: false }, slots, "2026-11-17", "10:00"), "busy");
  assert.equal(hallBadge({ is_active: false, status: "ACTIVE", closed_today: false }, slots, "2026-11-17", "10:00"), "inactive");
  assert.equal(hallBadge({ is_active: true }, slots, "2026-11-17", "08:00"), "soon");
  assert.equal(hallBadge({ is_active: true, status: "ACTIVE", closed_today: false }, [], "2026-11-17", "08:00"), "free");
});

test("the decision trail keeps only the actions people took, oldest first", () => {
  const step = (name_ar: string, step_type = "TASK") => ({ name_ar, name_en: name_ar, step_type });
  const event = (id: number, event_type: string, action: string | null, at: string, extra = {}) =>
    ({ id, event_type, action, comment: "", created_at: at, from_step: step("رئيس القسم"), to_step: step("العميد"), actor: { id: 1, display_name: "سارة" }, ...extra });
  const trail = decisionTrail([
    event(3, "ACTION_TAKEN", "APPROVE", "2026-11-17T10:00:00Z", { comment: "تمام" }),
    event(1, "STARTED", null, "2026-11-17T08:00:00Z"),
    event(2, "ACTION_TAKEN", "SUBMIT", "2026-11-17T08:00:01Z"),
    event(4, "TASK_OPENED", null, "2026-11-17T10:00:01Z"),
  ]);
  assert.deepEqual(trail.map((row) => [row.action, row.step, row.actor, row.comment]), [
    ["SUBMIT", "رئيس القسم", "سارة", ""],
    ["APPROVE", "رئيس القسم", "سارة", "تمام"],
  ]);
});
