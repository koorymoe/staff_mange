import assert from "node:assert/strict";
import { test } from "node:test";
import { fullName, inputOf, joinDate, listOf, splitDate, type PersonalRecord } from "./hr.ts";

test("birth date splits into day, month and year and joins back", () => {
  assert.deepEqual(splitDate("1990-05-07"), { year: "1990", month: "5", day: "7" });
  assert.equal(joinDate({ year: "1990", month: "5", day: "7" }), "1990-05-07");
  assert.equal(joinDate({ year: "1990", month: "", day: "7" }), null);
  assert.deepEqual(splitDate(null), { year: "", month: "", day: "" });
});

test("an empty record becomes a blank form and names join in order", () => {
  const blank = inputOf(null);
  assert.equal(blank.first_name_ar, "");
  assert.equal(blank.has_chronic_disease, false);
  const record = { ...(blank as object), first_name_ar: "علي", second_name_ar: "حسن", surname_ar: "الربيعي",
    birth_governorate: { id: 3, name_ar: "بغداد", name_en: "Baghdad" }, birth_district: null } as unknown as PersonalRecord;
  assert.equal(fullName(record, "ar"), "علي حسن الربيعي");
  assert.equal(inputOf(record).birth_governorate, 3);
  assert.deepEqual(listOf({ results: [1, 2] }), [1, 2]);
});
