import { describe, expect, test } from "vitest";

import { freeSpot, move, overlapping, overlaps, position, type Rect, resize, smallest, tableSize } from "./floor-plan";

const grid = { columns: 10, rows: 8 };
const rect = (x: number, y: number, width = 2, height = 2) => ({ x, y, width, height });

describe("座位圖", () => {
  test("移動不會超出範圍", () => {
    expect(move(rect(4, 4), 1, -1, grid)).toEqual(rect(5, 3));
    expect(move(rect(4, 4), 99, 99, grid)).toEqual(rect(8, 6));
    expect(move(rect(4, 4), -99, -99, grid)).toEqual(rect(0, 0));
  });

  test("改變大小時左上角不動，至少一格，也不會超出範圍", () => {
    expect(resize(rect(4, 4), 1, 1, grid)).toEqual(rect(4, 4, 3, 3));
    expect(resize(rect(4, 4), -9, -9, grid)).toEqual(rect(4, 4, 1, 1));
    expect(resize(rect(4, 4), 99, 99, grid)).toEqual(rect(4, 4, 6, 4));
  });

  test("相鄰不算重疊", () => {
    expect(overlaps(rect(0, 0), rect(2, 0))).toBe(false);
    expect(overlaps(rect(0, 0), rect(1, 1))).toBe(true);
    const [a, b, c] = [rect(0, 0), rect(1, 1), rect(5, 5)];
    expect(overlapping([a, b, c])).toEqual(new Set([a, b]));
  });

  test("找空位時先留走道，不夠才貼著放", () => {
    expect(freeSpot(rect(0, 0), [], grid)).toEqual(rect(1, 1));
    expect(freeSpot(rect(0, 0), [rect(1, 1)], grid)).toEqual(rect(4, 1));
    expect(freeSpot({ width: 10, height: 2 }, [rect(0, 0, 10, 2)], grid)).toEqual(rect(0, 2, 10, 2));
    expect(freeSpot(rect(0, 0), [rect(0, 0, 10, 8)], grid)).toEqual(rect(0, 0));
  });

  test("一直新增桌子，在放滿之前都不會重疊", () => {
    const placed: Rect[] = [];
    for (let i = 0; i < 20; i++) {
      placed.push(freeSpot(tableSize(2), placed, { columns: 24, rows: 14 }));
    }
    expect(overlapping(placed).size).toBe(0);
  });

  test("縮小場地時不會切掉已經擺好的東西", () => {
    expect(smallest([])).toEqual({ columns: 8, rows: 6 });
    expect(smallest([rect(10, 1), rect(0, 7)])).toEqual({ columns: 12, rows: 9 });
  });

  test("位置換算成百分比", () => {
    expect(position(rect(5, 2), grid)).toEqual({ left: "50%", top: "25%", width: "20%", height: "25%" });
  });
});
