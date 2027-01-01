import { expect, test } from "@playwright/test";

import { addTable, addToCart, clockIn, createBrand, dialog, fill, hydrated, seatAtA1, setUpCounter } from "./support";

// 模擬的出單機（apps/api/internal/devprinter）。
const PRINTER_URL = process.env.E2E_PRINTER_URL ?? "http://localhost:8093";

test("依出餐區印廚房單，廚房畫面只看自己那一區", async ({ page, context, browser }) => {
  const brand = await test.step("Given 有熱食與吧台兩個出餐區的菜單", async () => {
    const slug = await createBrand(page, "e2e-station");
    await page.goto(`/${slug}/menu/stations`);
    for (const name of ["熱食", "吧台"]) {
      await dialog(page, "新增出餐區", { name });
      await expect(page.getByText(name, { exact: true })).toBeVisible();
    }
    for (const [category, station, item, price] of [
      ["主食", "熱食", "牛肉麵", "180"],
      ["飲料", "吧台", "紅茶", "30"],
    ]) {
      await page.goto(`/${slug}/menu`);
      await page.getByRole("button", { name: "新增分類" }).click();
      const box = page.getByRole("dialog");
      await fill(box, { name: category });
      await box.getByLabel("出餐區").selectOption(station);
      await box.locator("button[type=submit]").click();
      await expect(box).toBeHidden();
      await page.getByRole("link", { name: "新增餐點" }).click();
      await page.getByRole("combobox", { name: "分類" }).selectOption(category);
      await fill(page.locator("main:visible"), { name: item, price });
      await page.getByRole("button", { name: "儲存" }).click();
      await expect(page.getByRole("link", { name: item })).toBeVisible();
    }
    await page.goto(`/${slug}/menu/stations`);
    await expect(page.getByRole("listitem").filter({ hasText: "熱食" })).toContainText("主食");
    await addTable(page, slug);
    await setUpCounter(page, slug);
    return slug;
  });

  const machine = await context.newPage();
  await test.step("And 熱食的廚房單由「廚房」這一台印", async () => {
    await page.goto(`/${brand}/main/settings`);
    await page.getByRole("button", { name: "新增出單機" }).click();
    const box = page.getByRole("dialog");
    await fill(box, { name: "廚房" });
    await box.getByRole("button", { name: "新增出單機" }).click();
    const address = await box.getByLabel("出單機的網址").inputValue();
    await page.keyboard.press("Escape");
    await machine.goto(PRINTER_URL);
    await machine.getByLabel("出單機的網址").fill(address);
    await machine.getByRole("button", { name: "連線" }).click();

    const hot = page.getByLabel("熱食");
    await hydrated(hot);
    await hot.selectOption("廚房");
    await page.getByRole("button", { name: "儲存廚房單設定" }).click();
    await expect(page.getByText("已儲存")).toBeVisible();
    await page.reload();
    await expect(page.getByLabel("熱食")).toHaveValue(/.+/);
    await expect(page.getByLabel("吧台")).toHaveValue("");
  });

  await clockIn(page);
  const orderUrl = await seatAtA1(page);
  const guest = await (await browser.newContext({ locale: "zh-TW", viewport: { width: 390, height: 844 } })).newPage();
  const order = async (...names: string[]) => {
    await guest.goto(orderUrl);
    for (const name of names) {
      await addToCart(guest, name);
    }
    await guest.getByRole("button", { name: /送出訂單/ }).click();
    await expect(guest.getByText(names[0]).first()).toBeVisible();
  };
  const ticket = page.getByRole("article", { name: /A1/ });

  await test.step("When 廚房的平板只看熱食並打開提示音", async () => {
    await page.addInitScript(() => {
      const start = OscillatorNode.prototype.start;
      OscillatorNode.prototype.start = function (when) {
        document.documentElement.dataset.beeps = String(Number(document.documentElement.dataset.beeps ?? 0) + 1);
        start.call(this, when);
      };
    });
    await page.goto("/pos/kitchen");
    const station = page.getByLabel("出餐區");
    await hydrated(station);
    await station.selectOption("熱食");
    await page.getByRole("button", { name: /提示音/ }).click();
  });

  await test.step("And 顧客只點紅茶，Then 熱食的畫面沒有訂單、不響，也不印", async () => {
    await order("紅茶");
    await page.goto("/pos/orders");
    await expect(page.getByText("紅茶")).toBeVisible();
    await page.goto("/pos/kitchen");
    await expect(page.getByLabel("出餐區")).toHaveValue(/.+-.+/); // 重新打開後仍然只看熱食
    await expect(page.getByText("目前沒有要做的餐點")).toBeVisible();
    await expect(page.locator("html[data-beeps]")).toHaveCount(0);
    await expect(machine.getByText("印了 0 張")).toBeVisible();
  });

  await test.step("When 顧客點牛肉麵與紅茶，Then 熱食響一次、只看到牛肉麵，印出一張", async () => {
    await page.locator("h1").click(); // 提示音要碰一下畫面才能發出
    await order("牛肉麵", "紅茶");
    await expect(ticket).toContainText("牛肉麵");
    await expect(ticket).not.toContainText("紅茶");
    await expect(page.locator("html[data-beeps='2']")).toHaveCount(1); // 一次提示是兩聲
    await expect(machine.getByText("印了 1 張")).toBeVisible();
  });

  await test.step("When 改看吧台，Then 原本就有的兩張紅茶不算新訂單，不會響", async () => {
    await page.getByLabel("出餐區").selectOption("吧台");
    await expect(ticket).toHaveCount(2);
    await expect(ticket.first()).toContainText("紅茶");
    await expect(page.locator("html[data-beeps='2']")).toHaveCount(1);
  });

  await test.step("When 補印與取消，Then 各多印一張；沒有出單機的訂單說明原因", async () => {
    await page.goto("/pos/orders");
    const both = page.getByRole("article").filter({ hasText: "牛肉麵" });
    const reprint = both.getByRole("button", { name: /補印 #\d+ 的廚房單/ });
    await hydrated(reprint);
    await reprint.click();
    await expect(machine.getByText("印了 2 張")).toBeVisible();

    await both.getByRole("listitem").filter({ hasText: "牛肉麵" }).getByRole("button", { name: "取消餐點" }).click();
    await page.getByRole("dialog").getByRole("button", { name: "取消餐點" }).click();
    await expect(machine.getByText("印了 3 張")).toBeVisible();

    const teaOnly = page.getByRole("article").filter({ hasNotText: "牛肉麵" });
    await teaOnly.getByRole("button", { name: /補印/ }).click();
    await expect(page.getByText("這張訂單的餐點沒有設定出單機", { exact: false })).toBeVisible();
  });
});
