import { expect, test } from "@playwright/test";

import { addTable, createBrand, openEveryDay } from "./support";

test("新門市照著清單設定，做完一項就少一項", async ({ page }) => {
  const list = page.getByRole("list", { name: /開始營業前/ });
  const brand = await test.step("Given 剛建立的品牌", () => createBrand(page, "e2e-setup"));

  await test.step("When 打開門市總覽，Then 列出六項", async () => {
    await page.goto(`/${brand}/main`);
    await expect(page.getByRole("heading", { name: "開始營業前，還有 6 項要設定" })).toBeVisible();
    await expect(list.getByRole("listitem")).toHaveCount(6);
  });

  await test.step("When 從清單前往新增桌子並設定營業時間，Then 那兩項消失", async () => {
    await list.getByRole("link", { name: /新增桌子/ }).click();
    await expect(page).toHaveURL(new RegExp(`/${brand}/main/floor-plan$`));
    await addTable(page, brand);
    await openEveryDay(page, brand);
    await page.goto(`/${brand}/main`);
    await expect(list.getByRole("listitem")).toHaveCount(4);
    await expect(list.getByText("新增桌子")).toBeHidden();
    await expect(list.getByText("設定營業時間")).toBeHidden();
  });
});
