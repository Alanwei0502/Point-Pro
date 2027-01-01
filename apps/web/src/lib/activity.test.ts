import { createTranslator } from "next-intl";
import { describe, expect, test } from "vitest";

import en from "../../messages/en.json";
import zhTW from "../../messages/zh-TW.json";
import { activityValues } from "./activity";

const money = (amount: number) => `$${amount}`;

describe.each([
  ["zh-TW", zhTW] as const,
  ["en", en] as const,
])("%s 的操作紀錄", (locale, messages) => {
  const t = createTranslator({
    locale,
    messages: messages as typeof zhTW,
    namespace: "Activity.action",
    onError: (error) => {
      throw error;
    },
  });

  // role、from、to 由頁面換成目前語系的名稱。
  test.each(Object.keys(messages.Activity.action) as (keyof typeof zhTW.Activity.action)[])("%s 顯示得出說明，不會變成代碼", (action) => {
    const text = t(action, { ...activityValues({}, money), role: "", from: "", to: "" });
    expect(text).not.toContain("Activity.action");
  });
});

test("金額加上幣別，其他照當時的文字", () => {
  expect(activityValues({ name: "九折", counted: "1000", difference: "-20" }, money)).toMatchObject({
    name: "九折",
    counted: "$1000",
    difference: "$-20",
    location: "",
  });
});
