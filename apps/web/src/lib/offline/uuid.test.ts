import { expect, test } from "vitest";

import { uuidv7 } from "./uuid";

test("依產生的先後排序，時鐘往回調也一樣", () => {
  const now = Date.now();
  const ids = [uuidv7(now), uuidv7(now), uuidv7(now), uuidv7(now - 60_000), uuidv7(now + 5)];
  expect([...ids].sort()).toEqual(ids);
  expect(new Set(ids).size).toBe(ids.length);
  for (const id of ids) {
    expect(id).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
  }
  expect(parseInt(ids[0].replaceAll("-", "").slice(0, 12), 16)).toBe(now);
});
