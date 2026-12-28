import { expect, test } from "vitest";

import { addDays, parseDate } from "./date";

test("addDays 跨月、跨年", () => {
  expect(addDays("2026-12-31", 1)).toBe("2027-01-01");
  expect(addDays("2028-03-01", -1)).toBe("2028-02-29");
});

test("parseDate 只接受存在的日期", () => {
  expect(parseDate("2026-12-28")).toBe("2026-12-28");
  for (const bad of [undefined, "", "2026-2-3", "2026-02-30", "2026-13-01", "nope", ["2026-12-28"]]) {
    expect(parseDate(bad)).toBeUndefined();
  }
});
