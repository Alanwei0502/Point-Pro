import { expect, test } from "./record";
import { addItem, addTable, addToCart, clockIn, createBrand, dialog, hydrated, seatAtA1, setUpCounter } from "./support";

// 廚房的平板沒電或被關掉時，只有它自己知道。櫃台要看得到，否則客人點了餐，廚房卻沒有人做。
test("廚房的平板關掉後有新訂單，櫃台會看到提醒", async ({ page, browser }) => {
  const { brand, orderUrl } = await test.step("Given 客人已經入座", async () => {
    const brand = await createBrand(page, "e2e-kitchen-screen");
    await addItem(page, brand, "牛肉麵", "180");
    await addTable(page, brand);
    await setUpCounter(page, brand);
    await clockIn(page);
    return { brand, orderUrl: await seatAtA1(page) };
  });

  const openKitchen = async (name: string) => {
    // 沿用店長的登入來綁定，但是另一台裝置。
    const context = await browser.newContext({ locale: "zh-TW", storageState: await page.context().storageState() });
    const tablet = await context.newPage();
    await tablet.goto(`/${brand}/main/team`);
    await dialog(tablet, "綁定這台裝置", { name });
    await clockIn(tablet);
    const reported = tablet.waitForResponse((r) => r.url().endsWith("/pos/presence") && r.request().postData()!.includes("kitchen"));
    await tablet.getByRole("link", { name: "廚房", exact: true }).click();
    expect((await reported).status()).toBe(204);
    return tablet;
  };
  const notice = (name: string) => page.getByRole("status").getByText(`「${name}」的廚房畫面沒有開著`);

  const grill = await test.step("Given 熱食區與吧台各有一台平板開著廚房，然後都關掉", async () => {
    const [grill, bar] = [await openKitchen("熱食區平板"), await openKitchen("吧台平板")];
    await bar.context().close();
    await grill.goto("about:blank");
    return grill;
  });

  await test.step("Then 沒有要做的餐點時不提醒", async () => {
    await page.waitForTimeout(62_000); // 伺服器等 60 秒沒有回報，才當作沒有開著
    await page.goto("/pos/floor");
    await expect(page.getByRole("link", { name: "入座", exact: true })).toBeVisible();
    await expect(notice("熱食區平板")).toBeHidden();
  });

  await test.step("When 客人點餐，Then 櫃台不用重新整理就看到兩台都沒有開著", async () => {
    const guest = await (await browser.newContext({ locale: "zh-TW" })).newPage();
    await guest.goto(orderUrl);
    await addToCart(guest, "牛肉麵");
    await guest.getByRole("button", { name: /送出訂單/ }).click();
    await expect(notice("熱食區平板")).toBeVisible();
    await expect(notice("吧台平板")).toBeVisible();
  });

  await test.step("When 熱食區的平板重新打開廚房，Then 它的提醒自己消失，吧台的還在", async () => {
    await grill.goto("/pos/kitchen");
    await expect(grill.getByRole("button", { name: "牛肉麵 上菜" })).toBeVisible();
    await expect(notice("熱食區平板")).toBeHidden();
    await expect(notice("吧台平板")).toBeVisible();
  });

  await test.step("When 吧台的平板壞了，店員按不用再提醒，Then 消失", async () => {
    const dismiss = page.getByRole("button", { name: "不用再提醒：吧台平板" });
    await hydrated(dismiss);
    await dismiss.click();
    await expect(notice("吧台平板")).toBeHidden();
  });
});
