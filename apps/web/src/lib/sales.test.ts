import { describe, expect, it } from "vitest";

import { axisTop, changePercent, parsePeriod } from "./sales";

describe("parsePeriod", () => {
  it("接受 1、7、30 天", () => {
    expect(["1", "7", "30"].map(parsePeriod)).toEqual([1, 7, 30]);
  });

  it("沒有指定或亂改網址時是 7 天", () => {
    expect([undefined, "", "8", "7.0", ["1", "30"]].map(parsePeriod)).toEqual([7, 7, 7, 7, 7]);
  });
});

describe("changePercent", () => {
  it("和前一段期間相差的百分比，四捨五入到整數", () => {
    expect(changePercent(1125, 1000)).toBe(13);
    expect(changePercent(500, 1000)).toBe(-50);
    expect(changePercent(1000, 1000)).toBe(0);
  });

  it("前一段期間沒有營業額時不能比較", () => {
    expect(changePercent(1000, 0)).toBeUndefined();
  });
});

describe("axisTop", () => {
  it("刻度的最大值是好讀的整數，而且不小於資料", () => {
    expect([1, 60, 240, 998, 1000, 1001, 84_300].map(axisTop)).toEqual([2, 60, 400, 1000, 1000, 2000, 100_000]);
  });

  it("一半的刻度也是整數", () => {
    for (let max = 1; max < 3000; max += 7) {
      expect(Number.isInteger(axisTop(max) / 2)).toBe(true);
    }
  });

  it("都是 0 的時候仍然有刻度", () => {
    expect(axisTop(0)).toBe(100);
  });
});
