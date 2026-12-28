import type { Locale } from "@/i18n/routing";

// 產品首頁的網址帶有語系，搜尋引擎才會分別收錄；其他頁面的語系存在 cookie。
// 中文是 /，英文是 /en。不依瀏覽器的語言自動跳轉，搜尋引擎與使用者看到的才會一致。
export function marketingPath(pathname: string): { locale: Locale; pathname: string } {
  if (pathname === "/en" || pathname.startsWith("/en/")) {
    return { locale: "en", pathname: pathname.slice("/en".length) || "/" };
  }
  return { locale: "zh-TW", pathname };
}

export function marketingUrls(siteUrl: string): { locale: Locale; url: string }[] {
  return [
    { locale: "zh-TW", url: `${siteUrl}/` },
    { locale: "en", url: `${siteUrl}/en` },
  ];
}
