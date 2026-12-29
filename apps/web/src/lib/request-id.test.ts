import { describe, expect, it } from "vitest";

import { RequestId } from "./request-id";

describe("RequestId", () => {
  it.each(["no_response", "internal"])("不確定有沒有成功（%s）時，再送一次用同一個", (error) => {
    const id = new RequestId();
    const first = id.take();
    id.settle(error);
    expect(id.take()).toBe(first);
  });

  it.each([undefined, "slot_full", "already_booked"])("收到明確的結果（%s）之後換新的", (error) => {
    const id = new RequestId();
    const first = id.take();
    id.settle(error);
    expect(id.take()).not.toBe(first);
  });

  it("斷線好幾次之後才收到結果，下一筆仍然是新的", () => {
    const id = new RequestId();
    const first = id.take();
    id.settle("no_response");
    id.take();
    id.settle("no_response");
    expect(id.take()).toBe(first);
    id.settle();
    expect(id.take()).not.toBe(first);
  });
});
