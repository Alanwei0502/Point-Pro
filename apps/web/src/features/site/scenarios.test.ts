import { expect, it } from "vitest";

import en from "../../../messages/en.json";
import zh from "../../../messages/zh-TW.json";
import { scenarios } from "./scenarios";

it.each([["zh-TW", zh], ["en", en]])("示範的每個情境都有 %s 的說明，也沒有多餘的", (_, messages) => {
  const described = Object.fromEntries(Object.entries(messages.Demo.groups).map(([group, { items }]) => [group, Object.keys(items)]));
  expect(described).toEqual(Object.fromEntries(Object.entries(scenarios).map(([group, items]) => [group, Object.keys(items)])));
});

it("示範的路徑都是資料夾，靜態網站才找得到", () => {
  for (const path of Object.values(scenarios).flatMap((group) => Object.values(group))) {
    expect(path).toMatch(/^(app|shop|go)\/.*[^/]?\/$/);
  }
});
