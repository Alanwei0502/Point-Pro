import { expect, test } from "@playwright/test";

import { clockIn, createBrand, fill, setUpCounter } from "./support";

// 模擬的出單機（apps/api/internal/devprinter）。
const PRINTER_URL = process.env.E2E_PRINTER_URL ?? "http://localhost:8093";

test("店長新增出單機、印測試頁；缺紙時門市裝置看得到", async ({ page, context }) => {
  const brand = await test.step("Given 有一台門市裝置的店", async () => {
    const slug = await createBrand(page, "e2e-printer");
    await setUpCounter(page, slug);
    return slug;
  });
  const settings = page.getByRole("list", { name: "出單機" });
  const machine = await context.newPage();

  await test.step("When 店長新增廚房的出單機，並把網址填進機器", async () => {
    await page.goto(`/${brand}/main/settings`);
    await page.getByRole("button", { name: "新增出單機" }).click();
    const box = page.getByRole("dialog");
    await fill(box, { name: "廚房" });
    await box.getByRole("button", { name: "新增出單機" }).click();
    const address = await box.getByLabel("出單機的網址").inputValue();
    await page.keyboard.press("Escape");
    await expect(settings.getByText("還沒有連線過", { exact: false })).toBeVisible();

    await machine.goto(PRINTER_URL);
    await machine.getByLabel("出單機的網址").fill(address);
    await machine.getByRole("button", { name: "連線" }).click();
  });

  await test.step("And 印測試頁，Then 機器印出一張，設定顯示正常", async () => {
    await page.getByRole("button", { name: "印測試頁：廚房" }).click();
    await expect(page.getByText("已送出")).toBeVisible();
    await expect(machine.getByText("印了 1 張")).toBeVisible();
    await page.reload();
    await expect(settings.getByText(/正常，最後連線/)).toBeVisible();
  });

  await test.step("When 機器缺紙，Then 門市裝置不用重新整理就看到提醒，裝好紙後消失", async () => {
    await clockIn(page);
    const notice = page.getByText("「廚房」出單機缺紙", { exact: false });
    await expect(notice).toBeHidden();
    await machine.getByRole("button", { name: "缺紙" }).click();
    await expect(notice).toBeVisible();
    await machine.getByRole("button", { name: "正常" }).click();
    await expect(notice).toBeHidden();
  });
});
