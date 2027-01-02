import { expect, it } from "vitest";

import { onlineSeats, toInput, toLayout } from "./plan-layout";

const door = { label: "門", x: 0, y: 0, width: 2, height: 1 };
const plan = { columns: 12, rows: 8, fixtures: [door] };
const table = (id: string, x: number, onlineBookable = true) => ({
  id,
  name: id.toUpperCase(),
  capacity: 2,
  onlineBookable,
  placement: { x, y: 2, width: 2, height: 2, shape: "round" as const },
});
const layout = toLayout(plan, [table("a", 0), table("b", 4)]);

it("載入後直接儲存，內容不變", () => {
  expect(toInput(layout, layout)).toEqual({ plan, tables: [table("a", 0), table("b", 4)], removedTables: [] });
});

it("只把刪掉的桌子列為移除，新增後又刪掉的不算", () => {
  const now = { ...layout, items: layout.items.filter((i) => i.key !== "a") };
  expect(toInput(now, layout)).toMatchObject({ tables: [table("b", 4)], removedTables: ["a"] });
  expect(toInput(layout, now)).toMatchObject({ removedTables: [] });
});

it("留給現場的桌子儲存後仍然留給現場，不算進線上開放的座位", () => {
  const kept = toLayout(plan, [table("a", 0), table("b", 4, false)]);
  expect(toInput(kept, kept).tables).toEqual([table("a", 0), table("b", 4, false)]);
  expect(onlineSeats(kept)).toEqual({ open: 2, total: 4 });
  expect(onlineSeats(toLayout(plan, [table("b", 4, false)]))).toEqual({ open: 0, total: 2 });
});
