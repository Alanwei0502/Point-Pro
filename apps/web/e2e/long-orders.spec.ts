import { randomUUID } from "node:crypto";

import type { Page } from "@playwright/test";

import { expect, test } from "./record";
import { addItem, addTable, clockIn, createBrand, hydrated, seatAtA1, setUpCounter } from "./support";

const TABLET = { width: 1180, height: 820 };
const LINES = 30;
const LONG_NOTE = "對花生與甲殼類過敏請換鍋，不要香菜不要蔥，少鹽少油，湯麵分開裝。".repeat(4).slice(0, 100);
const LONG_WORD = `https://example.com/${"allergy".repeat(20)}`.slice(0, 100);

test.use({ viewport: TABLET });

async function placeLongOrder(page: Page, orderUrl: string, itemId: string) {
  const note = (i: number) => [LONG_NOTE, LONG_WORD][i] ?? `第 ${i + 1} 道`;
  const order = {
    token: new URL(orderUrl).pathname.split("/").pop(),
    requestId: randomUUID(),
    expectedTotal: 180 * 3 * LINES,
    items: Array.from({ length: LINES }, (_, i) => ({ itemId, quantity: 3, optionIds: [], note: note(i) })),
  };
  const status = await page.evaluate(async (body) => {
    const headers = { "Content-Type": "application/json" };
    return (await fetch("/api/visits/orders", { method: "POST", headers, body: JSON.stringify(body) })).status;
  }, order);
  expect(status).toBe(201);
}

const cutOff = (page: Page) =>
  page.getByRole("article").evaluate((card) => {
    const board = card.closest("ul")!;
    const bottom = board.getBoundingClientRect().top + board.clientHeight;
    const pieces = [...card.getClientRects()];
    const whole = (r: DOMRect) => r.bottom <= bottom + 1 && pieces.some((p) => r.left >= p.left - 1 && r.right <= p.right + 1);
    const texts = [...card.querySelectorAll("ul span, ul p")].filter((el) => !el.closest("[aria-hidden]"));
    return [...card.querySelectorAll("button, [role=button]"), ...texts]
      .filter((el) => [...el.getClientRects()].some((r) => !whole(r)) || el.scrollWidth > el.clientWidth + 1)
      .filter((el) => getComputedStyle(el).display !== "inline" || [...el.getClientRects()].some((r) => !whole(r)))
      .map((el) => el.getAttribute("aria-label") ?? el.textContent);
  });

const rightEdge = (box: { x: number; width: number } | null) => box!.x + box!.width;

test("一張訂單有很多道、備註很長時，廚房與待出餐的每一道都看得到、按得到", async ({ page }) => {
  await test.step("Given A1 一次點了 30 道，其中有 100 字的備註和不能斷行的網址", async () => {
    const brand = await createBrand(page, "e2e-long-order");
    await addItem(page, brand, "牛肉麵", "180");
    const itemId = (await page.getByRole("link", { name: "牛肉麵" }).getAttribute("href"))!.split("/").pop()!;
    await addTable(page, brand);
    await setUpCounter(page, brand);
    await clockIn(page);
    await placeLongOrder(page, await seatAtA1(page), itemId);
  });
  const ticket = page.getByRole("article");
  const continued = page.locator("[data-continued] span:last-child");
  const after = page.getByRole("button", { name: "後面還有 1 張訂單" });

  await test.step("When 打開廚房，Then 接到右邊幾欄，每一欄都寫桌號，也寫出後面還有", async () => {
    await page.goto("/pos/kitchen");
    await expect(ticket.getByRole("button", { name: "牛肉麵 上菜" })).toHaveCount(LINES);
    await expect(continued.first()).toHaveText(/^續 2\//);
    await expect(ticket.getByText("A1", { exact: true })).toHaveCount((await continued.count()) + 1);
    expect(await cutOff(page)).toEqual([]);
    await expect(after).toBeVisible();
  });

  await test.step("When 一直往後翻，Then 最後一道上得了菜", async () => {
    await hydrated(after);
    const last = ticket.getByRole("button", { name: "牛肉麵 上菜" }).last();
    await expect(async () => {
      await after.click({ timeout: 1_000 });
      await expect(after).toHaveCount(0, { timeout: 1_000 });
    }).toPass();
    await expect.poll(async () => rightEdge(await last.boundingBox())).toBeLessThanOrEqual(TABLET.width);
    await expect(last).toContainText("第 30 道");
    await last.click();
    await expect(ticket.getByText("第 30 道")).toHaveCount(0);
  });

  await test.step("When 打開待出餐，上 1 份、取消 1 份，Then 所有按鈕都還在訂單裡", async () => {
    await page.goto("/pos/orders");
    const dish = ticket.getByRole("listitem").filter({ hasText: "第 3 道" });
    const serveOne = dish.getByRole("button", { name: "牛肉麵 上 1 份" });
    await hydrated(serveOne);
    await serveOne.click();
    await expect(dish.getByText("已上 1/3")).toBeVisible();
    await dish.getByRole("button", { name: "取消餐點：牛肉麵" }).click();
    const box = page.getByRole("dialog");
    await box.getByLabel("取消幾份").fill("1");
    await box.getByRole("button", { name: "取消餐點" }).click();
    await expect(dish.getByText("取消 1", { exact: true })).toBeVisible();
    await expect(continued.first()).toHaveText(/^續 2\//);
    expect(await cutOff(page)).toEqual([]);
  });

  await test.step("When 正在取消餐點時平板轉成直的，Then 訂單重新分欄，視窗還開著", async () => {
    await ticket.getByRole("listitem").filter({ hasText: "第 8 道" }).getByRole("button", { name: "取消餐點：牛肉麵" }).click();
    const box = page.getByRole("dialog");
    await box.getByLabel("取消幾份").fill("2");
    const columns = await continued.count();
    await page.setViewportSize({ width: TABLET.height, height: TABLET.width });
    await expect.poll(() => continued.count()).not.toBe(columns);
    await expect(box.getByLabel("取消幾份")).toHaveValue("2");
    await page.keyboard.press("Escape");
  });

  await test.step("When 換成手機，Then 整頁往下捲，不分欄", async () => {
    await page.setViewportSize({ width: 390, height: 844 });
    await expect(continued).toHaveCount(0);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth)).toBeLessThanOrEqual(0);
  });
});
