import { expect, it } from "vitest";

import { toInput, toLayout } from "./plan-layout";

it("載入後直接儲存，內容不變；還沒擺上去的桌子不送出", () => {
  const door = { label: "門", x: 0, y: 0, width: 2, height: 1 };
  const placement = { x: 3, y: 2, width: 2, height: 2, shape: "round" as const };
  const plan = { columns: 12, rows: 8, fixtures: [door] };
  const tables = [
    { id: "a", name: "A1", capacity: 2, placement },
    { id: "b", name: "A2", capacity: 4 },
  ];
  expect(toInput(toLayout(plan, tables))).toEqual({ plan, tables: [{ id: "a", placement }] });
});
