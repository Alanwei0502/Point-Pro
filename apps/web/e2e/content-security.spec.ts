import { expect, test } from "@playwright/test";

test("頁面被插入外站的程式時，瀏覽器不會載入", async ({ page }) => {
  await page.goto("http://localhost/");
  const blocked = await page.evaluate(
    () =>
      new Promise<string>((resolve) => {
        document.addEventListener("securitypolicyviolation", (e) => resolve(`${e.effectiveDirective} ${e.blockedURI}`));
        const script = document.createElement("script");
        script.src = "https://evil.test/steal.js";
        script.onerror = () => setTimeout(() => resolve("載入失敗，但不是被 CSP 擋下"), 1000);
        document.head.append(script);
      }),
  );
  expect(blocked).toBe("script-src-elem https://evil.test/steal.js");
});
