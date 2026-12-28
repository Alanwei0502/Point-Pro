import { describe, expect, it } from "vitest";

import { copyGroup, editGroup, groupContent, withoutNames } from "./option-groups";

const spice = {
  id: "g1",
  name: "辣度",
  minSelect: 1,
  maxSelect: 1,
  options: [
    { id: "o1", name: "不辣", priceDelta: 0 },
    { id: "o2", name: "特辣", priceDelta: 10 },
  ],
};

describe("選項群組的草稿", () => {
  it("編輯原有的群組時保留 ID", () => {
    expect(groupContent(editGroup(spice))).toEqual(spice);
  });

  it("套用常用群組時內容相同，但不帶原本的 ID", () => {
    expect(groupContent(copyGroup(spice))).toEqual({
      id: undefined,
      name: "辣度",
      minSelect: 1,
      maxSelect: 1,
      options: [
        { id: undefined, name: "不辣", priceDelta: 0 },
        { id: undefined, name: "特辣", priceDelta: 10 },
      ],
    });
  });

  it("同一個常用群組套用兩次，每一列的 key 都不同", () => {
    const [a, b] = [copyGroup(spice), copyGroup(spice)];
    const keys = [a, b].flatMap((g) => [g.key, ...g.options.map((o) => o.key)]);
    expect(new Set(keys).size).toBe(keys.length);
  });

  it("送出時去掉名稱前後的空白", () => {
    const draft = copyGroup({ ...spice, name: " 辣度 ", options: [{ name: " 小辣 ", priceDelta: 0 }] });
    expect(groupContent(draft)).toMatchObject({ name: "辣度", options: [{ name: "小辣" }] });
  });
});

it("withoutNames 去掉已經有的名稱", () => {
  expect(withoutNames([{ name: "辣度" }, { name: "甜度" }], [{ name: "辣度" }])).toEqual([{ name: "甜度" }]);
});
