import { expect, test } from "vitest";

import { needsPractice } from "./practice";

test.each([
  ["沒有練習過", undefined, true],
  ["剛剛練習過", "2027-01-31T00:00:00Z", false],
  ["剛好 30 天", "2027-01-01T00:00:00Z", false],
  ["超過 30 天", "2026-12-31T23:59:59Z", true],
])("%s", (_, at, want) => {
  expect(needsPractice(at, Date.parse("2027-01-31T00:00:00Z"))).toBe(want);
});
