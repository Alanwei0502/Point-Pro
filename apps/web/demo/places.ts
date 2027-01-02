// 示範網站的網址：真正的系統有兩個網站（後台與門市裝置、顧客頁面），而且語系存在 cookie。
// 靜態檔沒有子網域也沒有 cookie，所以網站與語系都放進路徑，查詢參數變成最後一層資料夾：
//   app.localhost/pos/bills?date=2027-01-01 的英文版 → en/app/pos/bills/date=2027-01-01/
//
// 輸出程式（export.ts）與瀏覽器（runtime.ts）共用這一份，兩邊才不會對不起來。

export type Site = "app" | "shop";
export type Place = { locale: string; site: Site; path: string };

export const DEFAULT_LOCALE = "zh-TW";

// 頁面所在的資料夾，相對於示範網站的根目錄。
export function folderOf({ locale, site, path }: Place): string {
  const { pathname, searchParams } = new URL(path, "http://localhost");
  searchParams.sort();
  const query = searchParams.toString();
  return [locale === DEFAULT_LOCALE ? "" : locale, site, ...pathname.split("/"), query].filter(Boolean).join("/") + "/";
}

// 畫面上的連結指向哪一頁。from 是目前的頁面；離開系統的連結（電話、其他網站）回傳 undefined。
export function placeOf(href: string, from: Place, brand: string): Place | undefined {
  const hosts: Record<string, Site> = { "app.localhost": "app", [`${brand}.localhost`]: "shop" };
  const here = Object.keys(hosts).find((host) => hosts[host] === from.site);
  let url: URL;
  try {
    url = new URL(href, `http://${here}${from.path}`);
  } catch {
    return undefined;
  }
  const site = hosts[url.host];
  if (url.protocol !== "http:" || !site) {
    return undefined;
  }
  // 切換語系時，next-intl 會前往 /{語系}/...，由伺服器記住選擇再拿掉。
  const [, first, ...rest] = url.pathname.split("/");
  if (first === "en" || first === "zh-TW") {
    return { locale: first, site, path: `/${rest.join("/")}${url.search}` };
  }
  return { locale: from.locale, site, path: url.pathname + url.search };
}
