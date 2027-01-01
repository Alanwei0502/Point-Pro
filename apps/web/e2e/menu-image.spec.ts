import { type Page } from "@playwright/test";

import { expect, test } from "./record";
import { addItem, createBrand, hydrated } from "./support";

// 縮小要用到瀏覽器的 canvas，單元測試測不到。
test("管理者上傳餐點圖片，存進去的是縮小後的圖片", async ({ page }) => {
  await test.step("Given 菜單上有一道餐點", async () => {
    const brand = await createBrand(page, "e2e-image");
    await addItem(page, brand, "牛肉麵", "180");
    await page.getByRole("link", { name: "牛肉麵" }).click();
    await hydrated(page.getByLabel("圖片"));
  });
  const image = page.locator("main:visible form img");

  await test.step("When 上傳 2000×1500 的圖片，Then 存進去的是 640×480，而且檔案變小", async () => {
    const photo = await draw(page, 2000, 1500);
    await page.getByLabel("圖片").setInputFiles({ name: "photo.png", mimeType: "image/png", buffer: photo });
    await expect(image).toBeVisible();
    const saved = await stored(page, await image.getAttribute("src"));
    expect(saved).toMatchObject({ width: 640, height: 480, type: "image/webp" });
    expect(saved.size).toBeLessThan(photo.length);
  });

  await test.step("When 上傳 80×60 的圖片，Then 不會被放大", async () => {
    const before = await image.getAttribute("src");
    const icon = await draw(page, 80, 60);
    await page.getByLabel("圖片").setInputFiles({ name: "icon.png", mimeType: "image/png", buffer: icon });
    await expect(image).not.toHaveAttribute("src", before!);
    expect(await stored(page, await image.getAttribute("src"))).toMatchObject({ width: 80, height: 60 });
  });

  await test.step("When 上傳壞掉的圖片，Then 被拒絕，原本的圖片不變", async () => {
    const before = await image.getAttribute("src");
    await page
      .getByLabel("圖片")
      .setInputFiles({ name: "broken.png", mimeType: "image/png", buffer: Buffer.from("not an image") });
    await expect(page.getByText("圖片上傳失敗")).toBeVisible();
    await expect(image).toHaveAttribute("src", before!);
  });
});

// 產生一張有內容的 PNG。純色的圖片壓縮後太小，看不出有沒有縮小。
async function draw(page: Page, width: number, height: number) {
  const base64 = await page.evaluate(
    ([width, height]) => {
      const canvas = document.createElement("canvas");
      canvas.width = width;
      canvas.height = height;
      const context = canvas.getContext("2d")!;
      for (let i = 0; i < 300; i++) {
        context.fillStyle = `hsl(${(i * 47) % 360} 70% 50%)`;
        context.fillRect((i * 97) % width, (i * 61) % height, width / 8, height / 8);
      }
      return canvas.toDataURL("image/png").split(",")[1];
    },
    [width, height],
  );
  return Buffer.from(base64, "base64");
}

// 直接讀取存在 S3 的檔案，檢查真正的尺寸。
async function stored(page: Page, src: string | null) {
  const response = await page.request.get(src!);
  const body = await response.body();
  const type = response.headers()["content-type"];
  const size = await page.evaluate(async (url) => {
    const image = new Image();
    image.src = url;
    await image.decode();
    return { width: image.naturalWidth, height: image.naturalHeight };
  }, `data:${type};base64,${body.toString("base64")}`);
  return { ...size, type, size: body.length };
}
