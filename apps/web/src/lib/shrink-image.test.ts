import { describe, expect, it } from "vitest";

import { fitWithin } from "./shrink-image";

describe("圖片縮小後的尺寸", () => {
  it("長邊超過上限時，等比例縮小到上限", () => {
    expect(fitWithin(2000, 1500, 640)).toEqual({ width: 640, height: 480 });
    expect(fitWithin(3000, 4000, 640)).toEqual({ width: 480, height: 640 });
  });

  it("本來就不超過上限時，不放大", () => {
    expect(fitWithin(640, 480, 640)).toEqual({ width: 640, height: 480 });
    expect(fitWithin(80, 60, 640)).toEqual({ width: 80, height: 60 });
  });

  it("很細長的圖片，短邊至少 1 px", () => {
    expect(fitWithin(10_000, 2, 640)).toEqual({ width: 640, height: 1 });
  });
});
