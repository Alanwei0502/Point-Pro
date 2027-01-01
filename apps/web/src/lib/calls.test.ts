import { expect, test } from "vitest";

import { waitingCalls } from "./calls";

const floor = {
  tables: [
    { name: "A1", visitId: "v1" },
    { name: "A2", visitId: "v1" },
    { name: "B1", visitId: "v2" },
    { name: "B2" },
  ],
  visits: [
    { id: "v1", calls: [{ kind: "checkout" as const, calledAt: "2027-01-01T12:05:00Z" }] },
    {
      id: "v2",
      calls: [
        { kind: "help" as const, calledAt: "2027-01-01T12:00:00Z" },
        { kind: "checkout" as const, calledAt: "2027-01-01T12:10:00Z" },
      ],
    },
  ],
};

test("等最久的排前面，併桌時列出所有桌號", () => {
  expect(waitingCalls(floor).map((c) => [c.tables.join("、"), c.kind])).toEqual([
    ["B1", "help"],
    ["A1、A2", "checkout"],
    ["B1", "checkout"],
  ]);
});

test("沒有人呼叫時是空的", () => {
  expect(waitingCalls({ ...floor, visits: [{ id: "v1", calls: [] }] })).toEqual([]);
});
