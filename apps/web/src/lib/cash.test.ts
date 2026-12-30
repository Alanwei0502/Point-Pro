import { expect, test } from "vitest";

import { cashSuggestions } from "./cash";

test.each([
  [780, [780, 800, 1000]],
  [1220, [1220, 1300, 1500, 2000]],
  [95, [95, 100, 500, 1000]],
  [500, [500, 1000]],
  [1000, [1000]],
])("應收 %i 時，客人最可能給 %j", (total, expected) => {
  expect(cashSuggestions(total)).toEqual(expected);
});
