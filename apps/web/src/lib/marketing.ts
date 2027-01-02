import type { Locale } from "@/i18n/routing";

// 產品首頁的網址帶有語系，搜尋引擎才會分別收錄；其他頁面的語系存在 cookie。
// 中文是 /，英文是 /en。不依瀏覽器的語言自動跳轉，搜尋引擎與使用者看到的才會一致。
export function marketingPath(pathname: string): { locale: Locale; pathname: string } {
  if (pathname === "/en" || pathname.startsWith("/en/")) {
    return { locale: "en", pathname: pathname.slice("/en".length) || "/" };
  }
  return { locale: "zh-TW", pathname };
}

// 首頁某個語系的連結。basePath 是網站所在的路徑，放在網域的根目錄時是空的。
export function marketingHref(locale: Locale, basePath = ""): string {
  return basePath + (locale === "en" ? "/en" : "/");
}

// 發布到 GitHub Pages 的首頁（make showcase）才有設定。appUrl 是後台的完整網址，還沒有後台時是空的。
export const showcase = {
  basePath: process.env.SHOWCASE_BASE_PATH,
  appUrl: process.env.SHOWCASE_APP_URL,
};

// 「登入」與「免費開店」按鈕的連結。
// 正式環境是 /start，由 proxy.ts 轉到後台。GitHub Pages 沒有 proxy，只能在建置時決定：
// 有後台就直接連過去，還沒有就到「即將開放」頁。
export function startHref(locale: Locale, { basePath, appUrl }: { basePath?: string; appUrl?: string }): string {
  if (!basePath) {
    return "/start";
  }
  return appUrl || `${marketingHref(locale, basePath).replace(/\/$/, "")}/soon`;
}

// 公開示範的入口（見 demo/README.md），結尾是 /，後面可以直接接示範裡的路徑。
export function demoHref(locale: Locale, basePath = ""): string {
  return `${basePath}/demo/${locale === "en" ? "en/" : ""}`;
}

export function marketingUrls(siteUrl: string): { locale: Locale; url: string }[] {
  return [
    { locale: "zh-TW", url: marketingHref("zh-TW", siteUrl) },
    { locale: "en", url: marketingHref("en", siteUrl) },
  ];
}
