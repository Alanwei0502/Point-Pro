import { describe, expect, it } from "vitest";

import { searchMenu } from "./menu-search";

const item = (name: string) => ({ id: name, name });
const menu = [
  { id: "meat", name: "熱炒肉類", items: [item("宮保雞丁"), item("蔥爆牛肉"), item("沙茶炒牛肉")] },
  { id: "drink", name: "飲料", items: [item("Coca Cola"), item("紅茶")] },
];
const found = (query: string) => searchMenu(menu, query).flatMap((c) => c.items.map((i) => i.name));

describe("搜尋餐點", () => {
  it("沒有輸入時是整份菜單", () => {
    expect(searchMenu(menu, "")).toEqual(menu);
    expect(searchMenu(menu, "  ")).toEqual(menu);
  });

  it("字的順序相同就算符合，不用連在一起", () => {
    expect(found("牛肉")).toEqual(["蔥爆牛肉", "沙茶炒牛肉"]);
    expect(found("宮雞")).toEqual(["宮保雞丁"]);
    expect(found("雞宮")).toEqual([]);
  });

  it("不分大小寫，也不管空白", () => {
    expect(found("cocacola")).toEqual(["Coca Cola"]);
    expect(found(" 紅 茶 ")).toEqual(["紅茶"]);
  });

  it("沒有符合的分類不會出現", () => {
    expect(searchMenu(menu, "紅茶").map((c) => c.id)).toEqual(["drink"]);
    expect(searchMenu(menu, "披薩")).toEqual([]);
  });
});
